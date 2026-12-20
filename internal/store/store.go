// Package store provides atomic JSON persistence plus a self-healing loader.
// Nothing here is platform specific; AppDataDir follows os.UserConfigDir on
// both Windows (%AppData%) and Linux ($XDG_CONFIG_HOME or ~/.config).
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	mu      sync.Mutex
	rootDir string
)

// Root returns (and lazily creates) the application data directory.
func Root() string {
	mu.Lock()
	defer mu.Unlock()
	if rootDir != "" {
		return rootDir
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	rootDir = filepath.Join(base, "qihang")
	_ = os.MkdirAll(filepath.Join(rootDir, "icons", "apps"), 0o755)
	_ = os.MkdirAll(filepath.Join(rootDir, "icons", "favicon"), 0o755)
	_ = os.MkdirAll(filepath.Join(rootDir, "webview"), 0o755)
	return rootDir
}

// Path joins a file name onto the app data directory.
func Path(name string) string { return filepath.Join(Root(), name) }

const (
	ConfigFile    = "config.json"
	PlatformsFile = "platforms.json"
	CacheFile     = "scan_cache.json"
	FaviconDir    = "icons/favicon"
	AppIconDir    = "icons/apps"
	WebViewDir    = "webview"
)

// WriteJSON writes via a temp file + fsync + rename so a crash mid-write can
// never leave a truncated JSON. Concurrent callers are serialised by mu.
func WriteJSON(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", name, err)
	}
	b = append(b, '\n')

	// Resolve the path BEFORE locking: Path -> Root also takes mu, and Go's
	// sync.Mutex is not reentrant. Doing it inside the critical section would
	// deadlock the very first config write at startup.
	dst := Path(name)
	mu.Lock()
	defer mu.Unlock()

	tmp := dst + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open temp %s: %w", name, err)
	}
	if _, err = f.Write(b); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("write temp %s: %w", name, err)
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("sync temp %s: %w", name, err)
	}
	if err = f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("close temp %s: %w", name, err)
	}
	if err = os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename %s: %w", name, err)
	}
	return nil
}

// ReadJSON loads a JSON file. The bool result is true only when the file is
// missing or contains invalid JSON, i.e. when writing back the caller's
// default value is safe. A read/I/O error (permissions, transient disk error)
// returns (false, err): the caller must not overwrite a file it could not read.
// It never overwrites a valid file, so manual edits are never lost on startup.
func ReadJSON(name string, v any) (bool, error) {
	p := Path(name)
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", name, err)
	}
	// Windows Notepad (and some editors) still save "UTF-8 with BOM". Go's
	// JSON decoder rejects the BOM and the self-healing loader would silently
	// replace a perfectly valid hand-edited config with defaults. Strip it.
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	if err := json.Unmarshal(b, v); err != nil {
		return true, fmt.Errorf("decode %s: %w", name, err)
	}
	return false, nil
}

// EnsureFile writes the embedded default bytes only when the file is absent.
// Used for platforms.json self-healing after a manual deletion.
func EnsureFile(name string, defaults []byte) error {
	p := Path(name)
	if _, err := os.Stat(p); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat %s: %w", name, err)
	}
	mu.Lock()
	defer mu.Unlock()
	// Root() would try to take mu again; p was already resolved above.
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", name, err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, defaults, 0o600); err != nil {
		return fmt.Errorf("write temp %s: %w", name, err)
	}
	if err := os.Rename(tmp, p); err != nil {
		return fmt.Errorf("rename %s: %w", name, err)
	}
	return nil
}

// WriteBytes stores raw bytes (favicon / icon cache) atomically.
func WriteBytes(rel string, b []byte) error {
	// Resolve Root() before locking (Root takes mu itself).
	dst := filepath.Join(Root(), filepath.FromSlash(rel))
	mu.Lock()
	defer mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", rel, err)
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("write temp %s: %w", rel, err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		return fmt.Errorf("rename %s: %w", rel, err)
	}
	return nil
}

// ReadBytes returns nil when the cache entry does not exist.
func ReadBytes(rel string) []byte {
	b, err := os.ReadFile(filepath.Join(Root(), filepath.FromSlash(rel)))
	if err != nil {
		return nil
	}
	return b
}

// ClearDir removes a cache directory and recreates it empty. It refuses to
// touch anything outside the application data root, and deliberately does NOT
// cover the webview user-data directory (deleting that while a window is open
// would corrupt the browser process — it is handled by the data folder link).
func ClearDir(rel string) error {
	target := filepath.Clean(filepath.Join(Root(), filepath.FromSlash(rel)))
	root := filepath.Clean(Root())
	if target == root || !strings.HasPrefix(target, root+string(os.PathSeparator)) {
		return fmt.Errorf("refusing to clear %q outside the app data root", rel)
	}
	mu.Lock()
	defer mu.Unlock()
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("clear %s: %w", rel, err)
	}
	return os.MkdirAll(target, 0o755)
}
