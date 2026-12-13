//go:build linux

package browser

/*
#include <stdlib.h>

// Implemented in browser_linux_c.go (which owns the //export functions).
// cgo preambles are per-file, so these two must be declared here as well.
extern void qihang_browser_set_backdrop_async(void* win, int kind);
extern int  qihang_browser_rgba_supported(void);
*/
import "C"

// B3 on Linux: GTK 3's rgba visual + app-paintable. There is no DWM-like
// per-window material API here, so all three translucent backdrops map onto
// the same mechanism; the visible difference between Mica/Acrylic/Tabbed is
// produced by the --glass-* presets in the frontend, exactly as the
// "same look, different implementation" rule requires.

// BackdropCapable is a real compositor check, not a build-tag assumption:
// without a 32-bit rgba visual, app-paintable would give a black window.
func BackdropCapable() bool { return C.qihang_browser_rgba_supported() != 0 }

func (w *nativeWindow) SetBackdrop(b Backdrop) {
	if w.ptr == nil {
		return
	}
	C.qihang_browser_set_backdrop_async(w.ptr, C.int(b))
}
