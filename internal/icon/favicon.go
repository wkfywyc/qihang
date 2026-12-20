package icon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"qihang/internal/model"
	"qihang/internal/store"
)

var (
	faviconHTTP = &http.Client{Timeout: 6 * time.Second}
	linkIconRE  = regexp.MustCompile(`(?is)<link[^>]+rel\s*=\s*["']?[^"'>]*icon[^>]+>`)
	hrefRE      = regexp.MustCompile(`(?is)href\s*=\s*["']([^"']+)["']`)
)

func faviconRel(id string) string {
	return store.FaviconDir + "/" + Key(id) + ".bin"
}

// ClearFaviconCache drops all cached favicons so RefreshFavicons can retry
// sites that failed or changed their icon. It never touches app icons.
func ClearFaviconCache() error {
	if err := store.ClearDir(store.FaviconDir); err != nil {
		return fmt.Errorf("clear favicon cache: %w", err)
	}
	return nil
}

func sniffMime(b []byte) string {
	switch {
	case len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(b) >= 4 && b[0] == 0 && b[1] == 0 && b[2] == 1 && b[3] == 0:
		return "image/x-icon"
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "image/jpeg"
	case len(b) >= 5 && strings.Contains(strings.ToLower(string(b[:min(len(b), 256)])), "<svg"):
		return "image/svg+xml"
	default:
		// Unknown bytes (HTML error pages, JSON, etc.) are not an image. The
		// caller rejects an empty MIME instead of caching junk as an icon.
		return ""
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// SniffMime exposes the shared detector for user-chosen local icon files.
func SniffMime(b []byte) string { return sniffMime(b) }

// Refresh discards one cached favicon and fetches it again. The "official site
// icon" button in the custom-icon dialog uses this so a stale or missing icon
// can always be retried without clearing the whole cache.
func Refresh(p model.Platform) (string, error) {
	if err := os.Remove(store.Path(faviconRel(p.ID))); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("clear cached favicon for %s: %w", p.ID, err)
	}
	u, err := Favicon(p)
	if err != nil {
		return "", fmt.Errorf("refresh favicon for %s: %w", p.ID, err)
	}
	return u, nil
}

// Favicon fetches a site's favicon at runtime and caches it locally.
// No official logo is ever stored in the repository. Any failure is returned;
// the caller then leaves IconData empty and the frontend draws a colour tile.
func Favicon(p model.Platform) (string, error) {
	if b := store.ReadBytes(faviconRel(p.ID)); len(b) > 0 {
		if mime := sniffMime(b); mime != "" {
			return AnyDataURL(mime, b), nil
		}
		// A junk entry cached by an older build: ignore it and refetch.
	}

	u, err := url.Parse(p.URL)
	if err != nil {
		return "", fmt.Errorf("parse platform URL %s: %w", p.ID, err)
	}
	// Resolve relative <link rel=icon href> values against the site root, not
	// against a deep console path such as /qianfan/overview.
	rootURL, err := url.Parse(u.Scheme + "://" + u.Host + "/")
	if err != nil {
		return "", fmt.Errorf("parse platform root %s: %w", p.ID, err)
	}
	root := u.Scheme + "://" + u.Host
	candidates := []string{root + "/favicon.ico", root + "/favicon.png"}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	// Try the homepage <link rel="icon"> first when it is cheap to fetch.
	if body, err := get(ctx, root); err == nil && len(body) < 2<<20 {
		for _, tag := range linkIconRE.FindAllString(string(body), 4) {
			if m := hrefRE.FindStringSubmatch(tag); len(m) == 2 {
				if href, err := url.Parse(m[1]); err == nil {
					abs := rootURL.ResolveReference(href)
					if abs.Scheme == "https" || abs.Scheme == "http" {
						candidates = append([]string{abs.String()}, candidates...)
					}
				}
			}
		}
	}

	for _, c := range candidates {
		b, err := get(ctx, c)
		if err != nil || len(b) == 0 || len(b) > 1<<20 {
			continue
		}
		mime := sniffMime(b)
		if mime == "image/svg+xml" || mime == "image/png" || mime == "image/x-icon" || mime == "image/jpeg" {
			if err := store.WriteBytes(faviconRel(p.ID), b); err != nil {
				return "", fmt.Errorf("cache favicon %s: %w", p.ID, err)
			}
			return AnyDataURL(mime, b), nil
		}
	}
	return "", fmt.Errorf("no favicon found for %s", p.ID)
}

func get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "qihang/1.0 (personal self-use workbench)")
	resp, err := faviconHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GET %s: status %d", u, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}
