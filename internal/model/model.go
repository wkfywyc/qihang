// Package model holds every data structure that crosses the Go <-> frontend boundary.
// Field names are stable: changing them breaks stored config.json / cache.json.
package model

// AppInfo is one locally discovered (or manually added) AI desktop application.
// IconData is a PNG data URL, never a filesystem path, so both WebView backends
// can render it without any asset-server plumbing.
type AppInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Target   string `json:"target,omitempty"` // resolved executable, used to dedup identities
	Args     string `json:"args,omitempty"`
	WorkDir  string `json:"workDir,omitempty"`
	IconData string `json:"iconData,omitempty"`
	IconHint string `json:"iconHint,omitempty"` // Windows: IconLocation; Linux: Icon value
	Source   string `json:"source"`             // desktop / startmenu / registry / applications / flatpak / snap / manual / drop
	AddedAt  int64  `json:"addedAt"`
	IsManual bool   `json:"isManual"`
}

// Platform is one AI developer console entry, loaded from platforms.json.
type Platform struct {
	ID       string `json:"id"`
	NameKey  string `json:"nameKey"`
	URL      string `json:"url"`
	Color    string `json:"color"`
	Category string `json:"category"`
	// Runtime-only fields: sent to the frontend but omitted when writing
	// platforms.json, which keeps exactly the five specified columns.
	Name     string `json:"name,omitempty"`
	IconData string `json:"iconData,omitempty"`
	// StatusKey is an optional i18n key describing a platform's current state
	// (sunset, overseas mirror, portal-only). It is derived at runtime, so
	// platforms.json still contains exactly the five specified columns.
	StatusKey string `json:"statusKey,omitempty"`
}

// PlatformFile is the on-disk shape of platforms.json.
type PlatformFile struct {
	Version   int        `json:"version"`
	Platforms []Platform `json:"platforms"`
}

// FloatPosition is the top-left corner of the mini floating window. The window
// is draggable from the page; the end of a drag writes the resulting position
// back here.
type FloatPosition struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// FloatTile is one launcher button rendered by the mini window. A tile either
// launches a local app (Act "launch") or opens a platform (Act "openPlatform").
type FloatTile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IconData string `json:"iconData,omitempty"`
	Color    string `json:"color,omitempty"`
	Act      string `json:"act"` // "launch"（本机应用）或 "openPlatform"（开放平台）
}

// Config is the user's mutable configuration. A missing or corrupt file is
// healed at startup instead of overwriting anything on disk.
type Config struct {
	Lang                string            `json:"lang"`                // "" = follow system, "zh-CN", "en"
	Theme               string            `json:"theme"`               // "" = follow system, "dark", "light"
	Material            string            `json:"material"`            // main window appearance preset key
	GlassAlpha          float64           `json:"glassAlpha"`          // main window opacity 0.20..1.00; 0 = preset default
	FloatMaterial       string            `json:"floatMaterial"`       // floating-window preset; "" = default (liquid glass), "__follow__" = follow main
	FloatGlassAlpha     float64           `json:"floatGlassAlpha"`     // floating-window opacity; 0 = follow main window
	AutoStart           bool              `json:"autoStart"`           // OS login item switch
	Hotkey              string            `json:"hotkey"`              // global summon combo; ""/unknown = default, "none" = off
	FloatAutoShow       bool              `json:"floatAutoShow"`       // open the mini window at startup
	Hidden              []string          `json:"hidden"`              // app IDs the user hid
	ManualApps          []AppInfo         `json:"manualApps"`          // manual + dropped entries, survive rescans
	CustomPlatforms     []Platform        `json:"customPlatforms"`     // user-added platforms
	PlatformURLs        map[string]string `json:"platformUrls"`        // id -> user-overridden URL
	Renames             map[string]string `json:"renames"`             // app id / platform id -> display name
	ExtraKeywords       []string          `json:"extraKeywords"`       // user-added discovery rules, no rebuild needed
	PlatformStatuses    map[string]string `json:"platformStatuses"`    // id -> status i18n key; "" clears a default badge
	CustomIcons         map[string]string `json:"customIcons"`         // id -> image data URL chosen in the icon dialog
	AppOrder            []string          `json:"appOrder"`            // long-press drag order of local app tiles
	PlatformOrder       []string          `json:"platformOrder"`       // long-press drag order of platform tiles
	FloatTiles          []string          `json:"floatTiles"`          // 用户自选的磁贴 id，最多 4 个；空表示自动
	FloatPos            *FloatPosition    `json:"floatPos,omitempty"`  // nil 表示默认位置（主屏工作区右下角）
	PopupOverFullscreen bool              `json:"popupOverFullscreen"` // true = 全屏时仍显示浮窗；false（零值，默认）= 全屏/勿扰时保持安静
}

