// Package i18n owns every user-visible string. No UI text lives in Go code or
// in the frontend markup: the frontend always renders via t(key).
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
)

//go:embed locales/*.json
var localeFS embed.FS

const (
	ZhCN = "zh-CN"
	En   = "en"
)

var (
	mu     sync.RWMutex
	table  = map[string]map[string]string{}
	loaded bool
)

func load() error {
	mu.Lock()
	defer mu.Unlock()
	if loaded {
		return nil
	}
	entries, err := localeFS.ReadDir("locales")
	if err != nil {
		return fmt.Errorf("read locale directory: %w", err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := localeFS.ReadFile("locales/" + e.Name())
		if err != nil {
			return fmt.Errorf("read locale %s: %w", e.Name(), err)
		}
		var m map[string]string
		if err := json.Unmarshal(b, &m); err != nil {
			return fmt.Errorf("decode locale %s: %w", e.Name(), err)
		}
		table[strings.TrimSuffix(e.Name(), ".json")] = m
	}
	loaded = true
	return nil
}

// detectEnv is the POSIX-environment fallback used on non-Windows platforms
// (and as a secondary hint on Windows).
func detectEnv() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := strings.ToLower(os.Getenv(k))
		if strings.Contains(v, "zh") {
			return ZhCN
		}
		if strings.HasPrefix(v, "en") || v == "c" || v == "posix" {
			return En
		}
	}
	return En
}

// Resolve normalises a stored preference into a supported language.
func Resolve(lang string) string {
	if lang == "" {
		return Detect()
	}
	if lang == ZhCN || strings.HasPrefix(strings.ToLower(lang), "zh") {
		return ZhCN
	}
	return En
}

// Strings returns the whole dictionary for one language (frontend bootstrap).
func Strings(lang string) map[string]string {
	if err := load(); err != nil {
		return map[string]string{}
	}
	mu.RLock()
	defer mu.RUnlock()
	m, ok := table[Resolve(lang)]
	if !ok {
		m = table[En]
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// T translates a key, falling back to English and finally to the key itself.
// It is used to attach contextual, localised prefixes to Go errors.
func T(lang, key string) string {
	if err := load(); err != nil {
		return key
	}
	mu.RLock()
	defer mu.RUnlock()
	if m := table[Resolve(lang)]; m != nil {
		if v, ok := m[key]; ok {
			return v
		}
	}
	if m := table[En]; m != nil {
		if v, ok := m[key]; ok {
			return v
		}
	}
	return key
}

// Fmt translates and substitutes {name}-style placeholders.
func Fmt(lang, key string, kv ...string) string {
	s := T(lang, key)
	for i := 0; i+1 < len(kv); i += 2 {
		s = strings.ReplaceAll(s, "{"+kv[i]+"}", kv[i+1])
	}
	return s
}

// Supported lists the languages offered in the settings UI.
func Supported() []string { return []string{ZhCN, En} }
