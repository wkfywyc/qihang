// Package browser owns the F4 platform windows.
//
// Wails v2 officially supports exactly ONE window per process (multi-window
// is a v3 feature). The workbench itself is that single Wails window; every
// platform tile opens a separate, frameless, native WebView window created by
// the platform layer (WebView2 on Windows, WebKitGTK on Linux). Both backends
// share <AppDataDir>/webview so login state persists and is shared between
// platform windows. This file holds the shared window registry and policy;
// browser_windows.go / browser_linux.go hold the native implementations.
package browser

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"

	"qihang/internal/i18n"
	"qihang/internal/model"
	"qihang/internal/store"
)

// NativeWindow is what each platform backend returns.
type NativeWindow interface {
	Focus()
	Close()
	// ApplyTheme re-skins the self-drawn 32px title bar of an already-open
	// window. theme is always a concrete "dark" / "light".
	ApplyTheme(theme string)
	// ApplyLang re-translates the self-drawn bar labels, so a language switch
	// is genuinely global and does not leave already-open windows in the old
	// language (a real requirement of acceptance criterion 6).
	ApplyLang(lang string)
	// SetBackdrop opts this window into (or out of) OS-level transparent
	// composition. It is a runtime operation on our native windows; the one
	// Wails window is configured once at creation in main.go.
	SetBackdrop(b Backdrop)
	// Move relocates the native frame to (x, y) without changing its size.
	// Used by the mini window; page drags (MoveFloatBy) and SetFloatPosition
	// both end up here.
	Move(x, y int)
}

// Default position of the mini workbench on first open, in screen pixels.
// This is the last-resort fallback; the app layer normally asks
// DefaultFloatPosition for the primary work area's bottom-right corner.
const (
	defaultFloatX = 880
	defaultFloatY = 120
)

// Size of the fixed mini workbench window, in screen pixels.
const (
	FloatWidth  = 260
	FloatHeight = 260
)

// Manager keeps one window per platform id: repeated clicks focus the existing
// window instead of spawning duplicates.
type Manager struct {
	mu sync.Mutex
	// openMu serialises native window creation. Without it two fast clicks on
	// the same tile could both pass the "not open yet" check and create two
	// windows; on Linux the second creation would also overwrite the first
	// window's ready/close callback slot keyed by platform id.
	openMu        sync.Mutex
	windows       map[string]NativeWindow
	infos         map[string]model.WindowInfo
	lang          string
	theme         string
	backdrop      Backdrop
	floatBackdrop Backdrop
	floatX        int
	floatY        int
	onChange      func()
}

// SetOnChange registers a notification fired whenever the open-window set
// changes, so the settings drawer can refresh without polling.
func (m *Manager) SetOnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

