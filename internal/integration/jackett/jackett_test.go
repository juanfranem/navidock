package jackett

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const testKey = "0123456789abcdef0123456789abcdef"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct {
	method, path, query string
}

// upstream is a Jackett server made of fixtures; it answers only
// GET /api/v2.0/indexers (optionally under a sub-path).
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	status int
	body   []byte
	seen   []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.URL.RawQuery})
	status, body := u.status, u.body
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if r.URL.Query().Get("apikey") != testKey {
		u.t.Errorf("apikey = %q", r.URL.Query().Get("apikey"))
	}
	if strings.TrimPrefix(r.URL.Path, "/jackett") != "/api/v2.0/indexers" {
		http.NotFound(w, r)
		return
	}
	if status == 0 {
		status = http.StatusOK
	}
	if body == nil {
		body = fixture(u.t, "indexers.json")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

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

func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func cardOf(t *testing.T, typ, rawURL string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: typ, Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}
}

// withKey stands in for the host's injector in tests that call Fetch directly.
type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	q := r.URL.Query()
	q.Set("apikey", testKey)
	r.URL.RawQuery = q.Encode()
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

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "jackett", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
}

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

func checked(t *testing.T, view string, v integration.Value) {
	t.Helper()
	got, err := integration.CheckValueWith(view, false, v, New().Manifest().I18n["en"])
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(got.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, got.Data)
	}
}

// AC1
func TestManifestIsValid(t *testing.T) {
	j := New()
	if _, err := integration.NewRegistry(j); err != nil {
		t.Fatal(err)
	}
	m := j.Manifest()
	if m.ID != "jackett" || m.Category != integration.CategoryArr || m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Category, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || len(c.Fields) != 1 || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	wantSecret := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInQuery, Name: "apikey"}
	if c.Secret == nil || *c.Secret != wantSecret {
		t.Errorf("secret = %+v", c.Secret)
	}
	want := map[string]struct {
		view    string
		ttl     time.Duration
		private bool
	}{
		"jackett.summary":  {"counts", 5 * time.Minute, false},
		"jackett.indexers": {"status", 5 * time.Minute, true},
	}
	if len(m.Cards) != len(want) {
		t.Fatalf("cards = %+v", m.Cards)
	}
	for _, spec := range m.Cards {
		w, ok := want[spec.Type]
		if !ok || spec.View != w.view || spec.TTL != w.ttl || integration.PrivateCard(m, spec) != w.private {
			t.Errorf("card = %+v, want %+v", spec, w)
		}
		keys := []string{spec.LabelKey, "connection", "url", "urlHelp", "key", "keyHelp", "configured", "withErrors"}
		for _, f := range spec.Fields {
			keys = append(keys, f.LabelKey, f.HelpKey)
		}
		for _, loc := range []string{"en", "es"} {
			for _, k := range keys {
				if k != "" && m.I18n[loc][k] == "" {
					t.Errorf("%s: no text for %q", loc, k)
				}
			}
		}
	}
}

var errorCases = []struct {
	name   string
	status int
	body   []byte
	code   string
	upCode int
}{
	{"401", http.StatusUnauthorized, []byte(`{}`), integration.CodeUpstreamUnauthorized, 401},
	{"403", http.StatusForbidden, []byte(`{}`), integration.CodeUpstreamUnauthorized, 403},
	{"404", http.StatusNotFound, []byte(`{}`), integration.CodeUpstreamStatus, 404},
	{"500", http.StatusInternalServerError, []byte(`{}`), integration.CodeUpstreamStatus, 500},
	{"login page with 200", http.StatusOK, nil, integration.CodeInvalidResponse, 0},
	{"object, not array", http.StatusOK, []byte(`{}`), integration.CodeInvalidResponse, 0},
	{"body over 1 MiB", http.StatusOK, []byte(`[]` + strings.Repeat(" ", maxBodyBytes)), integration.CodeInvalidResponse, 0},
}

// AC2
func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/jackett/"} {
		u := newUpstream(t)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		reqs := u.requests()
		wantPath := strings.TrimSuffix(path, "/") + "/api/v2.0/indexers"
		if len(reqs) != 1 || reqs[0].path != wantPath || reqs[0].method != http.MethodGet {
			t.Errorf("%q: requests = %+v, want GET %s", path, reqs, wantPath)
		}
		q, _ := url.ParseQuery(reqs[0].query)
		if q.Get("configured") != "true" {
			t.Errorf("query = %q", reqs[0].query)
		}
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			body := tt.body
			if body == nil {
				body = fixture(t, "login-page.html")
			}
			u.set(func(u *upstream) { u.status, u.body = tt.status, body })
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
	if err := New().TestConnection(context.Background(), integration.Connection{Options: json.RawMessage(`{"url":"ftp://x"}`)}, env()); err == nil {
		t.Error("bad address: want an error")
	} else if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("code = %s", c)
	}
}