// Clone returns a detached copy so json.Marshal can run without holding the
// app lock while other goroutines update the live configuration.
func (c *Config) Clone() *Config {
	if c == nil {
		return nil
	}
	out := *c
	out.Hidden = append([]string(nil), c.Hidden...)
	out.ManualApps = append([]AppInfo(nil), c.ManualApps...)
	out.CustomPlatforms = append([]Platform(nil), c.CustomPlatforms...)
	out.ExtraKeywords = append([]string(nil), c.ExtraKeywords...)
	out.AppOrder = append([]string(nil), c.AppOrder...)
	out.PlatformOrder = append([]string(nil), c.PlatformOrder...)
	out.FloatTiles = append([]string(nil), c.FloatTiles...)
	if c.FloatPos != nil {
		pos := *c.FloatPos
		out.FloatPos = &pos
	}
	cloneMap := func(m map[string]string) map[string]string {
		if m == nil {
			return nil
		}
		d := make(map[string]string, len(m))
		for k, v := range m {
			d[k] = v
		}
		return d
	}
	out.PlatformURLs = cloneMap(c.PlatformURLs)
	out.Renames = cloneMap(c.Renames)
	out.CustomIcons = cloneMap(c.CustomIcons)
	out.PlatformStatuses = cloneMap(c.PlatformStatuses)
	return &out
}

// NewConfig returns a fully initialised zero-state config.
func NewConfig() *Config {
	return &Config{
		Hidden:           []string{},
		ManualApps:       []AppInfo{},
		CustomPlatforms:  []Platform{},
		PlatformURLs:     map[string]string{},
		Renames:          map[string]string{},
		ExtraKeywords:    []string{},
		CustomIcons:      map[string]string{},
		PlatformStatuses: map[string]string{},
		AppOrder:         []string{},
		PlatformOrder:    []string{},
		FloatTiles:       []string{},
	}
}

// MatchInfo explains one discovered tile: which rule hit it, and in which
// metadata field. Runtime-only; it is never written to config.json.
type MatchInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Keyword  string `json:"keyword"`
	FieldKey string `json:"fieldKey"`
	Manual   bool   `json:"manual"`
}

// WindowInfo describes one open F4 platform window for the bottom-right tray.
type WindowInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Diagnostics is the copy-to-clipboard payload in the settings drawer. It is
// deliberately free of cookies, login state and absolute file contents.
type Diagnostics struct {
	AppVersion      string         `json:"appVersion"`
	GoVersion       string         `json:"goVersion"`
	WailsVersion    string         `json:"wailsVersion"`
	Platform        string         `json:"platform"`
	Lang            string         `json:"lang"`
	Theme           string         `json:"theme"`
	Material        string         `json:"material"`
	GlassAlpha      float64        `json:"glassAlpha"`
	FloatMaterial   string         `json:"floatMaterial"`
	FloatGlassAlpha float64        `json:"floatGlassAlpha"`
	AutoStart       bool           `json:"autoStart"`
	AppDataDir      string         `json:"appDataDir"`
	WebViewDataDir  string         `json:"webViewDataDir"`
	AppCount        int            `json:"appCount"`
	PlatformCount   int            `json:"platformCount"`
	OpenWindows     int            `json:"openWindows"`
	HiddenCount     int            `json:"hiddenCount"`
	Sources         map[string]int `json:"sources"`
	LastScanAt      int64          `json:"lastScanAt"`
}

// ScanCache is the last discovery result, shown immediately on startup.
type ScanCache struct {
	Version     int       `json:"version"` // bump when identity/dedup rules change
	GeneratedAt int64     `json:"generatedAt"`
	Apps        []AppInfo `json:"apps"`
}

// Bootstrap is everything the frontend needs for its first paint.
type Bootstrap struct {
	Lang           string            `json:"lang"`
	LangPreference string            `json:"langPreference"` // "" / "zh-CN" / "en"
	Theme          string            `json:"theme"`          // user preference: "" / "dark" / "light"
	Material       string            `json:"material"`       // selected appearance preset
	GlassAlpha     float64           `json:"glassAlpha"`     // selected opacity (0 = preset default)
	AutoStart      bool              `json:"autoStart"`      // OS login item currently enabled
	RuleCount      int               `json:"ruleCount"`
	Strings        map[string]string `json:"strings"`
	Apps           []AppInfo         `json:"apps"`
	Platforms      []Platform        `json:"platforms"`
	Categories     []string          `json:"categories"`
	AppDataDir     string            `json:"appDataDir"`
	ExtraKeywords  []string          `json:"extraKeywords"`
	Sources        map[string]int    `json:"sources"`
	Scanned        int               `json:"scanned"`
	LastScanAt     int64             `json:"lastScanAt"`
	LastScanMs     int64             `json:"lastScanMs"`
	Version        string            `json:"version"`
	GoVersion      string            `json:"goVersion"`
	WailsVersion   string            `json:"wailsVersion"`
}
