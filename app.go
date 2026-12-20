package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	goruntime "runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"qihang/internal/autostart"
	"qihang/internal/browser"
	"qihang/internal/discover"
	"qihang/internal/hotkey"
	"qihang/internal/i18n"
	"qihang/internal/icon"
	"qihang/internal/launch"
	"qihang/internal/model"
	"qihang/internal/platforms"
	"qihang/internal/store"
)

const (
	EvtApps       = "apps:list"
	EvtPlatforms  = "platforms:list"
	EvtIcons      = "icons:ready"
	EvtFavicon    = "platform:icon"
	EvtLang       = "lang:changed"
	EvtTheme      = "theme:changed"
	EvtAppearance = "appearance:changed"
	EvtWindows    = "windows:changed"
	EvtStats      = "scan:stats"
	EvtIconChange = "icon:changed"
	EvtStatus     = "status"
)

// App is the single Wails binding object. Every exported method is callable
// from the frontend as window.go.main.App.<Method>().
type App struct {
	ctx      context.Context
	browsers *browser.Manager

	mu            sync.RWMutex
	visMu         sync.Mutex
	visOp         sync.Mutex // serialises visibility flips with the runtime Show/Hide calls
	visible       bool       // workbench shown? guarded by visMu (runtime calls happen outside the lock)
	cfg           *model.Config
	lang          string
	theme         string // "" = follow system, "dark", "light"
	effective     string // resolved "dark" / "light" from the frontend
	scanned       []model.AppInfo
	apps          []model.AppInfo
	platforms     []model.Platform
	icons         map[string]string
	scanning      bool
	rescanPending bool // a rules change arrived while a scan was already running
	scanAt        int64
	scanMs        int64
	sources       map[string]int
}

func NewApp() *App {
	return &App{
		cfg:     model.NewConfig(),
		lang:    i18n.Detect(),
		theme:   "",
		icons:   map[string]string{},
		sources: map[string]int{},
	}
}

func (a *App) startup(ctx context.Context) {
	a.browsers = browser.NewManager(a.lang)
	a.ctx = ctx
	a.registerFloatHooks()

	// 1) Self-healing load: a missing/corrupt config is rebuilt, a valid one is
	//    never overwritten on startup.
	var cfg model.Config
	healed, err := store.ReadJSON(store.ConfigFile, &cfg)
	var cfgErr error
	switch {
	case err != nil && !healed:
		// The file exists but could not be read (permissions, transient I/O).
		// Use defaults for this session, but never overwrite data we could not
		// read: a later successful launch will load the intact file again.
		a.cfg = model.NewConfig()
		cfgErr = err
	case err != nil || healed:
		// Missing, or valid JSON syntax that does not decode into Config:
		// safe to rebuild with defaults.
		a.cfg = model.NewConfig()
		if werr := store.WriteJSON(store.ConfigFile, a.cfg); werr != nil {
			cfgErr = werr
		}
	default:
		a.cfg = &cfg
	}
	// Fill missing fields and normalise preferences in memory only; a valid
	// config.json is never rewritten on startup.
	normalizeConfig(a.cfg)
	if a.cfg.Lang != "" {
		a.lang = a.cfg.Lang
	}
	// NewManager was created above with the OS-detected language. Replace the
	// manager's cache with the language loaded from config.json so platform
	// windows and the auto-shown mini window use the stored preference.
	a.browsers.SetLang(a.lang)
	// Old config files simply lack "theme": the zero value means follow system.
	a.theme = a.cfg.Theme
	// The stored flag is only a preference: the OS is the source of truth.
	// If the user removed the login item by hand, heal the flag in memory.
	if a.cfg.AutoStart && !autostart.Enabled() {
		a.cfg.AutoStart = false
	}
	if cfgErr != nil {
		a.emitStatus(fmt.Sprintf("%s: %v", i18n.T(a.langNow(), "err.config"), cfgErr))
	}
	a.syncBackdrop()
	// "Quiet in full-screen": poll for full-screen / do-not-disturb sessions
	// and close the mini window when one begins (see app_quiet.go). The
	// setting is normalised, so starting the watcher here sees the final config.
	go a.quietWatch()
	p := a.floatPosition()
	a.browsers.SetFloatPosition(p.X, p.Y)
	// Wails documents that the runtime may not be usable inside OnStartup
	// (the window is still being created on another thread), so only record
	// the initial visibility here — do not call Show/WindowUnminimise yet.
	a.visMu.Lock()
	a.visible = true
	a.visMu.Unlock()
	if err := a.applyHotkey(a.cfg.Hotkey); err != nil {
		// A combo owned by another app must not break startup; report it and
		// keep the stored value so the user can pick another in the drawer.
		a.emitStatus(fmt.Sprintf("%s: %v", i18n.T(a.langNow(), "err.hotkey"), err))
	}
	// Rules edited in the settings drawer must be live before the first scan.
	discover.SetExtraKeywords(a.cfg.ExtraKeywords)
	if a.browsers != nil {
		a.browsers.SetOnChange(func() { a.emit(EvtWindows, a.GetWindows()) })
	}
	if err := platforms.Ensure(); err != nil {
		// Ensure failed: reporting "restored" here would hide the real error.
		a.emitStatus(fmt.Sprintf("%s: %v", i18n.T(a.langNow(), "err.platforms"), err))
	}
	a.reloadPlatforms()

	// 2) Show the cache immediately so the 3-second first paint requirement is
	//    met even before a fresh scan finishes.
	var cache model.ScanCache
	if ok, err := store.ReadJSON(store.CacheFile, &cache); err == nil && ok == false && cache.Version == 1 {
		a.scanned = cache.Apps
		src := map[string]int{}
		for _, app := range cache.Apps {
			src[app.Source]++
		}
		a.sources = src
		a.scanAt = cache.GeneratedAt
	}
	a.mergeApps()
	a.emit(EvtApps, a.appsSnapshot())

	// 3) Native OS file drop (.lnk / .desktop), not HTML5-only drags.
	runtime.OnFileDrop(ctx, func(x, y int, paths []string) {
		_ = a.AddDropped(paths)
	})

	// 4) Background scan + icon extraction + favicon fetching.
	go a.scanAsync(false)
	go a.fetchFavicons()

	// 5) Cold-start --open: open a platform console directly. A short delay
	//    lets the Wails window finish attaching its WebView before a native
	//    WebView2 / WebKitGTK window is created alongside it.
	if startupOpenID != "" {
		go func() {
			time.Sleep(300 * time.Millisecond)
			_ = a.OpenPlatform(startupOpenID)
		}()
	}
	// B2: a self-starting mini window is created after the workbench is up,
	// so the native WebView never races Wails' own window initialisation.
	if a.cfg.FloatAutoShow {
		go func() {
			time.Sleep(500 * time.Millisecond)
			if a.quietNow() {
				return
			}
			_ = a.browsers.OpenFloat()
		}()
	}
	// If the app was launched by the OS login item while a full-screen game or
	// video was already running, hide the workbench too, so nothing pops over
	// the content. A user-initiated launch always shows the workbench: only
	// autostart may hide it (the float auto-show above is still silenced).
	// Wails documents that the runtime is unusable directly inside OnStartup,
	// hence the delay. The hotkey (Alt+Space) or a second launch with --show
	// can still bring the workbench back.
	if a.quietNow() && autostart.Enabled() {
		go func() {
			time.Sleep(600 * time.Millisecond)
			a.setVisible(false)
		}()
	}
}

