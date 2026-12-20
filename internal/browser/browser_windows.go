//go:build windows

package browser

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"

	"qihang/internal/i18n"
	"qihang/internal/launch"
	"qihang/internal/model"
)

// Windows platform window: a Win32 WS_POPUP window with a self-drawn 32px
// title bar, plus a child HWND hosting a WebView2 controller from the same
// go-webview2 COM layer that Wails v2 uses. No address bar, no iframe.
//
// NOTE (README "Known differences"): all coupling to pkg/edge lives in
// newChromium() below. If your Wails tag vendors a go-webview2 with different
// method names, check `go doc github.com/wailsapp/go-webview2/pkg/edge` and
// adjust that one function only.

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")

	pRegisterClassEx  = user32.NewProc("RegisterClassExW")
	pCreateWindowEx   = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pGetClientRect    = user32.NewProc("GetClientRect")
	pScreenToClient   = user32.NewProc("ScreenToClient")
	pFillRect         = user32.NewProc("FillRect")
	pDrawText         = user32.NewProc("DrawTextW")
	pBeginPaint       = user32.NewProc("BeginPaint")
	pEndPaint         = user32.NewProc("EndPaint")
	pMoveWindow       = user32.NewProc("MoveWindow")
	pShowWindow       = user32.NewProc("ShowWindow")
	pSetForeground    = user32.NewProc("SetForegroundWindow")
	pPostMessage      = user32.NewProc("PostMessageW")
	pPostQuitMessage  = user32.NewProc("PostQuitMessage")
	pGetMessage       = user32.NewProc("GetMessageW")
	pTranslateMessage = user32.NewProc("TranslateMessage")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pLoadCursor       = user32.NewProc("LoadCursorW")
	pGetDpiForWindow  = user32.NewProc("GetDpiForWindow")
	pDestroyWindow    = user32.NewProc("DestroyWindow")
	pCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	pDeleteObject     = gdi32.NewProc("DeleteObject")
	pSetTextColor     = gdi32.NewProc("SetTextColor")
	pSetBkMode        = gdi32.NewProc("SetBkMode")
	pInvalidateRect   = user32.NewProc("InvalidateRect")
	pSetWindowText    = user32.NewProc("SetWindowTextW")
	pSetWindowPos     = user32.NewProc("SetWindowPos")
	pGetModuleHandle  = kernel32.NewProc("GetModuleHandleW")
	pCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	pCoUninitialize   = ole32.NewProc("CoUninitialize")
)

const (
	wmPaint      = 0x000F
	wmSize       = 0x0005
	wmEraseBkgnd = 0x0014
	wmLButtonUp  = 0x0202
	wmNcHitTest  = 0x0084
	wmClose      = 0x0010
	wmDestroy    = 0x0002
	wmDpiChanged = 0x02E0

	htClient   = 1
	htCaption  = 2
	swShow     = 5
	swMinimize = 6

	swpNoSize     = 0x0001
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	wsExTopmost = 0x00000008

	wsPopup        = 0x80000000
	wsThickFrame   = 0x00040000
	wsVisible      = 0x10000000
	wsChild        = 0x40000000
	wsClipChildren = 0x02000000

	csHRedraw = 0x0002
	csVRedraw = 0x0001
	csOwnDC   = 0x0020

	idcArrow      = 32512
	dtVCenter     = 0x00000004
	dtSingle      = 0x00000020
	dtRight       = 0x00000002
	dtEndEllipsis = 0x00008000

	topBarLogicalPx = 32

	// Class of the child HWND that hosts the WebView2 controller. The stock
	// "STATIC" class carries an opaque background brush: with a transparent
	// WebView2 on top it painted a solid plate over the OS backdrop, so the
	// mini window looked completely opaque even with acrylic applied to its
	// parent. Our own class deliberately has NO brush (see ensureWindowClass).
	viewHostClassName = "QihangViewHost"

	// WebView2 client-area background modes for native windows.
	chromiumBgDefault     = 0 // platform windows: leave WebView2's own opaque default
	chromiumBgTransparent = 1 // float on a compositing OS: show DWM material through
	chromiumBgDark        = 2 // float fallback: opaque dark base, CSS glass composites over it
	chromiumBgLight       = 3 // float fallback: opaque light base
)

