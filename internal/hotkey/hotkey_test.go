package hotkey

import "testing"

func TestParseComboCanonicalAndValidation(t *testing.T) {
	c, err := ParseCombo("  SHIFT + CTRL + K ")
	if err != nil {
		t.Fatalf("ParseCombo: %v", err)
	}
	if got := c.String(); got != "ctrl+shift+k" {
		t.Errorf("canonical combo = %q, want ctrl+shift+k", got)
	}
	if !IsAllowed(c.String()) {
		t.Errorf("Allowed() does not include %q", c.String())
	}
	for _, bad := range []string{"", "k", "ctrl+", "ctrl+ctrl+k", "hyper+k", "ctrl+unknown", "ctrl+shift+ctrl+k"} {
		if _, err := ParseCombo(bad); err == nil {
			t.Errorf("ParseCombo(%q) = nil error, want validation error", bad)
		}
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"":                 DefaultCombo,
		"none":             Disabled,
		"NONE":             Disabled,
		"ALT+Q":            "alt+q",
		"shift+alt+space":  "alt+shift+space",
		"not-a-real-combo": DefaultCombo,
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}