func (a *App) shutdown(ctx context.Context) {
	hotkey.Stop()
	if a.browsers != nil {
		a.browsers.CloseAll()
	}
}

// onSecondInstanceLaunch is called by Wails' single-instance lock: focus the
// existing workbench instead of spawning a second process window.
func (a *App) onSecondInstanceLaunch(data options.SecondInstanceData) {
	if a.ctx == nil {
		return
	}
	// Launch actions are untrusted input (see Wails single-instance-lock
	// docs): they only map to fixed show/hide calls, never to a URL or shell.
	switch parseLaunchAction(data.Args) {
	case "toggle":
		a.toggleWorkbench()
		return
	case "hide":
		a.setVisible(false)
		return
	case "show":
		a.setVisible(true)
		return
	}
	a.setVisible(true)
	// A second instance forwards --open <id> to the running workbench; the id
	// is only looked up in the local platform list, never used as a URL.
	if id := parseOpenFlag(data.Args); id != "" {
		go func() { _ = a.OpenPlatform(id) }()
	}
}

func (a *App) emit(name string, payload any) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, name, payload)
	}
}

func (a *App) emitStatus(s string) { a.emit(EvtStatus, s) }

// langNow returns the current resolved UI language. Reads happen from
// background goroutines (scan, icons, quiet watch) while SetLang may update
// the language, so every read that is not already inside a.mu must go through
// this helper.
func (a *App) langNow() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.lang
}

// Snapshots are emitted outside the lock: a slice header is three words and
// must never be read while a background scan replaces it.
func (a *App) appsSnapshot() []model.AppInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return append([]model.AppInfo(nil), a.apps...)
}

func (a *App) platformsSnapshot() []model.Platform {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return append([]model.Platform(nil), a.platforms...)
}

// normalizeTheme guards the stored preference. Any unknown value falls back
// to "follow system", so a hand-edited or corrupt config can never break the UI.
func normalizeTheme(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "dark":
		return "dark"
	case "light":
		return "light"
	default:
		return ""
	}
}

// normalizeLangPref maps a stored/requested language preference onto the only
// forms the UI can represent: "" (follow system), "zh-CN" or "en". Anything
// unknown falls back to English instead of being persisted as a dead value
// that no drawer option can select.
func normalizeLangPref(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return i18n.Resolve(s)
}

// normalizeEffective resolves the concrete look handed to the native windows.
func normalizeEffective(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), "light") {
		return "light"
	}
	return "dark"
}

