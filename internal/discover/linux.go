//go:build linux

package discover

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"qihang/internal/model"
)

// Linux discovery follows the freedesktop Desktop Entry spec. The three
// levels are system applications, user applications and Flatpak/Snap export
// directories. No full-disk scan is performed.

func scan() ([]model.AppInfo, error) {
	seen := map[string]bool{}
	var out []model.AppInfo
	for _, root := range desktopRoots() {
		_ = filepath.WalkDir(root.Dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if depth(root.Dir, path) > 2 {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.EqualFold(filepath.Ext(path), ".desktop") {
				return nil
			}
			a, err := appFromDesktop(path, root.Source, true)
			if err != nil {
				// Non-AI / hidden / malformed entries are normal; skip this file.
				return nil
			}
			if !seen[a.ID] {
				seen[a.ID] = true
				out = append(out, a)
			}
			return nil
		})
	}
	return out, nil
}

type rootSpec struct {
	Dir    string
	Source string
}

func desktopRoots() []rootSpec {
	home, _ := os.UserHomeDir()
	xdgData := os.Getenv("XDG_DATA_HOME")
	if xdgData == "" {
		xdgData = filepath.Join(home, ".local", "share")
	}
	roots := []rootSpec{
		{"/usr/share/applications", "applications"},
		{"/usr/local/share/applications", "applications"},
		{filepath.Join(xdgData, "applications"), "applications"},
		{"/var/lib/flatpak/exports/share/applications", "flatpak"},
		{filepath.Join(xdgData, "flatpak", "exports", "share", "applications"), "flatpak"},
		{"/var/lib/snapd/desktop/applications", "snap"},
	}
	if v := os.Getenv("XDG_DATA_DIRS"); v != "" {
		for _, d := range strings.Split(v, ":") {
			if d != "" {
				roots = append(roots, rootSpec{Dir: filepath.Join(d, "applications"), Source: "applications"})
			}
		}
	}
	return roots
}

func depth(root, p string) int {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == "." {
		return 0
	}
	return len(strings.Split(rel, string(os.PathSeparator)))
}

type desktopEntry struct {
	Name, GenericName, Comment, Exec, Icon, TryExec string
	NoDisplay, Hidden                               bool
}

// readDesktop parses the [Desktop Entry] group only and honours Name[zh_CN].
func readDesktop(path string, lang string) (desktopEntry, error) {
	lang = strings.ToLower(strings.TrimSpace(lang))
	switch {
	case strings.HasPrefix(lang, "zh"):
		lang = "zh"
	case len(lang) >= 2:
		lang = lang[:2]
	default:
		lang = ""
	}
	f, err := os.Open(path)
	if err != nil {
		return desktopEntry{}, fmt.Errorf("open desktop file: %w", err)
	}
	defer f.Close()

	var e desktopEntry
	var baseName, bestLocalised string
	bestScore := 0
	inGroup := false
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 512*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inGroup = line == "[Desktop Entry]"
			continue
		}
		if !inGroup {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		localised := ""
		if i := strings.IndexByte(k, '['); i > 0 {
			// Malformed keys such as "Name[" or "Name[zh_CN" must be skipped,
			// not sliced into a panic that kills the whole background scan.
			if k[len(k)-1] != ']' || i+1 >= len(k)-1 {
				continue
			}
			localised = strings.ToLower(k[i+1 : len(k)-1])
			k = k[:i]
		}
		switch k {
		case "Name":
			if localised == "" {
				baseName = v
			} else if lang != "" {
				// Keep the best match instead of letting file line order decide.
				score := 0
				if localised == lang {
					score = 2
				} else if strings.HasPrefix(localised, lang+"_") {
					score = 3
				}
				if score > bestScore {
					bestScore = score
					bestLocalised = v
				}
			}
		case "GenericName":
			e.GenericName = v
		case "Comment":
			e.Comment = v
		case "Exec":
			e.Exec = v
		case "Icon":
			e.Icon = v
		case "TryExec":
			e.TryExec = v
		case "NoDisplay":
			e.NoDisplay = strings.EqualFold(v, "true")
		case "Hidden":
			e.Hidden = strings.EqualFold(v, "true")
		}
	}
	if err := sc.Err(); err != nil {
		return desktopEntry{}, fmt.Errorf("scan desktop file: %w", err)
	}
	e.Name = baseName
	if bestLocalised != "" {
		e.Name = bestLocalised
	}
	if e.Name == "" || e.Exec == "" {
		return desktopEntry{}, fmt.Errorf("desktop file missing Name or Exec")
	}
	return e, nil
}

// stripFieldCodes removes %U %F %u %f and every other freedesktop field code,
// while keeping a literal %% as a single percent sign.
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
			i++ // drop the field code
			continue
		}
		b.WriteByte('%')
	}
	return b.String()
}

// splitExec tokenises an Exec line, preserving quoted arguments.
func splitExec(s string) []string {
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

// execFields splits Exec into the executable and its arguments. Wrapper
// commands (env / flatpak run / snap run) are kept verbatim: they ARE what
// has to be executed, and launch_linux.go re-reads Exec anyway.
func execFields(execLine string) (string, string) {
	parts := splitExec(strings.TrimSpace(stripFieldCodes(execLine)))
	if len(parts) == 0 {
		return "", ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}

func appFromDesktop(path, source string, requireRule bool) (model.AppInfo, error) {
	e, err := readDesktop(path, os.Getenv("LANG"))
	if err != nil {
		return model.AppInfo{}, err
	}
	if e.NoDisplay || e.Hidden {
		return model.AppInfo{}, fmt.Errorf("desktop entry is NoDisplay/Hidden")
	}
	bin, args := execFields(e.Exec)
	if bin == "" {
		return model.AppInfo{}, fmt.Errorf("desktop entry has no executable")
	}
	if requireRule && !IsAIApp(e.Name, e.GenericName, e.Comment, bin, filepath.Base(path)) {
		return model.AppInfo{}, fmt.Errorf("not an AI app: %s", e.Name)
	}
	return model.AppInfo{
		ID:       ID(path),
		Name:     e.Name,
		Path:     path,
		Target:   bin,
		Args:     args,
		WorkDir:  filepath.Dir(path),
		IconHint: e.Icon,
		Source:   source,
		AddedAt:  time.Now().Unix(),
	}, nil
}

// parseOne is used for dropped .desktop files: the rule library is bypassed
// because a manual drop is always an explicit user decision.
func parseOne(path string) (model.AppInfo, error) {
	if !strings.EqualFold(filepath.Ext(path), ".desktop") {
		return model.AppInfo{}, fmt.Errorf("expected a .desktop file")
	}
	if _, err := os.Stat(path); err != nil {
		return model.AppInfo{}, fmt.Errorf("stat dropped file: %w", err)
	}
	return appFromDesktop(path, "drop", false)
}
