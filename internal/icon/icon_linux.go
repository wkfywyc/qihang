//go:build linux

package icon

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	_ "image/gif"
	_ "image/jpeg"
)

// Linux icon lookup follows the freedesktop icon theme spec: an Icon value is
// either an absolute path or a theme name resolved under hicolor / pixmaps /
// Flatpak & Snap export trees. SVG is rasterised with an external converter
// that is always run under a timeout; failures fall back to the frontend tile.

const rasterTimeout = 6 * time.Second

func extractOne(j Job) ([]byte, error) {
	candidates := iconCandidates(j.Hint)
	if len(candidates) == 0 {
		candidates = iconCandidates(j.Name)
	}
	for _, p := range candidates {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		ext := strings.ToLower(filepath.Ext(p))
		switch ext {
		case ".svg", ".svgz":
			return rasterise(p)
		case ".png":
			return b, nil
		default:
			img, _, err := image.Decode(bytes.NewReader(b))
			if err != nil {
				continue
			}
			var out bytes.Buffer
			if err := png.Encode(&out, img); err != nil {
				continue
			}
			return out.Bytes(), nil
		}
	}
	return nil, fmt.Errorf("no freedesktop icon for %q", j.Hint)
}

func iconCandidates(name string) []string {
	name = strings.TrimSpace(strings.Trim(name, `"`))
	if name == "" {
		return nil
	}
	if filepath.IsAbs(name) {
		return []string{name, name + ".png", name + ".svg"}
	}

	home, _ := os.UserHomeDir()
	xdgData := os.Getenv("XDG_DATA_HOME")
	if xdgData == "" {
		xdgData = filepath.Join(home, ".local", "share")
	}
	roots := []string{
		filepath.Join(xdgData, "icons"),
		filepath.Join(home, ".icons"),
		"/usr/share/icons",
		"/usr/local/share/icons",
		"/usr/share/pixmaps",
		"/var/lib/flatpak/exports/share/icons",
		filepath.Join(xdgData, "flatpak", "exports", "share", "icons"),
		"/var/lib/snapd/desktop/icons",
	}
	if v := os.Getenv("XDG_DATA_DIRS"); v != "" {
		for _, d := range strings.Split(v, ":") {
			roots = append(roots, filepath.Join(d, "icons"), filepath.Join(d, "pixmaps"))
		}
	}
	sizes := []string{"256x256", "128x128", "96x96", "64x64", "48x48", "scalable", "symbolic"}
	subs := []string{"apps", "devices", "places", "status", ""}

	var out []string
	add := func(p string) {
		for _, e := range []string{".png", ".svg", ".svgz", ""} {
			out = append(out, p+e)
		}
	}
	add(name)
	for _, root := range roots {
		for _, size := range sizes {
			for _, sub := range subs {
				add(filepath.Join(root, "hicolor", size, sub, name))
			}
		}
		add(filepath.Join(root, "hicolor", "scalable", "apps", name))
		add(filepath.Join(root, name))
		for _, sub := range subs {
			add(filepath.Join(root, sub, name))
		}
	}
	return out
}

// rasterise converts SVG to a 256px PNG with a hard timeout on any converter.
func rasterise(src string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), rasterTimeout)
	defer cancel()

	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("qihang-icon-%d.png", time.Now().UnixNano()))
	defer os.Remove(tmp)

	commands := [][]string{
		{"rsvg-convert", "-w", "256", "-h", "256", "-o", tmp, src},
		{"convert", "-background", "none", "-resize", "256x256", src, tmp},
	}
	for _, argv := range commands {
		if _, err := exec.LookPath(argv[0]); err != nil {
			continue
		}
		cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
		if out, err := cmd.CombinedOutput(); err == nil {
			b, readErr := os.ReadFile(tmp)
			if readErr == nil && len(b) > 0 {
				return b, nil
			}
		} else if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("rasterise %s: %w", src, ctx.Err())
		} else {
			_ = out // keep the error path explicit for debugging
		}
	}
	return nil, fmt.Errorf("no SVG rasteriser available for %s (install librsvg2-bin)", src)
}