// normalizeConfig fills nil collections and normalises every persisted
// preference in place. It is shared by startup (in memory only) and config
// import (before writing), so both paths produce the same canonical shape.
func normalizeConfig(cfg *model.Config) {
	if cfg == nil {
		return
	}
	if cfg.ManualApps == nil {
		cfg.ManualApps = []model.AppInfo{}
	}
	if cfg.CustomPlatforms == nil {
		cfg.CustomPlatforms = []model.Platform{}
	}
	if cfg.Hidden == nil {
		cfg.Hidden = []string{}
	}
	if cfg.PlatformURLs == nil {
		cfg.PlatformURLs = map[string]string{}
	}
	if cfg.Renames == nil {
		cfg.Renames = map[string]string{}
	}
	if cfg.ExtraKeywords == nil {
		cfg.ExtraKeywords = []string{}
	}
	if cfg.CustomIcons == nil {
		cfg.CustomIcons = map[string]string{}
	}
	if cfg.PlatformStatuses == nil {
		cfg.PlatformStatuses = map[string]string{}
	}
	if cfg.AppOrder == nil {
		cfg.AppOrder = []string{}
	}
	if cfg.PlatformOrder == nil {
		cfg.PlatformOrder = []string{}
	}
	if cfg.FloatTiles == nil {
		cfg.FloatTiles = []string{}
	}
	cfg.Lang = normalizeLangPref(cfg.Lang)
	cfg.Theme = normalizeTheme(cfg.Theme)
	cfg.Material = model.NormalizeMaterial(cfg.Material)
	cfg.GlassAlpha = model.ClampAlpha(cfg.GlassAlpha)
	cfg.FloatMaterial = normalizeFloatMaterial(cfg.FloatMaterial)
	cfg.FloatGlassAlpha = model.ClampAlpha(cfg.FloatGlassAlpha)
	cfg.Hotkey = hotkey.Normalize(cfg.Hotkey)
}

func (a *App) saveCfg() error {
	// Keep the read lock across the write. Mutators need the write lock, so a
	// slow save can never race with a newer change and then persist a stale
	// snapshot over it (the classic lost-update problem for config.json).
	a.mu.RLock()
	defer a.mu.RUnlock()
	snapshot, lang := a.cfg.Clone(), a.lang
	if err := store.WriteJSON(store.ConfigFile, snapshot); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "err.write"), err)
	}
	return nil
}

// ---------------------------------------------------------------- discovery

func (a *App) mergeApps() {
	a.mu.Lock()
	defer a.mu.Unlock()
	list := discover.Merge(a.scanned, a.cfg.ManualApps, a.cfg, a.lang)
	for i := range list {
		if u := a.cfg.CustomIcons[list[i].ID]; u != "" {
			list[i].IconData = u
		} else if u, ok := a.icons[list[i].ID]; ok {
			list[i].IconData = u
		}
	}
	a.apps = orderBy(list, a.cfg.AppOrder, func(x model.AppInfo) string { return x.ID })
}

// orderBy applies the long-press drag order without disturbing the natural
// name-sorted order of tiles the user never moved. Newly discovered tiles
// simply land at the end, which is the Win10 Start behaviour.
func orderBy[T any](in []T, order []string, id func(T) string) []T {
	if len(order) == 0 {
		return in
	}
	rank := map[string]int{}
	for i, key := range order {
		if _, exists := rank[key]; !exists {
			rank[key] = i
		}
	}
	out := append([]T(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, oki := rank[id(out[i])]
		rj, okj := rank[id(out[j])]
		if oki && okj {
			return ri < rj
		}
		return oki && !okj
	})
	return out
}

func (a *App) scanStats() map[string]any {
	a.mu.RLock()
	defer a.mu.RUnlock()
	src := map[string]int{}
	for k, v := range a.sources {
		src[k] = v
	}
	return map[string]any{
		"lastScanAt": a.scanAt,
		"lastScanMs": a.scanMs,
		"sources":    src,
		"scanned":    len(a.scanned),
	}
}

func (a *App) scanAsync(announce bool) {
	a.mu.Lock()
	if a.scanning {
		// New rules must not be silently dropped just because startup's scan
		// is still running; run one more pass when it finishes.
		a.rescanPending = true
		a.mu.Unlock()
		return
	}
	a.scanning = true
	a.mu.Unlock()

	a.emitStatus(i18n.T(a.langNow(), "apps.scanning"))
	started := time.Now()
	result, err := discover.Scan()
	if err != nil {
		a.emitStatus(fmt.Sprintf("%s: %v", i18n.T(a.langNow(), "err.scan"), err))
	} else {
		src := map[string]int{}
		for _, app := range result {
			src[app.Source]++
		}
		scanAt := time.Now().Unix()
		a.mu.Lock()
		a.scanned = result
		a.sources = src
		a.scanAt = scanAt
		a.scanMs = time.Since(started).Milliseconds()
		a.mu.Unlock()
		a.mergeApps()
		_ = store.WriteJSON(store.CacheFile, model.ScanCache{
			Version: 1, GeneratedAt: scanAt, Apps: result,
		})
		a.emit(EvtApps, a.appsSnapshot())
		a.emit(EvtStats, a.scanStats())
		if announce {
			a.emitStatus(i18n.Fmt(a.langNow(), "apps.scanned", "n", fmt.Sprint(len(result))))
		}
		go a.extractAppIcons()
	}

	a.mu.Lock()
	a.scanning = false
	rerun := a.rescanPending
	a.rescanPending = false
	a.mu.Unlock()
	if rerun {
		go a.scanAsync(true)
	}
}