type rect struct{ Left, Top, Right, Bottom int32 }
type point struct{ X, Y int32 }

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type paintStruct struct {
	Hdc         windows.Handle
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type winMsg struct {
	Hwnd     windows.Handle
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

type winState struct {
	hwnd     windows.Handle
	viewHwnd windows.Handle
	chromium *edge.Chromium
	title    string
	name     string
	baseURL  string
	lang     string
	theme    string
	onClosed func()
	closing  atomic.Bool
	isFloat  bool // mini workbench: no external button, always on top
}

type nativeWindow struct{ state *winState }

func (w *nativeWindow) Focus() {
	if w.state != nil {
		pShowWindow.Call(uintptr(w.state.hwnd), swShow)
		pSetForeground.Call(uintptr(w.state.hwnd))
	}
}

func (w *nativeWindow) Close() {
	if w.state != nil && !w.state.closing.Load() {
		pPostMessage.Call(uintptr(w.state.hwnd), wmClose, 0, 0)
	}
}

func (w *nativeWindow) ApplyTheme(theme string) {
	if w.state == nil {
		return
	}
	if theme != "light" {
		theme = "dark"
	}
	stateMu.Lock()
	w.state.theme = theme
	stateMu.Unlock()
	w.refreshDWMDarkMode()
	// Repaint the title bar on the window's own UI thread.
	pInvalidateRect.Call(uintptr(w.state.hwnd), 0, 1)
}

func (w *nativeWindow) ApplyLang(lang string) {
	if w.state == nil {
		return
	}
	label := i18n.Fmt(lang, "browser.windowTitle", "name", w.state.name)
	if label == "browser.windowTitle" {
		label = w.state.name + " · Qihang"
	}
	stateMu.Lock()
	w.state.lang = lang
	w.state.title = label
	stateMu.Unlock()
	if ptr, err := windows.UTF16PtrFromString(label); err == nil {
		pSetWindowText.Call(uintptr(w.state.hwnd), uintptr(unsafe.Pointer(ptr)))
	}
	pInvalidateRect.Call(uintptr(w.state.hwnd), 0, 1)
}

// Move relocates the frame window to (x, y) in screen pixels, keeping its
// current size and z-order. It is how the mini window moves: page drags
// (MoveFloatBy) and SetFloatPosition both end up here.
func (w *nativeWindow) Move(x, y int) {
	if w.state == nil {
		return
	}
	pSetWindowPos.Call(uintptr(w.state.hwnd), 0, uintptr(x), uintptr(y), 0, 0,
		swpNoSize|swpNoZOrder|swpNoActivate)
}

var (
	stateMu   sync.Mutex
	states    = map[windows.Handle]*winState{}
	classOnce sync.Once
	classErr  error
)

func dpiScale(hwnd windows.Handle) int {
	if err := pGetDpiForWindow.Find(); err != nil {
		return 96 // pre-1607 Windows 10
	}
	dpi, _, _ := pGetDpiForWindow.Call(uintptr(hwnd))
	if dpi == 0 {
		return 96
	}
	return int(dpi)
}

func topBarHeight(hwnd windows.Handle) int { return topBarLogicalPx * dpiScale(hwnd) / 96 }

// buttonRects returns minimise / close / external hit regions in client coords.
func buttonRects(w, bar, scale int) (minR, closeR, extR rect) {
	btn := bar
	closeR = rect{int32(w - btn), 0, int32(w), int32(bar)}
	minR = rect{int32(w - 2*btn), 0, int32(w - btn), int32(bar)}
	extW := 160 * scale / 96
	extR = rect{int32(w - 2*btn - extW), 0, int32(w - 2*btn), int32(bar)}
	return
}

func wndProc(hwnd windows.Handle, message uint32, wParam, lParam uintptr) uintptr {
	stateMu.Lock()
	s := states[hwnd]
	stateMu.Unlock()

	switch message {
	case wmNcHitTest:
		if s != nil {
			// The mini window has no native titlebar and is not resizable;
			// dragging is handled by the page (moveFloat -> Move). Report the
			// client area so Windows never starts a system caption drag.
			if s.isFloat {
				return htClient
			}
			pt := point{int32(int16(lParam & 0xFFFF)), int32(int16((lParam >> 16) & 0xFFFF))}
			pScreenToClient.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&pt)))
			var r rect
			pGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r)))
			bar := topBarHeight(hwnd)
			if pt.Y >= 0 && pt.Y < int32(bar) {
				w := int(r.Right - r.Left)
				minR, closeR, extR := buttonRects(w, bar, dpiScale(hwnd))
				inRect := func(rc rect) bool { return pt.X >= rc.Left && pt.X < rc.Right }
				if inRect(minR) || inRect(closeR) || inRect(extR) {
					return htClient
				}
				return htCaption
			}
		}
	case wmEraseBkgnd:
		// Never erase. Neither the frame window nor the WebView2 host child
		// has a class background brush, and an erase would paint an opaque
		// plate over the OS backdrop the mini window is supposed to show.
		return 1
	case wmPaint:
		// The mini window draws nothing natively: let DefWindowProc validate
		// the paint, the WebView child covers the whole client area.
		if s != nil && !s.isFloat {
			var ps paintStruct
			hdc, _, _ := pBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			if hdc != 0 {
				drawTitleBar(s, windows.Handle(hdc))
				pEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			}
			return 0
		}
	case wmSize:
		if s != nil && s.chromium != nil {
			if s.viewHwnd != 0 {
				var r rect
				pGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r)))
				bar := topBarHeight(hwnd)
				if s.isFloat {
					bar = 0 // no self-drawn title bar: WebView fills the client area
				}
				w := r.Right - r.Left
				h := r.Bottom - r.Top - int32(bar)
				if w < 0 {
					w = 0
				}
				if h < 0 {
					h = 0
				}
				pMoveWindow.Call(uintptr(s.viewHwnd), 0, uintptr(bar),
					uintptr(w), uintptr(h), 1)
			}
			s.chromium.Resize()
		}
	case wmLButtonUp:
		// The mini window has no native title-bar buttons; its close button
		// lives in the page and goes through /api/action.
		if s != nil && !s.isFloat {
			var r rect
			pGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r)))
			bar := topBarHeight(hwnd)
			x := int32(int16(lParam & 0xFFFF))
			y := int32(int16((lParam >> 16) & 0xFFFF))
			if y < int32(bar) {
				w := int(r.Right - r.Left)
				minR, closeR, extR := buttonRects(w, bar, dpiScale(hwnd))
				switch {
				case x >= closeR.Left && x <= closeR.Right:
					// WM_LBUTTONUP may arrive from the viewHwnd WebView host
					// child window, but the real frame is always s.hwnd, so
					// close/minimize are always sent to s.hwnd.
					pPostMessage.Call(uintptr(s.hwnd), wmClose, 0, 0)
				case x >= minR.Left && x <= minR.Right:
					pShowWindow.Call(uintptr(s.hwnd), swMinimize)
				case !s.isFloat && x >= extR.Left && x <= extR.Right:
					go func() { _ = launch.OpenExternal(s.baseURL) }()
				}
				return 0
			}
		}
	case wmDpiChanged:
		// topBarHeight() changes with DPI: re-run our WM_SIZE layout so the
		// child WebView is moved below the new bar and resized accordingly.
		pPostMessage.Call(uintptr(hwnd), wmSize, 0, 0)
		pShowWindow.Call(uintptr(hwnd), swShow)
	case wmClose:
		if s != nil {
			s.closing.Store(true)
		}
	case wmDestroy:
		stateMu.Lock()
		delete(states, hwnd)
		stateMu.Unlock()
		// Only the frame itself ends the window; a destroyed child (e.g. the
		// WebView host) must not fire onClosed / quit the message loop.
		if s != nil && s.hwnd == hwnd {
			if s.onClosed != nil {
				s.onClosed()
			}
			pPostQuitMessage.Call(0)
		}
		return 0
	}
	r, _, _ := pDefWindowProc.Call(uintptr(hwnd), uintptr(message), wParam, lParam)
	return r
}

