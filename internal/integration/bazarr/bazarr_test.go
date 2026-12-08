package bazarr

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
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

type request struct {
	method, path, key, accept string
}

// upstream is a Bazarr made of the fixtures, also under the /bazarr base
// URL. Every request must be a GET. set replaces a route's answer.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu       sync.Mutex
	seen     []request
	override map[string]answer
}

type answer struct {
	status int
	body   string
}

var routes = map[string]string{
	"/api/system/status": "system-status.json",
	"/api/system/health": "health.json",
	"/api/badges":        "badges.json",
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, override: map[string]answer{}}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("X-API-KEY"), r.Header.Get("Accept")})
		a, overridden := u.override[r.URL.Path]
		u.mu.Unlock()
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-API-KEY") != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if overridden {
			if a.status != 0 {
				w.WriteHeader(a.status)
			}
			_, _ = w.Write([]byte(a.body))
			return
		}
		name, ok := routes[strings.TrimPrefix(r.URL.Path, "/bazarr")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(fixture(t, name))
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) set(path string, a answer) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.override[path] = a
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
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

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "bazarr", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
}

func fetch(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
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

func direct(t *testing.T, c integration.Card) (integration.Value, error) {
	t.Helper()
	hc := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	hc.Transport = withKey{hc.Transport}
	return New().Fetch(context.Background(), c, integration.Env{HTTP: hc})
}

type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-API-KEY", testKey)
	return k.base.RoundTrip(r)
}

func sameAsChecked(t *testing.T, c integration.Card, checked *integration.Value) {
	t.Helper()
	v, err := direct(t, c)
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != string(checked.Data) || !reflect.DeepEqual(v.Stat, checked.Stat) {
		t.Fatalf("Fetch %s %+v\nchecked %s %+v", v.Data, v.Stat, checked.Data, checked.Stat)
	}
}

func TestManifestIsValid(t *testing.T) {
	m := New().Manifest()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		view string
		stat bool
		ttl  time.Duration
	}{
		"bazarr.health": {"list", true, 5 * time.Minute},
		"bazarr.wanted": {"counts", false, 15 * time.Minute},
	}
	if len(m.Cards) != len(want) {
		t.Fatalf("cards = %d", len(m.Cards))
	}
	for _, c := range m.Cards {
		w, ok := want[c.Type]
		if !ok || c.View != w.view || c.Stat != w.stat || c.TTL != w.ttl {
			t.Errorf("%s: view %s stat %v ttl %v; want %+v", c.Type, c.View, c.Stat, c.TTL, w)
		}
		if _, _, ok := reg.Lookup(c.Type); !ok {
			t.Errorf("%s not registered", c.Type)
		}
		if problems := integration.ValidateOptions(c.Fields, json.RawMessage(`{}`), "options"); len(problems) == 0 {
			t.Errorf("%s: the connection is not required", c.Type)
		}
	}
	cs := m.Connection
	if m.ID != "bazarr" || cs.URLField != "url" || !cs.InsecureTLS || cs.Secret == nil ||
		cs.Secret.In != integration.SecretInHeader || cs.Secret.Name != "X-API-KEY" {
		t.Fatalf("connection = %+v %+v", cs, cs.Secret)
	}
	if len(cs.Fields) != 1 || cs.Fields[0].Key != "url" || !cs.Fields[0].Required {
		t.Fatalf("fields = %+v", cs.Fields)
	}
}

func TestTexts(t *testing.T) {
	m := New().Manifest()
	keys := []string{m.Connection.LabelKey, m.Connection.Secret.LabelKey, m.Connection.Secret.HelpKey,
		"wanted.episodes", "wanted.movies", "wanted.providers"}
	for _, f := range m.Connection.Fields {
		keys = append(keys, f.LabelKey, f.HelpKey)
	}
	for _, c := range m.Cards {
		keys = append(keys, c.LabelKey)
		for _, f := range c.Fields {
			keys = append(keys, f.LabelKey, f.HelpKey)
		}
	}
	for _, lang := range []string{"en", "es"} {
		for _, k := range keys {
			if k != "" && strings.TrimSpace(m.I18n[lang][k]) == "" {
				t.Errorf("%s: no text for %q", lang, k)
			}
		}
	}
	if m.I18n["en"]["wanted"] != "Bazarr: wanted" || m.I18n["es"]["health"] != "Bazarr: estado" {
		t.Fatalf("names = %q, %q", m.I18n["en"]["wanted"], m.I18n["es"]["health"])
	}
}

// AC4
func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	c := conn(t, u.srv.URL+"/bazarr/")
	s := keyFor(t, u.srv.URL)["c1"]
	spec := New().Manifest().Connection.Secret
	test := func() *integration.ErrorInfo {
		return f.TestConnection(context.Background(), New(), c, spec, &s)
	}
	if info := test(); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/bazarr/api/system/status" || reqs[0].key != testKey ||
		reqs[0].accept != "application/json" {
		t.Fatalf("requests = %+v", reqs)
	}
	wrong := integration.Secret{Integration: "bazarr", Origin: c.Origin, Value: "wrong", Rev: "1"}
	if info := f.TestConnection(context.Background(), New(), c, spec, &wrong); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong key = %+v", info)
	}
	for _, tt := range []struct {
		a    answer
		code string
	}{
		{answer{body: `{"data":[]}`}, integration.CodeInvalidResponse},
		{answer{body: `{"bazarr_version":"1"}`}, integration.CodeInvalidResponse},
		{answer{body: `<html>login</html>`}, integration.CodeInvalidResponse},
		{answer{status: http.StatusInternalServerError, body: `{}`}, integration.CodeUpstreamStatus},
	} {
		u.set("/bazarr/api/system/status", tt.a)
		if info := test(); info == nil || info.Code != tt.code {
			t.Errorf("%+v: test = %+v, want %s", tt.a, info, tt.code)
		}
	}
}