func (a *App) extractAppIcons() {
	a.mu.RLock()
	jobs := make([]icon.Job, 0, len(a.apps))
	for _, app := range a.apps {
		if app.IconData == "" {
			jobs = append(jobs, icon.Job{ID: app.ID, Path: app.Path, Hint: app.IconHint, Name: app.Name})
		}
	}
	a.mu.RUnlock()

	results := icon.ExtractAll(jobs) // worker pool, max 8
	byID := map[string]string{}
	for _, r := range results {
		if r.DataURL != "" {
			byID[r.ID] = r.DataURL
		}
		if r.Err != nil {
			a.emitStatus(fmt.Sprintf("%s (%s): %v", i18n.T(a.langNow(), "err.icon"), r.ID, r.Err))
		}
	}
	if len(byID) == 0 {
		return
	}
	a.mu.Lock()
	for i := range a.apps {
		if a.cfg.CustomIcons[a.apps[i].ID] != "" {
			continue // a user-chosen icon always wins over an extracted one
		}
		if u, ok := byID[a.apps[i].ID]; ok {
			a.apps[i].IconData = u
			a.icons[a.apps[i].ID] = u
		}
	}
	a.mu.Unlock()
	a.emit(EvtIcons, byID)
	a.emit(EvtApps, a.appsSnapshot())
}

func (a *App) fetchFavicons() {
	a.mu.RLock()
	list := append([]model.Platform(nil), a.platforms...)
	a.mu.RUnlock()

	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, p := range list {
		wg.Add(1)
		go func(p model.Platform) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			a.mu.RLock()
			custom := a.cfg.CustomIcons[p.ID] != ""
			a.mu.RUnlock()
			if custom {
				return
			}
			u, err := icon.Favicon(p)
			if err != nil {
				return // fallback placeholder is rendered by the frontend
			}
			a.mu.Lock()
			// The user may have chosen an icon while the network request ran.
			if a.cfg.CustomIcons[p.ID] != "" {
				a.mu.Unlock()
				return
			}
			a.icons[p.ID] = u
			for i := range a.platforms {
				if a.platforms[i].ID == p.ID {
					a.platforms[i].IconData = u
					break
				}
			}
			a.mu.Unlock()
			a.emit(EvtFavicon, map[string]string{"id": p.ID, "iconData": u})
		}(p)
	}
	wg.Wait()
}

// ---------------------------------------------------------------- bootstrap / settings

const AppVersion = "0.2.0"

func buildVersions() (goVer, wailsVer string) {
	goVer, wailsVer = "unknown", "v2"
	if info, ok := debug.ReadBuildInfo(); ok {
		goVer = info.GoVersion
		for _, d := range info.Deps {
			if d.Path == "github.com/wailsapp/wails/v2" {
				wailsVer = d.Version
				break
			}
		}
	}
	return
}

func (a *App) Bootstrap() (model.Bootstrap, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	src := map[string]int{}
	for k, v := range a.sources {
		src[k] = v
	}
	goVer, wailsVer := buildVersions()
	builtin := len(discover.Keywords)
	return model.Bootstrap{
		Lang:           a.lang,
		LangPreference: a.cfg.Lang,
		Theme:          a.theme,
		Material:       a.cfg.Material,
		GlassAlpha:     a.cfg.GlassAlpha,
		AutoStart:      autostart.Enabled(),
		RuleCount:      builtin,
		Strings:        i18n.Strings(a.lang),
		Apps:           append([]model.AppInfo(nil), a.apps...),
		Platforms:      append([]model.Platform(nil), a.platforms...),
		Categories:     platforms.Categories(),
		AppDataDir:     store.Root(),
		ExtraKeywords:  a.cfg.ExtraKeywords,
		Sources:        src,
		Scanned:        len(a.scanned),
		LastScanAt:     a.scanAt,
		LastScanMs:     a.scanMs,
		Version:        AppVersion,
		GoVersion:      goVer,
		WailsVersion:   wailsVer,
	}, nil
}

func (a *App) GetStrings(lang string) map[string]string {
	return i18n.Strings(i18n.Resolve(lang))
}

// SetLang applies a language change instantly, without a restart. The stored
// value is the raw preference: "" means "follow system" and must survive a
// restart, so we never persist the resolved language in that case.
func (a *App) SetLang(pref string) error {
	p := normalizeLangPref(pref)
	a.mu.Lock()
	prevLang, prevCfgLang := a.lang, a.cfg.Lang
	lang := i18n.Resolve(p)
	a.lang = lang
	a.cfg.Lang = p
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		a.mu.Lock()
		a.lang, a.cfg.Lang = prevLang, prevCfgLang
		a.mu.Unlock()
		return err
	}
	if a.browsers != nil {
		a.browsers.SetLang(lang)
	}
	a.mergeApps()
	a.reloadPlatforms()
	a.emit(EvtLang, map[string]any{
		"lang":       lang,
		"strings":    i18n.Strings(lang),
		"preference": p,
	})
	a.emit(EvtApps, a.appsSnapshot())
	a.emit(EvtPlatforms, a.platformsSnapshot())
	a.emitStatus(i18n.T(lang, "settings.saved"))
	return nil
}

