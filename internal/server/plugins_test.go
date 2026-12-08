package server

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/plugin"
	"github.com/juanfranem/navidock/internal/secrets"
)

// demoPackage is a declarative plugin "demo" whose card fetches
// <server option><path> and shows its "n" as the stat.
func demoPackage(id, version, path string) []byte {
	return []byte(`{"format":1,"runtime":"declarative","nameKey":"plugin.name","descriptionKey":"plugin.description",
"permissions":{"hosts":["api.example.org"]},
"manifest":{"id":"` + id + `","version":"` + version + `","contract":1,"cards":[{"type":"` + id + `.card","labelKey":"card",
"fields":[{"key":"server","type":"url","labelKey":"f.server","required":true}],"view":"list","stat":true,"ttlSec":300,"w":1,"h":1,
"fetch":{"url":"{{options.server}}` + path + `","data":{"items":{"each":"/items","title":"/t"}},"stat":{"value":"/n"}}}],
"i18n":{"en":{"plugin.name":"Demo","plugin.description":"A demo plugin.","card":"Demo card","f.server":"Server"},"es":{"plugin.name":"Demostración"}}}}`)
}

func digest(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

// fakeReleases stands in for GitHub: repo (lower case owner/repo) →
// version → package. Every host is served by one TLS test server.
type fakeReleases struct {
	srv   *httptest.Server
	mu    sync.Mutex
	repos map[string]map[string][]byte
	hold  chan struct{} // when set, asset downloads wait for it
	// digests are listed as the assets' "digest" by version, when set.
	digests map[string]string
	calls   int
}

func newFakeReleases(t *testing.T) *fakeReleases {
	t.Helper()
	f := &fakeReleases{repos: map[string]map[string][]byte{}}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeReleases) set(repo, version string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.repos[repo] == nil {
		f.repos[repo] = map[string][]byte{}
	}
	f.repos[repo][version] = data
}

func (f *fakeReleases) requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeReleases) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.calls++
	hold := f.hold
	f.mu.Unlock()
	path := strings.ToLower(r.URL.Path)
	switch r.Host {
	case "api.github.com":
		repo, ok := strings.CutSuffix(strings.TrimPrefix(path, "/repos/"), "/releases")
		f.mu.Lock()
		versions, found := f.repos[repo]
		var list []map[string]any
		for v := range versions {
			asset := map[string]any{"name": plugin.AssetName, "browser_download_url": "https://github.com/" + repo + "/releases/download/v" + v + "/" + plugin.AssetName}
			if d, ok := f.digests[v]; ok {
				asset["digest"] = "sha256:" + d
			}
			list = append(list, map[string]any{
				"tag_name": "v" + v, "draft": false, "prerelease": false, "published_at": "2026-12-01T00:00:00Z",
				"assets": []map[string]any{asset},
			})
		}
		f.mu.Unlock()
		if !ok || !found {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found","documentation_url":"https://docs.github.com/rest/releases/releases#list-releases","status":"404"}`))
			return
		}
		writeJSON(w, http.StatusOK, list)
	case "github.com":
		if hold != nil {
			<-hold
		}
		rest, _ := strings.CutSuffix(strings.TrimPrefix(path, "/"), "/"+plugin.AssetName)
		repo, tag, _ := strings.Cut(rest, "/releases/download/")
		f.mu.Lock()
		data, ok := f.repos[repo][strings.TrimPrefix(tag, "v")]
		f.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	default:
		http.Error(w, "unexpected host", http.StatusTeapot)
	}
}

// github sends every host to the fake server.
func (f *fakeReleases) github() plugin.GitHub {
	return plugin.GitHub{UserAgent: "NaviDock/t", NewClient: func() *http.Client {
		tr := f.srv.Client().Transport.(*http.Transport).Clone()
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", f.srv.Listener.Addr().String())
		}
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // test certificate
		return &http.Client{Transport: tr}
	}}
}

type pluginEnv struct {
	h      http.Handler
	cookie *http.Cookie
	dir    string
	cat    *integration.Catalog
	cfg    *config.Store
	gh     *fakeReleases
	store  *plugin.Store
}

