// Package hotkey owns the OS-level global hotkey that shows/hides the
// workbench. Registration is platform specific (hotkey_windows.go /
// hotkey_linux.go, isolated by build tags); this file holds the shared combo
// grammar so a stored config value can never contain an arbitrary string.
package hotkey

import (
	"fmt"
	"sort"
	"strings"
)

const (
	DefaultCombo = "alt+space"
	Disabled     = "none"
)

var knownMods = map[string]bool{
	"alt": true, "ctrl": true, "shift": true, "win": true,
}

var knownKeys = map[string]bool{
	"a": true, "b": true, "c": true, "d": true, "e": true, "f": true,
	"g": true, "h": true, "i": true, "j": true, "k": true, "l": true,
	"m": true, "n": true, "o": true, "p": true, "q": true, "r": true,
	"s": true, "t": true, "u": true, "v": true, "w": true, "x": true,
	"y": true, "z": true,
	"0": true, "1": true, "2": true, "3": true, "4": true,
	"5": true, "6": true, "7": true, "8": true, "9": true,
	"space": true, "enter": true, "tab": true, "esc": true,
	"up": true, "down": true, "left": true, "right": true,
	"home": true, "end": true, "insert": true, "delete": true,
	"f1": true, "f2": true, "f3": true, "f4": true,
	"f5": true, "f6": true, "f7": true, "f8": true,
	"f9": true, "f10": true, "f11": true, "f12": true,
}

// Combo is a parsed hotkey: one or more modifiers plus exactly one main key.
// A bare key is refused on purpose — registering one globally would swallow
// ordinary typing in every other application.
type Combo struct {
	Mods []string
	Key  string
}

func (c Combo) String() string {
	return strings.Join(append(append([]string{}, c.Mods...), c.Key), "+")
}

// ParseCombo accepts "alt+space", "ctrl+shift+k" etc., case-insensitively.
// Modifier order is normalised so config.json stays canonical regardless of
// how the value was written.
func ParseCombo(s string) (Combo, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return Combo{}, fmt.Errorf("empty combo")
	}
	parts := strings.Split(s, "+")
	if len(parts) < 2 {
		return Combo{}, fmt.Errorf("a global hotkey needs at least one modifier")
	}
	seen := map[string]bool{}
	var c Combo
	for _, p := range parts[:len(parts)-1] {
		p = strings.TrimSpace(p)
		if !knownMods[p] {
			return Combo{}, fmt.Errorf("unknown modifier %q", p)
		}
		if seen[p] {
			return Combo{}, fmt.Errorf("duplicate modifier %q", p)
		}
		seen[p] = true
		c.Mods = append(c.Mods, p)
	}
	key := strings.TrimSpace(parts[len(parts)-1])
	if !knownKeys[key] {
		return Combo{}, fmt.Errorf("unknown key %q", key)
	}
	c.Key = key
	// Canonical order: ctrl, alt, shift, win (matches the drawer's labels).
	order := map[string]int{"ctrl": 0, "alt": 1, "shift": 2, "win": 3}
	sort.SliceStable(c.Mods, func(i, j int) bool { return order[c.Mods[i]] < order[c.Mods[j]] })
	return c, nil
}

// Normalize validates a stored value and returns either Disabled or a
// canonical combo string. Unknown/empty values fall back to the default, so a
// hand-edited config.json can never disable the hotkey by accident.
func Normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == Disabled {
		return Disabled
	}
	c, err := ParseCombo(s)
	if err != nil {
		return DefaultCombo
	}
	return c.String()
}

// Allowed lists the combos offered by the settings drawer. Anything outside
// this list is rejected before registration, so no stored value can turn into
// an unexpected global grab.
func Allowed() []string {
	return []string{Disabled, "alt+space", "alt+q", "ctrl+alt+q", "ctrl+shift+k"}
}

func IsAllowed(s string) bool {
	for _, v := range Allowed() {
		if v == s {
			return true
		}
	}
	return false
}
