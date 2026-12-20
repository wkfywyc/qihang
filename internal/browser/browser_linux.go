//go:build linux

package browser

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.0
#include <stdlib.h>
#include <gtk/gtk.h>
#include <webkit2/webkit.h>

// Implemented in browser_linux_c.go (this file contains //export, so its
// preamble may only hold declarations).
extern int  qihangGoDecidePolicy(char* uri, char* base);
extern void qihangGoOpenExternal(char* uri);
extern void qihangGoWindowClosed(char* id);
extern void qihangGoWindowReady(void* win, char* id);

extern void qihang_browser_new_async(char* title, char* url, char* base,
                                     char* userDataDir, char* id,
                                     char* externalLabel, char* minLabel,
                                     char* closeLabel, char* guard, char* theme,
                                     int isFloat, int backdrop, int x, int y);
extern void qihang_browser_set_backdrop_async(void* win, int kind);
extern int  qihang_browser_rgba_supported(void);
extern void qihang_browser_focus_async(void* win);
extern void qihang_browser_move_async(void* win, int x, int y);
extern void qihang_browser_close_async(void* win);
extern void qihang_browser_apply_theme_async(void* win, char* theme);
extern void qihang_browser_apply_lang_async(void* win, char* title,
                                            char* externalLabel, char* minLabel,
                                            char* closeLabel);
extern int  qihang_browser_work_area(int* x, int* y, int* w, int* h);
*/
import "C"

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"qihang/internal/i18n"
	"qihang/internal/launch"
	"qihang/internal/model"
)

// Linux platform window: a decorated=FALSE GtkWindow with a 32px self-drawn
// header (GtkBox + labels/buttons) and a WebKitWebView created with an
// explicit WebKitWebsiteDataManager rooted at <AppDataDir>/webview.
// Both "create" and "decide-policy" NEW_WINDOW_ACTION signals are handled,
// which is the WebKitGTK equivalent of WebView2's NewWindowRequested.

var (
	readyMu    sync.Mutex
	readyChans = map[string]chan unsafe.Pointer{}
	closeMu    sync.Mutex
	closeHooks = map[string]func(){}
	windowSeq  atomic.Uint64
)

// windowToken gives every native window attempt a unique callback key. Using
// the platform id itself would let a late destroy callback from an old window
// (or a timed-out creation) claim the ready/close hook of a newer window that
// happens to use the same id. C only treats this as an opaque string.
func windowToken(id string) string {
	return fmt.Sprintf("%s#%d", id, windowSeq.Add(1))
}

type nativeWindow struct {
	ptr  unsafe.Pointer
	name string
}

// browserWorkArea reports the primary monitor's work area in screen pixels
// (position plus size), falling back to the whole screen when no monitor
// object is available. ok is false when GTK has no display at all.
func browserWorkArea() (x, y, w, h int, ok bool) {
	var cx, cy, cw, ch C.int
	if C.qihang_browser_work_area(&cx, &cy, &cw, &ch) == 0 {
		return 0, 0, 0, 0, false
	}
	return int(cx), int(cy), int(cw), int(ch), true
}

func (w *nativeWindow) Focus() {
	if w.ptr != nil {
		C.qihang_browser_focus_async(w.ptr)
	}
}
func (w *nativeWindow) Close() {
	if w.ptr != nil {
		C.qihang_browser_close_async(w.ptr)
	}
}

// Move relocates the window to (x, y) on the GTK main loop. The mini window
// has no native titlebar; page drag and the position setting both move it
// through here.
func (w *nativeWindow) Move(x, y int) {
	if w.ptr != nil {
		C.qihang_browser_move_async(w.ptr, C.int(x), C.int(y))
	}
}

func (w *nativeWindow) ApplyTheme(theme string) {
	if w.ptr == nil {
		return
	}
	if theme != "light" {
		theme = "dark"
	}
	c := C.CString(theme)
	// The C side strdup()s the value before returning, so freeing here is safe.
	C.qihang_browser_apply_theme_async(w.ptr, c)
	C.free(unsafe.Pointer(c))
}