func (m *Manager) notify() {
	m.mu.Lock()
	fn := m.onChange
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func NewManager(lang string) *Manager {
	return &Manager{
		windows:       map[string]NativeWindow{},
		infos:         map[string]model.WindowInfo{},
		lang:          lang,
		theme:         "dark",
		backdrop:      BackdropNone,
		floatBackdrop: BackdropNone,
		floatX:        defaultFloatX,
		floatY:        defaultFloatY,
	}
}

func (m *Manager) SetLang(lang string) {
	m.mu.Lock()
	m.lang = lang
	ws := make([]NativeWindow, 0, len(m.windows))
	for _, w := range m.windows {
		ws = append(ws, w)
	}
	m.mu.Unlock()
	for _, w := range ws {
		w.ApplyLang(lang)
	}
}

// SetTheme updates the look used for future windows and re-skins every window
// that is already open, so a settings change never leaves mixed title bars.
func (m *Manager) SetTheme(theme string) {
	if theme != "light" {
		theme = "dark"
	}
	m.mu.Lock()
	m.theme = theme
	ws := make([]NativeWindow, 0, len(m.windows))
	for _, w := range m.windows {
		ws = append(ws, w)
	}
	m.mu.Unlock()
	for _, w := range ws {
		w.ApplyTheme(theme)
	}
}

// SetBackdrop applies a native material to every already-open native window
// and remembers it for windows opened later. A change of preset must not leave
// one platform window on Acrylic while its sibling is on Mica.
func (m *Manager) SetBackdrop(b Backdrop) {
	m.mu.Lock()
	m.backdrop = b
	ws := make([]NativeWindow, 0, len(m.windows))
	for id, w := range m.windows {
		if id != FloatWindowID {
			ws = append(ws, w)
		}
	}
	m.mu.Unlock()
	for _, w := range ws {
		w.SetBackdrop(b)
	}
}

// SetFloatBackdrop changes only the mini window's native material, so the
// independent float appearance (TODO.md section C) really is independent of
// the platform windows and the workbench.
func (m *Manager) SetFloatBackdrop(b Backdrop) {
	m.mu.Lock()
	m.floatBackdrop = b
	w := m.windows[FloatWindowID]
	m.mu.Unlock()
	if w != nil {
		w.SetBackdrop(b)
	}
}

// SetFloatPosition remembers where the mini window should be placed and, if it
// is already open, moves it there immediately. A page drag (MoveFloatBy) is
// the other repositioning path; both move the window through Move.
func (m *Manager) SetFloatPosition(x, y int) {
	m.mu.Lock()
	m.floatX, m.floatY = x, y
	w := m.windows[FloatWindowID]
	m.mu.Unlock()
	if w != nil {
		w.Move(x, y)
	}
}

// MoveFloatBy shifts the remembered mini-window position by (dx, dy) and moves
// an already-open mini window by the same amount. The result is clamped so the
// mini window can never be dragged off the top-left edge of the coordinate
// space (negative positions would be invisible on Windows).
func (m *Manager) MoveFloatBy(dx, dy int) {
	m.mu.Lock()
	x, y := m.floatX+dx, m.floatY+dy
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	m.floatX, m.floatY = x, y
	w := m.windows[FloatWindowID]
	m.mu.Unlock()
	if w != nil {
		w.Move(x, y)
	}
}

// FloatPosition returns the position the mini window currently remembers
// (either the last SetFloatPosition or the last drag). It does not read the
// OS position, so it stays valid while the mini window is closed.
func (m *Manager) FloatPosition() (int, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.floatX, m.floatY
}

// Open focuses an existing window or creates a new frameless one.
func (m *Manager) Open(p model.Platform) error {
	m.openMu.Lock()
	defer m.openMu.Unlock()

	m.mu.Lock()
	if w, ok := m.windows[p.ID]; ok {
		m.mu.Unlock()
		w.Focus()
		return nil
	}
	lang, theme, backdrop := m.lang, m.theme, m.backdrop
	m.mu.Unlock()

	// created/closedEarly are guarded by m.mu. The callback fires on the native
	// UI thread and keeps its own window identity: a late close callback from
	// an older window must never delete a newer window registered under the
	// same platform id.
	var created NativeWindow
	closedEarly := false
	w, err := openPlatformWindow(p, lang, theme, backdrop, func() {
		m.mu.Lock()
		if created == nil {
			closedEarly = true
			m.mu.Unlock()
			return
		}
		if m.windows[p.ID] != created {
			m.mu.Unlock()
			return
		}
		delete(m.windows, p.ID)
		delete(m.infos, p.ID)
		m.mu.Unlock()
		m.notify()
	})
	if err != nil {
		return fmt.Errorf("create window for %s: %w", p.ID, err)
	}

	m.mu.Lock()
	if closedEarly {
		m.mu.Unlock()
		return fmt.Errorf("window for %s closed before it was registered", p.ID)
	}
	// openMu makes this branch unreachable in practice; keep it defensive in
	// case a future caller bypasses Open.
	if existing, ok := m.windows[p.ID]; ok {
		m.mu.Unlock()
		w.Close()
		existing.Focus()
		return nil
	}
	created = w
	m.windows[p.ID] = w
	m.infos[p.ID] = model.WindowInfo{ID: p.ID, Name: p.Name, URL: p.URL}
	m.mu.Unlock()
	m.notify()
	return nil
}

// OpenFloat shows the always-on-top mini workbench. It is a third native
// window type (not a platform console), so it gets its own id in the shared
// registry but still flows through windows:changed, the tray, ApplyTheme and
// ApplyLang exactly like the platform windows.
func (m *Manager) OpenFloat() error {
	m.openMu.Lock()
	defer m.openMu.Unlock()

	m.mu.Lock()
	if w, ok := m.windows[FloatWindowID]; ok {
		m.mu.Unlock()
		w.Focus()
		return nil
	}
	lang, theme, backdrop := m.lang, m.theme, m.floatBackdrop
	x, y := m.floatX, m.floatY
	m.mu.Unlock()

	url, err := FrontendURL()
	if err != nil {
		return fmt.Errorf("mini window assets: %w", err)
	}
	var created NativeWindow
	closedEarly := false
	w, err := openFloatWindow(lang, theme, backdrop, url, x, y, func() {
		m.mu.Lock()
		if created == nil {
			closedEarly = true
			m.mu.Unlock()
			return
		}
		if m.windows[FloatWindowID] != created {
			m.mu.Unlock()
			return
		}
		delete(m.windows, FloatWindowID)
		delete(m.infos, FloatWindowID)
		m.mu.Unlock()
		m.notify()
	})
	if err != nil {
		return fmt.Errorf("create mini window: %w", err)
	}
	m.mu.Lock()
	if closedEarly {
		m.mu.Unlock()
		return fmt.Errorf("mini window closed before it was registered")
	}
	if existing, ok := m.windows[FloatWindowID]; ok {
		m.mu.Unlock()
		w.Close()
		existing.Focus()
		return nil
	}
	created = w
	m.windows[FloatWindowID] = w
	m.infos[FloatWindowID] = model.WindowInfo{
		ID: FloatWindowID, Name: i18n.T(lang, "float.windowTitle"), URL: "",
	}
	m.mu.Unlock()
	m.notify()
	return nil
}

func (m *Manager) HasFloat() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.windows[FloatWindowID]
	return ok
}

func (m *Manager) CloseFloat() { m.CloseWindow(FloatWindowID) }

