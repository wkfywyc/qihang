package launch

import "testing"

func TestOpenExternalRejectsNonHTTPSchemes(t *testing.T) {
	// All inputs are rejected before the platform launcher is called, so this
	// test never opens a browser or protocol handler.
	bad := []string{
		"",
		"file:///C:/Windows/System32/calc.exe",
		"javascript:alert(1)",
		"ms-msdt:/id",
		"ftp://example.com/file",
		"//example.com/no-scheme",
		"https:///no-host",
	}
	for _, raw := range bad {
		if err := OpenExternal(raw); err == nil {
			t.Errorf("OpenExternal(%q) = nil, want scheme validation error", raw)
		}
	}
}
