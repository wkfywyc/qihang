//go:build windows

package icon

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows icon extraction goes through Win32 icon APIs directly (no
// System.Drawing / no cgo). We ask for a 256x256 icon first so high-DPI tiles
// stay crisp, then fall back through ExtractIconEx and SHGetFileInfo.

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")

	procPrivateExtractIcons = user32.NewProc("PrivateExtractIconsW")
	procExtractIconEx       = shell32.NewProc("ExtractIconExW")
	procDestroyIcon         = user32.NewProc("DestroyIcon")
	procGetIconInfo         = user32.NewProc("GetIconInfo")
	procGetDC               = user32.NewProc("GetDC")
	procReleaseDC           = user32.NewProc("ReleaseDC")
	procSHGetFileInfo       = shell32.NewProc("SHGetFileInfoW")
	procGetObject           = gdi32.NewProc("GetObjectW")
	procGetDIBits           = gdi32.NewProc("GetDIBits")
	procDeleteObject        = gdi32.NewProc("DeleteObject")
)

const (
	shgfiIcon      = 0x000000100
	shgfiLargeIcon = 0x000000000
	imageIcon      = 1
	biRGB          = 0
	dibRGBColors   = 0
	targetSize     = 256
)

type iconInfo struct {
	FIcon    uint32
	XHotspot uint32
	YHotspot uint32
	HbmMask  windows.Handle
	HbmColor windows.Handle
}

type bitmap struct {
	BmType       int32
	BmWidth      int32
	BmHeight     int32
	BmWidthBytes int32
	BmPlanes     uint16
	BmBitsPixel  uint16
	BmBits       uintptr
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type shFileInfo struct {
	HIcon         windows.Handle
	IIcon         int32
	DwAttributes  uint32
	SzDisplayName [260]uint16
	SzTypeName    [80]uint16
}

// extractOne is the platform-specific half of the shared worker pool.
func extractOne(j Job) ([]byte, error) {
	file, index := parseIconLocation(j.Hint)
	if file == "" {
		file, index = j.Path, 0
	}

	// 1) Ask the shell for a real 256x256 icon (handles multi-size .ico).
	if h, err := privateExtract(file, index, targetSize); err == nil && h != 0 {
		defer destroyIcon(h)
		if b, err := hiconToPNG(h); err == nil {
			return b, nil
		}
	}

	// 2) Classic large icon.
	if h, err := extractIconEx(file, index); err == nil && h != 0 {
		defer destroyIcon(h)
		if b, err := hiconToPNG(h); err == nil {
			return b, nil
		}
	}

	// 3) Shell fallback, also resolves .lnk to its target icon.
	if h, err := shGetFileInfo(j.Path); err == nil && h != 0 {
		defer destroyIcon(h)
		if b, err := hiconToPNG(h); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("no icon for %q", j.Path)
}

func parseIconLocation(s string) (string, int) {
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if s == "" {
		return "", -1
	}
	if i := strings.LastIndexByte(s, ','); i > 0 {
		var idx int
		if _, err := fmt.Sscanf(strings.TrimSpace(s[i+1:]), "%d", &idx); err == nil {
			return strings.TrimSpace(strings.Trim(s[:i], `"`)), idx
		}
	}
	if _, err := windows.UTF16PtrFromString(s); err == nil {
		return s, 0
	}
	return "", -1
}

func privateExtract(file string, index, size int) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return 0, fmt.Errorf("utf16 %q: %w", file, err)
	}
	var h windows.Handle
	var iconID uint32
	r, _, callErr := procPrivateExtractIcons.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(index),
		uintptr(size), uintptr(size),
		uintptr(unsafe.Pointer(&h)),
		uintptr(unsafe.Pointer(&iconID)),
		1, 0)
	if callErr != nil && callErr != syscall.Errno(0) {
		return 0, fmt.Errorf("PrivateExtractIconsW %q: %w", file, callErr)
	}
	if r == 0 || h == 0 {
		return 0, fmt.Errorf("PrivateExtractIconsW returned no icon for %q", file)
	}
	return h, nil
}

func extractIconEx(file string, index int) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return 0, fmt.Errorf("utf16 %q: %w", file, err)
	}
	var large, small windows.Handle
	r, _, callErr := procExtractIconEx.Call(
		uintptr(unsafe.Pointer(p)), uintptr(index),
		uintptr(unsafe.Pointer(&large)), uintptr(unsafe.Pointer(&small)), 1)
	if callErr != nil && callErr != syscall.Errno(0) {
		return 0, fmt.Errorf("ExtractIconExW %q: %w", file, callErr)
	}
	if r == 0 || large == 0 {
		return 0, fmt.Errorf("ExtractIconExW returned no icon for %q", file)
	}
	if small != 0 {
		destroyIcon(small)
	}
	return large, nil
}

