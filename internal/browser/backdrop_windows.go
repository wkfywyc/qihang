//go:build windows

package browser

// Runtime DWM materials for our native Win32 windows. The single Wails
// workbench window is configured at creation in main.go (Wails does not
// expose a runtime BackdropType switch), but platform and mini windows are
// plain HWNDs we own, so DwmSetWindowAttribute works on them at any time.

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	dwmapi            = windows.NewLazySystemDLL("dwmapi.dll")
	pDwmSetWindowAttr = dwmapi.NewProc("DwmSetWindowAttribute")

	capOnce  sync.Once
	capable  bool
)

const (
	dwmwaUseImmersiveDarkMode = 20
	dwmwaSystemBackdropType   = 38
)

// BackdropCapable reports whether the OS build can honour
// DWMWA_SYSTEMBACKDROP_TYPE. Microsoft's floor is Windows 11 build 22621;
// Wails' BackdropType has the same requirement. Reading CurrentBuild from the
// registry avoids manifest-dependent version helpers (same approach as the
// official Wails sample). A failed DLL/proc lookup is treated as "not capable"
// so the frontend gets the honest degraded look instead of a blank window.
func BackdropCapable() bool {
	capOnce.Do(func() {
		if err := pDwmSetWindowAttr.Find(); err != nil {
			return
		}
		k, err := registry.OpenKey(registry.LOCAL_MACHINE,
			`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
		if err != nil {
			return
		}
		defer k.Close()
		build, _, err := k.GetStringValue("CurrentBuild")
		if err != nil {
			return
		}
		n := 0
		for _, c := range build {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
		}
		capable = n >= 22621
	})
	return capable
}

// applyDWMAttr checks the HRESULT. An unrecognised attribute must not be
// reported as "composited": that is exactly the "config says yes, screen says
// no" failure described in the DWM docs and community write-ups.
func applyDWMAttr(hwnd windows.Handle, attr uintptr, value uintptr, size uintptr) bool {
	r, _, _ := pDwmSetWindowAttr.Call(uintptr(hwnd), attr, value, size)
	return r == 0 // S_OK
}

func (w *nativeWindow) SetBackdrop(b Backdrop) {
	if w.state == nil || w.state.hwnd == 0 {
		return
	}
	if !BackdropCapable() {
		// Explicitly clear any material a previous preset left behind.
		v := uint32(BackdropNone)
		applyDWMAttr(w.state.hwnd, dwmwaSystemBackdropType,
			uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
		return
	}
	v := uint32(b)
	if !applyDWMAttr(w.state.hwnd, dwmwaSystemBackdropType,
		uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v)) {
		v = uint32(BackdropNone)
		applyDWMAttr(w.state.hwnd, dwmwaSystemBackdropType,
			uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
		return
	}
	// Keep the system-drawn frame in step with our own locked palette. With
	// Acrylic on a light desktop, a light DWM frame would show through the
	// transparent part of our bar regardless of the app's dark preference.
	dark := int32(0)
	if w.state.theme == "dark" {
		dark = 1
	}
	applyDWMAttr(w.state.hwnd, dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
}

// ApplyTheme must also refresh the DWM frame, otherwise switching to a dark
// preset leaves a light system frame around the transparent window.
func (w *nativeWindow) refreshDWMDarkMode() {
	if w.state == nil || !BackdropCapable() {
		return
	}
	dark := int32(0)
	if w.state.theme == "dark" {
		dark = 1
	}
	applyDWMAttr(w.state.hwnd, dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
}
