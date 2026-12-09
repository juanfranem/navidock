package tdarr

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const testKey = "tdarr-test-key-123"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct {
	method, path, key, body string
}

// upstream is a Tdarr server made of fixtures: GET /api/v2/status and the
// statistics query on POST /api/v2/cruddb (optionally under a sub-path).
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	status int
	body   []byte
	seen   []request
	// wantKey, when set, makes every request without it fail the test.
	wantKey string
}

func newUpstream(t *testing.T, wantKey string) *upstream {
	u := &upstream{t: t, wantKey: wantKey}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("x-api-key"), string(b)})
	status, body := u.status, u.body
	u.mu.Unlock()
	if got := r.Header.Get("x-api-key"); got != u.wantKey {
		u.t.Errorf("%s: x-api-key = %q, want %q", r.URL.Path, got, u.wantKey)
	}
	var file string
	switch p := strings.TrimPrefix(r.URL.Path, "/tdarr"); {
	case p == "/api/v2/status" && r.Method == http.MethodGet:
		file = "status.json"
	case p == "/api/v2/cruddb" && r.Method == http.MethodPost:
		file = "statistics.json"
	default:
		http.NotFound(w, r)
		return
	}
	if status == 0 {
		status = http.StatusOK
	}
	if body == nil {
		body = fixture(u.t, file)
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
	r.Header.Set("x-api-key", testKey)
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
	return secrets{"c1": {Integration: "tdarr", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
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

// AC5
func TestManifestIsValid(t *testing.T) {
	a := New()
	if _, err := integration.NewRegistry(a); err != nil {
		t.Fatal(err)
	}
	m := a.Manifest()
	if m.ID != "tdarr" || m.Category != integration.CategoryMedia || m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Category, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || len(c.Fields) != 1 || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	wantSecret := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "x-api-key", Optional: true}
	if c.Secret == nil || *c.Secret != wantSecret {
		t.Errorf("secret = %+v", c.Secret)
	}
	want := map[string]struct {
		ttl time.Duration
	}{
		"tdarr.queue":   {30 * time.Second},
		"tdarr.savings": {10 * time.Minute},
	}
	if len(m.Cards) != len(want) {
		t.Fatalf("cards = %+v", m.Cards)
	}
	for _, spec := range m.Cards {
		w, ok := want[spec.Type]
		if !ok || spec.View != "counts" || spec.TTL != w.ttl || integration.PrivateCard(m, spec) {
			t.Errorf("card = %+v, want %+v", spec, w)
		}
		keys := []string{spec.LabelKey, "connection", "url", "urlHelp", "key", "keyHelp",
			"transcodeQueue", "healthQueue", "errors", "spaceSaved", "transcoded"}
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
	{"not JSON", http.StatusOK, nil, integration.CodeInvalidResponse, 0},
	{"no fields", http.StatusOK, []byte(`{}`), integration.CodeInvalidResponse, 0},
	{"array", http.StatusOK, []byte(`[]`), integration.CodeInvalidResponse, 0},
	{"body over 1 MiB", http.StatusOK, []byte(`{"status":"good"` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
}

func override(t *testing.T, u *upstream, status int, body []byte) {
	t.Helper()
	if body == nil {
		body = fixture(t, "login-page.html")
	}
	u.set(func(u *upstream) { u.status, u.body = status, body })
}

// AC5
func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/tdarr/"} {
		u := newUpstream(t, testKey)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		reqs := u.requests()
		want := strings.TrimSuffix(path, "/") + "/api/v2/status"
		if len(reqs) != 1 || reqs[0].path != want || reqs[0].method != http.MethodGet {
			t.Errorf("%q: requests = %+v, want GET %s", path, reqs, want)
		}
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t, testKey)
			override(t, u, tt.status, tt.body)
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

// AC5: the key is optional; with one the host sends it only to its origin.
func TestKeyThroughHost(t *testing.T) {
	u := newUpstream(t, testKey)
	r := fetchThroughHost(t, cardOf(t, "tdarr.queue", u.srv.URL), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("with key: result = %+v", r)
	}

	// No secret bound: the fetch still runs, with no header.
	open := newUpstream(t, "")
	r = fetchThroughHost(t, cardOf(t, "tdarr.queue", open.srv.URL), secrets{})
	if r.Error != nil || r.Value == nil {
		t.Fatalf("without key: result = %+v", r)
	}
	// A secret saved for another origin is never sent here.
	other := newUpstream(t, testKey)
	r = fetchThroughHost(t, cardOf(t, "tdarr.queue", open.srv.URL), keyFor(t, other.srv.URL))
	if r.Error != nil {
		t.Fatalf("other origin: result = %+v", r)
	}
	if n := len(other.requests()); n != 0 {
		t.Errorf("requests to the other origin = %d", n)
	}
}

// AC6
func TestQueue(t *testing.T) {
	for _, path := range []string{"", "/tdarr"} {
		u := newUpstream(t, testKey)
		v, err := New().Fetch(context.Background(), cardOf(t, "tdarr.queue", u.srv.URL+path), env())
		if err != nil {
			t.Fatal(err)
		}
		want := `{"items":[{"labelKey":"transcodeQueue","value":37},{"labelKey":"healthQueue","value":12},{"labelKey":"errors","value":7}]}`
		if string(v.Data) != want {
			t.Errorf("data = %s, want %s", v.Data, want)
		}
		checked(t, "counts", v)
		reqs := u.requests()
		if len(reqs) != 1 || reqs[0].method != http.MethodPost || reqs[0].path != path+"/api/v2/cruddb" {
			t.Fatalf("requests = %+v", reqs)
		}
		if reqs[0].body != statsQuery {
			t.Errorf("body = %s", reqs[0].body)
		}
	}
}

// AC7
func TestSavings(t *testing.T) {
	u := newUpstream(t, testKey)
	v, err := New().Fetch(context.Background(), cardOf(t, "tdarr.savings", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"items":[{"labelKey":"spaceSaved","value":812},{"labelKey":"transcoded","value":1384}]}`
	if string(v.Data) != want {
		t.Errorf("data = %s, want %s", v.Data, want)
	}
	checked(t, "counts", v)

	// A negative difference (output larger than input) is shown as 0.
	override(t, u, 200, []byte(`{"sizeDiff":-3.2,"table2Count":4}`))
	v, err = New().Fetch(context.Background(), cardOf(t, "tdarr.savings", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"items":[{"labelKey":"spaceSaved","value":0},{"labelKey":"transcoded","value":4}]}`; string(v.Data) != want {
		t.Errorf("negative: data = %s, want %s", v.Data, want)
	}
}

// AC8
func TestFetchErrors(t *testing.T) {
	for _, typ := range []string{"tdarr.queue", "tdarr.savings"} {
		for _, tt := range errorCases {
			t.Run(typ+" "+tt.name, func(t *testing.T) {
				u := newUpstream(t, testKey)
				override(t, u, tt.status, tt.body)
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
	// Negative or missing counters are invalid.
	for _, body := range []string{`{"table1Count":-1,"table3Count":0,"table4Count":0,"table6Count":0}`, `{"table1Count":1}`} {
		u := newUpstream(t, testKey)
		override(t, u, 200, []byte(body))
		_, err := New().Fetch(context.Background(), cardOf(t, "tdarr.queue", u.srv.URL), env())
		if c, _ := code(err); c != integration.CodeInvalidResponse {
			t.Errorf("%s: code = %s", body, c)
		}
	}
	if _, err := New().Fetch(context.Background(), integration.Card{Type: "tdarr.nope"}, env()); err == nil {
		t.Error("unknown card type: want an error")
	}
}

func TestBaseURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"http://192.168.1.10:8265", "http://192.168.1.10:8265"},
		{"https://tdarr.example.com/t/?x=1#home", "https://tdarr.example.com/t"},
		{"http://user:pass@192.168.1.10:8265/", "http://192.168.1.10:8265"},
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
