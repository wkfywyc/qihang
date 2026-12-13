package browser

// B3: OS-level transparent composition.
//
// The CSS frosted look (plate gradient + backdrop-filter + grain) is
// self-contained: it blurs whatever is behind the element INSIDE the webview,
// which for Wails is just the window's own background. Truly seeing the
// desktop through the window needs the window layer to opt in:
//
//   Windows: Wails windows.Options{WebviewIsTransparent, WindowIsTranslucent,
//            BackdropType} for the one Wails window, plus DwmSetWindowAttribute
//            (DWMWA_SYSTEMBACKDROP_TYPE = 38) for our native Win32 windows.
//   Linux:   GTK rgba visual + gtk_widget_set_app_paintable and a transparent
//            WebKitWebView background, scheduled on the GTK main loop.
//
// Both platforms share this file's Backdrop values and the material mapping,
// so a preset means the same thing everywhere. Where the OS declines to
// compose (older Windows, no rgba visual, compositor off, high contrast,
// battery saver), Composited() reports false and the frontend raises the plate
// alpha and substitutes a faint gradient for the blur. "Same look, different
// implementation" is the deliberate rule here.

import "strings"

// Backdrop mirrors DWM_SYSTEMBACKDROP_TYPE and windows.BackdropType.
// Keep the numbers aligned with both APIs (Auto=0, None=1, Mica=2,
// Acrylic=3, Tabbed=4) so no translation table is needed.
type Backdrop int

const (
	BackdropAuto    Backdrop = 0
	BackdropNone    Backdrop = 1
	BackdropMica    Backdrop = 2
	BackdropAcrylic Backdrop = 3
	BackdropTabbed  Backdrop = 4
)

// BackdropForMaterial maps one of the nine presets to a native material.
// "solid" and unknown keys explicitly opt OUT (BackdropNone), which also
// removes any DWM material a previous preset may have left behind.
func BackdropForMaterial(key string, frosted bool) Backdrop {
	if !frosted {
		return BackdropNone
	}
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "mica":
		return BackdropMica
	case "linenwhite", "creammist", "icecrystal", "hairlineglass", "prismhaze":
		// Light, glassy presets want the real translucent Acrylic sample.
		return BackdropAcrylic
	case "smokedblack", "midnightvelvet":
		// Dark presets need Mica Alt: Acrylic's brightest variant would wash
		// out the near-black plate and hurt white-on-black legibility.
		return BackdropTabbed
	default:
		return BackdropNone
	}
}

// IsTranslucent says whether a backdrop needs the window to be transparent at
// creation. Wails' BackdropType only applies when WindowIsTranslucent is true.
func IsTranslucent(b Backdrop) bool { return b == BackdropMica || b == BackdropAcrylic || b == BackdropTabbed }