// SetTheme persists the appearance preference and pushes the concrete look to
// every already-open platform window. System dark/light detection lives in the
// frontend (matchMedia), which passes both values here, so Go needs no
// platform-specific "is the OS dark" probe. Calling it on startup with the
// stored values is idempotent and does not rewrite config.json.
func (a *App) SetTheme(preference, effective string) error {
	pref := normalizeTheme(preference)
	eff := normalizeEffective(effective)

	a.mu.Lock()
	prevEff, prevTheme, prevCfgTheme := a.effective, a.theme, a.cfg.Theme
	a.effective = eff
	changed := a.cfg.Theme != pref
	a.theme = pref
	a.cfg.Theme = pref
	a.mu.Unlock()

	if changed {
		if err := a.saveCfg(); err != nil {
			a.mu.Lock()
			a.effective, a.theme, a.cfg.Theme = prevEff, prevTheme, prevCfgTheme
			a.mu.Unlock()
			// Repaint the old palette so the UI does not keep showing a theme
			// that failed to persist.
			a.emitAppearance("main", prevEff)
			return err
		}
	}
	// Appearance owns the effective palette: a dark-locked preset must repaint
	// the native title bars even when the system theme is light.
	a.emitAppearance("main", eff)
	if changed {
		a.emitStatus(i18n.T(a.langNow(), "status.themeChanged"))
	}
	return nil
}

func (a *App) OpenDataDir() error {
	if err := launch.OpenDataDir(); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.external"), err)
	}
	return nil
}

// ---------------------------------------------------------------- apps

func (a *App) GetApps() []model.AppInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return append([]model.AppInfo(nil), a.apps...)
}

func (a *App) Rescan() error { go a.scanAsync(true); return nil }

func (a *App) AddFiles() error {
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: i18n.T(a.langNow(), "apps.add"),
	})
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.discover"), err)
	}
	if p == "" {
		return nil
	}
	return a.AddDropped([]string{p})
}

func (a *App) AddDropped(paths []string) error {
	added := 0
	for _, p := range paths {
		p = strings.TrimSpace(strings.Trim(p, `"`))
		if p == "" {
			continue
		}
		app, err := discover.ParseOne(p)
		if err != nil {
			continue
		}
		a.mu.Lock()
		exists := false
		for _, m := range a.cfg.ManualApps {
			if m.ID == app.ID {
				exists = true
				break
			}
		}
		if !exists {
			a.cfg.ManualApps = append(a.cfg.ManualApps, app)
			added++
		}
		a.mu.Unlock()
	}
	if added == 0 {
		a.emitStatus(i18n.T(a.langNow(), "apps.duplicate"))
		return nil
	}
	if err := a.saveCfg(); err != nil {
		return err
	}
	a.mergeApps()
	a.emit(EvtApps, a.appsSnapshot())
	a.emitStatus(i18n.Fmt(a.langNow(), "apps.added", "n", fmt.Sprint(added)))
	go a.extractAppIcons()
	return nil
}

func (a *App) findApp(id string) (model.AppInfo, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, app := range a.apps {
		if app.ID == id {
			return app, true
		}
	}
	return model.AppInfo{}, false
}

func (a *App) Launch(id string) error {
	app, ok := a.findApp(id)
	if !ok {
		return fmt.Errorf("%s: %s", i18n.T(a.langNow(), "err.launch"), id)
	}
	if err := launch.Open(app); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "apps.launchFailed"), err)
	}
	return nil
}

func (a *App) Reveal(id string) error {
	app, ok := a.findApp(id)
	if !ok {
		return fmt.Errorf("%s: %s", i18n.T(a.langNow(), "apps.revealFailed"), id)
	}
	if err := launch.Reveal(app.Path); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "apps.revealFailed"), err)
	}
	return nil
}

func (a *App) Rename(id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	a.mu.Lock()
	a.cfg.Renames[id] = name
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		return err
	}
	a.mergeApps()
	a.reloadPlatforms()
	a.emit(EvtApps, a.appsSnapshot())
	a.emit(EvtPlatforms, a.platformsSnapshot())
	a.emitStatus(i18n.T(a.langNow(), "apps.renamed"))
	return nil
}

func (a *App) Remove(id string) error {
	a.mu.Lock()
	n := 0
	a.cfg.ManualApps = filterApps(a.cfg.ManualApps, id, &n)
	if n == 0 {
		found := false
		for _, h := range a.cfg.Hidden {
			if h == id {
				found = true
				break
			}
		}
		if !found {
			a.cfg.Hidden = append(a.cfg.Hidden, id)
		}
	}
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		return err
	}
	a.mergeApps()
	a.emit(EvtApps, a.appsSnapshot())
	a.emitStatus(i18n.T(a.langNow(), "apps.removed"))
	return nil
}

func filterApps(in []model.AppInfo, id string, removed *int) []model.AppInfo {
	out := make([]model.AppInfo, 0, len(in))
	for _, x := range in {
		if x.ID == id {
			*removed++
			continue
		}
		out = append(out, x)
	}
	return out
}

func (a *App) RestoreHidden() (int, error) {
	a.mu.Lock()
	kept := make([]string, 0, len(a.cfg.Hidden))
	n := 0
	for _, h := range a.cfg.Hidden {
		if strings.HasPrefix(h, "app:") {
			n++
		} else {
			kept = append(kept, h)
		}
	}
	a.cfg.Hidden = kept
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		return n, err
	}
	a.mergeApps()
	a.emit(EvtApps, a.appsSnapshot())
	a.emitStatus(i18n.Fmt(a.langNow(), "apps.hiddenRestored", "n", fmt.Sprint(n)))
	return n, nil
}

// ---------------------------------------------------------------- platforms

