// Package platforms loads, validates and hot-reloads the 32 built-in
// developer-console entries. The source of truth at runtime is
// <AppDataDir>/platforms.json; the embedded copy is only used to heal a
// deleted or corrupt file.
package platforms

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"qihang/internal/i18n"
	"qihang/internal/model"
	"qihang/internal/store"
)

var (
	mu           sync.Mutex
	defaultBytes []byte
	lastMod      time.Time
	cache        []model.Platform
)

// SetDefaults is called once from main.go with the embedded platforms.json.
func SetDefaults(b []byte) {
	mu.Lock()
	defaultBytes = append([]byte(nil), b...)
	mu.Unlock()
}

// Ensure writes the default file when it is missing. A corrupt file is left in
// place but reported, so user edits are never silently overwritten.
func Ensure() error {
	if len(defaultBytes) == 0 {
		return fmt.Errorf("embedded platform defaults are empty")
	}
	return store.EnsureFile(store.PlatformsFile, defaultBytes)
}

func parse(b []byte) ([]model.Platform, error) {
	var f model.PlatformFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("decode platforms.json: %w", err)
	}
	if len(f.Platforms) == 0 {
		return nil, fmt.Errorf("platforms.json contains no entries")
	}
	seen := map[string]bool{}
	out := make([]model.Platform, 0, len(f.Platforms))
	for _, p := range f.Platforms {
		if strings.TrimSpace(p.ID) == "" || seen[p.ID] {
			return nil, fmt.Errorf("duplicate or empty platform id: %q", p.ID)
		}
		seen[p.ID] = true
		if u, err := url.Parse(p.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return nil, fmt.Errorf("platform %q has an invalid URL %q", p.ID, p.URL)
		}
		if !strings.HasPrefix(p.Color, "#") || len(p.Color) != 7 {
			p.Color = "#4C8DFF"
		}
		switch p.Category {
		case "overseas", "china", "creative":
		default:
			p.Category = "overseas"
		}
		out = append(out, p)
	}
	return out, nil
}

// load reads the user file, falling back to embedded defaults on any error.
func load() ([]model.Platform, error) {
	b, err := os.ReadFile(store.Path(store.PlatformsFile))
	if err != nil {
		if len(defaultBytes) == 0 {
			return nil, fmt.Errorf("read platforms.json: %w", err)
		}
		return parse(defaultBytes)
	}
	ps, err := parse(b)
	if err != nil {
		return nil, err
	}
	return ps, nil
}

// Reset restores the on-disk file to the embedded defaults.
func Reset() error {
	if len(defaultBytes) == 0 {
		return fmt.Errorf("embedded platform defaults are empty")
	}
	if err := store.WriteBytes(store.PlatformsFile, defaultBytes); err != nil {
		return err
	}
	Reload()
	return nil
}

// Reload drops the mtime-based cache so the next List re-reads from disk.
func Reload() {
	mu.Lock()
	lastMod = time.Time{}
	cache = nil
	mu.Unlock()
}

// List returns the merged, localised platform list. Language switching and
// platforms.json edits take effect on the next call, with no restart.
func List(lang string, cfg *model.Config) ([]model.Platform, error) {
	mu.Lock()
	defer mu.Unlock()

	st, statErr := os.Stat(store.Path(store.PlatformsFile))
	mod := time.Now()
	if statErr == nil {
		mod = st.ModTime()
	}
	if cache == nil || !mod.Equal(lastMod) {
		ps, err := load()
		if err == nil {
			cache, lastMod = ps, mod
		} else if cache == nil {
			return nil, err
		} else {
			lastMod = mod // keep the last good result, retry on next change
		}
	}

	hidden := map[string]bool{}
	for _, id := range cfg.Hidden {
		hidden[id] = true
	}

	// Derived, runtime-only state derived from each platform's own public
	// notices. platforms.json keeps exactly five columns; these keys only add
	// an i18n badge in the UI so a sunset or mirror site is never a surprise.
	status := map[string]string{
		"lingyiwanwu":     "platform.status.sunset",
		"stepfun":         "platform.status.overseas",
		"zhipu-bigmodel":  "platform.status.portal",
		"tencent-hunyuan": "platform.status.portal",
	}

	out := make([]model.Platform, 0, len(cache)+len(cfg.CustomPlatforms))
	seen := map[string]bool{}
	for _, p := range append(append([]model.Platform{}, cache...), cfg.CustomPlatforms...) {
		if hidden[p.ID] || p.ID == "" || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		if k, ok := status[p.ID]; ok {
			p.StatusKey = k
		}
		if strings.HasPrefix(p.ID, "custom:") {
			p.Name = p.NameKey // user supplied literal, not an i18n key
		} else {
			p.Name = i18n.T(lang, p.NameKey)
			if p.Name == p.NameKey { // key missing in dictionary -> show id instead
				p.Name = p.ID
			}
		}
		if n, ok := cfg.Renames[p.ID]; ok && strings.TrimSpace(n) != "" {
			p.Name = n
		}
		if u, ok := cfg.PlatformURLs[p.ID]; ok && strings.TrimSpace(u) != "" {
			if u2, err := url.Parse(u); err == nil && (u2.Scheme == "https" || u2.Scheme == "http") && u2.Host != "" {
				p.URL = u
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// Categories returns category ids in a stable display order.
func Categories() []string {
	return []string{"china", "overseas", "creative"}
}

// NormalizeURL validates and normalises a user-supplied URL.
func NormalizeURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty URL")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("invalid URL %q", s)
	}
	return u.String(), nil
}

// ValidateFile is a helper for CONTRIBUTING PR checks: it validates a raw file.
func ValidateFile(b []byte) error {
	ps, err := parse(b)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.ID)
	}
	sort.Strings(ids)
	return nil
}
