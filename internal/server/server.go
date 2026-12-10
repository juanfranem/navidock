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
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/background"
	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/savedsecret"
	"github.com/juanfranem/navidock/internal/secrets"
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
	// Auth is the login state. When set, the auth routes are registered and,
	// unless Gate is set, it guards the protected routes. main always sets it.
	Auth *auth.Service
	// SecureCookies sets the Secure flag on the session cookie even over
	// plain http (NAVIDOCK_SECURE_COOKIES, ADR 0013 Q4).
	SecureCookies bool
	// AuthHeader names the header a trusted proxy uses to pass the signed-in
	// user (NAVIDOCK_AUTH_HEADER, ADR 0013 Q5); it needs TrustedProxies.
	AuthHeader string
	// TrustedProxies are the peers whose X-Forwarded-For/-Proto and
	// AuthHeader are believed (NAVIDOCK_TRUSTED_PROXIES).
	TrustedProxies TrustedProxies
	// OIDC is the single sign-on provider (M3e1, ADR 0020); nil when not
	// configured.
	OIDC *auth.OIDC
	// Integrations is the integration catalog, read per request; nil serves
	// an empty one.
	Integrations *integration.Catalog
	// Values fetches integration card values; nil means a default fetcher
	// for Integrations and Secrets.
	Values *integration.Fetcher
	// Secrets holds the connections' secrets (ADR 0023); nil keeps them in
	// memory only.
	Secrets *secrets.Store
	// Plugins installs and removes plugins (M8d); nil leaves the
	// /api/plugins routes out.
	Plugins *PluginOptions
	// Gate guards protected API routes; nil with no Auth allows everything
	// (ADR 0012). Tests set it to a fake.
	Gate Gate
	// Background is the uploaded background picture (ADR 0091); nil leaves it
	// out: no header on /api/config and the route answers 404.
	Background *background.Store
	// Now is the clock of the card action rate limit; nil means time.Now.
	Now func() time.Time
}

// gateFor is the access gate of opts: the given one, or the sign-in gate when
// login is available, or nil (everything allowed).
func gateFor(opts Options) Gate {
	if opts.Gate == nil && opts.Auth != nil {
		proxy := headerAuth{header: opts.AuthHeader, proxies: opts.TrustedProxies}
		return authGate{svc: opts.Auth, proxy: proxy}
	}
	return opts.Gate
}

// frameSources is the frame-src value for one visitor (ADR 0084): the origins
// of the embed cards they may see. Write access sees all of them, a reader
// only those of public cards, and a visitor refused reading none, because the
// page itself is served before sign-in.
func frameSources(frames []config.EmbedFrame, gate Gate, r *http.Request) string {
	if len(frames) == 0 || (gate != nil && !gate.Allow(r, AccessRead)) {
		return "'none'"
	}
	all := gate == nil || gate.Allow(r, AccessWrite)
	var out []string
	for _, f := range frames {
		if all || f.Public {
			out = append(out, f.Origin)
		}
	}
	if len(out) == 0 {
		return "'none'"
	}
	return strings.Join(out, " ")
}

// apiRoutes builds the API mux. Every route is registered as public or
// protected; the returned list lets tests check that none is missing.
func apiRoutes(opts Options) (*http.ServeMux, []route) {
	proxy := headerAuth{header: opts.AuthHeader, proxies: opts.TrustedProxies}
	gate := gateFor(opts)
	t := &routeTable{mux: http.NewServeMux(), gate: gate}
	t.public("/api/health", health(opts.Version))
	t.public("/api/auth/session", sessionHandler(opts.Auth, proxy, opts.OIDC))
	writes := &sync.Mutex{}
	access := actionAccess{svc: opts.Auth, proxy: proxy}
	who := func(r *http.Request) (string, string, string) {
		name, via := access.who(r)
		return name, via, opts.TrustedProxies.clientIP(r)
	}
	if opts.Auth != nil {
		a := authHandlers{svc: opts.Auth, secure: opts.SecureCookies, proxies: opts.TrustedProxies, proxy: proxy, cfg: opts.Config, writes: writes}
		t.public("/api/auth/login", a.login)
		t.public("/api/auth/logout", a.logout)
		t.writeOnly("/api/auth/settings", a.settings)
		t.writeOnly("/api/auth/users", a.users)
		t.writeOnly("/api/auth/users/{name}", a.user)
		t.writeOnly("/api/auth/users/{name}/password", a.password)
		t.writeOnly("/api/auth/users/{name}/oidc", a.userOIDC)
		if opts.OIDC == nil {
			t.public("/api/auth/oidc/login", ssoNotConfigured)
			t.public("/api/auth/oidc/callback", ssoNotConfigured)
			t.writeOnly("/api/auth/oidc/link", ssoNotConfigured)
		} else {
			o := oidcHandlers{authHandlers: a, o: opts.OIDC}
			t.public("/api/auth/oidc/login", o.login)
			t.public("/api/auth/oidc/callback", o.callback)
			t.writeOnly("/api/auth/oidc/link", o.link)
		}
	}
	sec := opts.Secrets
	if sec == nil {
		sec = secrets.NewMemory()
	}
	t.protected("/api/config", configHandler(opts.Config, opts.Background, opts.Integrations, sec, writes, t.canWrite, who))
	checker := opts.Status
	if checker == nil {
		checker = status.New("NaviDock/" + opts.Version)
	}
	t.protected("/api/background", backgroundHandler(opts.Background))
	t.protected("/api/status", statusHandler(opts.Config, checker))
	t.protected("/api/custom.css", customCSSHandler(opts.Config))
	t.protected("/api/theme/import", themeImportHandler("NaviDock/"+opts.Version))
	t.protected("/api/integrations", integrationsHandler(opts.Integrations))
	t.protected("/api/integrations/aemet/municipalities", municipalitiesHandler())
	values := opts.Values
	if values == nil {
		values = integration.NewFetcher(opts.Integrations, integration.FetcherOptions{UserAgent: "NaviDock/" + opts.Version, Secrets: savedsecret.Source{Store: sec}})
	}
	cards := &cardIndex{store: opts.Config, cat: opts.Integrations, fetcher: values, secrets: sec}
	t.protected("/api/values", valuesHandler(cards, values, access, t.canWrite))
	acts := &actionHandler{cards: cards, fetcher: values, access: access, proxies: opts.TrustedProxies, limiter: newActionLimiter(opts.Now), refusals: newActionLimiter(opts.Now)}
	t.writeOnly("/api/cards/{cardId}/action", acts.serve)
	// Camera images are write class (ADR 0033 Q7 = B, ADR 0047).
	t.writeOnly("/api/cards/{cardId}/image", imageHandler(cards, values))
	conns := connectionHandlers{config: opts.Config, cat: opts.Integrations, secrets: sec, fetcher: values, writes: writes, canWrite: t.canWrite}
	t.writeOnly("/api/connections/{id}/secret", conns.secret)
	t.writeOnly("/api/connections/{id}/test", conns.test)
	if opts.Plugins != nil {
		t.plugins(&pluginHandlers{
			store: opts.Plugins.Store, github: opts.Plugins.GitHub, catalog: opts.Integrations, secrets: sec,
			svc: opts.Auth, proxy: proxy, proxies: opts.TrustedProxies,
		})
	}
	t.public("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", nil)
	})
	return t.mux, t.routes
}