func shGetFileInfo(path string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, fmt.Errorf("utf16 %q: %w", path, err)
	}
	var fi shFileInfo
	_, _, callErr := procSHGetFileInfo.Call(
		uintptr(unsafe.Pointer(p)), 0,
		uintptr(unsafe.Pointer(&fi)),
		unsafe.Sizeof(fi),
		shgfiIcon|shgfiLargeIcon)
	if callErr != nil && callErr != syscall.Errno(0) {
		return 0, fmt.Errorf("SHGetFileInfoW %q: %w", path, callErr)
	}
	if fi.HIcon == 0 {
		return 0, fmt.Errorf("SHGetFileInfoW returned no icon for %q", path)
	}
	return fi.HIcon, nil
}

func hiconToPNG(h windows.Handle) ([]byte, error) {
	var ii iconInfo
	r, _, callErr := procGetIconInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&ii)))
	if callErr != nil && callErr != syscall.Errno(0) {
		return nil, fmt.Errorf("GetIconInfo: %w", callErr)
	}
	// GetIconInfo allocates both bitmaps even when there is no colour plane;
	// release them before any early return to avoid leaking GDI handles.
	if ii.HbmMask != 0 {
		defer procDeleteObject.Call(uintptr(ii.HbmMask))
	}
	if ii.HbmColor != 0 {
		defer procDeleteObject.Call(uintptr(ii.HbmColor))
	}
	if r == 0 || ii.HbmColor == 0 {
		return nil, fmt.Errorf("GetIconInfo returned no colour bitmap")
	}

	var bm bitmap
	if r, _, callErr := procGetObject.Call(
		uintptr(ii.HbmColor), unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return nil, fmt.Errorf("GetObjectW: %w", callErr)
		}
		return nil, fmt.Errorf("GetObjectW returned no bitmap")
	}
	w, hh := int(bm.BmWidth), int(bm.BmHeight)
	if w <= 0 || hh <= 0 || w > 1024 || hh > 1024 {
		return nil, fmt.Errorf("implausible icon size %dx%d", w, hh)
	}

	buf := make([]byte, w*hh*4)
	hdr := bitmapInfoHeader{
		BiSize:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:    int32(w),
		BiHeight:   -int32(hh), // top-down
		BiPlanes:   1,
		BiBitCount: 32,
	}
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return nil, fmt.Errorf("GetDC returned NULL")
	}
	defer procReleaseDC.Call(0, hdc)

	r, _, callErr = procGetDIBits.Call(
		hdc, uintptr(ii.HbmColor), 0, uintptr(hh),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&hdr)), dibRGBColors)
	if callErr != nil && callErr != syscall.Errno(0) {
		return nil, fmt.Errorf("GetDIBits: %w", callErr)
	}
	if r == 0 {
		return nil, fmt.Errorf("GetDIBits copied no scanlines")
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, hh))
	alphaSeen := false
	for y := 0; y < hh; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			b, g, rr, a := buf[i], buf[i+1], buf[i+2], buf[i+3]
			if a != 0 {
				alphaSeen = true
			}
			img.SetNRGBA(x, y, color.NRGBA{R: rr, G: g, B: b, A: a})
		}
	}
	if !alphaSeen { // some 32bpp icons leave the alpha byte at zero
		for y := 0; y < hh; y++ {
			for x := 0; x < w; x++ {
				c := img.NRGBAAt(x, y)
				c.A = 255
				img.SetNRGBA(x, y, c)
			}
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, upscaleIfSmall(img)); err != nil {
		return nil, fmt.Errorf("encode PNG: %w", err)
	}
	return out.Bytes(), nil
}

// upscaleIfSmall uses nearest-neighbour (no blur) to reach 256px for small
// icons. Native 256px icons are returned untouched.
func upscaleIfSmall(src *image.NRGBA) image.Image {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w >= 128 && h >= 128 {
		return src
	}
	size := targetSize
	nw, nh := size, size*h/w
	if h > w {
		nh, nw = size, size*w/h
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	ox, oy := (size-nw)/2, (size-nh)/2
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < nh; y++ {
		sy := y * h / nh
		for x := 0; x < nw; x++ {
			sx := x * w / nw
			dst.SetNRGBA(x+ox, y+oy, src.NRGBAAt(sx, sy))
		}
	}
	return dst
}

func destroyIcon(h windows.Handle) {
	if h != 0 {
		procDestroyIcon.Call(uintptr(h))
	}
}