// AC4
func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	for _, typ := range []string{"bazarr.health", "bazarr.wanted"} {
		r := fetch(t, card(t, typ, u.srv.URL), secrets{})
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", typ, r.Error)
		}
	}
	if reqs := u.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

// AC5
func TestHealth(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "bazarr.health", u.srv.URL), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "2" || r.Value.Stat.Label != "" {
		t.Fatalf("stat = %+v", r.Value.Stat)
	}
	var d arr.ListData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	want := []arr.ListItem{
		{Title: "Bazarr doesn't have write permission to this directory.", Source: "/media/tv", Level: "warning"},
		{Title: "Harbor Lights has no languages profile.", Source: "Missing languages profile", Level: "warning"},
	}
	if !reflect.DeepEqual(d.Items, want) {
		t.Fatalf("items = %+v", d.Items)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/api/system/health" || reqs[0].method != http.MethodGet {
		t.Fatalf("requests = %+v", reqs)
	}
	sameAsChecked(t, card(t, "bazarr.health", u.srv.URL), r.Value)

	// No issues: an empty list and a zero stat.
	u.set("/api/system/health", answer{body: `{"data":[]}`})
	v, err := direct(t, card(t, "bazarr.health", u.srv.URL))
	if err != nil || string(v.Data) != `{"items":[]}` || v.Stat == nil || v.Stat.Value != "0" {
		t.Fatalf("empty = %s %+v %v", v.Data, v.Stat, err)
	}
}

// AC5, AC6
func TestInvalid(t *testing.T) {
	for _, tt := range []struct{ typ, path, body string }{
		{"bazarr.health", "/api/system/health", `[]`},
		{"bazarr.health", "/api/system/health", `{"data":{}}`},
		{"bazarr.health", "/api/system/health", `{}`},
		{"bazarr.health", "/api/system/health", `{"data":[`},
		{"bazarr.wanted", "/api/badges", `{"episodes":1,"movies":2}`},
		{"bazarr.wanted", "/api/badges", `{"episodes":-1,"movies":2,"providers":0}`},
		{"bazarr.wanted", "/api/badges", `{"episodes":"1","movies":2,"providers":0}`},
		{"bazarr.wanted", "/api/badges", `[]`},
		{"bazarr.wanted", "/api/badges", strings.Repeat(" ", arr.MaxBodyBytes+1) + `{}`},
	} {
		u := newUpstream(t)
		u.set(tt.path, answer{body: tt.body})
		_, err := direct(t, card(t, tt.typ, u.srv.URL))
		var e *integration.Error
		if !errors.As(err, &e) || e.Code != integration.CodeInvalidResponse {
			t.Errorf("%s %.40s: err = %v", tt.typ, tt.body, err)
		}
	}
}

// AC6
func TestWanted(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "bazarr.wanted", u.srv.URL+"/bazarr"), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	if r.Value.Stat != nil {
		t.Fatalf("stat = %+v; want none", r.Value.Stat)
	}
	var d integration.CountsData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	base := u.srv.URL + "/bazarr"
	want := []integration.CountItem{
		{LabelKey: "wanted.episodes", Value: 37, URL: base + "/wanted/series"},
		{LabelKey: "wanted.movies", Value: 4, URL: base + "/wanted/movies"},
		{LabelKey: "wanted.providers", Value: 1, URL: base + "/system/providers"},
	}
	if !reflect.DeepEqual(d.Items, want) {
		t.Fatalf("items = %+v", d.Items)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/bazarr/api/badges" || reqs[0].accept != "application/json" {
		t.Fatalf("requests = %+v", reqs)
	}
	sameAsChecked(t, card(t, "bazarr.wanted", u.srv.URL+"/bazarr"), r.Value)
}

func TestStatuses(t *testing.T) {
	for status, code := range map[int]string{
		http.StatusTooManyRequests:     integration.CodeUpstreamRateLimited,
		http.StatusNotFound:            integration.CodeUpstreamStatus,
		http.StatusInternalServerError: integration.CodeUpstreamStatus,
	} {
		u := newUpstream(t)
		u.set("/api/badges", answer{status: status, body: `{}`})
		_, err := direct(t, card(t, "bazarr.wanted", u.srv.URL))
		var e *integration.Error
		if !errors.As(err, &e) || e.Code != code {
			t.Errorf("%d: err = %v, want %s", status, err, code)
		}
	}
}

func TestNotConfigured(t *testing.T) {
	for _, c := range []integration.Card{
		{Type: "bazarr.health", Options: json.RawMessage(`{}`)},
		card(t, "bazarr.other", "http://127.0.0.1:1"),
	} {
		_, err := direct(t, c)
		var e *integration.Error
		if !errors.As(err, &e) || e.Code != integration.CodeNotConfigured {
			t.Errorf("%s: err = %v", c.Type, err)
		}
	}
}