// newPluginEnv starts a server with login on (cookie signs in) unless
// opts sets Auth itself.
func newPluginEnv(t *testing.T, opts Options, loginOn bool) *pluginEnv {
	t.Helper()
	e := &pluginEnv{dir: t.TempDir(), cat: integration.NewCatalog(nil), gh: newFakeReleases(t)}
	cfg, err := config.Load(e.dir, config.WithIntegrations(e.cat))
	if err != nil {
		t.Fatal(err)
	}
	e.cfg = cfg
	e.store = &plugin.Store{DataDir: e.dir, Expect: plugin.Expect{
		HostVersion: "1.0.0", BuiltinIDs: []string{"news"},
		Runtimes: map[string]plugin.Runtime{plugin.RuntimeDeclarative: plugin.Declarative{}},
	}}
	opts.Config, opts.Integrations = cfg, e.cat
	opts.Values = integration.NewFetcher(e.cat, integration.FetcherOptions{UserAgent: "t"})
	opts.Plugins = &PluginOptions{Store: e.store, GitHub: e.gh.github()}
	if loginOn {
		e.h, e.cookie = enabledServer(t, opts, enableBody)
	} else {
		opts.Version, opts.Static = "t", builtUI
		if opts.Auth == nil {
			opts.Auth = testAuth(t)
		}
		e.h = New(opts)
	}
	return e
}

func (e *pluginEnv) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, e.h, authReq{method: method, path: path, body: body, cookie: e.cookie})
}

func (e *pluginEnv) install(t *testing.T, repo, version string) *httptest.ResponseRecorder {
	t.Helper()
	data := e.gh.repos[repo][version]
	return e.do(t, http.MethodPost, "/api/plugins", fmt.Sprintf(`{"source":%q,"version":%q,"sha256":%q}`, repo, version, digest(data)))
}

var pluginRoutes = []struct{ method, path string }{
	{http.MethodGet, "/api/plugins"},
	{http.MethodPost, "/api/plugins"},
	{http.MethodPost, "/api/plugins/preview"},
	{http.MethodDelete, "/api/plugins/demo"},
	{http.MethodPost, "/api/plugins/demo/check"},
	{http.MethodPost, "/api/plugins/demo/update"},
	{http.MethodPost, "/api/plugins/demo/rollback"},
}

func pluginBody(method, path string) string {
	switch {
	case method != http.MethodPost || strings.HasSuffix(path, "/check") || strings.HasSuffix(path, "/rollback"):
		return ""
	case strings.HasSuffix(path, "/update"):
		return `{"version":"1.1.0","sha256":"00"}`
	}
	return `{"source":"acme/demo","version":"1.0.0","sha256":"00"}`
}

func TestPluginRoutesNeedWrite(t *testing.T) {
	gate := &fakeGate{deny: map[Access]bool{AccessWrite: true}}
	e := newPluginEnv(t, Options{Gate: gate}, false)
	for _, r := range pluginRoutes {
		t.Run(r.method+" "+r.path, func(t *testing.T) {
			assertUnauthenticated(t, e.do(t, r.method, r.path, pluginBody(r.method, r.path)))
		})
	}
	if n := e.gh.requests(); n != 0 {
		t.Fatalf("%d GitHub requests while denied", n)
	}

	// Guests may read the dashboard, never the plugin routes.
	g := newPluginEnv(t, Options{}, true)
	wantStatus(t, send(t, g.h, authReq{method: http.MethodPut, path: "/api/auth/settings", cookie: g.cookie, body: `{"enabled":true,"guestView":true}`}), http.StatusOK, "")
	wantStatus(t, send(t, g.h, authReq{method: http.MethodGet, path: "/api/config"}), http.StatusOK, "")
	assertUnauthenticated(t, send(t, g.h, authReq{method: http.MethodGet, path: "/api/plugins"}))
}

func TestPluginRoutesMethods(t *testing.T) {
	e := newPluginEnv(t, Options{}, true)
	for path, allow := range map[string]string{
		"/api/plugins":               "GET, HEAD, POST",
		"/api/plugins/preview":       http.MethodPost,
		"/api/plugins/demo":          http.MethodDelete,
		"/api/plugins/demo/check":    http.MethodPost,
		"/api/plugins/demo/update":   http.MethodPost,
		"/api/plugins/demo/rollback": http.MethodPost,
	} {
		res := e.do(t, http.MethodPut, path, "")
		if res.Code != http.StatusMethodNotAllowed || res.Header().Get("Allow") != allow {
			t.Errorf("PUT %s = %d Allow %q, want 405 %q", path, res.Code, res.Header().Get("Allow"), allow)
		}
	}
}

