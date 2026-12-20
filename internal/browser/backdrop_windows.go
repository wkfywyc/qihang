//go:build windows

package browser

// Runtime OS materials for our native Win32 windows.
//
// Two eras, one behaviour:
//   - Windows 11 22H2+ (build >= 22621): the documented DWM backdrop
//     (DWMWA_SYSTEMBACKDROP_TYPE), which samples live content behind the
//     window and re-samples it as the window moves.
//   - Windows 10 1809+ (build >= 17763): no DWM backdrop API exists. The
//     shared, long-standing fallback is the undocumented
//     SetWindowCompositionAttribute + ACCENT_ENABLE_ACRYLICBLURBEHIND path,
//     the same API Wails itself calls (with plain BLURBEHIND) for
//     WindowIsTranslucent on Windows 10. The gradient colour is kept almost
//     transparent on purpose: the CSS --glass-* plate stays the single source
//     of tint, so the OS layer only contributes the blur.
//
// The single Wails workbench window is configured at creation in main.go
// (Wails has no runtime BackdropType setter), but platform and mini windows
// are plain HWNDs we own, so their material is switched at any time.

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	dwmapi            = windows.NewLazySystemDLL("dwmapi.dll")
	pDwmSetWindowAttr = dwmapi.NewProc("DwmSetWindowAttribute")
	pSetWindowComp    = user32.NewProc("SetWindowCompositionAttribute")

	capOnce sync.Once
	capable bool
	buildNo int // CurrentBuild parsed once; 0 when the registry read failed
)

const (
	dwmwaUseImmersiveDarkMode = 20
	dwmwaSystemBackdropType   = 38

	wcaAccentPolicy = 19
	// ACCENT_STATE values (undocumented Win10 enum, see Wails' w32 package).
	accentDisabled          = 0
	accentEnableBlurBehind  = 3
	accentEnableAcrylicBlur = 4
)

// accentPolicy mirrors ACCENT_POLICY: four DWORDs, no padding on any arch.
type accentPolicy struct {
	AccentState   int32
	AccentFlags   int32
	GradientColor int32 // AABBGGRR
	AnimationID   int32
}

type winCompAttrData struct {
	Attrib uint32
	PvData unsafe.Pointer
	CbData uintptr
}

// BackdropCapable reports whether the OS build can honour
// DWMWA_SYSTEMBACKDROP_TYPE or Win10 AccentPolicy.
// On Windows 11 (build >= 22621), we use the official DWM API.
// On Windows 10 (build >= 17763), we use SetWindowCompositionAttribute.
func BackdropCapable() bool {
	capOnce.Do(func() {
		buildNo = currentBuild()
		switch {
		case buildNo >= 22621:
			capable = pDwmSetWindowAttr.Find() == nil
		case buildNo >= 17763:
			capable = pSetWindowComp.Find() == nil
		}
	})
	return capable
}

// currentBuild reads CurrentBuild from the registry once. A failure yields 0,
// which every capability branch treats as "cannot composite" — the honest
// degraded answer instead of a blank window.
func currentBuild() int {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer k.Close()
	build, _, err := k.GetStringValue("CurrentBuild")
	if err != nil {
		return 0
	}
	n := 0
	for _, c := range build {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// isWin11 selects the documented DWM path; Win10 keeps the accent fallback.
func isWin11() bool {
	BackdropCapable() // ensure buildNo is populated
	return buildNo >= 22621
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
	if !isWin11() {
		// Win10: clear the accent for "solid", otherwise ask the compositor
		// for acrylic with a near-transparent gradient (the CSS plate owns the
		// visible tint; the OS layer only supplies blur + noise).
		state := int32(accentDisabled)
		if b != BackdropNone {
			state = accentEnableAcrylicBlur
		}
		policy := accentPolicy{
			AccentState:   state,
			AccentFlags:   0,
			GradientColor: 0x01000000, // alpha 1/255: blur only, no extra tint
		}
		data := winCompAttrData{
			Attrib: wcaAccentPolicy,
			PvData: unsafe.Pointer(&policy),
			CbData: unsafe.Sizeof(policy),
		}
		pSetWindowComp.Call(uintptr(w.state.hwnd), uintptr(unsafe.Pointer(&data)))
		return
	}
	stateMu.Lock()
	theme := w.state.theme
	stateMu.Unlock()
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
	if theme == "dark" {
		dark = 1
	}
	applyDWMAttr(w.state.hwnd, dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
}

// ApplyTheme must also refresh the DWM frame, otherwise switching to a dark
// preset leaves a light system frame around the transparent window.
func (w *nativeWindow) refreshDWMDarkMode() {
	if w.state == nil || !isWin11() {
		return
	}
	stateMu.Lock()
	theme := w.state.theme
	stateMu.Unlock()
	dark := int32(0)
	if theme == "dark" {
		dark = 1
	}
	applyDWMAttr(w.state.hwnd, dwmwaUseImmersiveDarkMode,
		uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
}
