//go:build windows

package autostart

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// TestSetEnabledRoundTrip exercises the real HKCU Run key and restores the
// previous state exactly, so it is safe to run on a developer machine that
// already has qihang registered.
func TestSetEnabledRoundTrip(t *testing.T) {
	var had bool
	var prev string
	if k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE); err == nil {
		if v, _, e := k.GetStringValue(valueName); e == nil {
			had, prev = true, v
		}
		k.Close()
	}
	defer func() {
		if had {
			if k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE); err == nil {
				_ = k.SetStringValue(valueName, prev)
				k.Close()
			}
		} else {
			_ = Set(false)
		}
	}()

	if err := Set(true); err != nil {
		// Sandboxed CI / locked-down sessions may deny HKCU writes. That is an
		// environment restriction, not a product failure: skip instead of
		// reporting a red suite that cannot exercise the registry at all.
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			t.Skipf("HKCU Run key is not writable in this environment: %v", err)
		}
		t.Fatalf("Set(true): %v", err)
	}
	if !Enabled() {
		t.Fatalf("Enabled() = false right after Set(true)")
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("open Run key: %v", err)
	}
	v, _, err := k.GetStringValue(valueName)
	k.Close()
	if err != nil {
		t.Fatalf("read Run value: %v", err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if want := `"` + exe + `"`; v != want {
		t.Fatalf("Run value = %q, want quoted executable %q", v, want)
	}

	if err := Set(false); err != nil {
		t.Fatalf("Set(false): %v", err)
	}
	if Enabled() {
		t.Fatalf("Enabled() = true right after Set(false)")
	}
	// Idempotent: disabling twice is not an error.
	if err := Set(false); err != nil {
		t.Fatalf("second Set(false): %v", err)
	}
}