// AC2
func TestKeyThroughHost(t *testing.T) {
	u := newUpstream(t)
	r := fetchThroughHost(t, cardOf(t, "jackett.summary", u.srv.URL), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	if len(u.requests()) != 1 {
		t.Errorf("requests = %+v", u.requests())
	}

	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                 secrets{},
		"secret for another origin": keyFor(t, other.srv.URL),
	} {
		r := fetchThroughHost(t, cardOf(t, "jackett.summary", u.srv.URL), src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
	}
	if n := len(u.requests()) + len(other.requests()); n != 1 {
		t.Errorf("requests = %d, want only the first", n)
	}
}

// AC3
func TestSummary(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "jackett.summary", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"items":[{"labelKey":"configured","value":4},{"labelKey":"withErrors","value":2}]}`
	if string(v.Data) != want {
		t.Errorf("data = %s, want %s", v.Data, want)
	}
	checked(t, "counts", v)
}

// AC4
func TestIndexers(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "jackett.indexers", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"items":[` +
		`{"name":"Broken One","state":"error"},` +
		`{"name":"Zeta Tracker","state":"error"},` +
		`{"name":"Alpha Tracker","state":"ok"},` +
		`{"name":"Example Hub","state":"ok"}]}`
	if string(v.Data) != want {
		t.Errorf("data =\n%s\nwant\n%s", v.Data, want)
	}
	if strings.Contains(string(v.Data), "timed out") || strings.Contains(string(v.Data), testKey) {
		t.Error("upstream error text or key in the value")
	}
	checked(t, "status", v)

	// Over the view's limit: cut, still valid.
	var many []map[string]any
	for i := range 60 {
		many = append(many, map[string]any{"id": "x", "name": "Indexer " + string(rune('A'+i%26)) + string(rune('a'+i/26)), "configured": true})
	}
	body, _ := json.Marshal(many)
	u.set(func(u *upstream) { u.body = body })
	v, err = New().Fetch(context.Background(), cardOf(t, "jackett.indexers", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	var d struct{ Items []json.RawMessage }
	_ = json.Unmarshal(v.Data, &d)
	if len(d.Items) != maxRows {
		t.Errorf("rows = %d, want %d", len(d.Items), maxRows)
	}
	checked(t, "status", v)
}

// AC4: guests never get the private card.
func TestIndexersArePrivate(t *testing.T) {
	m := New().Manifest()
	for _, spec := range m.Cards {
		if spec.Type == "jackett.indexers" && !integration.PrivateCard(m, spec) {
			t.Error("jackett.indexers must be private")
		}
	}
}

// AC8
func TestFetchErrors(t *testing.T) {
	for _, typ := range []string{"jackett.summary", "jackett.indexers"} {
		for _, tt := range errorCases {
			t.Run(typ+" "+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				body := tt.body
				if body == nil {
					body = fixture(t, "login-page.html")
				}
				u.set(func(u *upstream) { u.status, u.body = tt.status, body })
				_, err := New().Fetch(context.Background(), cardOf(t, typ, u.srv.URL), env())
				if c, s := code(err); c != tt.code || s != tt.upCode {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
				}
			})
		}
		_, err := New().Fetch(context.Background(), integration.Card{Type: typ, Options: json.RawMessage(`{}`)}, env())
		if c, _ := code(err); c != integration.CodeNotConfigured {
			t.Errorf("%s: no connection: code = %s", typ, c)
		}
	}
	if _, err := New().Fetch(context.Background(), integration.Card{Type: "jackett.nope"}, env()); err == nil {
		t.Error("unknown card type: want an error")
	}
}

func TestBaseURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"http://192.168.1.10:9117", "http://192.168.1.10:9117"},
		{"http://192.168.1.10:9117/", "http://192.168.1.10:9117"},
		{"https://tv.example.com/jackett/?x=1#home", "https://tv.example.com/jackett"},
		{"http://user:pass@192.168.1.10:9117", "http://192.168.1.10:9117"},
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
}
