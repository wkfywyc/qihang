//go:build windows

package hotkey

// Windows global hotkey via RegisterHotKey + a dedicated message-loop thread.
// The loop lives on its own locked OS thread so it never competes with Wails'
// main window or the STA threads owned by internal/browser.

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterHotKey     = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	pGetMessageW        = user32.NewProc("GetMessageW")
	pPostThreadMessage  = user32.NewProc("PostThreadMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessageW   = user32.NewProc("DispatchMessageW")
	pGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")
)

const (
	modAlt      = 0x0001
	modControl  = 0x0002
	modShift    = 0x0004
	modWin      = 0x0008
	modNoRepeat = 0x4000

	wmHotkey = 0x0312
	wmQuit   = 0x0012
	hotkeyID = 0x5151 // arbitrary, private to this process
)

type winMsg struct {
	Hwnd    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

var (
	mu       sync.Mutex
	threadID uint32
)

func Supported() bool { return true }

func modBits(mods []string) uintptr {
	var v uintptr
	for _, m := range mods {
		switch m {
		case "alt":
			v |= modAlt
		case "ctrl":
			v |= modControl
		case "shift":
			v |= modShift
		case "win":
			v |= modWin
		}
	}
	return v | modNoRepeat // never fire twice for one held key
}

func virtualKey(k string) (uintptr, error) {
	if len(k) == 1 {
		c := k[0]
		if c >= 'a' && c <= 'z' {
			return uintptr(c - 32), nil // VK_A..VK_Z
		}
		if c >= '0' && c <= '9' {
			return uintptr(c), nil // VK_0..VK_9
		}
	}
	table := map[string]uintptr{
		"space": 0x20, "enter": 0x0D, "tab": 0x09, "esc": 0x1B,
		"up": 0x26, "down": 0x28, "left": 0x25, "right": 0x27,
		"home": 0x24, "end": 0x23, "insert": 0x2D, "delete": 0x2E,
		"f1": 0x70, "f2": 0x71, "f3": 0x72, "f4": 0x73,
		"f5": 0x74, "f6": 0x75, "f7": 0x76, "f8": 0x77,
		"f9": 0x78, "f10": 0x79, "f11": 0x7A, "f12": 0x7B,
	}
	if v, ok := table[k]; ok {
		return v, nil
	}
	return 0, fmt.Errorf("unsupported key %q", k)
}

// Start registers the combo and invokes cb on the hotkey thread. A failed
// RegisterHotKey (combo already taken by another app) is returned to the
// caller, which keeps the previous config value instead of persisting a lie.
func Start(c Combo, cb func()) error {
	Stop()
	vk, err := virtualKey(c.Key)
	if err != nil {
		return err
	}
	bits := modBits(c.Mods)

	ready := make(chan error, 1)
	tid := make(chan uint32, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		id, _, _ := pGetCurrentThreadID.Call()
		tid <- uint32(id)

		r, _, e := pRegisterHotKey.Call(0, hotkeyID, bits, vk)
		if r == 0 {
			ready <- fmt.Errorf("RegisterHotKey(%s): %v", strings.Join(append(c.Mods, c.Key), "+"), e)
			return
		}
		ready <- nil
		defer func() {
			pUnregisterHotKey.Call(0, hotkeyID)
			mu.Lock()
			if threadID == uint32(id) {
				threadID = 0
			}
			mu.Unlock()
		}()

		var msg winMsg
		for {
			ret, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if ret == 0 || uint32(ret) == ^uint32(0) { // WM_QUIT or error
				return
			}
			if msg.Message == wmHotkey && msg.WParam == hotkeyID && cb != nil {
				cb()
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()

	if err := <-ready; err != nil {
		return err
	}
	mu.Lock()
	threadID = <-tid
	mu.Unlock()
	return nil
}

// Stop ends the message loop by posting WM_QUIT to its thread id; the loop
// unregisters the hotkey on the same thread, as the API requires.
func Stop() {
	mu.Lock()
	id := threadID
	threadID = 0
	mu.Unlock()
	if id != 0 {
		pPostThreadMessage.Call(uintptr(id), wmQuit, 0, 0)
	}
}
