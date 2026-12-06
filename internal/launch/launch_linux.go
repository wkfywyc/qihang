//go:build linux

package launch

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"qihang/internal/model"
)

func start(a model.AppInfo) error {
	if !strings.EqualFold(filepath.Ext(a.Path), ".desktop") {
		return StartDetached(a.Path, splitArgs(a.Args), a.WorkDir)
	}
	bin, args, err := desktopExec(a.Path)
	if err != nil {
		return err
	}
	return StartDetached(bin, args, a.WorkDir)
}

// desktopExec re-reads Exec so Flatpak/Snap wrappers (e.g. "flatpak run ...")
// are executed verbatim instead of being mistaken for the app binary.
func desktopExec(path string) (string, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", nil, fmt.Errorf("open desktop file: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 512*1024)
	inGroup := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			inGroup = line == "[Desktop Entry]"
			continue
		}
		if !inGroup || !strings.HasPrefix(line, "Exec=") {
			continue
		}
		parts := splitArgs(stripFieldCodes(strings.TrimPrefix(line, "Exec=")))
		if len(parts) == 0 {
			break
		}
		return parts[0], parts[1:], nil
	}
	if err := sc.Err(); err != nil {
		return "", nil, fmt.Errorf("scan desktop file: %w", err)
	}
	return "", nil, fmt.Errorf("desktop file has no Exec line")
}

func stripFieldCodes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			b.WriteByte('%')
			break
		}
		n := s[i+1]
		if n == '%' {
			b.WriteByte('%')
			i++
			continue
		}
		if (n >= 'a' && n <= 'z') || (n >= 'A' && n <= 'Z') {
			i++
			continue
		}
		b.WriteByte('%')
	}
	return b.String()
}

func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	quote := byte(0)
	escaped := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case ' ', '\t':
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	flush()
	return out
}

func reveal(path string) error {
	_, err := RunWithTimeout("xdg-open", filepath.Dir(filepath.Clean(path)))
	return err
}

func openExternal(u string) error {
	_, err := RunWithTimeout("xdg-open", u)
	return err
}

func openFolder(dir string) error {
	_, err := RunWithTimeout("xdg-open", filepath.Clean(dir))
	return err
}

func applyDetached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
