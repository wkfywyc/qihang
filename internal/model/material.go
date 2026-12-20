package model

// MaterialSpec describes one appearance preset. It is the single source of
// truth shared by the workbench CSS variables, the settings drawer and the
// effective light/dark palette handed to the native platform-window title
// bars. Adding a preset here (plus its i18n nameKey) is all it takes to offer
// another look; the frontend never hard-codes the numbers.
//
// The parameters mirror the ten appearance presets returned by Materials():
//
//	Blur     backdrop blur radius in px
//	Sat      backdrop-filter saturation
//	Alpha    default glass opacity (0.20..1.00); the user can override it live
//	Tint     RGB of the glass plate
//	Grain    opacity of the SVG turbulence overlay (frosted grain)
//	Hair     1px inner edge opacity  (the "cut edge" of the acrylic plate)
//	Hair2    top highlight opacity
//	Shadow   drop shadow opacity
//	Tile     tile plate opacity      (kept higher than the glass so text stays legible)
//	TileEdge tile inner edge opacity
//	TopBar   32px self-drawn bar highlight
type MaterialSpec struct {
	Key      string  `json:"key"`
	NameKey  string  `json:"nameKey"`
	Theme    string  `json:"theme"` // "auto" (follow theme preference) / "light" / "dark"
	Blur     int     `json:"blur"`
	Sat      float64 `json:"sat"`
	Alpha    float64 `json:"alpha"`
	Tint     [3]int  `json:"tint"`
	Grain    float64 `json:"grain"`
	Hair     float64 `json:"hair"`
	Hair2    float64 `json:"hair2"`
	Shadow   float64 `json:"shadow"`
	Tile     float64 `json:"tile"`
	TileEdge float64 `json:"tileEdge"`
	TopBar   float64 `json:"topBar"`
	Frosted  bool    `json:"frosted"`
}

// AppearanceState is what GetAppearance hands to the frontend on startup.
type AppearanceState struct {
	Materials []MaterialSpec `json:"materials"`
	Selected  string         `json:"selected"`
	Alpha     float64        `json:"alpha"`
	// AlphaOverride is the stored opacity override for this scope (0 = the
	// selected preset's own default). Switching presets must send this value,
	// not the resolved Alpha, otherwise a preset's default opacity would be
	// persisted as an explicit override for the next preset.
	AlphaOverride float64 `json:"alphaOverride"`
	Effective     string  `json:"effective"`
	// Scope is "main" or "float". Follows is true for the float scope when no
	// independent look has been chosen, so the drawer can show it explicitly.
	Scope   string `json:"scope"`
	Follows bool   `json:"follows"`
	// Composited reports whether the OS window layer can actually show the
	// desktop behind the app. When false the frontend raises the plate alpha
	// and swaps in a faint gradient instead of relying on backdrop-filter.
	// Runtime-only, never written to config.json.
	Composited bool `json:"composited"`
}

const (
	MinGlassAlpha = 0.20
	MaxGlassAlpha = 1.00
	// DefaultFloatMaterial is the mini floating window's own initial look.
	// It is independent of the workbench, which keeps the original "solid"
	// default. "__follow__" (autostart.FollowValue) is the opt-in sentinel
	// for "mirror the main window" and is resolved in the app layer.
	DefaultFloatMaterial = "liquidGlass"
)

