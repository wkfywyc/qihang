package browser

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSameSite(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"https://www.example.com/a", "https://example.com/b", true},
		{"https://console.example.com", "https://example.com", false},
		{"https://example.com", "http://example.com", false}, // scheme downgrade is not same-site
		{"http://example.com", "http://www.example.com", true},
		{"https://example.com", "https://other.example.com", false},
		{"not a url", "https://example.com", false},
		{"https://example.com", "", false},
	}
	for _, c := range cases {
		if got := sameSite(c.a, c.b); got != c.want {
			t.Errorf("sameSite(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestDecidePolicy(t *testing.T) {
	cases := []struct {
		base, target string
		want         int
	}{
		{"https://www.example.com/x", "https://example.com/y", PolicyIgnoreSame},
		{"https://console.example.com/x", "https://www.example.com/y", PolicyIgnoreExternal}, // subdomains are cross-site
		{"https://console.example.com/x", "https://accounts.other.com/oauth", PolicyIgnoreExternal},
		{"https://console.example.com/x", "http://console.example.com/y", PolicyIgnoreExternal}, // no plaintext downgrade
		{"https://console.example.com/x", "about:blank", PolicyUse},
		{"https://console.example.com/x", "javascript:void(0)", PolicyUse},
		{"https://console.example.com/x", "", PolicyUse},
	}
	for _, c := range cases {
		if got := DecidePolicy(c.base, c.target); got != c.want {
			t.Errorf("DecidePolicy(%q, %q) = %d, want %d", c.base, c.target, got, c.want)
		}
	}
}

func TestExternalURLFromMessage(t *testing.T) {
	cases := []struct {
		msg  string
		want string
	}{
		{`{"qihang":"openExternal","url":"https://example.com/a?b=1"}`, "https://example.com/a?b=1"},
		{`{"qihang":"openExternal","url":"http://example.com"}`, "http://example.com"},
		{`{"qihang":"openExternal","url":"file:///C:/Windows/System32/calc.exe"}`, ""},
		{`{"qihang":"openExternal","url":"javascript:alert(1)"}`, ""},
		{`{"qihang":"openExternal","url":"ms-msdt:/id"}`, ""},
		{`{"qihang":"other","url":"https://example.com"}`, ""},
		{`not json`, ""},
		{`{"qihang":"openExternal","url":"https:///nohost"}`, ""},
	}
	for _, c := range cases {
		if got := externalURLFromMessage(c.msg); got != c.want {
			t.Errorf("externalURLFromMessage(%q) = %q, want %q", c.msg, got, c.want)
		}
	}
}

func TestFloatMuxLoopbackPolicy(t *testing.T) {
	tree := fstest.MapFS{
		"mini.html": &fstest.MapFile{Data: []byte("<html>mini</html>")},
	}
	var gotAction, gotID string
	var gotDX, gotDY int
	actionErr := error(nil)
	actionCalls := 0
	stateCalls := 0
	h := newFloatMux(tree,
		func() any { stateCalls++; return map[string]any{"lang": "en"} },
		func(action, id string, dx, dy int) error {
			actionCalls++
			gotAction, gotID, gotDX, gotDY = action, id, dx, dy
			return actionErr
		})

	do := func(method, target, host, contentType, origin, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Host = host
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// Static asset and state require a loopback Host header.
	rr := do(http.MethodGet, "/mini.html", "127.0.0.1:4321", "", "", "")
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "mini") {
		t.Fatalf("mini.html: code=%d body=%q", rr.Code, rr.Body.String())
	}
	if rr := do(http.MethodGet, "/api/state", "evil.example", "", "", ""); rr.Code != http.StatusForbidden {
		t.Fatalf("DNS-rebinding Host: code=%d, want 403", rr.Code)
	}
	rr = do(http.MethodGet, "/api/state", "localhost:4321", "", "", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("state: code=%d body=%q", rr.Code, rr.Body.String())
	}
	if got := rr.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("state Cache-Control = %q, want no-store", got)
	}
	if stateCalls != 1 {
		t.Fatalf("state provider calls = %d, want 1", stateCalls)
	}
	if rr := do(http.MethodPost, "/api/state", "127.0.0.1:4321", "application/json", "", `{}`); rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST state: code=%d, want 405", rr.Code)
	}

	// A same-origin JSON action is accepted; id is trimmed and deltas passed.
	rr = do(http.MethodPost, "/api/action", "127.0.0.1:4321", "application/json; charset=utf-8",
		"http://127.0.0.1:4321", `{"action":"launch","id":"  app:1  ","dx":3,"dy":-2}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("action: code=%d body=%q", rr.Code, rr.Body.String())
	}
	if actionCalls != 1 || gotAction != "launch" || gotID != "app:1" || gotDX != 3 || gotDY != -2 {
		t.Fatalf("action got (%q, %q, %d, %d) calls=%d", gotAction, gotID, gotDX, gotDY, actionCalls)
	}

	// CORS-simple content types and cross-origin JSON are refused; requests
	// without an Origin header (native WebView) remain allowed.
	if rr := do(http.MethodPost, "/api/action", "127.0.0.1:4321", "text/plain", "", `{"action":"show"}`); rr.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain action: code=%d, want 415", rr.Code)
	}
	if rr := do(http.MethodPost, "/api/action", "127.0.0.1:4321", "application/json", "https://evil.example", `{"action":"show"}`); rr.Code != http.StatusForbidden {
		t.Fatalf("cross-origin action: code=%d, want 403", rr.Code)
	}
	if rr := do(http.MethodPost, "/api/action", "127.0.0.1:4321", "application/json", "", `{"action":"show"}`); rr.Code != http.StatusOK {
		t.Fatalf("same-origin action without Origin header: code=%d, want 200", rr.Code)
	}
	// Unknown verbs, trailing JSON and over-limit bodies never reach the app.
	before := actionCalls
	if rr := do(http.MethodPost, "/api/action", "127.0.0.1:4321", "application/json", "", `{"action":"rm -rf"}`); rr.Code != http.StatusBadRequest {
		t.Fatalf("unknown action: code=%d, want 400", rr.Code)
	}
	if rr := do(http.MethodPost, "/api/action", "127.0.0.1:4321", "application/json", "", `{"action":"show"}{"action":"hide"}`); rr.Code != http.StatusBadRequest {
		t.Fatalf("trailing JSON: code=%d, want 400", rr.Code)
	}
	if rr := do(http.MethodPost, "/api/action", "127.0.0.1:4321", "application/json", "", strings.Repeat(" ", 5000)); rr.Code != http.StatusBadRequest {
		t.Fatalf("oversized body: code=%d, want 400", rr.Code)
	}
	if rr := do(http.MethodGet, "/api/action", "127.0.0.1:4321", "", "", ""); rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET action: code=%d, want 405", rr.Code)
	}
	if actionCalls != before {
		t.Fatalf("rejected requests reached the action handler: %d -> %d", before, actionCalls)
	}

	// A handler error is reported as 400 and never as success.
	actionErr = errors.New("launch failed")
	if rr := do(http.MethodPost, "/api/action", "127.0.0.1:4321", "application/json", "", `{"action":"launch","id":"x"}`); rr.Code != http.StatusBadRequest {
		t.Fatalf("action handler error: code=%d, want 400", rr.Code)
	}
}
