//go:build linux

package hotkey

// Linux has no native OS-wide hotkey API without an X11/Wayland client
// dependency. Rather than pulling libX11 cgo into the build (and breaking the
// WebKitGTK-only dependency set), the equivalent capability is exposed as a
// command-line action: `qihang --toggle` is forwarded to the running instance
// through SingleInstanceLock, so desktop environments can bind it to any
// shortcut they like. This keeps "one app, one global shortcut" honest: the
// look/behaviour is the same, only the registration mechanism differs.

func Supported() bool { return false }

func Start(_ Combo, _ func()) error { return nil }

func Stop() {}
