//go:build windows

package browser

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Margin between the mini window and the work-area edges (right/bottom) when
// it is placed at the default bottom-right corner.
const floatDefaultMargin = 24

const spiGetWorkArea = 0x0030

var (
	floatUser32            = windows.NewLazySystemDLL("user32.dll")
	pSystemParametersInfoW = floatUser32.NewProc("SystemParametersInfoW")
)

// workAreaRect is a private copy of RECT so this file does not depend on the
// layout of any struct declared by another platform file in this package.
type workAreaRect struct{ Left, Top, Right, Bottom int32 }

// DefaultFloatPosition returns the top-left corner that puts a width x height
// window in the bottom-right corner of the primary monitor's work area (the
// screen minus the taskbar), leaving a 24px margin. The result is clamped to
// the work area's top-left so a work area smaller than the window never yields
// negative coordinates. If the work area cannot be read, or width/height are
// not positive, it falls back to the historical 880,120 spot.
func DefaultFloatPosition(width, height int) (x, y int) {
	if width <= 0 || height <= 0 {
		return 880, 120
	}
	var work workAreaRect
	ok, _, _ := pSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&work)), 0)
	if ok == 0 || work.Right <= work.Left || work.Bottom <= work.Top {
		return 880, 120
	}
	x = int(work.Right) - width - floatDefaultMargin
	y = int(work.Bottom) - height - floatDefaultMargin
	if x < int(work.Left) {
		x = int(work.Left)
	}
	if y < int(work.Top) {
		y = int(work.Top)
	}
	return x, y
}
