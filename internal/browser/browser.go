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
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"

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
}

// Manager keeps one window per platform id: repeated clicks focus the existing
// window instead of spawning duplicates.
type Manager struct {
	mu       sync.Mutex
	windows  map[string]NativeWindow
	infos    map[string]model.WindowInfo
	lang     string
	theme    string
	onChange func()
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
		windows: map[string]NativeWindow{},
		infos:   map[string]model.WindowInfo{},
		lang:    lang,
		theme:   "dark",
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

// Open focuses an existing window or creates a new frameless one.
func (m *Manager) Open(p model.Platform) error {
	m.mu.Lock()
	if w, ok := m.windows[p.ID]; ok {
		m.mu.Unlock()
		w.Focus()
		return nil
	}
	theme := m.theme
	m.mu.Unlock()

	w, err := openPlatformWindow(p, m.lang, theme, func() {
		m.mu.Lock()
		delete(m.windows, p.ID)
		delete(m.infos, p.ID)
		m.mu.Unlock()
		m.notify()
	})
	if err != nil {
		return fmt.Errorf("create window for %s: %w", p.ID, err)
	}

	m.mu.Lock()
	if existing, ok := m.windows[p.ID]; ok { // race between two rapid clicks
		m.mu.Unlock()
		w.Close()
		existing.Focus()
		return nil
	}
	m.windows[p.ID] = w
	m.infos[p.ID] = model.WindowInfo{ID: p.ID, Name: p.Name, URL: p.URL}
	m.mu.Unlock()
	m.notify()
	return nil
}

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
	PolicyUse          = 0 // let the WebView handle it
	PolicyIgnoreExternal = 1 // ignore the new-window request, send URL to system browser
	PolicyIgnoreSame   = 2 // ignore the new-window request, load in current window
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
	host := func(s string) string {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return ""
		}
		h := strings.ToLower(u.Hostname())
		return strings.TrimPrefix(h, "www.")
	}
	ha, hb := host(a), host(b)
	return ha != "" && ha == hb
}

// NavigationGuard is injected into each platform window's document. It removes
// target=_blank / window.open surprises before WebView2 or WebKitGTK can turn
// them into a bare popup, and keeps OAuth popups usable via the ↗ button.
const NavigationGuard = `(function(){
  function guard(u){
    if(!u || typeof u !== 'string') return true;
    try {
      var base = location.href;
      var same = (function(a,b){try{return new URL(a,base).hostname.replace(/^www\./,'') === new URL(b,base).hostname.replace(/^www\./,'')}catch(e){return false}})(u,base);
      if(same){ location.href = u; return false; }
    } catch(e) {}
    return true; // cross-site: let the native decide-policy handler deal with it
  }
  var orig = window.open;
  window.open = function(u){ if(guard(u) === false) return null; return orig.apply(window, arguments); };
  document.addEventListener('click', function(e){
    var a = e.target && e.target.closest ? e.target.closest('a[target="_blank"]') : null;
    if(a && a.href && guard(a.href) === false){ e.preventDefault(); }
  }, true);
})();`
