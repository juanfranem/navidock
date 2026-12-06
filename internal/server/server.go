// Package server wires the NaviDock HTTP API and the embedded frontend.
package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"regexp"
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
	return securityHeaders(contentSecurityPolicy(opts.Static), allowedHosts(opts.AllowedHosts, mux))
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

func securityHeaders(csp string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// contentSecurityPolicy builds the policy sent with every response (ADR 0008).
// Scripts are limited to our own files plus the exact inline scripts of the
// built index.html, allowed by hash. Styles allow inline attributes because
// Svelte sets CSS variables through style="", but not <style> elements
// (style-src-elem; browsers without CSP3 fall back to style-src). Images may come from any web
// site because link icons are remote URLs (maintainer decision on #13).
func contentSecurityPolicy(fsys fs.FS) string {
	script := "'self'"
	if index, err := fs.ReadFile(fsys, "index.html"); err == nil {
		for _, h := range inlineScriptHashes(index) {
			script += " '" + h + "'"
		}
	}
	return "default-src 'self'; script-src " + script +
		"; style-src 'self' 'unsafe-inline'; style-src-elem 'self'; img-src 'self' data: http: https:; connect-src 'self'; font-src 'self'" +
		"; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
}

var inlineScript = regexp.MustCompile(`(?is)<script(\s[^>]*)?>(.*?)</script\s*>`)
var srcAttr = regexp.MustCompile(`(?i)\ssrc\s*=`)

// inlineScriptHashes returns the CSP hash source of each inline <script> in
// page, in order. Scripts loaded with src are covered by 'self' instead.
func inlineScriptHashes(page []byte) []string {
	var out []string
	for _, m := range inlineScript.FindAllSubmatch(page, -1) {
		if srcAttr.Match(m[1]) {
			continue
		}
		// Browsers hash the script text after turning CR LF and CR into LF.
		body := bytes.ReplaceAll(m[2], []byte("\r\n"), []byte("\n"))
		body = bytes.ReplaceAll(body, []byte("\r"), []byte("\n"))
		sum := sha256.Sum256(body)
		out = append(out, "sha256-"+base64.StdEncoding.EncodeToString(sum[:]))
	}
	return out
}
