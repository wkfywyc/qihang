//go:build windows

package discover

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"qihang/internal/model"
)

// Three-level Windows discovery:
//   1. user + public Desktop  (.lnk)
//   2. user + global Start Menu (.lnk)
//   3. Uninstall registry keys as a fallback for apps without shortcuts
// .lnk files are resolved with COM IShellLinkW; WScript.Shell is the fallback.

var (
	ole32                = windows.NewLazySystemDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")

	clsidShellLink = windows.GUID{Data1: 0x00021401, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidShellLinkW  = windows.GUID{Data1: 0x000214F9, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidPersistFile = windows.GUID{Data1: 0x0000010B, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

const (
	clsctxInprocServer = 0x1
	coinitApartment    = 0x2
	maxPath            = 260
)

type win32FindData struct {
	DwFileAttributes   uint32
	FtCreationTime     windows.Filetime
	FtLastAccessTime   windows.Filetime
	FtLastWriteTime    windows.Filetime
	NFileSizeHigh      uint32
	NFileSizeLow       uint32
	DwReserved0        uint32
	DwReserved1        uint32
	CFileName          [maxPath]uint16
	CAlternateFileName [14]uint16
}

type shortcutInfo struct {
	Target, Args, WorkDir, IconLocation, Description string
}

func initCOM() func() {
	r, _, _ := procCoInitializeEx.Call(0, coinitApartment)
	// S_OK (0) and S_FALSE (1) both mean COM is now usable on this thread.
	if r != 0 && r != 1 {
		return func() {}
	}
	return func() { procCoUninitialize.Call() }
}

// vtableOf returns the COM vtable slots of an interface pointer.
func vtableOf(p unsafe.Pointer) *[32]uintptr {
	if p == nil {
		return nil
	}
	// Read the vtable as a pointer directly instead of round-tripping through
	// uintptr: COM vtables live in module memory and are never moved by the GC.
	vt := *(*unsafe.Pointer)(p)
	if vt == nil {
		return nil
	}
	return (*[32]uintptr)(vt)
}

func callCOM(slots *[32]uintptr, index int, args ...uintptr) uintptr {
	if slots == nil || slots[index] == 0 {
		return 0x80004002 // E_NOINTERFACE
	}
	r, _, _ := syscall.SyscallN(slots[index], args...)
	return r
}

// resolveIShellLinkW is the primary parser. It walks the IShellLinkW and
// IPersistFile vtables directly, so there is no IDispatch dependency.
func resolveIShellLinkW(lnk string) (shortcutInfo, error) {
	var punk unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidShellLinkW)),
		uintptr(unsafe.Pointer(&punk)))
	if int32(hr) < 0 || punk == nil {
		return shortcutInfo{}, fmt.Errorf("CoCreateInstance IShellLinkW: hr=0x%08x", uint32(hr))
	}
	slots := vtableOf(punk)
	defer callCOM(slots, 2, uintptr(punk)) // Release

	var ppf unsafe.Pointer
	hr = callCOM(slots, 0, uintptr(punk),
		uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&ppf)))
	if int32(hr) < 0 || ppf == nil {
		return shortcutInfo{}, fmt.Errorf("QueryInterface IPersistFile: hr=0x%08x", uint32(hr))
	}
	pfSlots := vtableOf(ppf)
	defer callCOM(pfSlots, 2, uintptr(ppf))

	p, err := windows.UTF16PtrFromString(lnk)
	if err != nil {
		return shortcutInfo{}, fmt.Errorf("utf16 shortcut path: %w", err)
	}
	hr = callCOM(pfSlots, 5, uintptr(ppf), uintptr(unsafe.Pointer(p)), 0) // Load(STGM_READ)
	if int32(hr) < 0 {
		return shortcutInfo{}, fmt.Errorf("IPersistFile.Load: hr=0x%08x", uint32(hr))
	}

	var out shortcutInfo
	grab := func(index int, flags uint32) string {
		buf := make([]uint16, maxPath)
		hr := callCOM(slots, index, uintptr(punk),
			uintptr(unsafe.Pointer(&buf[0])), maxPath, uintptr(unsafe.Pointer(&win32FindData{})), uintptr(flags))
		if int32(hr) < 0 {
			return ""
		}
		return windows.UTF16ToString(buf)
	}
	out.Target = grab(3, 0)      // GetPath
	out.Description = grab(6, 0) // GetDescription
	out.WorkDir = grab(8, 0)     // GetWorkingDirectory
	out.Args = grab(10, 0)       // GetArguments
	buf := make([]uint16, maxPath)
	var iconIdx int32
	if int32(callCOM(slots, 16, uintptr(punk), uintptr(unsafe.Pointer(&buf[0])), maxPath,
		uintptr(unsafe.Pointer(&iconIdx)))) >= 0 { // GetIconLocation
		loc := windows.UTF16ToString(buf)
		if loc != "" {
			out.IconLocation = fmt.Sprintf("%s,%d", loc, iconIdx)
		}
	}
	return out, nil
}

