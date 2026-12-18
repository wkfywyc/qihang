//go:build windows

package browser

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// FullscreenActive reports whether a full-screen app or do-not-disturb state
// is active. Its full contract is documented in fullscreen.go.
//
// Primary probe: shell32!SHQueryUserNotificationState, which returns S_OK (0)
// and one of the QUNS_* states. RUNNING_D3D_FULL_SCREEN, PRESENTATION_MODE
// and QUIET_TIME always mean "keep quiet". BUSY is weaker: Windows reports it
// whenever any full-screen window exists, including overlay/borderless
// windows that merely sit in the background, so it only counts when the
// FOREGROUND window really is full-screen (covers its monitor, no caption,
// not our own process). Any other successful state means the float window
// may be shown.
//
// Fallback (only when the shell32 probe is unavailable or fails): the same
// foreground-window check. This catches borderless full-screen games that the
// notification-state API does not report on some systems.
func FullscreenActive() bool {
	// LazyProc.Call panics when the procedure cannot be found, so probe the
	// export first: SHQueryUserNotificationState does not exist on very old
	// Windows versions and the contract says failures fall back, never panic.
	if pSHQueryUserNotificationState.Find() == nil {
		var state int32
		if r, _, _ := pSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state))); r == 0 {
			switch state {
			case qunsRunningD3DFullScreen, qunsPresentationMode, qunsQuietTime:
				return true
			case qunsBusy:
				// QUNS_BUSY is also returned for background full-screen
				// overlays, so confirm with the foreground window itself.
				return foregroundFullscreen()
			}
			return false
		}
	}
	return foregroundFullscreen()
}

// foregroundFullscreen reports whether the foreground window is a genuine
// full-screen window: it covers its monitor (window rectangle equals the
// monitor's rcMonitor), has no WS_CAPTION, and belongs to another process.
// Leftover full-screen overlays in the background are never the foreground
// window, so they do not trigger this; our own window is excluded too so the
// always-on-top mini window can never silence itself.
// A normal maximised window keeps thin borders/caption, so it is not affected.
func foregroundFullscreen() bool {
	// All of these are standard user32/kernel32 exports, but Find() errors are
	// checked anyway so an unexpected failure returns false instead of panicking.
	if pGetForegroundWindow.Find() != nil ||
		pGetWindowRect.Find() != nil ||
		pMonitorFromWindow.Find() != nil ||
		pGetMonitorInfoW.Find() != nil ||
		pGetWindowLongW.Find() != nil ||
		pGetWindowThreadProcessID.Find() != nil ||
		pGetCurrentProcessID.Find() != nil {
		return false
	}
	hwnd, _, _ := pGetForegroundWindow.Call()
	if hwnd == 0 {
		return false
	}
	// Our own process is never a reason to go quiet: otherwise the mini window
	// (borderless) or a child window could hide the app's own UI.
	var pid uint32
	pGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid != 0 && pid == ownProcessID() {
		return false
	}
	var wr rect
	if r, _, _ := pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr))); r == 0 {
		return false
	}
	mon, _, _ := pMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if mon == 0 {
		return false
	}
	var mi monitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	if r, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return false
	}
	if wr != mi.rcMonitor {
		return false
	}
	style, _, _ := pGetWindowLongW.Call(hwnd, gwlStyle)
	return uint32(style)&wsCaption == 0
}

// ownProcessID returns this process's PID once; a cached value keeps the 1.5s
// poll free of a redundant kernel32 syscall.
var ownPID struct {
	once sync.Once
	pid  uint32
}

func ownProcessID() uint32 {
	ownPID.once.Do(func() {
		if pGetCurrentProcessID.Find() == nil {
			r, _, _ := pGetCurrentProcessID.Call()
			ownPID.pid = uint32(r)
		}
	})
	return ownPID.pid
}

// Values returned by SHQueryUserNotificationState (QUERY_USER_NOTIFICATION_STATE).
const (
	qunsBusy                 = 2 // QUNS_BUSY: a full-screen window exists or presentation settings applied (weak; needs foreground check)
	qunsRunningD3DFullScreen = 3 // QUNS_RUNNING_D3D_FULL_SCREEN: Direct3D full-screen app
	qunsPresentationMode     = 4 // QUNS_PRESENTATION_MODE
	qunsQuietTime            = 6 // QUNS_QUIET_TIME
)

const (
	gwlStyle                = ^uintptr(15) // GWL_STYLE (-16), sign-extended for GetWindowLongW's int parameter
	wsCaption               = 0x00C00000   // WS_CAPTION = WS_BORDER | WS_DLGFRAME
	monitorDefaultToNearest = 2            // MONITOR_DEFAULTTONEAREST
)

// monitorInfo mirrors the Win32 MONITORINFO layout returned by GetMonitorInfoW.
type monitorInfo struct {
	cbSize    uint32
	rcMonitor rect
	rcWork    rect
	dwFlags   uint32
}

var (
	// shell32 is not declared elsewhere in this package. user32 is declared in
	// browser_windows.go and is reused here; do not redeclare it.
	shell32 = windows.NewLazySystemDLL("shell32.dll")

	pSHQueryUserNotificationState = shell32.NewProc("SHQueryUserNotificationState")

	pGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	pGetWindowRect            = user32.NewProc("GetWindowRect")
	pMonitorFromWindow        = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	pGetWindowLongW           = user32.NewProc("GetWindowLongW")
	pGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")

	// kernel32 is declared in browser_windows.go and is reused here.
	pGetCurrentProcessID = kernel32.NewProc("GetCurrentProcessId")
)