func (w *nativeWindow) ApplyLang(lang string) {
	if w.ptr == nil {
		return
	}
	title := i18n.Fmt(lang, "browser.windowTitle", "name", w.name)
	if title == "browser.windowTitle" {
		title = w.name + " · Qihang"
	}
	cTitle := C.CString(title)
	cExt := C.CString(i18n.T(lang, "browser.openExternal"))
	cMin := C.CString(i18n.T(lang, "browser.minimize"))
	cClose := C.CString(i18n.T(lang, "browser.close"))
	// All four strings are strdup()'d on the C side before this returns.
	C.qihang_browser_apply_lang_async(w.ptr, cTitle, cExt, cMin, cClose)
	C.free(unsafe.Pointer(cTitle))
	C.free(unsafe.Pointer(cExt))
	C.free(unsafe.Pointer(cMin))
	C.free(unsafe.Pointer(cClose))
}

//export qihangGoDecidePolicy
func qihangGoDecidePolicy(uri, base *C.char) C.int {
	return C.int(DecidePolicy(C.GoString(base), C.GoString(uri)))
}

//export qihangGoOpenExternal
func qihangGoOpenExternal(uri *C.char) {
	// Called from a GTK signal handler on the main loop. xdg-open can block for
	// seconds; dispatch it so the whole GUI never freezes.
	s := C.GoString(uri)
	go func() { _ = launch.OpenExternal(s) }()
}

//export qihangGoWindowClosed
func qihangGoWindowClosed(id *C.char) {
	key := C.GoString(id)
	closeMu.Lock()
	fn := closeHooks[key]
	delete(closeHooks, key)
	closeMu.Unlock()
	if fn != nil {
		fn()
	}
}

//export qihangGoWindowReady
func qihangGoWindowReady(win unsafe.Pointer, id *C.char) {
	key := C.GoString(id)
	readyMu.Lock()
	ch := readyChans[key]
	delete(readyChans, key)
	readyMu.Unlock()
	if ch != nil {
		ch <- win
		return
	}
	// No waiter: the caller timed out between scheduling and creation. Close
	// the orphan on the GTK main loop instead of leaving an unowned window.
	if win != nil {
		C.qihang_browser_close_async(win)
	}
}

func openPlatformWindow(p model.Platform, lang, theme string, backdrop Backdrop, onClosed func()) (NativeWindow, error) {
	if theme != "light" {
		theme = "dark"
	}
	title := i18n.Fmt(lang, "browser.windowTitle", "name", p.Name)
	if title == "browser.windowTitle" {
		title = p.Name + " · Qihang"
	}
	extLabel := i18n.T(lang, "browser.openExternal")
	minLabel := i18n.T(lang, "browser.minimize")
	closeLabel := i18n.T(lang, "browser.close")

	ch := make(chan unsafe.Pointer, 1)
	token := windowToken(p.ID)
	readyMu.Lock()
	readyChans[token] = ch
	readyMu.Unlock()
	closeMu.Lock()
	closeHooks[token] = onClosed
	closeMu.Unlock()

	cTitle := C.CString(title)
	cURL := C.CString(p.URL)
	cBase := C.CString(p.URL)
	cData := C.CString(UserDataDir())
	cID := C.CString(token)
	cExt := C.CString(extLabel)
	cMin := C.CString(minLabel)
	cClose := C.CString(closeLabel)
	cGuard := C.CString(NavigationGuard)
	cTheme := C.CString(theme)
	defer func() {
		C.free(unsafe.Pointer(cTitle))
		C.free(unsafe.Pointer(cURL))
		C.free(unsafe.Pointer(cBase))
		C.free(unsafe.Pointer(cData))
		C.free(unsafe.Pointer(cID))
		C.free(unsafe.Pointer(cExt))
		C.free(unsafe.Pointer(cMin))
		C.free(unsafe.Pointer(cClose))
		C.free(unsafe.Pointer(cGuard))
		C.free(unsafe.Pointer(cTheme))
	}()

	// GTK is not thread-safe: creation is scheduled onto the existing GTK main
	// loop (started by the Wails workbench window) via g_idle_add.
	// Platform windows keep their original placement; create_window_impl
	// centres them (GTK_WIN_POS_CENTER), so 120, 90 is only passed for parity.
	C.qihang_browser_new_async(cTitle, cURL, cBase, cData, cID, cExt, cMin, cClose, cGuard, cTheme, 0, C.int(backdrop), 120, 90)

	select {
	case win := <-ch:
		if win == nil {
			return nil, fmt.Errorf("WebKitGTK window creation failed")
		}
		return &nativeWindow{ptr: win, name: p.Name}, nil
	case <-time.After(8 * time.Second):
		readyMu.Lock()
		delete(readyChans, token)
		readyMu.Unlock()
		closeMu.Lock()
		delete(closeHooks, token)
		closeMu.Unlock()
		return nil, fmt.Errorf("timed out creating WebKitGTK window")
	}
}