// resolveWScriptShell is the documented fallback when IShellLinkW fails
// (e.g. unusual shortcut monsters, permission-restricted COM activation).
func resolveWScriptShell(lnk string) (shortcutInfo, error) {
	unknown, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return shortcutInfo{}, fmt.Errorf("create WScript.Shell: %w", err)
	}
	defer unknown.Release()
	disp, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return shortcutInfo{}, fmt.Errorf("query IDispatch: %w", err)
	}
	defer disp.Release()
	sc, err := oleutil.CallMethod(disp, "CreateShortcut", lnk)
	if err != nil {
		return shortcutInfo{}, fmt.Errorf("CreateShortcut: %w", err)
	}
	defer sc.Clear()

	get := func(name string) string {
		v, err := oleutil.GetProperty(sc.ToIDispatch(), name)
		if err != nil {
			return ""
		}
		defer v.Clear()
		return v.ToString()
	}
	out := shortcutInfo{
		Target:       get("TargetPath"),
		Args:         get("Arguments"),
		WorkDir:      get("WorkingDirectory"),
		Description:  get("Description"),
		IconLocation: get("IconLocation"),
	}
	return out, nil
}

func resolveShortcut(lnk string) (shortcutInfo, string, error) {
	info, err := resolveIShellLinkW(lnk)
	method := "ishelllinkw"
	if err != nil || strings.TrimSpace(info.Target) == "" {
		info, err = resolveWScriptShell(lnk)
		method = "wscript.shell"
		if err != nil {
			return shortcutInfo{}, method, fmt.Errorf("both COM parsers failed: %w", err)
		}
	}
	if strings.TrimSpace(info.Target) == "" {
		return shortcutInfo{}, method, fmt.Errorf("shortcut has no target")
	}
	return info, method, nil
}

func scan() ([]model.AppInfo, error) {
	// COM apartment state is per OS thread; Go may migrate a goroutine at any
	// safe point, so pin the thread for the whole scan.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	done := initCOM()
	defer done()

	roots := shortcutRoots()
	seen := map[string]bool{}
	var out []model.AppInfo

	for _, root := range roots {
		if root.Dir == "" {
			continue
		}
		_ = filepath.WalkDir(root.Dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil // skip unreadable branches, never abort the whole scan
			}
			if d.IsDir() {
				if depth(root.Dir, path) > 3 {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.EqualFold(filepath.Ext(path), ".lnk") {
				return nil
			}
			a, err := appFromShortcut(path, root.Source)
			if err != nil {
				// Broken / non-AI shortcuts are normal; skip only this entry.
				return nil
			}
			if !seen[a.ID] {
				seen[a.ID] = true
				out = append(out, a)
			}
			return nil
		})
	}

	// Level 3: registry Uninstall keys, only for entries not already found.
	for _, a := range registryFallback(seen) {
		seen[a.ID] = true
		out = append(out, a)
	}
	return out, nil
}

type rootSpec struct {
	Dir    string
	Source string
}

func shortcutRoots() []rootSpec {
	home, _ := os.UserHomeDir()
	public := os.Getenv("PUBLIC")
	appData := os.Getenv("APPDATA")
	programData := os.Getenv("ProgramData")
	add := func(base, tail, source string) rootSpec {
		if base == "" {
			return rootSpec{}
		}
		return rootSpec{Dir: filepath.Join(base, tail), Source: source}
	}
	return []rootSpec{
		add(home, "Desktop", "desktop"),
		add(public, "Desktop", "desktop"),
		add(appData, `Microsoft\Windows\Start Menu\Programs`, "startmenu"),
		add(programData, `Microsoft\Windows\Start Menu\Programs`, "startmenu"),
	}
}