func drawTitleBar(s *winState, hdc windows.Handle) {
	// Theme / language / title are mutated from the settings goroutine, while
	// painting happens on the window's UI thread. Take one coherent snapshot.
	stateMu.Lock()
	theme, lang, title := s.theme, s.lang, s.title
	stateMu.Unlock()

	var r rect
	pGetClientRect.Call(uintptr(s.hwnd), uintptr(unsafe.Pointer(&r)))
	bar := int32(topBarHeight(s.hwnd))
	w := int(r.Right - r.Left)
	minR, closeR, extR := buttonRects(w, int(bar), dpiScale(s.hwnd))
	isFloat := s.isFloat

	// COLORREF is 0x00BBGGRR. Both palettes are defined here so the bar never
	// inherits a system colour that the rest of the UI has already overridden.
	var barColor, btnColor, extColor, textColor uintptr
	if theme == "light" {
		barColor, btnColor, extColor, textColor =
			0x00F9F5F3, // #F3F5F9
			0x00F0E8E4, // #E4E8F0
			0x00FFE6DC, // #DCE6FF
			0x0028201C // #1C2028
	} else {
		barColor, btnColor, extColor, textColor =
			0x00231C19, // #191C23
			0x00332B26, // #262B33
			0x0057463C, // #3C4657
			0x00EFE9E6 // #E6E9EF
	}

	bg, _, _ := pCreateSolidBrush.Call(barColor)
	barRect := rect{0, 0, int32(w), bar}
	pFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&barRect)), bg)
	pDeleteObject.Call(bg)

	btnBrush, _, _ := pCreateSolidBrush.Call(btnColor)
	pFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&closeR)), btnBrush)
	pFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&minR)), btnBrush)
	if !isFloat {
		extBrush, _, _ := pCreateSolidBrush.Call(extColor)
		pFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(&extR)), extBrush)
		pDeleteObject.Call(extBrush)
	}
	pDeleteObject.Call(btnBrush)

	// DrawText uses the DC text colour; without this the dark bar renders
	// near-black text. TRANSPARENT keeps the filled rectangles visible.
	pSetTextColor.Call(uintptr(hdc), textColor)
	pSetBkMode.Call(uintptr(hdc), 1) // TRANSPARENT

	draw := func(text string, r rect, flags uintptr) {
		t, err := windows.UTF16PtrFromString(text)
		if err != nil {
			return
		}
		// -1 = NUL-terminated: UTF-16 code units, not runes, is what Win32 wants.
		pDrawText.Call(uintptr(hdc), uintptr(unsafe.Pointer(t)), ^uintptr(0),
			uintptr(unsafe.Pointer(&r)), flags)
	}
	titleRight := extR.Left
	if isFloat {
		titleRight = minR.Left
	}
	draw(title, rect{12, 0, titleRight - 12, bar}, dtVCenter|dtSingle|dtEndEllipsis)
	if !isFloat {
		draw(i18n.T(lang, "browser.openExternal"), rect{extR.Left + 8, 0, extR.Right - 8, bar}, dtVCenter|dtSingle)
	}
	draw("─", rect{minR.Left, 0, minR.Right - 8, bar}, dtVCenter|dtSingle|dtRight)
	draw("×", rect{closeR.Left, 0, closeR.Right - 8, bar}, dtVCenter|dtSingle|dtRight)
}

