//go:build linux

package browser

// DefaultFloatPosition returns the top-left corner that puts a width x height
// window in the bottom-right corner of the primary monitor's work area (the
// screen minus panels/docks), leaving a 24px margin. The result is clamped to
// the work area's top-left so a work area smaller than the window never yields
// coordinates above/left of the monitor. If the work area cannot be read, or
// width/height are not positive, it falls back to the historical 880,120 spot.
func DefaultFloatPosition(width, height int) (x, y int) {
	if width <= 0 || height <= 0 {
		return 880, 120
	}
	ax, ay, aw, ah, ok := browserWorkArea()
	if !ok || aw <= 0 || ah <= 0 {
		return 880, 120
	}
	x = ax + aw - width - 24
	y = ay + ah - height - 24
	if x < ax {
		x = ax
	}
	if y < ay {
		y = ay
	}
	return x, y
}
