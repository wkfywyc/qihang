//go:build linux

package autostart

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Linux uses the XDG autostart spec: ~/.config/autostart/qihang.desktop
// ($XDG_CONFIG_HOME is honoured by os.UserConfigDir). No systemd unit, no
// elevated writes, and the file is removed — not just hidden — on disable.
const desktopName = "qihang.desktop"

func desktopPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("user config dir: %w", err)
	}
	return filepath.Join(base, "autostart", desktopName), nil
}

// Enabled treats a missing file as "off" and a Hidden=true entry as "off".
func Enabled() bool {
	p, err := desktopPath()
	if err != nil {
		return false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	return !strings.Contains(string(b), "Hidden=true")
}

// Set writes an atomically replaced Desktop Entry or removes it. Exec is
// quoted so an install path containing spaces stays a single argument.
func Set(enabled bool) error {
	p, err := desktopPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	exe, err := Command()
	if err != nil {
		return err
	}
	content := "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Version=1.0\n" +
		"Name=qihang\n" +
		"Comment=Qihang AI tool workbench\n" +
		`Exec="` + exe + `"` + "\n" +
		"Terminal=false\n" +
		"Hidden=false\n" +
		"X-GNOME-Autostart-enabled=true\n"

	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, p)
}