func TestPluginRoutesNeedASignedInUser(t *testing.T) {
	trusted, err := ParseTrustedProxies("10.0.0.2")
	if err != nil {
		t.Fatal(err)
	}
	// Login off: the gate allows writes, but nobody is signed in.
	e := newPluginEnv(t, Options{AuthHeader: "Remote-User", TrustedProxies: trusted}, false)
	for _, r := range pluginRoutes {
		wantStatus(t, e.do(t, r.method, r.path, pluginBody(r.method, r.path)), http.StatusForbidden, "login_required")
	}
	// A header from an untrusted peer is no user either.
	wantStatus(t, viaProxy(t, e.h, http.MethodGet, "/api/plugins", "10.0.0.9", map[string]string{"Remote-User": "ana"}), http.StatusForbidden, "login_required")
	wantStatus(t, viaProxy(t, e.h, http.MethodGet, "/api/plugins", "10.0.0.2", map[string]string{"Remote-User": "ana"}), http.StatusOK, "")

	// Login on: a session is a signed-in user.
	on := newPluginEnv(t, Options{}, true)
	res := on.do(t, http.MethodGet, "/api/plugins", "")
	wantStatus(t, res, http.StatusOK, "")
	if got := strings.TrimSpace(res.Body.String()); got != `{"i18n":{},"plugins":[]}` {
		t.Fatalf("empty list = %s", got)
	}
}