func ensureWindowClass() error {
	classOnce.Do(func() {
		hinst, _, _ := pGetModuleHandle.Call(0)
		cursor, _, _ := pLoadCursor.Call(0, idcArrow)
		name, _ := windows.UTF16PtrFromString("QihangBrowserWindow")
		wc := wndClassEx{
			CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
			Style:         csHRedraw | csVRedraw | csOwnDC,
			LpfnWndProc:   windows.NewCallback(wndProc),
			HInstance:     windows.Handle(hinst),
			HCursor:       windows.Handle(cursor),
			LpszClassName: name,
		}
		r, _, e := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
		if r == 0 {
			classErr = fmt.Errorf("RegisterClassExW: %v", e)
			return
		}
		// The WebView2 host child. HbrBackground stays 0 and wndProc refuses
		// WM_ERASEBKGND, so nothing is painted behind the webview: a
		// transparent WebView2 then shows the parent window's OS backdrop
		// instead of a solid plate. Platform windows keep an opaque WebView2
		// (chromiumBgDefault), so this changes nothing for them.
		hostName, _ := windows.UTF16PtrFromString(viewHostClassName)
		hc := wndClassEx{
			CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
			Style:         csHRedraw | csVRedraw,
			LpfnWndProc:   windows.NewCallback(wndProc),
			HInstance:     windows.Handle(hinst),
			HCursor:       windows.Handle(cursor),
			LpszClassName: hostName,
		}
		if r, _, e := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&hc))); r == 0 {
			classErr = fmt.Errorf("RegisterClassExW(view host): %v", e)
		}
	})
	return classErr
}