// openFloatWindow creates the always-on-top mini workbench on Linux. It shares
// the GTK/WebKitGTK construction path with platform windows (isFloat=1), but
// has no header bar and no native titlebar: the page provides the buttons, the
// window is not resizable, and it starts at (x, y) with a 260x260 default size.
func openFloatWindow(lang, theme string, backdrop Backdrop, url string, x, y int, onClosed func()) (NativeWindow, error) {
	if theme != "light" {
		theme = "dark"
	}
	title := i18n.T(lang, "float.windowTitle")
	if title == "float.windowTitle" {
		title = "Qihang mini"
	}
	extLabel := i18n.T(lang, "browser.openExternal")
	minLabel := i18n.T(lang, "browser.minimize")
	closeLabel := i18n.T(lang, "browser.close")

	ch := make(chan unsafe.Pointer, 1)
	token := windowToken(FloatWindowID)
	readyMu.Lock()
	readyChans[token] = ch
	readyMu.Unlock()
	closeMu.Lock()
	closeHooks[token] = onClosed
	closeMu.Unlock()

	cTitle := C.CString(title)
	cURL := C.CString(url)
	cBase := C.CString(url)
	cData := C.CString(UserDataDir())
	cID := C.CString(token)
	cExt := C.CString(extLabel)
	cMin := C.CString(minLabel)
	cClose := C.CString(closeLabel)
	cGuard := C.CString(NavigationGuard)
	cTheme := C.CString(theme)
	defer func() {
		C.free(unsafe.Pointer(cTitle))
		C.free(unsafe.Pointer(cURL))
		C.free(unsafe.Pointer(cBase))
		C.free(unsafe.Pointer(cData))
		C.free(unsafe.Pointer(cID))
		C.free(unsafe.Pointer(cExt))
		C.free(unsafe.Pointer(cMin))
		C.free(unsafe.Pointer(cClose))
		C.free(unsafe.Pointer(cGuard))
		C.free(unsafe.Pointer(cTheme))
	}()

	C.qihang_browser_new_async(cTitle, cURL, cBase, cData, cID, cExt, cMin, cClose, cGuard, cTheme, 1, C.int(backdrop), C.int(x), C.int(y))

	select {
	case win := <-ch:
		if win == nil {
			return nil, fmt.Errorf("WebKitGTK mini window creation failed")
		}
		return &nativeWindow{ptr: win, name: title}, nil
	case <-time.After(8 * time.Second):
		readyMu.Lock()
		delete(readyChans, token)
		readyMu.Unlock()
		closeMu.Lock()
		delete(closeHooks, token)
		closeMu.Unlock()
		return nil, fmt.Errorf("timed out creating WebKitGTK mini window")
	}
}
