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

// BackdropForMaterial maps a preset to a native material. Every frosted
// preset uses Acrylic on purpose: it is the only DWM backdrop that samples
// the LIVE content behind the window and re-samples as the window moves, so
// the glass tracks whatever is underneath instead of showing a static wallpaper.
// Mica / Mica Alt only sample the desktop wallpaper once and cannot follow a
// window across other windows — they are deliberately not used here.
// "solid" and unknown keys opt OUT (BackdropNone), which also clears any DWM
// material a previous preset left behind. Legibility of dark presets is kept
// by the frontend's near-opaque CSS plate, not by downgrading the backdrop.
func BackdropForMaterial(key string, frosted bool) Backdrop {
	if !frosted {
		return BackdropNone
	}
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "solid", "":
		return BackdropNone
	default:
		return BackdropAcrylic
	}
}

// IsTranslucent says whether a backdrop needs the window to be transparent at
// creation. Wails' BackdropType only applies when WindowIsTranslucent is true.
func IsTranslucent(b Backdrop) bool {
	return b == BackdropMica || b == BackdropAcrylic || b == BackdropTabbed
}
