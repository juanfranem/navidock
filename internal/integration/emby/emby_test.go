package emby

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const testKey = "0f1e2d3c4b5a69788796a5b4c3d2e1f0"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// request is what the test server saw.
type request struct {
	method, path, token, accept string
	query                       url.Values
}

// upstream is an Emby server made of fixtures. Every request must be a GET
// carrying the test key under /emby (or /media/emby, a reverse proxy's
// sub-path).
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu sync.Mutex
	// fixtures and statuses by route name: items, info, sessions, folders.
	files    map[string]string
	statuses map[string]int
	// counts is TotalRecordCount by ParentId; a missing id answers 500.
	counts map[string]int
	// body, when set, replaces the fixture of every route.
	body []byte
	seen []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t,
		files: map[string]string{"items": "items-mixed.json", "info": "system-info.json",
			"sessions": "sessions.json", "folders": "media-folders.json"},
		statuses: map[string]int{},
		counts:   map[string]int{"4": 120, "5": 34, "6": 560, "7": 3},
	}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("X-Emby-Token"), r.Header.Get("Accept"), r.URL.Query()})
	files, statuses, counts, body := u.files, u.statuses, u.counts, u.body
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("X-Emby-Token"); got != testKey {
		u.t.Errorf("%s: X-Emby-Token = %q, want the test key", r.URL.Path, got)
	}
	route := ""
	switch strings.TrimPrefix(r.URL.Path, "/media") {
	case "/emby/Items":
		route = "items"
		if id := r.URL.Query().Get("ParentId"); id != "" {
			n, ok := counts[id]
			if !ok {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"Items":[],"TotalRecordCount":` + itoa(n) + `}`))
			return
		}
	case "/emby/System/Info":
		route = "info"
	case "/emby/Sessions":
		route = "sessions"
	case "/emby/Library/MediaFolders":
		route = "folders"
	default:
		http.NotFound(w, r)
		return
	}
	status := statuses[route]
	if status == 0 {
		status = http.StatusOK
	}
	if body == nil {
		body = fixture(u.t, files[route])
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

func (u *upstream) set(f func(u *upstream)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(u)
}

// conn resolves a connection to rawURL as the server does.
func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func cardOf(t *testing.T, typ, rawURL, options string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: typ, Options: json.RawMessage(options), Connection: &c}
}

// withKey stands in for the host's injector in tests that call Fetch
// directly: it adds the key to every request.
type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Emby-Token", testKey)
	return k.base.RoundTrip(r)
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	c.Transport = withKey{c.Transport}
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func code(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

// secrets is an in-memory integration.SecretSource.
type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "emby", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
}

// fetchThroughHost runs a fetch the way the server does: through the
// Fetcher, which injects the key (ADR 0023).
func fetchThroughHost(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

// errCase is an upstream answer and the error it maps to.
type errCase struct {
	name    string
	status  int
	fixture string
	body    []byte
	code    string
	upCode  int
}

// errorCases are the answers every request maps to errors.
var errorCases = []errCase{
	{"401", http.StatusUnauthorized, "items-empty.json", nil, integration.CodeUpstreamUnauthorized, 401},
	{"403", http.StatusForbidden, "items-empty.json", nil, integration.CodeUpstreamUnauthorized, 403},
	{"404", http.StatusNotFound, "items-empty.json", nil, integration.CodeUpstreamStatus, 404},
	{"500", http.StatusInternalServerError, "items-empty.json", nil, integration.CodeUpstreamStatus, 500},
	{"login page with 200", http.StatusOK, "login-page.html", nil, integration.CodeInvalidResponse, 0},
	{"body over 1 MiB", http.StatusOK, "", []byte(`{"Items":[]` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
}

func TestManifestIsValid(t *testing.T) {
	e := New()
	if _, err := integration.NewRegistry(e); err != nil {
		t.Fatal(err)
	}
	m := e.Manifest()
	if m.ID != "emby" || m.Category != integration.CategoryMedia || m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Category, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Origin != "" ||
		len(c.Fields) != 1 || c.Fields[0].Key != "url" || c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	wantSecret := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "X-Emby-Token"}
	if c.Secret == nil || *c.Secret != wantSecret {
		t.Errorf("secret = %+v", c.Secret)
	}
	want := map[string]struct {
		view string
		stat bool
		ttl  time.Duration
	}{
		"emby.latest":      {"list", false, 10 * time.Minute},
		"emby.now-playing": {"progress", true, 30 * time.Second},
		"emby.libraries":   {"counts", false, 30 * time.Minute},
	}
	if len(m.Cards) != len(want) {
		t.Fatalf("cards = %+v", m.Cards)
	}
	for _, spec := range m.Cards {
		w, ok := want[spec.Type]
		if !ok || spec.View != w.view || spec.Stat != w.stat || spec.TTL != w.ttl || spec.Private {
			t.Errorf("card = %+v, want %+v", spec, w)
		}
		if len(spec.Fields) == 0 || spec.Fields[0].Key != "connection" || !spec.Fields[0].Required {
			t.Errorf("%s: first field = %+v", spec.Type, spec.Fields)
		}
		// Every label and help key exists in both languages.
		keys := []string{spec.LabelKey}
		for _, f := range spec.Fields {
			keys = append(keys, f.LabelKey, f.HelpKey)
			for _, ch := range f.Choices {
				keys = append(keys, ch.LabelKey)
			}
		}
		for _, loc := range []string{"en", "es"} {
			for _, k := range keys {
				if k != "" && m.I18n[loc][k] == "" {
					t.Errorf("%s: no text for %q", loc, k)
				}
			}
		}
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"connection", "url", "urlHelp", "key", "keyHelp"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
	if keyHelp := m.I18n["en"]["keyHelp"]; !strings.Contains(keyHelp, "API Keys") {
		t.Errorf("keyHelp = %q", keyHelp)
	}
}

func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/media/"} {
		u := newUpstream(t)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		reqs := u.requests()
		want := strings.TrimSuffix(path, "/") + "/emby/System/Info"
		if len(reqs) != 1 || reqs[0].path != want || reqs[0].method != http.MethodGet || reqs[0].accept != "application/json" {
			t.Errorf("%q: requests = %+v, want GET %s", path, reqs, want)
		}
	}
	cases := append(errorCases, errCase{"JSON array", http.StatusOK, "", []byte(`[]`), integration.CodeInvalidResponse, 0})
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.statuses["info"], u.files["info"], u.body = tt.status, tt.fixture, tt.body })
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

func TestKeyThroughHost(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	c := conn(t, u.srv.URL)
	s := keyFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), c, New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].token != testKey {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                  secrets{},
		"secret for another origin":  keyFor(t, other.srv.URL),
		"secret for another service": secrets{"c1": {Integration: "aemet", Origin: conn(t, u.srv.URL).Origin, Value: testKey, Rev: "1"}},
	} {
		r := fetchThroughHost(t, cardOf(t, "emby.latest", u.srv.URL, `{"connection":"c1"}`), src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
	}
	if reqs := append(u.requests(), other.requests()...); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

func TestRedirectToAnotherHostCarriesNoKey(t *testing.T) {
	var mu sync.Mutex
	var foreign []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, token: r.Header.Get("X-Emby-Token")})
		mu.Unlock()
		_, _ = w.Write(fixture(t, "items-empty.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != testKey {
			t.Errorf("own origin: X-Emby-Token = %q", r.Header.Get("X-Emby-Token"))
		}
		http.Redirect(w, r, other.URL+"/emby/Items?"+r.URL.RawQuery, http.StatusFound)
	})
	r := fetchThroughHost(t, cardOf(t, "emby.latest", u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0].method != http.MethodGet || foreign[0].token != "" {
		t.Fatalf("other host saw %+v, want one GET without the key", foreign)
	}
}

func TestBaseURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"http://192.168.1.10:8096", "http://192.168.1.10:8096"},
		{"http://192.168.1.10:8096/", "http://192.168.1.10:8096"},
		{"https://media.example.com/media/?x=1#home", "https://media.example.com/media"},
		{"http://user:pass@192.168.1.10:8096", "http://192.168.1.10:8096"},
	}
	for _, tt := range tests {
		c := conn(t, tt.in)
		got, err := baseURL(&c)
		if err != nil || got.String() != tt.want {
			t.Errorf("%q: %v %v, want %s", tt.in, got, err, tt.want)
		}
	}
	if _, err := baseURL(nil); err == nil {
		t.Error("no connection: want an error")
	}
	if !reflect.DeepEqual(apiPrefix, "emby") {
		t.Errorf("apiPrefix = %q", apiPrefix)
	}
}