func depth(root, p string) int {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return 0
	}
	if rel == "." {
		return 0
	}
	return len(strings.Split(rel, string(os.PathSeparator)))
}

func appFromShortcut(lnk, source string) (model.AppInfo, error) {
	info, _, err := resolveShortcut(lnk)
	if err != nil {
		return model.AppInfo{}, fmt.Errorf("resolve %q: %w", lnk, err)
	}
	target := strings.Trim(info.Target, `"`)
	if _, err := os.Stat(target); err != nil {
		return model.AppInfo{}, fmt.Errorf("broken shortcut %q: %w", lnk, err)
	}
	name := strings.TrimSuffix(filepath.Base(lnk), filepath.Ext(lnk))
	if info.Description != "" {
		name = info.Description
	}
	if !IsAIApp(name, target, info.Description, info.Args) {
		return model.AppInfo{}, fmt.Errorf("not an AI app: %s", name)
	}
	return model.AppInfo{
		ID:       ID(lnk),
		Name:     cleanName(name),
		Path:     lnk,
		Target:   target,
		Args:     info.Args,
		WorkDir:  info.WorkDir,
		IconHint: info.IconLocation,
		Source:   source,
		AddedAt:  time.Now().Unix(),
	}, nil
}

func parseOne(path string) (model.AppInfo, error) {
	if !strings.EqualFold(filepath.Ext(path), ".lnk") {
		return model.AppInfo{}, fmt.Errorf("expected a .lnk file")
	}
	if _, err := os.Stat(path); err != nil {
		return model.AppInfo{}, fmt.Errorf("stat dropped file: %w", err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	done := initCOM()
	defer done()

	info, _, err := resolveShortcut(path)
	if err != nil {
		return model.AppInfo{}, err
	}
	target := strings.Trim(info.Target, `"`)
	if _, err := os.Stat(target); err != nil {
		return model.AppInfo{}, fmt.Errorf("dropped shortcut points to a missing target: %w", err)
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if info.Description != "" {
		name = info.Description
	}
	return model.AppInfo{
		ID:       ID(path),
		Name:     cleanName(name),
		Path:     path,
		Target:   target,
		Args:     info.Args,
		WorkDir:  info.WorkDir,
		IconHint: info.IconLocation,
		Source:   "drop",
		AddedAt:  time.Now().Unix(),
	}, nil
}

func cleanName(s string) string {
	s = strings.TrimSpace(s)
	for _, junk := range []string{" - 快捷方式", "(快捷方式)", "快捷方式", " - Shortcut", ".lnk"} {
		s = strings.ReplaceAll(s, junk, "")
	}
	return strings.TrimSpace(s)
}

func registryFallback(seen map[string]bool) []model.AppInfo {
	var out []model.AppInfo
	for _, hive := range []struct {
		k   registry.Key
		sub string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	} {
		k, err := registry.OpenKey(hive.k, hive.sub, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		for _, n := range names {
			sk, err := registry.OpenKey(k, n, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			display, _, _ := sk.GetStringValue("DisplayName")
			icon, _, _ := sk.GetStringValue("DisplayIcon")
			install, _, _ := sk.GetStringValue("InstallLocation")
			_ = sk.Close()
			if display == "" || !IsAIApp(display, icon, install) {
				continue
			}
			exe := firstExisting(iconPath(icon), install)
			if exe == "" {
				continue
			}
			a := model.AppInfo{
				ID:       ID(exe),
				Name:     cleanName(display),
				Path:     exe,
				Target:   exe,
				WorkDir:  filepath.Dir(exe),
				IconHint: iconPath(icon),
				Source:   "registry",
				AddedAt:  time.Now().Unix(),
			}
			if !seen[a.ID] {
				out = append(out, a)
			}
		}
		_ = k.Close()
	}
	return out
}

func iconPath(s string) string {
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if i := strings.LastIndexByte(s, ','); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	return strings.Trim(s, `"`)
}

func firstExisting(candidates ...string) string {
	for _, c := range candidates {
		c = strings.TrimSpace(strings.Trim(c, `"`))
		if c == "" {
			continue
		}
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return ""
}