// Info returns a stable, sorted snapshot of the open platform windows. The
// bottom-right tray uses it to make frameless windows discoverable again.
func (m *Manager) Info() []model.WindowInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.WindowInfo, 0, len(m.infos))
	for _, v := range m.infos {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (m *Manager) FocusWindow(id string) {
	m.mu.Lock()
	w := m.windows[id]
	m.mu.Unlock()
	if w != nil {
		w.Focus()
	}
}

func (m *Manager) CloseWindow(id string) {
	m.mu.Lock()
	w := m.windows[id]
	delete(m.windows, id)
	delete(m.infos, id)
	m.mu.Unlock()
	if w != nil {
		w.Close()
	}
	m.notify()
}

func (m *Manager) CloseAll() {
	m.mu.Lock()
	ws := make([]NativeWindow, 0, len(m.windows))
	for k, w := range m.windows {
		ws = append(ws, w)
		delete(m.windows, k)
		delete(m.infos, k)
	}
	m.mu.Unlock()
	for _, w := range ws {
		w.Close()
	}
	m.notify()
}

// UserDataDir is shared by every platform window: one cookie jar for all
// consoles, persisted across restarts.
func UserDataDir() string { return store.Path(store.WebViewDir) }

// Policy results returned to the native layer by DecidePolicy.
const (
	PolicyUse            = 0 // let the WebView handle it
	PolicyIgnoreExternal = 1 // ignore the new-window request, send URL to system browser
	PolicyIgnoreSame     = 2 // ignore the new-window request, load in current window
)

// DecidePolicy is the F4 new-window rule, shared by both backends:
// same-site links stay in the current window; cross-site and OAuth popups are
// sent to the system browser (the persistent ↗ button is the manual escape
// hatch when a site refuses to behave).
func DecidePolicy(baseURL, targetURL string) int {
	if targetURL == "" {
		return PolicyUse
	}
	if strings.HasPrefix(targetURL, "about:") || strings.HasPrefix(targetURL, "javascript:") {
		return PolicyUse
	}
	if sameSite(baseURL, targetURL) {
		return PolicyIgnoreSame
	}
	return PolicyIgnoreExternal
}

func sameSite(a, b string) bool {
	// Compare scheme as well as host. A same-host http:// target must not be
	// treated as "same site" and loaded in place: that would downgrade an
	// authenticated https console to plaintext and expose its cookies.
	parts := func(s string) (string, string) {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return "", ""
		}
		h := strings.ToLower(u.Hostname())
		return strings.ToLower(u.Scheme), strings.TrimPrefix(h, "www.")
	}
	sa, ha := parts(a)
	sb, hb := parts(b)
	return ha != "" && ha == hb && sa == sb
}

// externalURLFromMessage parses the WebView2 web-message that NavigationGuard
// sends for a cross-site popup. Only http(s) URLs are accepted; the host then
// opens them through launch.OpenExternal, which applies the same allow-list.
func externalURLFromMessage(message string) string {
	var m struct {
		Qihang string `json:"qihang"`
		URL    string `json:"url"`
	}
	if err := json.Unmarshal([]byte(message), &m); err != nil || m.Qihang != "openExternal" {
		return ""
	}
	u, err := url.Parse(strings.TrimSpace(m.URL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return u.String()
}

// NavigationGuard is injected into each platform window's document. It removes
// target=_blank / window.open surprises before WebView2 or WebKitGTK can turn
// them into a bare popup. Same-site URLs navigate in place; cross-site http(s)
// URLs are sent to the host (WebView2 via postMessage, WebKitGTK via its
// decide-policy signal) and end up in the system browser. About/javascript
// URLs are left to the engine; every other scheme is refused.
const NavigationGuard = `(function(){
  function postExternal(u){
    try {
      if (window.chrome && window.chrome.webview && typeof window.chrome.webview.postMessage === 'function') {
        window.chrome.webview.postMessage(JSON.stringify({ qihang: 'openExternal', url: u }));
        return true;
      }
    } catch(e) {}
    return false;
  }
  function guard(u){
    if(!u || typeof u !== 'string') return true;
    try {
      var abs = new URL(u, location.href);
      if(abs.protocol === 'about:' || abs.protocol === 'javascript:') return true;
      var targetHost = abs.hostname.replace(/^www\./,'').toLowerCase();
      var baseHost = new URL(location.href).hostname.replace(/^www\./,'').toLowerCase();
      if(targetHost !== '' && targetHost === baseHost){ location.href = abs.href; return false; }
      if(abs.protocol === 'http:' || abs.protocol === 'https:'){
        if(postExternal(abs.href)) return false; // WebView2: open through Go host
        return true; // WebKitGTK: let the native decide-policy handler route it
      }
      return false; // file:, ms-msdt:, custom schemes: refuse
    } catch(e) { return false; }
  }
  var orig = window.open;
  window.open = function(u){ if(!guard(u)) return null; return orig.apply(window, arguments); };
  document.addEventListener('click', function(e){
    var a = e.target && e.target.closest ? e.target.closest('a[target="_blank"]') : null;
    if(a && a.href && guard(a.href) === false){ e.preventDefault(); }
  }, true);
})();`
