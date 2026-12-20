package icon

import "testing"

func TestSniffMimeRejectsUnknownBytes(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0}
	ico := []byte{0, 0, 1, 0, 0}
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"png", png, "image/png"},
		{"ico", ico, "image/x-icon"},
		{"jpeg", jpeg, "image/jpeg"},
		{"svg", svg, "image/svg+xml"},
		{"html", []byte("<!doctype html><html>error</html>"), ""},
		{"json", []byte(`{"error":"nope"}`), ""},
		{"empty", nil, ""},
	}
	for _, c := range cases {
		if got := sniffMime(c.in); got != c.want {
			t.Errorf("%s: sniffMime = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestInitialAndColorValidation(t *testing.T) {
	if got := Initial("DeepSeek Harness"); got != "DH" {
		t.Errorf("Initial(%q) = %q, want DH", "DeepSeek Harness", got)
	}
	if got := Initial("豆包"); got != "豆" {
		t.Errorf("Initial(CJK) = %q, want 豆", got)
	}
	if got := Initial("   "); got != "?" {
		t.Errorf("Initial(blank) = %q, want ?", got)
	}
	for _, ok := range []string{"#4C8DFF", "#abcdef", "#000000"} {
		if !IsValidHexColor(ok) {
			t.Errorf("IsValidHexColor(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"", "4C8DFF", "#4C8DF", "#4C8DFFF", "#GGGGGG", "red"} {
		if IsValidHexColor(bad) {
			t.Errorf("IsValidHexColor(%q) = true, want false", bad)
		}
	}
}
