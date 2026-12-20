// Package launch starts local applications, reveals files and opens external
// URLs. Process creation is platform specific; this file holds the shared
// timeout policy and the detached-process contract.
package launch

import (
	"context"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"qihang/internal/model"
	"qihang/internal/store"
)

const commandTimeout = 8 * time.Second

// RunWithTimeout runs a short-lived external command under a hard timeout.
// Used for xdg-open, explorer, SVG rasterisers — never for the GUI app itself.
func RunWithTimeout(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return out, fmt.Errorf("command %s timed out after %s: %w", name, commandTimeout, ctx.Err())
	}
	if err != nil {
		return out, fmt.Errorf("command %s %v: %w", name, args, err)
	}
	return out, nil
}

// StartDetached launches a GUI app without waiting for it to exit. It only
// fails when the executable cannot be found or started; the child keeps
// running after qihang exits.
func StartDetached(name string, args []string, dir string) error {
	if name == "" {
		return fmt.Errorf("empty executable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	path, err := exec.LookPath(name)
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("LookPath %s timed out: %w", name, ctx.Err())
	}
	if err != nil {
		return fmt.Errorf("LookPath %s: %w", name, err)
	}
	cmd := exec.Command(path, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	applyDetached(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", path, err)
	}
	go func() { _ = cmd.Wait() }() // reap the child, never block the UI
	return nil
}

// Open launches one discovered app.
func Open(a model.AppInfo) error {
	if err := start(a); err != nil {
		return fmt.Errorf("launch %s (%s): %w", a.Name, a.Path, err)
	}
	return nil
}

// Reveal shows the app file in the OS file manager.
func Reveal(path string) error { return reveal(path) }

// OpenExternal sends an http(s) URL to the system browser (the F4 escape
// hatch). Other schemes are refused on purpose: a console page must not be
// able to launch arbitrary registered protocol handlers (ms-msdt:, file:,
// custom URI schemes) through ShellExecute/xdg-open.
func OpenExternal(raw string) error {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("open external: only http(s) URLs are allowed: %q", raw)
	}
	if err := openExternal(u.String()); err != nil {
		return fmt.Errorf("open external %s: %w", raw, err)
	}
	return nil
}

// OpenDataDir opens the configuration directory.
func OpenDataDir() error { return openFolder(store.Root()) }