// New returns the root HTTP handler.
func New(opts Options) http.Handler {
	api, _ := apiRoutes(opts)

	// Block writes coming from other sites' pages (CSRF): Sec-Fetch-Site,
	// falling back to Origin vs Host (ADR 0005). It runs before the gate.
	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "cross_origin", nil)
	}))

	mux := http.NewServeMux()
	mux.Handle("/api/", csrf.Handler(api))
	policies := contentSecurityPolicies(opts.Static)
	gate := gateFor(opts)
	csp := func(r *http.Request, document bool) string {
		p := policies.allowRemoteImages
		if opts.Config.Settings().BlockRemoteIcons {
			p = policies.blockRemoteImages
		}
		if !document {
			return p.with("'none'")
		}
		return p.with(frameSources(opts.Config.EmbedFrames(), gate, r))
	}
	// Only the HTML document carries the visitor's frame-src (ADR 0084): it
	// must not sit in a shared cache next to assets, so it is private and
	// varies by the credentials that decide it.
	vary := "Cookie"
	if opts.AuthHeader != "" {
		vary += ", " + opts.AuthHeader
	}
	mux.Handle("/", static(opts.Static, func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp(r, true))
		h.Set("Cache-Control", "private, no-cache")
		h.Set("Vary", vary)
	}))
	return securityHeaders(func(r *http.Request) string { return csp(r, false) }, allowedHosts(opts.AllowedHosts, mux))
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
// document runs before an HTML document is served.
func static(fsys fs.FS, document func(http.ResponseWriter, *http.Request)) http.Handler {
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
			document(w, r)
			files.ServeHTTP(w, r)
			return
		}
		if info, err := fs.Stat(fsys, name); err == nil && !info.IsDir() {
			if path.Ext(name) == ".html" {
				document(w, r)
			}
			// Files under _app/immutable/ are content-hashed and public (ADR 0087).
			if strings.HasPrefix(name, "_app/immutable/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			files.ServeHTTP(w, r)
			return
		}
		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		document(w, r)
		http.ServeFileFS(w, r, fsys, "index.html")
	})
}

// securityHeaders sets the headers every response gets; csp is asked per
// request because the policy follows the saved settings.
func securityHeaders(csp func(*http.Request) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp(r))
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// cspVariants are the two policies a response can get; which one depends on
// the "load icons from other sites" setting (ADR 0011, S2.1).
type cspVariants struct {
	allowRemoteImages, blockRemoteImages cspPolicy
}

// cspPolicy is a policy with a gap for the frame-src sources, which change
// with the saved embed cards and the visitor (ADR 0084).
type cspPolicy struct{ head, tail string }

func (p cspPolicy) with(frameSources string) string {
	return p.head + "; frame-src " + frameSources + p.tail
}

// contentSecurityPolicies builds the policies once (ADR 0008, 0011).
// Scripts are limited to our own files plus the exact inline scripts of the
// built index.html, allowed by hash. Styles allow inline attributes because
// Svelte sets CSS variables through style="", but not <style> elements
// (style-src-elem; browsers without CSP3 fall back to style-src), so custom
// CSS can only arrive as our own /api/custom.css. Images may come from any
// web site because link icons are remote URLs (maintainer decision on #13),
// unless remote icons are turned off: then neither icons nor custom CSS may
// load remote images.
func contentSecurityPolicies(fsys fs.FS) cspVariants {
	script := "'self'"
	if index, err := fs.ReadFile(fsys, "index.html"); err == nil {
		for _, h := range inlineScriptHashes(index) {
			script += " '" + h + "'"
		}
	}
	policy := func(img string) cspPolicy {
		return cspPolicy{head: "default-src 'self'; script-src " + script +
			"; style-src 'self' 'unsafe-inline'; style-src-elem 'self'; img-src " + img + "; connect-src 'self'; font-src 'self'" +
			"; object-src 'none'; base-uri 'none'; form-action 'self'", tail: "; frame-ancestors 'none'"}
	}
	return cspVariants{
		allowRemoteImages: policy("'self' data: http: https:"),
		blockRemoteImages: policy("'self' data:"),
	}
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
