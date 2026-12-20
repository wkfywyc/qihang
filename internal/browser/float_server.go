package browser

// Local-only front-end host for B2's mini floating window.
//
// Wails v2 injects window.go bindings into exactly one window (the
// workbench), so a native WebView window cannot call Go methods directly.
// Instead this package serves the embedded frontend/dist over a loopback-only,
// randomly ported HTTP server and exposes two tiny JSON endpoints. The
// floating page (mini.html) uses them for state and actions; nothing is
// written to disk and nothing is reachable from outside the machine.

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	FloatWindowID = "__float__"
	miniPage      = "/mini.html"
)

var (
	floatMu       sync.Mutex
	frontendFS    fs.FS
	stateProvider func() any
	actionHandler func(action, id string, dx, dy int) error
	serveOnce     sync.Once
	serveURL      string
	serveErr      error
)

// SetFrontendFS supplies the embedded frontend/dist tree from main.go.
func SetFrontendFS(f fs.FS) {
	floatMu.Lock()
	frontendFS = f
	floatMu.Unlock()
}

// SetFloatHooks registers the two callbacks owned by the app layer. State is
// a JSON-ready snapshot; action handles a fixed verb + a local id and, for the
// drag verbs, the pointer delta (dx, dy) since the previous move event.
func SetFloatHooks(state func() any, action func(action, id string, dx, dy int) error) {
	floatMu.Lock()
	stateProvider, actionHandler = state, action
	floatMu.Unlock()
}

// FrontendURL starts the loopback server once and returns the mini page URL
// handed to the native WebView. A failure is cached and reported to the
// caller, so a broken asset tree cannot leave an unowned window behind.
func FrontendURL() (string, error) {
	serveOnce.Do(func() {
		floatMu.Lock()
		tree, state, action := frontendFS, stateProvider, actionHandler
		floatMu.Unlock()
		if tree == nil {
			serveErr = errors.New("embedded frontend/dist was not registered")
			return
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			serveErr = err
			return
		}
		mux := newFloatMux(tree, state, action)
		srv := &http.Server{
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      10 * time.Second,
			IdleTimeout:       30 * time.Second,
		}
		go func() { _ = srv.Serve(ln) }()
		serveURL = "http://" + ln.Addr().String() + miniPage
	})
	return serveURL, serveErr
}

// newFloatMux builds the loopback-only handler. It is separate from
// FrontendURL so the HTTP policy can be tested without opening a socket.
//
// Threat model: any local web page can try to reach 127.0.0.1:<random port>.
// The handler therefore
//   - rejects non-loopback Host headers (DNS rebinding),
//   - requires application/json on POST /api/action (a CORS-simple
//     text/plain POST is rejected; a cross-origin JSON POST needs a preflight
//     this server never grants),
//   - rejects a cross-origin Origin header,
//   - accepts only the fixed action verbs and small request bodies.
func newFloatMux(tree fs.FS, state func() any, action func(action, id string, dx, dy int) error) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(tree)))
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if state == nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(state())
	})
	mux.HandleFunc("/api/action", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if action == nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		// Only real JSON requests: text/plain and form encodings are exactly
		// what a cross-origin page can send without a CORS preflight.
		mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mt != "application/json" {
			http.Error(w, "content type must be application/json", http.StatusUnsupportedMediaType)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !sameOrigin(origin, r.Host) {
			http.Error(w, "cross-origin request refused", http.StatusForbidden)
			return
		}
		var req struct {
			Action string `json:"action"`
			ID     string `json:"id"`
			DX     int    `json:"dx"`
			DY     int    `json:"dy"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := dec.Decode(&struct{}{}); err != io.EOF {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		// Fixed verbs only: an untrusted local page never gets to name
		// an arbitrary Go method or pass a URL.
		switch req.Action {
		case "launch", "openPlatform", "show", "hide", "toggle", "close",
			"moveFloat", "moveFloatEnd":
		default:
			http.Error(w, "unknown action", http.StatusBadRequest)
			return
		}
		if err := action(req.Action, strings.TrimSpace(req.ID), req.DX, req.DY); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHost(r.Host) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func sameOrigin(origin, hostport string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, hostport)
}