func (a *App) reloadPlatforms() error {
	// Snapshot the language and config under the lock: SetLang updates both
	// while a background scan or the UI may call this concurrently.
	a.mu.RLock()
	lang := a.lang
	cfg := a.cfg.Clone()
	a.mu.RUnlock()
	list, err := platforms.List(lang, cfg)
	if err != nil {
		a.emitStatus(fmt.Sprintf("%s: %v", i18n.T(lang, "err.platforms"), err))
		return fmt.Errorf("%s: %w", i18n.T(lang, "err.platforms"), err)
	}
	a.mu.Lock()
	for i := range list {
		if u := a.cfg.CustomIcons[list[i].ID]; u != "" {
			list[i].IconData = u
		} else if u, ok := a.icons[list[i].ID]; ok {
			list[i].IconData = u
		}
	}
	a.platforms = orderBy(list, a.cfg.PlatformOrder, func(p model.Platform) string { return p.ID })
	a.mu.Unlock()
	return nil
}

func (a *App) GetPlatforms() []model.Platform {
	a.reloadPlatforms()
	a.mu.RLock()
	defer a.mu.RUnlock()
	return append([]model.Platform(nil), a.platforms...)
}

func (a *App) OpenPlatform(id string) error {
	app, ok := a.findPlatform(id)
	if !ok {
		return fmt.Errorf("%s: %s", i18n.T(a.langNow(), "err.platforms"), id)
	}
	if a.browsers == nil {
		return fmt.Errorf("%s: window manager not ready", i18n.T(a.langNow(), "err.browser"))
	}
	if err := a.browsers.Open(app); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.browser"), err)
	}
	return nil
}

func (a *App) OpenPlatformExternal(id string) error {
	p, ok := a.findPlatform(id)
	if !ok {
		return fmt.Errorf("%s: %s", i18n.T(a.langNow(), "err.platforms"), id)
	}
	if err := launch.OpenExternal(p.URL); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.external"), err)
	}
	return nil
}

func (a *App) findPlatform(id string) (model.Platform, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, p := range a.platforms {
		if p.ID == id {
			return p, true
		}
	}
	return model.Platform{}, false
}

func (a *App) ReloadPlatforms() error {
	platforms.Reload()
	if err := a.reloadPlatforms(); err != nil {
		return err // never claim success (or push stale data) after a failed load
	}
	a.emit(EvtPlatforms, a.platformsSnapshot())
	a.emitStatus(i18n.T(a.langNow(), "platforms.saved"))
	go a.fetchFavicons()
	return nil
}

func (a *App) ResetPlatforms() error {
	if err := platforms.Reset(); err != nil {
		return err
	}
	a.mu.Lock()
	kept := make([]string, 0, len(a.cfg.Hidden))
	for _, h := range a.cfg.Hidden {
		if strings.HasPrefix(h, "app:") {
			kept = append(kept, h)
		}
	}
	a.cfg.Hidden = kept
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		return err
	}
	a.reloadPlatforms()
	a.emit(EvtPlatforms, a.platformsSnapshot())
	a.emitStatus(i18n.T(a.langNow(), "settings.resetDone"))
	return nil
}

func (a *App) SetPlatformURL(id, raw string) error {
	u, err := platforms.NormalizeURL(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.invalidUrl"), err)
	}
	a.mu.Lock()
	a.cfg.PlatformURLs[id] = u
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		return err
	}
	a.reloadPlatforms()
	a.emit(EvtPlatforms, a.platformsSnapshot())
	a.emitStatus(i18n.T(a.langNow(), "platforms.saved"))
	return nil
}

func (a *App) AddPlatform(name, rawURL, color string) error {
	u, err := platforms.NormalizeURL(rawURL)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.invalidUrl"), err)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%s", i18n.T(a.langNow(), "dialog.invalid"))
	}
	if !icon.IsValidHexColor(color) {
		color = "#4C8DFF"
	}
	p := model.Platform{
		ID: "custom:" + icon.Key(u), NameKey: name,
		URL: u, Color: color, Category: "overseas", Name: name,
	}
	a.mu.Lock()
	for _, existing := range a.cfg.CustomPlatforms {
		if existing.ID == p.ID || strings.EqualFold(existing.URL, p.URL) {
			a.mu.Unlock()
			return fmt.Errorf("%s", i18n.T(a.langNow(), "platforms.exists"))
		}
	}
	a.cfg.CustomPlatforms = append(a.cfg.CustomPlatforms, p)
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		return err
	}
	a.reloadPlatforms()
	a.emit(EvtPlatforms, a.platformsSnapshot())
	a.emitStatus(i18n.Fmt(a.langNow(), "apps.added", "n", "1"))
	go a.fetchFavicons()
	return nil
}

// ---------------------------------------------------------------- layout / drawer / icons

// SetOrder persists a long-press drag result. kind is "apps" or "platforms";
// unknown ids are harmless and simply keep their natural position.
func (a *App) SetOrder(kind string, ids []string) error {
	clean := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	a.mu.Lock()
	switch kind {
	case "apps":
		a.cfg.AppOrder = clean
	case "platforms":
		a.cfg.PlatformOrder = clean
	default:
		a.mu.Unlock()
		return fmt.Errorf("%s: unknown group %q", i18n.T(a.langNow(), "err.order"), kind)
	}
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.order"), err)
	}
	a.mergeApps()
	a.reloadPlatforms()
	a.emit(EvtApps, a.appsSnapshot())
	a.emit(EvtPlatforms, a.platformsSnapshot())
	a.emitStatus(i18n.T(a.langNow(), "status.orderSaved"))
	return nil
}