// Materials returns every selectable look in drawer order. "solid" is the
// original opaque appearance and stays the default, so existing users and old
// config.json files (which lack the material field) keep exactly the same UI.
func Materials() []MaterialSpec {
	return []MaterialSpec{
		{Key: "solid", NameKey: "material.solid", Theme: "auto"},

		{Key: "linenWhite", NameKey: "material.linenWhite", Theme: "light", Frosted: true,
			Blur: 28, Sat: 1.6, Alpha: .58, Tint: [3]int{255, 255, 255},
			Grain: .06, Hair: .75, Hair2: .35, Shadow: .14, Tile: .62, TileEdge: .78, TopBar: .30},

		{Key: "creamMist", NameKey: "material.creamMist", Theme: "light", Frosted: true,
			Blur: 16, Sat: 1.2, Alpha: .80, Tint: [3]int{255, 250, 242},
			Grain: .11, Hair: .88, Hair2: .50, Shadow: .10, Tile: .74, TileEdge: .90, TopBar: .42},

		{Key: "iceCrystal", NameKey: "material.iceCrystal", Theme: "light", Frosted: true,
			Blur: 44, Sat: 2.05, Alpha: .36, Tint: [3]int{238, 247, 255},
			Grain: .02, Hair: .98, Hair2: .70, Shadow: .10, Tile: .44, TileEdge: .62, TopBar: .62},

		// 液态玻璃：The mini window's default. Tracks the effective theme
		// ("auto"), which keeps it legible over both bright and dark desktops.
		{Key: "liquidGlass", NameKey: "material.liquidGlass", Theme: "auto", Frosted: true,
			Blur: 34, Sat: 2.15, Alpha: .34, Tint: [3]int{240, 247, 255},
			Grain: .02, Hair: .98, Hair2: .78, Shadow: .20, Tile: .50, TileEdge: .70, TopBar: .58},

		{Key: "mica", NameKey: "material.mica", Theme: "light", Frosted: true,
			Blur: 7, Sat: 1.1, Alpha: .88, Tint: [3]int{248, 249, 252},
			Grain: .04, Hair: .45, Hair2: .20, Shadow: .16, Tile: .80, TileEdge: .92, TopBar: .16},

		{Key: "smokedBlack", NameKey: "material.smokedBlack", Theme: "dark", Frosted: true,
			Blur: 24, Sat: 1.6, Alpha: .74, Tint: [3]int{20, 22, 28},
			Grain: .06, Hair: .10, Hair2: .06, Shadow: .42, Tile: .10, TileEdge: .14, TopBar: .07},

		{Key: "midnightVelvet", NameKey: "material.midnightVelvet", Theme: "dark", Frosted: true,
			Blur: 12, Sat: .9, Alpha: .92, Tint: [3]int{16, 18, 27},
			Grain: .16, Hair: .06, Hair2: .04, Shadow: .55, Tile: .08, TileEdge: .10, TopBar: .04},

		{Key: "hairlineGlass", NameKey: "material.hairlineGlass", Theme: "light", Frosted: true,
			Blur: 20, Sat: 1.85, Alpha: .26, Tint: [3]int{255, 255, 255},
			Grain: .01, Hair: .95, Hair2: .55, Shadow: .02, Tile: .30, TileEdge: .48, TopBar: .34},

		{Key: "prismHaze", NameKey: "material.prismHaze", Theme: "light", Frosted: true,
			Blur: 34, Sat: 2.8, Alpha: .50, Tint: [3]int{252, 251, 255},
			Grain: .03, Hair: .85, Hair2: .45, Shadow: .16, Tile: .54, TileEdge: .72, TopBar: .38},
	}
}

// NormalizeMaterial guards the stored preference. Unknown or empty values fall
// back to "solid", so a hand-edited config.json can never break the UI.
func NormalizeMaterial(s string) string {
	for _, m := range Materials() {
		if m.Key == s {
			return m.Key
		}
	}
	return "solid"
}

// ClampAlpha bounds a user-supplied opacity; a non-positive value means "use
// the preset default" (also the zero value of an old config.json field).
func ClampAlpha(a float64) float64 {
	if a <= 0 {
		return 0
	}
	if a < MinGlassAlpha {
		return MinGlassAlpha
	}
	if a > MaxGlassAlpha {
		return MaxGlassAlpha
	}
	return a
}

// ResolveMaterial returns the effective spec with the user's opacity override
// applied, plus the alpha that should be shown in the settings drawer.
func ResolveMaterial(key string, alpha float64) (MaterialSpec, float64) {
	k := NormalizeMaterial(key)
	for _, m := range Materials() {
		if m.Key != k {
			continue
		}
		if a := ClampAlpha(alpha); a > 0 {
			m.Alpha = a
		}
		return m, m.Alpha
	}
	return Materials()[0], Materials()[0].Alpha
}

// EffectiveTheme resolves the concrete palette handed to native windows.
// Dark- or light-locked presets override the theme preference so the 32px
// self-drawn bars never end up with unreadable text on a contrasting plate.
func EffectiveTheme(s MaterialSpec, preferenceEffective string) string {
	if s.Theme == "light" || s.Theme == "dark" {
		return s.Theme
	}
	if preferenceEffective == "light" {
		return "light"
	}
	return "dark"
}