func TestPluginPreview(t *testing.T) {
	e := newPluginEnv(t, Options{}, true)
	tooNew := strings.Replace(string(demoPackage("demo", "1.1.0", "/v2")), `"format":1,`, `"format":1,"minHost":"9.0.0",`, 1)
	e.gh.set("acme/demo", "1.0.0", demoPackage("demo", "1.0.0", "/v1"))
	e.gh.set("acme/demo", "1.1.0", []byte(tooNew))

	res := e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"https://github.com/acme/demo"}`)
	wantStatus(t, res, http.StatusOK, "")
	var body struct {
		Source   string             `json:"source"`
		Versions []plugin.Candidate `json:"versions"`
		Plugin   previewJSON        `json:"plugin"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Source != "github.com/acme/demo" || len(body.Versions) != 2 || body.Versions[0].Error != plugin.CodeHostTooOld || body.Versions[1].Error != "" {
		t.Fatalf("preview = %s", res.Body)
	}
	p := body.Plugin
	if p.ID != "demo" || p.Version != "1.0.0" || p.SHA256 != digest(demoPackage("demo", "1.0.0", "/v1")) ||
		!slices.Equal(p.Hosts, []string{"api.example.org"}) || len(p.Cards) != 1 || p.Cards[0].Type != "demo.card" ||
		p.I18n["en"]["plugin.name"] != "Demo" || p.I18n["es"]["plugin.name"] != "Demostración" || p.PublishedAt == "" {
		t.Fatalf("plugin = %+v", p)
	}

	res = e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"acme/demo","version":"1.1.0"}`)
	wantStatus(t, res, http.StatusUnprocessableEntity, "invalid_plugin")
	if !strings.Contains(res.Body.String(), `"code":"host_too_old"`) {
		t.Fatalf("body = %s", res.Body)
	}
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"acme/nope"}`), http.StatusNotFound, "source_not_found")
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"https://gitlab.com/a/b"}`), http.StatusUnprocessableEntity, "invalid_source")
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"acme/demo","version":"3.0.0"}`), http.StatusNotFound, "version_not_found")

	e.gh.set("acme/old", "1.0.0", []byte(strings.Replace(string(demoPackage("old", "1.0.0", "/")), `"format":1,`, `"format":1,"minHost":"9.0.0",`, 1)))
	res = e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"acme/old"}`)
	wantStatus(t, res, http.StatusUnprocessableEntity, "no_compatible_version")
	if !strings.Contains(res.Body.String(), `"error":"host_too_old"`) {
		t.Fatalf("body = %s", res.Body)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "plugins")); !os.IsNotExist(err) {
		t.Fatal("preview wrote to the plugins dir")
	}
}

// dashboardWithCard stores a board with one demo card fetching from server.
func dashboardWithCard(t *testing.T, cfg *config.Store, server string) {
	t.Helper()
	_, etag := cfg.Get()
	doc, err := config.Decode(strings.NewReader(`{"version":` + strconv.Itoa(config.CurrentVersion) + `,"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[` +
		`{"id":"c1","type":"demo.card","w":1,"h":1,"options":{"server":"` + server + `"}}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := cfg.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
}

func cardValue(t *testing.T, e *pluginEnv) integration.Result {
	t.Helper()
	res := e.do(t, http.MethodGet, "/api/values?cards=c1", "")
	var got map[string]integration.Result
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("%v: %s", err, res.Body)
	}
	return got["c1"]
}

func TestPluginLifecycle(t *testing.T) {
	e := newPluginEnv(t, Options{}, true)
	e.gh.set("acme/demo", "1.0.0", demoPackage("demo", "1.0.0", "/v1"))
	device := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"n":%q,"items":[]}`, r.URL.Path)
	}))
	defer device.Close()
	dashboardWithCard(t, e.cfg, device.URL)
	if v := cardValue(t, e); v.Error == nil || v.Error.Code != integration.CodeNotInstalled {
		t.Fatalf("before install: %+v", v)
	}

	// Install: exactly the confirmed digest.
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins", `{"source":"acme/demo","version":"1.0.0","sha256":"`+strings.Repeat("0", 64)+`"}`), http.StatusConflict, "digest_changed")
	if _, err := os.Stat(filepath.Join(e.dir, "plugins", "state.json")); !os.IsNotExist(err) || e.cat.Generation() != 0 {
		t.Fatal("a refused install changed something")
	}
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins", `{"source":"acme/demo","version":"1.0.0"}`), http.StatusUnprocessableEntity, "invalid_request")
	res := e.install(t, "acme/demo", "1.0.0")
	wantStatus(t, res, http.StatusCreated, "")
	if !strings.Contains(res.Body.String(), `"plugins":[{"id":"demo","source":"github.com/acme/demo","version":"1.0.0","installedAt":"`) ||
		!strings.Contains(res.Body.String(), `"i18n":{"demo":{"en":{"plugin.name":"Demo"},"es":{"plugin.name":"Demostración"}}}`) {
		t.Fatalf("install = %s", res.Body)
	}
	if v := cardValue(t, e); v.Value == nil || v.Value.Stat == nil || v.Value.Stat.Value != "/v1" {
		t.Fatalf("after install: %+v", v)
	}
	wantStatus(t, e.install(t, "acme/demo", "1.0.0"), http.StatusConflict, "already_installed")
	e.gh.set("other/demo", "1.0.0", demoPackage("demo", "1.0.0", "/x"))
	wantStatus(t, e.install(t, "other/demo", "1.0.0"), http.StatusConflict, "id_taken")
	e.gh.set("acme/news", "1.0.0", demoPackage("news", "1.0.0", "/x"))
	wantStatus(t, e.install(t, "acme/news", "1.0.0"), http.StatusConflict, "id_taken")

	// Check: one GitHub request, no change.
	e.gh.set("acme/demo", "1.1.0", demoPackage("demo", "1.1.0", "/v2"))
	gen, before := e.cat.Generation(), e.gh.requests()
	res = e.do(t, http.MethodPost, "/api/plugins/demo/check", "")
	wantStatus(t, res, http.StatusOK, "")
	if !strings.Contains(res.Body.String(), `"versions":[{"version":"1.1.0","publishedAt":"2026-12-01T00:00:00Z"}]`) || e.gh.requests()-before != 1 || e.cat.Generation() != gen {
		t.Fatalf("check = %s", res.Body)
	}
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/nope/check", ""), http.StatusNotFound, "not_installed")

	// Update, then roll back: values follow the code in use.
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/demo/rollback", ""), http.StatusConflict, "no_previous")
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/demo/update", `{"version":"1.1.0","sha256":"`+digest(demoPackage("demo", "1.0.0", "/v1"))+`"}`), http.StatusConflict, "digest_changed")
	res = e.do(t, http.MethodPost, "/api/plugins/demo/update", `{"version":"1.1.0","sha256":"`+digest(demoPackage("demo", "1.1.0", "/v2"))+`"}`)
	wantStatus(t, res, http.StatusOK, "")
	if !strings.Contains(res.Body.String(), `"version":"1.1.0","previousVersion":"1.0.0"`) {
		t.Fatalf("update = %s", res.Body)
	}
	if v := cardValue(t, e); v.Value == nil || v.Value.Stat.Value != "/v2" {
		t.Fatalf("after update: %+v", v)
	}
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/demo/update", `{"version":"1.0.0","sha256":"`+digest(demoPackage("demo", "1.0.0", "/v1"))+`"}`), http.StatusConflict, "not_newer")
	res = e.do(t, http.MethodPost, "/api/plugins/demo/rollback", "")
	wantStatus(t, res, http.StatusOK, "")
	if !strings.Contains(res.Body.String(), `"version":"1.0.0","previousVersion":"1.1.0"`) {
		t.Fatalf("rollback = %s", res.Body)
	}
	if v := cardValue(t, e); v.Value == nil || v.Value.Stat.Value != "/v1" {
		t.Fatalf("after rollback: %+v", v)
	}

	// Remove: files and entry go, the card stays and is not installed.
	_, etag := e.cfg.Get()
	wantStatus(t, e.do(t, http.MethodDelete, "/api/plugins/demo", ""), http.StatusNoContent, "")
	if _, after := e.cfg.Get(); after != etag {
		t.Fatal("removing a plugin changed the config ETag")
	}
	if _, err := os.Stat(filepath.Join(e.dir, "plugins", "demo")); !os.IsNotExist(err) {
		t.Fatal("plugin files left")
	}
	if v := cardValue(t, e); v.Error == nil || v.Error.Code != integration.CodeNotInstalled {
		t.Fatalf("after remove: %+v", v)
	}
	if res := e.do(t, http.MethodGet, "/api/plugins", ""); !strings.Contains(res.Body.String(), `"plugins":[]`) {
		t.Fatalf("list = %s", res.Body)
	}
	wantStatus(t, e.do(t, http.MethodDelete, "/api/plugins/demo", ""), http.StatusNotFound, "not_installed")
}