// SetExtraKeywords persists the user-editable discovery rules and rescans
// right away, so adding a rule never requires a rebuild.
func (a *App) SetExtraKeywords(list []string) error {
	seen := map[string]bool{}
	clean := make([]string, 0, len(list))
	for _, k := range list {
		v := strings.ToLower(strings.TrimSpace(k))
		if v == "" || len([]rune(v)) > 64 || seen[v] {
			continue
		}
		seen[v] = true
		clean = append(clean, v)
	}
	a.mu.Lock()
	prev := append([]string(nil), a.cfg.ExtraKeywords...)
	a.cfg.ExtraKeywords = clean
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		a.mu.Lock()
		a.cfg.ExtraKeywords = prev
		a.mu.Unlock()
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.keyword"), err)
	}
	discover.SetExtraKeywords(clean)
	go a.scanAsync(true)
	a.emitStatus(i18n.T(a.langNow(), "settings.saved"))
	return nil
}

func (a *App) GetWindows() []model.WindowInfo {
	if a.browsers == nil {
		return []model.WindowInfo{}
	}
	return a.browsers.Info()
}

func (a *App) FocusWindow(id string) error {
	if a.browsers == nil {
		return nil
	}
	a.browsers.FocusWindow(id)
	return nil
}

func (a *App) CloseWindow(id string) error {
	if a.browsers == nil {
		return nil
	}
	a.browsers.CloseWindow(id)
	return nil
}

func (a *App) CloseAllWindows() error {
	if a.browsers == nil {
		return nil
	}
	a.browsers.CloseAll()
	return nil
}

// Diagnostics returns a deliberately sanitised snapshot for issue reports:
// no cookies, no login state, no account data, no file contents.
func (a *App) Diagnostics() (model.Diagnostics, error) {
	a.mu.RLock()
	src := map[string]int{}
	for k, v := range a.sources {
		src[k] = v
	}
	lang, theme := a.lang, a.theme
	appCount, platformCount := len(a.apps), len(a.platforms)
	hiddenCount, lastScanAt := len(a.cfg.Hidden), a.scanAt
	material, glassAlpha := a.cfg.Material, a.cfg.GlassAlpha
	floatMaterial, floatGlassAlpha := a.cfg.FloatMaterial, a.cfg.FloatGlassAlpha
	a.mu.RUnlock()
	goVer, wailsVer := buildVersions()
	openWindows := 0
	if a.browsers != nil {
		openWindows = len(a.browsers.Info())
	}
	return model.Diagnostics{
		AppVersion:      AppVersion,
		GoVersion:       goVer,
		WailsVersion:    wailsVer,
		Platform:        goruntime.GOOS + "/" + goruntime.GOARCH,
		Lang:            lang,
		Theme:           theme,
		Material:        material,
		GlassAlpha:      glassAlpha,
		FloatMaterial:   floatMaterial,
		FloatGlassAlpha: floatGlassAlpha,
		AutoStart:       autostart.Enabled(),
		AppDataDir:      store.Root(),
		WebViewDataDir:  browser.UserDataDir(),
		AppCount:        appCount,
		PlatformCount:   platformCount,
		OpenWindows:     openWindows,
		HiddenCount:     hiddenCount,
		Sources:         src,
		LastScanAt:      lastScanAt,
	}, nil
}

// RefreshFavicons clears the shared favicon cache and re-fetches every platform
// that is not overridden by a user-chosen icon.
func (a *App) RefreshFavicons() error {
	if err := icon.ClearFaviconCache(); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.favicon"), err)
	}
	a.mu.Lock()
	for i := range a.platforms {
		id := a.platforms[i].ID
		if a.cfg.CustomIcons[id] == "" {
			a.platforms[i].IconData = ""
			// Drop the stale in-memory copy too; otherwise a later
			// reloadPlatforms could reapply an icon that was just cleared.
			delete(a.icons, id)
		}
	}
	snapshot := append([]model.Platform(nil), a.platforms...)
	a.mu.Unlock()
	for _, p := range snapshot {
		a.emitIconChange(p.ID, "")
	}
	a.emit(EvtPlatforms, snapshot)
	go a.fetchFavicons()
	return nil
}

func (a *App) emitIconChange(id, dataURL string) {
	a.emit(EvtIconChange, map[string]string{"id": id, "iconData": dataURL})
}

// setCustomIcon is the single write path for user-chosen icons. The data URL
// lives in config.json (atomic write), never in the repository.
func (a *App) setCustomIcon(id, dataURL string) error {
	if id == "" || dataURL == "" {
		return fmt.Errorf("%s: empty id or image", i18n.T(a.langNow(), "err.iconFile"))
	}
	a.mu.Lock()
	if a.cfg.CustomIcons == nil {
		a.cfg.CustomIcons = map[string]string{}
	}
	a.cfg.CustomIcons[id] = dataURL
	for i := range a.apps {
		if a.apps[i].ID == id {
			a.apps[i].IconData = dataURL
		}
	}
	for i := range a.platforms {
		if a.platforms[i].ID == id {
			a.platforms[i].IconData = dataURL
		}
	}
	a.icons[id] = dataURL
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.write"), err)
	}
	a.emitIconChange(id, dataURL)
	a.emit(EvtApps, a.appsSnapshot())
	a.emit(EvtPlatforms, a.platformsSnapshot())
	a.emitStatus(i18n.T(a.langNow(), "icon.saved"))
	return nil
}