// openFloatWindow creates the always-on-top mini workbench. It mirrors
// openPlatformWindow (same STA thread, same WebView2 embedding path) but has
// NO self-drawn title bar, no native titlebar and is not resizable; dragging
// is handled by the page (moveFloat -> Move). The page also provides the four
// launch buttons and a close button. isFloat=true makes WM_NCHITTEST answer
// htClient, WM_SIZE give the WebView the full client area and WM_PAINT skip
// the title bar. Its 260x260 frame starts at (x, y) in screen pixels; later
// repositioning goes through NativeWindow.Move.
func openFloatWindow(lang, theme string, backdrop Backdrop, url string, x, y int, onClosed func()) (NativeWindow, error) {
	if err := ensureWindowClass(); err != nil {
		return nil, err
	}
	if theme != "light" {
		theme = "dark"
	}
	title := i18n.T(lang, "float.windowTitle")
	if title == "float.windowTitle" {
		title = "Qihang mini"
	}

	ready := make(chan *winState, 1)
	errCh := make(chan error, 1)
	cancel := make(chan struct{})

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		r, _, _ := pCoInitializeEx.Call(0, 0x2)
		if r == 0 || r == 1 {
			defer pCoUninitialize.Call()
		}

		hinst, _, _ := pGetModuleHandle.Call(0)
		className, _ := windows.UTF16PtrFromString("QihangBrowserWindow")
		titlePtr, _ := windows.UTF16PtrFromString(title)
		// WS_EX_TOPMOST keeps the mini window above the workbench and consoles.
		// No WS_THICKFRAME: the frame must not be resizable by the user.
		hwnd, _, e := pCreateWindowEx.Call(
			wsExTopmost, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(titlePtr)),
			wsPopup|wsVisible|wsClipChildren,
			uintptr(x), uintptr(y), 260, 260, 0, 0, hinst, 0)
		if hwnd == 0 {
			errCh <- fmt.Errorf("CreateWindowExW(float): %v", e)
			return
		}
		main := windows.Handle(hwnd)

		childName, _ := windows.UTF16PtrFromString(viewHostClassName)
		// A transparent WebView2 shows the DWM backdrop through the mini
		// plate. When the OS cannot composite, give it an opaque theme base
		// instead — otherwise a low-alpha plate composites over WebView2's
		// default white and the window looks washed out / glassless.
		bgMode := chromiumBgDark
		if theme == "light" {
			bgMode = chromiumBgLight
		}
		// Transparent only when a real DWM material is actually requested;
		// a "solid" float preset means BackdropNone, and a transparent WebView2
		// over a window with no brush would show undefined pixels.
		if backdrop != BackdropNone && BackdropCapable() {
			bgMode = chromiumBgTransparent
		}
		view, _, e := pCreateWindowEx.Call(
			0, uintptr(unsafe.Pointer(childName)), 0,
			wsChild|wsVisible|wsClipChildren,
			0, 0, 260, 260,
			uintptr(main), 0, hinst, 0)
		if view == 0 {
			pDestroyWindow.Call(uintptr(main))
			errCh <- fmt.Errorf("CreateWindowExW(float child): %v", e)
			return
		}
		c, err := newChromium(windows.Handle(view), url, bgMode)
		if err != nil {
			pDestroyWindow.Call(view)
			pDestroyWindow.Call(uintptr(main))
			errCh <- err
			return
		}
		st := &winState{
			hwnd: main, viewHwnd: windows.Handle(view), chromium: c,
			title: title, name: title, baseURL: url, lang: lang, theme: theme,
			onClosed: onClosed, isFloat: true,
		}
		stateMu.Lock()
		states[main] = st
		stateMu.Unlock()
		pShowWindow.Call(uintptr(main), swShow)
		// The window is created WS_VISIBLE, so its first WM_SIZE/WM_PAINT can
		// be dispatched inside newChromium's Embed() message loop - before
		// states[main] exists. Those messages are dropped (s == nil), which
		// left the frame unlaid-out (the child not sized to the client area).
		// Re-post both now that the state is registered and on screen.
		pPostMessage.Call(uintptr(main), wmSize, 0, 0)
		pInvalidateRect.Call(uintptr(main), 0, 0)

		select {
		case <-cancel:
			pDestroyWindow.Call(view)
			pDestroyWindow.Call(uintptr(main))
			return
		default:
		}
		(&nativeWindow{state: st}).SetBackdrop(backdrop)
		ready <- st

		var m winMsg
		cancelled := false
		for {
			if !cancelled {
				select {
				case <-cancel:
					cancelled = true
					pPostMessage.Call(uintptr(main), wmClose, 0, 0)
				default:
				}
			}
			ret, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if ret == 0 || int32(ret) == -1 {
				break
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()

	select {
	case st := <-ready:
		return &nativeWindow{state: st}, nil
	case err := <-errCh:
		return nil, err
	case <-time.After(8 * time.Second):
		close(cancel)
		return nil, fmt.Errorf("timed out creating mini window")
	}
}

// newChromium is the ONLY place coupled to the WebView2 COM binding API.
// bgMode controls the WebView2 client-area background. Platform windows keep
// the opaque default so console text, API keys and billing pages never sit on
// a transparent surface. The float window is transparent when the OS can
// composite (DWM material shows through) and otherwise gets an opaque theme
// base so a low-alpha CSS plate composites over the right colour.
func newChromium(viewHwnd windows.Handle, url string, bgMode int) (*edge.Chromium, error) {
	c := edge.NewChromium()
	if c == nil {
		return nil, fmt.Errorf("edge.NewChromium returned nil")
	}
	// WebView2 opens target=_blank / window.open in an untracked popup by
	// default. NavigationGuard intercepts those in the page and posts cross-site
	// http(s) URLs here, so they open in the system browser instead.
	c.MessageCallback = func(message string) {
		if u := externalURLFromMessage(message); u != "" {
			go func() { _ = launch.OpenExternal(u) }()
		}
	}
	c.DataPath = UserDataDir()
	if !c.Embed(uintptr(viewHwnd)) {
		return nil, fmt.Errorf("WebView2 controller could not embed in child HWND")
	}
	// WebView2 accepts only 0 or 255 alpha. A fallback base (alpha 255) gives
	// the CSS glass something coherent to sit on when there is no composition.
	switch bgMode {
	case chromiumBgTransparent:
		c.SetBackgroundColour(0, 0, 0, 0)
	case chromiumBgDark:
		c.SetBackgroundColour(0x0f, 0x11, 0x15, 255)
	case chromiumBgLight:
		c.SetBackgroundColour(0xf3, 0xf5, 0xf9, 255)
	}
	// The injected guard handles target=_blank / window.open: same-site stays
	// here, cross-site http(s) is posted to MessageCallback and opened in the
	// system browser (the always-present ↗ button remains the manual escape).
	c.Init(NavigationGuard)
	c.Navigate(url)
	return c, nil
}

func openPlatformWindow(p model.Platform, lang, theme string, backdrop Backdrop, onClosed func()) (NativeWindow, error) {
	if err := ensureWindowClass(); err != nil {
		return nil, err
	}
	if theme != "light" {
		theme = "dark"
	}
	title := i18n.Fmt(lang, "browser.windowTitle", "name", p.Name)
	if title == "browser.windowTitle" {
		title = p.Name + " · Qihang"
	}

	ready := make(chan *winState, 1)
	errCh := make(chan error, 1)
	cancel := make(chan struct{}) // closed when the caller gives up (timeout)

	go func() {
		// Each native WebView window owns its STA thread + message loop.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		r, _, _ := pCoInitializeEx.Call(0, 0x2) // COINIT_APARTMENTTHREADED
		if r == 0 || r == 1 {
			defer pCoUninitialize.Call()
		}

		hinst, _, _ := pGetModuleHandle.Call(0)
		className, _ := windows.UTF16PtrFromString("QihangBrowserWindow")
		titlePtr, _ := windows.UTF16PtrFromString(title)
		hwnd, _, e := pCreateWindowEx.Call(
			0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(titlePtr)),
			wsPopup|wsThickFrame|wsVisible|wsClipChildren,
			120, 90, 1180, 820, 0, 0, hinst, 0)
		if hwnd == 0 {
			errCh <- fmt.Errorf("CreateWindowExW: %v", e)
			return
		}
		main := windows.Handle(hwnd)

		childName, _ := windows.UTF16PtrFromString(viewHostClassName)
		bar := topBarHeight(main)
		view, _, e := pCreateWindowEx.Call(
			0, uintptr(unsafe.Pointer(childName)), 0,
			wsChild|wsVisible|wsClipChildren,
			0, uintptr(bar), 1160, uintptr(820-bar),
			uintptr(main), 0, hinst, 0)
		if view == 0 {
			pDestroyWindow.Call(uintptr(main))
			errCh <- fmt.Errorf("CreateWindowExW(child): %v", e)
			return
		}

		c, err := newChromium(windows.Handle(view), p.URL, chromiumBgDefault)
		if err != nil {
			pDestroyWindow.Call(view)
			pDestroyWindow.Call(uintptr(main))
			errCh <- err
			return
		}
		s := &winState{
			hwnd: main, viewHwnd: windows.Handle(view), chromium: c,
			title: title, name: p.Name, baseURL: p.URL, lang: lang, theme: theme,
			onClosed: onClosed,
		}
		stateMu.Lock()
		states[main] = s
		stateMu.Unlock()
		pShowWindow.Call(uintptr(main), swShow)
		// Same race as the float window: the first WM_SIZE/WM_PAINT fires
		// during Embed(), while states[main] is still empty. Re-issue both.
		pPostMessage.Call(uintptr(main), wmSize, 0, 0)
		pInvalidateRect.Call(uintptr(main), 0, 0)

		// If the caller already timed out, do not leave an unowned window behind.
		select {
		case <-cancel:
			pDestroyWindow.Call(view)
			pDestroyWindow.Call(uintptr(main))
			return
		default:
		}
		(&nativeWindow{state: s}).SetBackdrop(backdrop)
		ready <- s

		var m winMsg
		cancelled := false
		for {
			if !cancelled {
				select {
				case <-cancel:
					cancelled = true
					pPostMessage.Call(uintptr(main), wmClose, 0, 0)
				default:
				}
			}
			ret, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if ret == 0 || int32(ret) == -1 {
				break
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()

	select {
	case s := <-ready:
		return &nativeWindow{state: s}, nil
	case err := <-errCh:
		return nil, err
	case <-time.After(8 * time.Second):
		close(cancel)
		return nil, fmt.Errorf("timed out creating WebView2 window")
	}
}
