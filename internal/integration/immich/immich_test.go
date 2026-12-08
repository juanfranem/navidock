package immich

import (
	"context"
	"encoding/json"
	"errors"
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

const testKey = "k3y-0123456789abcdefABCDEF"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct{ method, path, key, accept string }

// upstream is an Immich server made of fixtures: path (without a sub-path)
// -> answer. Every request must be a GET carrying the test key.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu      sync.Mutex
	status  int
	body    []byte
	fixture map[string]string
	seen    []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, status: http.StatusOK, fixture: map[string]string{
		"/api/server/statistics": "server-statistics.json",
		"/api/server/storage":    "server-storage.json",
		"/api/server/about":      "server-about.json",
	}}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("x-api-key"), r.Header.Get("Accept")})
	status, body := u.status, u.body
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("x-api-key"); got != testKey {
		u.t.Errorf("%s: x-api-key = %q, want the test key", r.URL.Path, got)
	}
	name, ok := u.fixture[strings.TrimPrefix(r.URL.Path, "/photos")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if body == nil {
		body = fixture(u.t, name)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

func (u *upstream) answer(status int, body []byte) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.status, u.body = status, body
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

func card(t *testing.T, typ, rawURL string) integration.Card {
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
	return secrets{"c1": {Integration: "immich", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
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

// AC1
func TestManifestIsValid(t *testing.T) {
	if _, err := integration.NewRegistry(New()); err != nil {
		t.Fatal(err)
	}
	m := New().Manifest()
	if m.ID != "immich" || m.Private {
		t.Errorf("manifest = %s private=%v", m.ID, m.Private)
	}
	c := m.Connection
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "x-api-key"}
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Secret == nil || *c.Secret != want {
		t.Fatalf("connection = %+v", c)
	}
	views := map[string]string{}
	for _, cs := range m.Cards {
		views[cs.Type] = cs.View
	}
	if len(views) != 2 || views["immich.stats"] != "counts" || views["immich.storage"] != "gauge" {
		t.Errorf("cards = %v", views)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"connection", "url", "urlHelp", "key", "keyHelp", "stats", "storage", "server",
			"stats.photos", "stats.videos", "stats.library", "storage.disk"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no text %s", loc, k)
			}
		}
	}
}

// AC2
func TestStats(t *testing.T) {
	for _, path := range []string{"", "/photos/"} {
		u := newUpstream(t)
		raw := u.srv.URL + path
		r := fetchThroughHost(t, card(t, "immich.stats", raw), keyFor(t, raw))
		if r.Error != nil || r.Value == nil {
			t.Fatalf("%q: result = %+v", path, r)
		}
		reqs := u.requests()
		want := strings.TrimSuffix(path, "/") + "/api/server/statistics"
		if len(reqs) != 1 || reqs[0].path != want || reqs[0].method != http.MethodGet || reqs[0].accept != "application/json" || reqs[0].key != testKey {
			t.Errorf("%q: requests = %+v, want GET %s", path, reqs, want)
		}
		const wantData = `{"items":[{"labelKey":"stats.photos","value":12345},{"labelKey":"stats.videos","value":321},{"labelKey":"stats.library","value":1200}]}`
		if string(r.Value.Data) != wantData || r.Value.Stat != nil {
			t.Errorf("%q: data = %s", path, r.Value.Data)
		}
		if _, err := integration.CheckValue("counts", false, *r.Value); err != nil {
			t.Errorf("CheckValue: %v", err)
		}
		if strings.Contains(string(r.Value.Data), "Example User") {
			t.Error("user names must not reach the value")
		}
	}
}

// AC3
func TestStorage(t *testing.T) {
	tests := []struct{ name, body, want string }{
		{"fixture", "", `{"items":[{"labelKey":"storage.disk","percent":40,"value":819.2,"unit":"GiB"}]}`},
		{"warning", `{"diskUseRaw":1073741824,"diskUsagePercentage":85.4}`, `{"items":[{"labelKey":"storage.disk","percent":85,"value":1,"unit":"GiB","level":"warning"}]}`},
		{"error", `{"diskUseRaw":0,"diskUsagePercentage":95}`, `{"items":[{"labelKey":"storage.disk","percent":95,"value":0,"unit":"GiB","level":"error"}]}`},
		{"clamped", `{"diskUseRaw":5,"diskUsagePercentage":130.2}`, `{"items":[{"labelKey":"storage.disk","percent":100,"value":0,"unit":"GiB","level":"error"}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			if tt.body != "" {
				u.answer(http.StatusOK, []byte(tt.body))
			}
			v, err := New().Fetch(context.Background(), card(t, "immich.storage", u.srv.URL), env())
			if err != nil {
				t.Fatal(err)
			}
			if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/api/server/storage" {
				t.Errorf("requests = %+v", reqs)
			}
			if string(v.Data) != tt.want {
				t.Errorf("data = %s\nwant   %s", v.Data, tt.want)
			}
			if _, err := integration.CheckValue("gauge", false, v); err != nil {
				t.Errorf("CheckValue: %v", err)
			}
		})
	}
}

type errCase struct {
	name   string
	status int
	body   []byte
	code   string
	up     int
}

func errorCases(t *testing.T) []errCase {
	return []errCase{
		{"401", 401, []byte(`{}`), integration.CodeUpstreamUnauthorized, 401},
		{"403 missing permission", 403, []byte(`{"message":"Missing required permission: server.statistics"}`), integration.CodeUpstreamUnauthorized, 403},
		{"404", 404, []byte(`{}`), integration.CodeUpstreamStatus, 404},
		{"500", 500, []byte(`{}`), integration.CodeUpstreamStatus, 500},
		{"login page", 200, fixture(t, "login-page.html"), integration.CodeInvalidResponse, 0},
		{"JSON array", 200, []byte(`[]`), integration.CodeInvalidResponse, 0},
		{"over 1 MiB", 200, []byte(`{"photos":1` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
	}
}

// AC4
func TestFetchErrors(t *testing.T) {
	for _, typ := range []string{"immich.stats", "immich.storage"} {
		for _, tt := range errorCases(t) {
			t.Run(typ+" "+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				u.answer(tt.status, tt.body)
				_, err := New().Fetch(context.Background(), card(t, typ, u.srv.URL), env())
				if c, s := code(err); c != tt.code || s != tt.up {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.up)
				}
			})
		}
	}
	for name, body := range map[string][]byte{
		"statistics incomplete": fixture(t, "server-statistics-incomplete.json"),
		"statistics negative":   []byte(`{"photos":-1,"videos":0,"usage":0}`),
		"storage no percentage": []byte(`{"diskUseRaw":1}`),
	} {
		t.Run(name, func(t *testing.T) {
			u := newUpstream(t)
			u.answer(200, body)
			typ := "immich.stats"
			if strings.HasPrefix(name, "storage") {
				typ = "immich.storage"
			}
			_, err := New().Fetch(context.Background(), card(t, typ, u.srv.URL), env())
			if c, _ := code(err); c != integration.CodeInvalidResponse {
				t.Errorf("err = %v, want invalid_response", err)
			}
		})
	}
}

func TestNotConfigured(t *testing.T) {
	_, err := New().Fetch(context.Background(), integration.Card{Type: "immich.stats", Options: json.RawMessage(`{}`)}, env())
	if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("err = %v", err)
	}
}

func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env()); err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/api/server/about" || reqs[0].method != http.MethodGet {
		t.Errorf("requests = %+v", reqs)
	}
	for _, tt := range errorCases(t) {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.answer(tt.status, tt.body)
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.up {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.up)
			}
		})
	}
}

func TestTestConnectionThroughHost(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	s := keyFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), conn(t, u.srv.URL), New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].key != testKey {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                 secrets{},
		"secret for another origin": keyFor(t, other.srv.URL),
	} {
		r := fetchThroughHost(t, card(t, "immich.stats", u.srv.URL), src)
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
	var foreignKeys []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreignKeys = append(foreignKeys, r.Header.Get("x-api-key"))
		mu.Unlock()
		_, _ = w.Write(fixture(t, "server-statistics.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	r := fetchThroughHost(t, card(t, "immich.stats", u.srv.URL), keyFor(t, u.srv.URL))
	if r.Error != nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreignKeys) != 1 || foreignKeys[0] != "" {
		t.Errorf("other host saw keys %q, want one request without a key", foreignKeys)
	}
}