func TestPluginListReportsBrokenPlugins(t *testing.T) {
	e := newPluginEnv(t, Options{}, true)
	e.gh.set("acme/demo", "1.0.0", demoPackage("demo", "1.0.0", "/v1"))
	wantStatus(t, e.install(t, "acme/demo", "1.0.0"), http.StatusCreated, "")
	if err := os.WriteFile(filepath.Join(e.dir, "plugins", "demo", "1.0.0.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := e.do(t, http.MethodGet, "/api/plugins", "")
	if !strings.Contains(res.Body.String(), `"error":"checksum_mismatch"`) {
		t.Fatalf("list = %s", res.Body)
	}
	e.cat.Swap(nil) // as with -no-plugins: installed but not served
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/demo/rollback", ""), http.StatusConflict, "no_previous")
	if err := os.WriteFile(filepath.Join(e.dir, "plugins", "demo", "1.0.0.json"), demoPackage("demo", "1.0.0", "/v1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := e.do(t, http.MethodGet, "/api/plugins", ""); !strings.Contains(res.Body.String(), `"error":"not_loaded"`) {
		t.Fatalf("list = %s", res.Body)
	}
}

func TestPluginChangesOneAtATime(t *testing.T) {
	e := newPluginEnv(t, Options{}, true)
	e.gh.set("acme/demo", "1.0.0", demoPackage("demo", "1.0.0", "/v1"))
	hold := make(chan struct{})
	e.gh.mu.Lock()
	e.gh.hold = hold
	e.gh.mu.Unlock()
	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- e.install(t, "acme/demo", "1.0.0") }()
	for e.gh.requests() < 2 { // the list, then the download that waits
		time.Sleep(time.Millisecond)
	}
	wantStatus(t, e.do(t, http.MethodDelete, "/api/plugins/demo", ""), http.StatusConflict, "busy")
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/demo/rollback", ""), http.StatusConflict, "busy")
	close(hold)
	wantStatus(t, <-done, http.StatusCreated, "")
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/demo/rollback", ""), http.StatusConflict, "no_previous")
}

func TestPluginPreviewsOneAtATime(t *testing.T) {
	e := newPluginEnv(t, Options{}, true)
	e.gh.set("acme/demo", "1.0.0", demoPackage("demo", "1.0.0", "/v1"))
	hold := make(chan struct{})
	e.gh.mu.Lock()
	e.gh.hold = hold
	e.gh.mu.Unlock()
	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"acme/demo"}`) }()
	for e.gh.requests() < 2 {
		time.Sleep(time.Millisecond)
	}
	before := e.gh.requests()
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"acme/demo"}`), http.StatusConflict, "busy")
	if e.gh.requests() != before {
		t.Fatal("a refused preview contacted GitHub")
	}
	close(hold)
	wantStatus(t, <-done, http.StatusOK, "")
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"acme/demo"}`), http.StatusOK, "")
}

// captureLog sends slog's default logger to a buffer for the test.
func captureLog(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestPluginDigestRefusalsAreLogged(t *testing.T) {
	logs := captureLog(t)
	e := newPluginEnv(t, Options{}, true)
	data := demoPackage("demo", "1.0.0", "/v1")
	e.gh.set("acme/demo", "1.0.0", data)
	wrong := strings.Repeat("0", 64)
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins", `{"source":"acme/demo","version":"1.0.0","sha256":"`+wrong+`"}`), http.StatusConflict, "digest_changed")
	line := logs.String()
	for _, want := range []string{"level=WARN", "digest_changed", "source=github.com/acme/demo", "version=1.0.0", "confirmed=" + wrong, "actual=" + digest(data), "by=admin", "via=session", "ip=10.0.0.1"} {
		if !strings.Contains(line, want) {
			t.Errorf("log lacks %q: %s", want, line)
		}
	}

	wantStatus(t, e.install(t, "acme/demo", "1.0.0"), http.StatusCreated, "")
	e.gh.set("acme/demo", "1.1.0", demoPackage("demo", "1.1.0", "/v2"))
	e.gh.digests = map[string]string{"1.1.0": wrong}
	wantStatus(t, e.do(t, http.MethodPost, "/api/plugins/demo/update", `{"version":"1.1.0","sha256":"`+digest(demoPackage("demo", "1.1.0", "/v2"))+`"}`), http.StatusBadGateway, "digest_mismatch")
	line = logs.String()
	for _, want := range []string{"digest_mismatch", "id=demo", "version=1.1.0", "listed=" + wrong, "actual=" + digest(demoPackage("demo", "1.1.0", "/v2"))} {
		if !strings.Contains(line, want) {
			t.Errorf("log lacks %q: %s", want, line)
		}
	}
}

func TestPluginPreviewMarksHostsAndTargets(t *testing.T) {
	e := newPluginEnv(t, Options{}, true)
	pkg := strings.Replace(string(demoPackage("demo", "1.0.0", "/v1")), `"hosts":["api.example.org"]`, `"hosts":["api.example.org","*.lan","192.168.1.1"]`, 1)
	// A second card with a fixed host that sends its "key" field in a header.
	pkg = strings.Replace(pkg, `}],
