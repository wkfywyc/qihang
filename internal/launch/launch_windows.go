//go:build windows

package launch

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"qihang/internal/model"
)

var (
	shell32     = windows.NewLazySystemDLL("shell32.dll")
	procShellEx = shell32.NewProc("ShellExecuteW")
)

const swShowNormal = 1

func shellExecute(verb, file, args, dir string) error {
	v, _ := windows.UTF16PtrFromString(verb)
	f, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return fmt.Errorf("utf16 file: %w", err)
	}
	a, _ := windows.UTF16PtrFromString(args)
	d, _ := windows.UTF16PtrFromString(dir)
	r, _, callErr := procShellEx.Call(0,
		uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(d)), swShowNormal)
	// ShellExecuteW returns >32 on success; otherwise it is an error code.
	if r <= 32 {
		return fmt.Errorf("ShellExecuteW(%s, %s) returned %d: %v", verb, file, r, callErr)
	}
	return nil
}

func start(a model.AppInfo) error {
	// .lnk carries its own arguments, working directory and elevation settings;
	// letting the Shell resolve it is more faithful than re-parsing the target.
	if strings.EqualFold(filepath.Ext(a.Path), ".lnk") {
		return shellExecute("open", a.Path, "", "")
	}
	return shellExecute("open", a.Path, a.Args, a.WorkDir)
}

func reveal(path string) error {
	_, err := RunWithTimeout("explorer.exe", `/select,"`+filepath.Clean(path)+`"`)
	return err
}

func openExternal(u string) error {
	return shellExecute("open", u, "", "")
}

func openFolder(dir string) error {
	return shellExecute("explore", filepath.Clean(dir), "", "")
}

func applyDetached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x00000200 | 0x00000008, // CREATE_NEW_PROCESS_GROUP | DETACHED_PROCESS
	}
}
