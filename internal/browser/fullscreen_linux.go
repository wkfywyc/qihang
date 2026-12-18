//go:build linux

package browser

// FullscreenActive always reports false on Linux. Its full contract is
// documented in fullscreen.go.
//
// 本机没有可靠的跨桌面环境全屏检测 API，因此不做判断：X11 没有统一的全屏
// 状态查询，Wayland 客户端无法读取其他应用的窗口状态，而 GNOME / KDE / XFCE
// 等桌面环境的私有接口互不兼容。与其猜测而误关用户的浮窗，不如在 Linux 上
// 保持原有行为（全屏时浮窗照常显示），把开关留给用户手动控制。
func FullscreenActive() bool {
	return false
}
