// Package server wires the NaviDock HTTP API and the embedded frontend.
package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/status"
)

// Options configures the HTTP handler.
type Options struct {
	Version string
	// Static is the built frontend (index.html at its root).
	Static fs.FS
	// Config is the dashboard document store.
	Config *config.Store
	// AllowedHosts are host names accepted besides localhost and IP literals.
	AllowedHosts []string
	// Status runs link status checks; nil means a default checker.
	Status *status.Checker
}

// New returns the root HTTP handler.
func New(opts Options) http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("/api/health", health(opts.Version))
	api.HandleFunc("/api/config", configHandler(opts.Config))
	checker := opts.Status
	if checker == nil {
		checker = status.New("NaviDock/" + opts.Version)
	}
	api.HandleFunc("/api/status", statusHandler(opts.Config, checker))
	api.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", nil)
	})

	// Until auth exists (M3), block writes coming from other sites' pages
	// (CSRF): Sec-Fetch-Site, falling back to Origin vs Host (ADR 0005).
	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "cross_origin", nil)
	}))

	mux := http.NewServeMux()
	mux.Handle("/api/", csrf.Handler(api))
	mux.Handle("/", static(opts.Static))
	return securityHeaders(allowedHosts(opts.AllowedHosts, mux))
}

func health(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the client went away; nothing useful to do
}

const placeholder = `<!doctype html><html><head><meta charset="utf-8"><title>NaviDock</title></head>
<body><p>The NaviDock frontend has not been built. Run <code>make build</code>.</p></body></html>`

// static serves the SPA: existing files as-is, unknown routes fall back to
// index.html, and missing files that look like assets (have an extension) 404.
func static(fsys fs.FS) http.Handler {
	if _, err := fs.Stat(fsys, "index.html"); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(placeholder))
		})
	}
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			files.ServeHTTP(w, r)
			return
		}
		if info, err := fs.Stat(fsys, name); err == nil && !info.IsDir() {
			files.ServeHTTP(w, r)
			return
		}
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, fsys, "index.html")
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