"i18n"`, `},{"type":"demo.fixed","labelKey":"card2","fields":[{"key":"key","type":"text","labelKey":"f.key"}],"view":"list","stat":false,"ttlSec":300,"w":1,"h":1,
"fetch":{"url":"https://api.example.org/x","headers":{"X-Key":"{{options.key}}"},"data":{"items":{"each":"/items","title":"/t"}}}}],
"i18n"`, 1)
	pkg = strings.Replace(pkg, `"f.server":"Server"`, `"f.server":"Server","card2":"Fixed","f.key":"API key"`, 1)
	e.gh.set("acme/demo", "1.0.0", []byte(pkg))

	res := e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"acme/demo"}`)
	wantStatus(t, res, http.StatusOK, "")
	var body struct {
		Plugin struct {
			HostRisks map[string]string `json:"hostRisks"`
			Cards     []struct {
				Type     string         `json:"type"`
				Host     string         `json:"host"`
				Scheme   string         `json:"scheme"`
				URLField *previewField  `json:"urlField"`
				Fields   []previewField `json:"fields"`
			} `json:"cards"`
			I18n map[string]map[string]string `json:"i18n"`
		} `json:"plugin"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	p := body.Plugin
	if len(p.HostRisks) != 2 || p.HostRisks["*.lan"] != plugin.RiskWildcard || p.HostRisks["192.168.1.1"] != plugin.RiskPrivate {
		t.Fatalf("hostRisks = %v", p.HostRisks)
	}
	if len(p.Cards) != 2 || p.Cards[0].URLField == nil || *p.Cards[0].URLField != (previewField{Key: "server", LabelKey: "f.server"}) || p.Cards[1].URLField != nil || p.Cards[0].Host != "" || p.Cards[0].Fields == nil || len(p.Cards[0].Fields) != 0 ||
		p.Cards[1].Host != "api.example.org" || p.Cards[1].Scheme != "https" || p.Cards[0].Scheme != "" || len(p.Cards[1].Fields) != 1 || p.Cards[1].Fields[0].Key != "key" || p.Cards[1].Fields[0].LabelKey != "f.key" {
		t.Fatalf("cards = %s", res.Body)
	}
	if p.I18n["en"]["f.key"] != "API key" || p.I18n["en"]["f.server"] != "Server" {
		t.Fatalf("i18n = %v", p.I18n)
	}
}

// connPackage is demoPackage "demo" with a connection whose secret goes where
// placement says (the "in" and "name" members of the secret spec).
func connPackage(version, placement string) []byte {
	pkg := string(demoPackage("demo", version, "/v1"))
	pkg = strings.Replace(pkg, `"fields":[{"key":"server","type":"url","labelKey":"f.server","required":true}]`,
		`"fields":[{"key":"server","type":"connection","labelKey":"f.conn","required":true}]`, 1)
	pkg = strings.Replace(pkg, `"url":"{{options.server}}/v1"`, `"url":"{{connection.url}}/v1","headers":{"X-Site":"{{connection.site}}"}`, 1)
	pkg = strings.Replace(pkg, `"i18n":{"en":{`, `"connection":{"labelKey":"conn","urlField":"url","fields":[`+
		`{"key":"url","type":"url","labelKey":"c.url","required":true},{"key":"site","type":"text","labelKey":"c.site"}],`+
		`"secret":{"labelKey":"c.key",`+placement+`}},"i18n":{"en":{"conn":"Demo server","c.url":"Address","c.site":"Site","c.key":"API key","f.conn":"Server",`, 1)
	return []byte(pkg)
}

// M8f AC6: the preview says where a plugin connection's requests and secret go.
func TestPluginPreviewShowsTheConnection(t *testing.T) {
	e := newPluginEnv(t, Options{}, true)
	e.gh.set("acme/demo", "1.0.0", connPackage("1.0.0", `"in":"header","name":"X-Api-Key"`))

	res := e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"acme/demo"}`)
	wantStatus(t, res, http.StatusOK, "")
	var body struct {
		Plugin struct {
			Cards []struct {
				Connection       bool           `json:"connection"`
				URLField         *previewField  `json:"urlField"`
				Fields           []previewField `json:"fields"`
				ConnectionFields []previewField `json:"connectionFields"`
			} `json:"cards"`
			Connection *previewConnection           `json:"connection"`
			I18n       map[string]map[string]string `json:"i18n"`
		} `json:"plugin"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	p := body.Plugin
	want := previewConnection{LabelKey: "conn", URLField: previewField{Key: "url", LabelKey: "c.url"},
		Secret: &previewSecret{LabelKey: "c.key", In: "header", Name: "X-Api-Key"}}
	if p.Connection == nil || p.Connection.LabelKey != want.LabelKey || p.Connection.URLField != want.URLField || p.Connection.Secret == nil || *p.Connection.Secret != *want.Secret {
		t.Fatalf("connection = %s", res.Body)
	}
	if len(p.Cards) != 1 || !p.Cards[0].Connection || p.Cards[0].URLField != nil || len(p.Cards[0].Fields) != 0 ||
		len(p.Cards[0].ConnectionFields) != 1 || p.Cards[0].ConnectionFields[0] != (previewField{Key: "site", LabelKey: "c.site"}) {
		t.Fatalf("cards = %s", res.Body)
	}
	for _, k := range []string{"conn", "c.url", "c.site", "c.key"} {
		if p.I18n["en"][k] == "" {
			t.Fatalf("i18n lacks %s: %v", k, p.I18n)
		}
	}
}

func TestPluginListHasHosts(t *testing.T) {
	e := newPluginEnv(t, Options{}, true)
	e.gh.set("acme/demo", "1.0.0", demoPackage("demo", "1.0.0", "/v1"))
	wantStatus(t, e.install(t, "acme/demo", "1.0.0"), http.StatusCreated, "")
	res := e.do(t, http.MethodGet, "/api/plugins", "")
	if !strings.Contains(res.Body.String(), `"hosts":["api.example.org"]`) {
		t.Fatalf("list = %s", res.Body)
	}
}

// #75 (D's warning): the install and update previews say where the secrets
// saved for this plugin id and source were sent, whatever is installed now:
// nothing (removed), a broken version, or one that dropped the secret.
func TestPluginPreviewHasSavedSecrets(t *testing.T) {
	acme := integration.PluginSecretSource("github.com/Acme/Demo")
	header := secrets.Placement{In: "header", Name: "x-api-key"}
	tests := []struct {
		name  string
		saved func(t *testing.T, s *secrets.Store)
		want  []secrets.Placement
	}{
		{name: "none saved", saved: func(*testing.T, *secrets.Store) {}, want: []secrets.Placement{}},
		{name: "saved in a header", want: []secrets.Placement{header}, saved: func(t *testing.T, s *secrets.Store) {
			mustSet(t, s.SetFrom("k1", "demo", acme, "https://a.lan", false, header, "v"))
			mustSet(t, s.SetFrom("k2", "demo", acme, "https://b.lan", false, header, "v"))
		}},
		{name: "saved before placements: unknown", want: []secrets.Placement{{}, header}, saved: func(t *testing.T, s *secrets.Store) {
			mustSet(t, s.SetFrom("k1", "demo", acme, "https://a.lan", false, secrets.Placement{}, "v"))
			mustSet(t, s.SetFrom("k2", "demo", acme, "https://b.lan", false, header, "v"))
		}},
		{name: "other source or plugin", want: []secrets.Placement{}, saved: func(t *testing.T, s *secrets.Store) {
			mustSet(t, s.SetFrom("k1", "demo", integration.PluginSecretSource("github.com/mallory/demo"), "https://a.lan", false, header, "v"))
			mustSet(t, s.SetFrom("k2", "other", acme, "https://a.lan", false, header, "v"))
			mustSet(t, s.Set("k3", "demo", "https://a.lan", false, "v"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sec := secrets.NewMemory()
			tt.saved(t, sec)
			e := newPluginEnv(t, Options{Secrets: sec}, true)
			e.gh.set("acme/demo", "1.0.0", connPackage("1.0.0", `"in":"query","name":"apikey"`))
			if got := previewSaved(t, e); !slices.Equal(got, tt.want) {
				t.Fatalf("savedSecrets = %v, want %v", got, tt.want)
			}
		})
	}
}

// (c): removing a plugin keeps its secrets, so reinstalling it from the same
// repository previews them.
func TestPluginPreviewAfterRemoveHasSavedSecrets(t *testing.T) {
	sec := secrets.NewMemory()
	header := secrets.Placement{In: "header", Name: "x-api-key"}
	e := newPluginEnv(t, Options{Secrets: sec}, true)
	e.gh.set("acme/demo", "1.0.0", connPackage("1.0.0", `"in":"header","name":"X-Api-Key"`))
	e.gh.set("acme/demo", "1.1.0", connPackage("1.1.0", `"in":"query","name":"apikey"`))
	wantStatus(t, e.install(t, "acme/demo", "1.0.0"), http.StatusCreated, "")
	mustSet(t, sec.SetFrom("k1", "demo", integration.PluginSecretSource("github.com/acme/demo"), "https://a.lan", false, header, "v"))
	wantStatus(t, e.do(t, http.MethodDelete, "/api/plugins/demo", ""), http.StatusNoContent, "")
	if got := previewSaved(t, e); !slices.Equal(got, []secrets.Placement{header}) {
		t.Fatalf("savedSecrets = %v", got)
	}
}

func mustSet(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// previewSaved previews acme/demo and returns its savedSecrets.
func previewSaved(t *testing.T, e *pluginEnv) []secrets.Placement {
	t.Helper()
	res := e.do(t, http.MethodPost, "/api/plugins/preview", `{"source":"acme/demo"}`)
	wantStatus(t, res, http.StatusOK, "")
	var body struct {
		Plugin struct {
			SavedSecrets []secrets.Placement `json:"savedSecrets"`
		} `json:"plugin"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Plugin.SavedSecrets == nil {
		t.Fatalf("no savedSecrets array: %s", res.Body)
	}
	return body.Plugin.SavedSecrets
}
