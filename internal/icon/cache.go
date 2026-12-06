// Package icon normalises every icon into a PNG data URL so that WebView2 and
// WebKitGTK render identically without any asset-server route. Extraction is
// platform specific (icon_windows.go / icon_linux.go); caching, the worker
// pool and favicon fetching are shared.
package icon

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"qihang/internal/store"
)

// Job is one icon extraction task. Hint is IconLocation on Windows and the
// freedesktop Icon value on Linux.
type Job struct {
	ID   string
	Path string
	Hint string
	Name string
}

// Result is one completed job. DataURL is empty when extraction failed, in
// which case the frontend renders the brand-colour initial placeholder.
type Result struct {
	ID      string
	DataURL string
	Err     error
}

const MaxWorkers = 8

// ExtractAll runs extractOne with a fixed worker pool of 8. First paint never
// waits for icons: callers render cached names immediately and merge results
// through an event when this returns.
func ExtractAll(jobs []Job) []Result {
	out := make([]Result, len(jobs))
	if len(jobs) == 0 {
		return out
	}
	workers := MaxWorkers
	if len(jobs) < workers {
		workers = len(jobs)
	}
	ch := make(chan int, len(jobs))
	for i := range jobs {
		ch <- i
	}
	close(ch)

	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for i := range ch {
				if cached := Cached(jobs[i].ID); cached != "" {
					out[i] = Result{ID: jobs[i].ID, DataURL: cached}
					continue
				}
				b, err := extractOne(jobs[i])
				if err != nil || len(b) == 0 {
					out[i] = Result{ID: jobs[i].ID, Err: err}
					continue
				}
				if err := SaveCached(jobs[i].ID, b); err != nil {
					out[i] = Result{ID: jobs[i].ID, Err: fmt.Errorf("cache icon %s: %w", jobs[i].ID, err)}
					continue
				}
				out[i] = Result{ID: jobs[i].ID, DataURL: PNGDataURL(b)}
			}
		}()
	}
	wg.Wait()
	return out
}

// ExtractFresh bypasses and then refreshes the cache. The custom-icon dialog
// uses it when the user asks to re-read the icon straight from the app file.
func ExtractFresh(job Job) Result {
	b, err := extractOne(job)
	if err != nil || len(b) == 0 {
		if err == nil {
			err = fmt.Errorf("no icon bytes for %s", job.ID)
		}
		return Result{ID: job.ID, Err: fmt.Errorf("extract %s: %w", job.ID, err)}
	}
	if err := SaveCached(job.ID, b); err != nil {
		return Result{ID: job.ID, Err: fmt.Errorf("cache icon %s: %w", job.ID, err)}
	}
	return Result{ID: job.ID, DataURL: PNGDataURL(b)}
}

// PNGDataURL wraps raw PNG bytes for an <img src>.
func PNGDataURL(b []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
}

// AnyDataURL wraps raw bytes with an explicit mime type (favicon.ico etc.).
func AnyDataURL(mime string, b []byte) string {
	if mime == "" {
		mime = "image/png"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)
}

func cacheRel(id string) string {
	return store.AppIconDir + "/" + Key(id) + ".bin"
}

// Cached returns a previously stored PNG data URL, or "".
func Cached(id string) string {
	b := store.ReadBytes(cacheRel(id))
	if len(b) == 0 {
		return ""
	}
	return PNGDataURL(b)
}

// SaveCached stores raw PNG bytes under a stable hash of the app id.
func SaveCached(id string, b []byte) error {
	return store.WriteBytes(cacheRel(id), b)
}

// Key is a short, path-safe digest used for cache file names.
func Key(s string) string {
	h := sha1.Sum([]byte(strings.ToLower(s)))
	return hex.EncodeToString(h[:])[:16]
}

// Initial returns the label used by the frontend placeholder.
func Initial(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "?"
	}
	r := []rune(name)
	if r[0] > 0x2E80 { // CJK: use one character
		return string(r[0])
	}
	parts := strings.FieldsFunc(name, func(r rune) bool {
		return r == ' ' || r == '-' || r == '_' || r == '.'
	})
	if len(parts) >= 2 {
		return strings.ToUpper(string([]rune(parts[0])[0]) + string([]rune(parts[1])[0]))
	}
	if len(r) >= 2 {
		return strings.ToUpper(string(r[:2]))
	}
	return strings.ToUpper(string(r[0]))
}

// IsValidHexColor guards user-supplied colours from breaking CSS.
func IsValidHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}
