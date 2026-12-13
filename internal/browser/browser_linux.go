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
                                     int isFloat, int backdrop);
extern void qihang_browser_set_backdrop_async(void* win, int kind);
extern int  qihang_browser_rgba_supported(void);
extern void qihang_browser_focus_async(void* win);
extern void qihang_browser_close_async(void* win);
extern void qihang_browser_apply_theme_async(void* win, char* theme);
extern void qihang_browser_apply_lang_async(void* win, char* title,
                                            char* externalLabel, char* minLabel,
                                            char* closeLabel);
*/
import "C"

import (
	"fmt"
	"sync"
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
)

type nativeWindow struct {
	ptr  unsafe.Pointer
	name string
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
	readyMu.Lock()
	readyChans[p.ID] = ch
	readyMu.Unlock()
	closeMu.Lock()
	closeHooks[p.ID] = onClosed
	closeMu.Unlock()

	cTitle := C.CString(title)
	cURL := C.CString(p.URL)
	cBase := C.CString(p.URL)
	cData := C.CString(UserDataDir())
	cID := C.CString(p.ID)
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
	C.qihang_browser_new_async(cTitle, cURL, cBase, cData, cID, cExt, cMin, cClose, cGuard, cTheme, 0, C.int(backdrop))

	select {
	case win := <-ch:
		if win == nil {
			return nil, fmt.Errorf("WebKitGTK window creation failed")
		}
		return &nativeWindow{ptr: win, name: p.Name}, nil
	case <-time.After(8 * time.Second):
		readyMu.Lock()
		delete(readyChans, p.ID)
		readyMu.Unlock()
		closeMu.Lock()
		delete(closeHooks, p.ID) // a stale hook could close a newer window
		closeMu.Unlock()
		return nil, fmt.Errorf("timed out creating WebKitGTK window")
	}
}

// openFloatWindow creates the always-on-top mini workbench on Linux. It shares
// the GTK/WebKitGTK construction path with platform windows (isFloat=1), so
// keep-above, the draggable custom titlebar and the small default size are the
// only differences.
func openFloatWindow(lang, theme string, backdrop Backdrop, url string, onClosed func()) (NativeWindow, error) {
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
	readyMu.Lock()
	readyChans[FloatWindowID] = ch
	readyMu.Unlock()
	closeMu.Lock()
	closeHooks[FloatWindowID] = onClosed
	closeMu.Unlock()

	cTitle := C.CString(title)
	cURL := C.CString(url)
	cBase := C.CString(url)
	cData := C.CString(UserDataDir())
	cID := C.CString(FloatWindowID)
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

	C.qihang_browser_new_async(cTitle, cURL, cBase, cData, cID, cExt, cMin, cClose, cGuard, cTheme, 1, C.int(backdrop))

	select {
	case win := <-ch:
		if win == nil {
			return nil, fmt.Errorf("WebKitGTK mini window creation failed")
		}
		return &nativeWindow{ptr: win, name: title}, nil
	case <-time.After(8 * time.Second):
		readyMu.Lock()
		delete(readyChans, FloatWindowID)
		readyMu.Unlock()
		closeMu.Lock()
		delete(closeHooks, FloatWindowID)
		closeMu.Unlock()
		return nil, fmt.Errorf("timed out creating WebKitGTK mini window")
	}
}