// ClearCustomIcon falls back to the derived icon (extracted app icon or
// runtime-fetched favicon) and re-derives it in the background.
func (a *App) ClearCustomIcon(id string) error {
	a.mu.Lock()
	delete(a.cfg.CustomIcons, id)
	for i := range a.apps {
		if a.apps[i].ID == id {
			a.apps[i].IconData = ""
		}
	}
	for i := range a.platforms {
		if a.platforms[i].ID == id {
			a.platforms[i].IconData = ""
		}
	}
	delete(a.icons, id)
	a.mu.Unlock()
	if err := a.saveCfg(); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.write"), err)
	}
	a.emitIconChange(id, "")
	a.emit(EvtApps, a.appsSnapshot())
	a.emit(EvtPlatforms, a.platformsSnapshot())
	go a.restoreDefaultIcon(id)
	return nil
}

func (a *App) restoreDefaultIcon(id string) {
	if app, ok := a.findApp(id); ok {
		r := icon.ExtractAll([]icon.Job{{
			ID: app.ID, Path: app.Path, Hint: app.IconHint, Name: app.Name,
		}})
		if len(r) == 1 && r[0].DataURL != "" {
			u := r[0].DataURL
			a.mu.Lock()
			if a.cfg.CustomIcons[id] != "" {
				a.mu.Unlock()
				return // a newer user choice wins over this stale restore
			}
			a.icons[id] = u
			for i := range a.apps {
				if a.apps[i].ID == id {
					a.apps[i].IconData = u
					break
				}
			}
			a.mu.Unlock()
			a.emitIconChange(id, u)
			a.emit(EvtApps, a.appsSnapshot())
		}
		return
	}
	if p, ok := a.findPlatform(id); ok {
		if u, err := icon.Favicon(p); err == nil {
			a.mu.Lock()
			if a.cfg.CustomIcons[id] != "" {
				a.mu.Unlock()
				return
			}
			a.icons[id] = u
			for i := range a.platforms {
				if a.platforms[i].ID == id {
					a.platforms[i].IconData = u
					break
				}
			}
			a.mu.Unlock()
			a.emitIconChange(id, u)
			a.emit(EvtPlatforms, a.platformsSnapshot())
		}
	}
}

// FetchOfficialIcon is the "official site icon" option in the custom icon
// dialog. No logo ships in the repo: the image is fetched from the platform's
// own public site at runtime (or re-extracted from the local app binary) and
// then cached in the user's data folder.
func (a *App) FetchOfficialIcon(id string) (string, error) {
	if p, ok := a.findPlatform(id); ok {
		u, err := icon.Refresh(p)
		if err != nil {
			return "", fmt.Errorf("%s: %w", i18n.T(a.langNow(), "icon.officialFailed"), err)
		}
		if err := a.setCustomIcon(id, u); err != nil {
			return "", err
		}
		return u, nil
	}
	if app, ok := a.findApp(id); ok {
		r := icon.ExtractFresh(icon.Job{
			ID: app.ID, Path: app.Path, Hint: app.IconHint, Name: app.Name,
		})
		if r.DataURL == "" {
			return "", fmt.Errorf("%s: %v", i18n.T(a.langNow(), "icon.officialFailed"), r.Err)
		}
		if err := a.setCustomIcon(id, r.DataURL); err != nil {
			return "", err
		}
		return r.DataURL, nil
	}
	return "", fmt.Errorf("%s: %s", i18n.T(a.langNow(), "err.icon"), id)
}

var allowedIconExt = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml",
	".ico": "image/x-icon", ".bmp": "image/bmp",
}

var (
	errIconInvalid = fmt.Errorf("unsupported image type")
	errIconTooBig  = fmt.Errorf("image exceeds 512 KiB")
)

func imageDataURL(path string) (string, error) {
	mt, ok := allowedIconExt[strings.ToLower(filepath.Ext(path))]
	if !ok {
		return "", errIconInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("read image: %w", err)
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil {
		return "", fmt.Errorf("stat image: %w", err)
	} else if st.Size() > 512<<10 {
		return "", errIconTooBig
	}
	// Read at most limit+1 bytes: the stat above can race with a growing file,
	// so never trust it as the only size check.
	b, err := io.ReadAll(io.LimitReader(f, (512<<10)+1))
	if err != nil {
		return "", fmt.Errorf("read image: %w", err)
	}
	if len(b) == 0 {
		return "", errIconInvalid
	}
	if len(b) > 512<<10 {
		return "", errIconTooBig
	}
	return icon.AnyDataURL(mt, b), nil
}

// PickIconFile opens a native file picker and stores the chosen image as this
// tile's icon. The file itself is never copied into the repository.
func (a *App) PickIconFile(id string) (string, error) {
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: i18n.T(a.langNow(), "icon.fromFile"),
	})
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T(a.langNow(), "err.iconFile"), err)
	}
	if p == "" {
		return "", nil // cancelled
	}
	u, err := imageDataURL(p)
	if err != nil {
		key := "icon.invalidFile"
		if err == errIconTooBig {
			key = "icon.tooLarge"
		}
		return "", fmt.Errorf("%s: %w", i18n.T(a.langNow(), key), err)
	}
	if err := a.setCustomIcon(id, u); err != nil {
		return "", err
	}
	return u, nil
}
