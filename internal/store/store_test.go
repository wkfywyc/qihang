package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useTempRoot points the package-level root at an isolated directory so tests
// never touch the real per-user qihang data folder.
func useTempRoot(t *testing.T) string {
	t.Helper()
	mu.Lock()
	old := rootDir
	root := t.TempDir()
	rootDir = root
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		rootDir = old
		mu.Unlock()
	})
	return root
}

func TestReadJSONDistinguishesMissingCorruptAndUnreadable(t *testing.T) {
	root := useTempRoot(t)
	var v struct {
		N int `json:"n"`
	}

	// Missing file: safe to write defaults.
	if healed, err := ReadJSON("missing.json", &v); err != nil || !healed {
		t.Fatalf("missing: healed=%v err=%v, want (true, nil)", healed, err)
	}

	// Invalid JSON: safe to rebuild with defaults.
	if err := os.WriteFile(filepath.Join(root, "bad.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if healed, err := ReadJSON("bad.json", &v); err == nil || !healed {
		t.Fatalf("corrupt: healed=%v err=%v, want (true, non-nil)", healed, err)
	}

	// Valid UTF-8 with BOM (Windows Notepad) must load unchanged.
	bom := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"n":7}`)...)
	if err := os.WriteFile(filepath.Join(root, "bom.json"), bom, 0o600); err != nil {
		t.Fatal(err)
	}
	if healed, err := ReadJSON("bom.json", &v); err != nil || healed || v.N != 7 {
		t.Fatalf("bom: healed=%v err=%v n=%d, want (false, nil, 7)", healed, err, v.N)
	}

	// A read error must NOT be reported as healable: the caller has to keep
	// the unreadable file instead of overwriting it with defaults. A directory
	// at the file path reliably makes os.ReadFile fail on every platform.
	if err := os.Mkdir(filepath.Join(root, "unreadable.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if healed, err := ReadJSON("unreadable.json", &v); err == nil || healed {
		t.Fatalf("unreadable: healed=%v err=%v, want (false, non-nil)", healed, err)
	}
}

func TestWriteJSONRoundTripIsNewlineTerminated(t *testing.T) {
	root := useTempRoot(t)
	in := map[string]string{"lang": "zh-CN"}
	if err := WriteJSON("config.json", in); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(root, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(b), "\n") {
		t.Fatalf("written JSON is not newline terminated: %q", b)
	}
	var out map[string]string
	if healed, err := ReadJSON("config.json", &out); err != nil || healed || out["lang"] != "zh-CN" {
		t.Fatalf("round trip: healed=%v err=%v out=%v", healed, err, out)
	}
}
