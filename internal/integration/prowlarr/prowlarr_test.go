package prowlarr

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

const testKey = "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d"

// now is the fixtures' "now": indexer 2 is blocked until 13:00, indexer 3
// was blocked until 09:00.
var now = time.Date(2026, 12, 8, 10, 30, 0, 0, time.UTC)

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

// upstream is a Prowlarr made of the fixtures, also under the /prowlarr
// URL Base. Every request must be a GET. override replaces a route's body.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu       sync.Mutex
	seen     []request
	override map[string]string
}

var routes = map[string]string{
	"/api/v1/system/status": "system-status.json",
	"/api/v1/health":        "health.json",
	"/api/v1/indexer":       "indexer.json",
	"/api/v1/indexerstatus": "indexerstatus.json",
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, override: map[string]string{}}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("X-Api-Key"), r.Header.Get("Accept")})
		body, overridden := u.override[r.URL.Path]
		u.mu.Unlock()
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Api-Key") != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if overridden {
			_, _ = w.Write([]byte(body))
			return
		}
		name, ok := routes[strings.TrimPrefix(r.URL.Path, "/prowlarr")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(fixture(t, name))
	}))
	t.Cleanup(u.srv.Close)
	return u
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
	return secrets{"c1": {Integration: "prowlarr", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
}

// fetch runs a fetch the way the server does: through the Fetcher, which
// injects the key (ADR 0023) and checks the value.
func fetch(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: src, Now: func() time.Time { return now },
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

// direct calls Fetch with a client that adds the key itself.
func direct(t *testing.T, c integration.Card) (integration.Value, error) {
	t.Helper()
	hc := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	hc.Transport = withKey{hc.Transport}
	return New().Fetch(context.Background(), c, integration.Env{HTTP: hc, Now: func() time.Time { return now }})
}

type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Api-Key", testKey)
	return k.base.RoundTrip(r)
}

// sameAsChecked asserts that what Fetch returns for c is exactly the value
// the host kept after CheckValue (AC7).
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
		"prowlarr.health":   {"list", true, 5 * time.Minute},
		"prowlarr.indexers": {"counts", false, 5 * time.Minute},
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
	if m.ID != "prowlarr" || m.Connection.Secret.Name != "X-Api-Key" || m.Connection.URLField != "url" {
		t.Fatalf("manifest = %s %+v", m.ID, m.Connection)
	}
}

func TestTexts(t *testing.T) {
	m := New().Manifest()
	keys := []string{m.Connection.LabelKey, m.Connection.Secret.LabelKey, m.Connection.Secret.HelpKey,
		"indexers.enabled", "indexers.failing"}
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
	if m.I18n["en"]["indexers"] != "Prowlarr: indexers" || m.I18n["es"]["health"] != "Prowlarr: estado" {
		t.Fatalf("names = %q, %q", m.I18n["en"]["indexers"], m.I18n["es"]["health"])
	}
}

// AC1
func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	c := conn(t, u.srv.URL+"/prowlarr/")
	s := keyFor(t, u.srv.URL)["c1"]
	spec := New().Manifest().Connection.Secret
	if info := f.TestConnection(context.Background(), New(), c, spec, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/prowlarr/api/v1/system/status" || reqs[0].key != testKey {
		t.Fatalf("requests = %+v", reqs)
	}
	wrong := integration.Secret{Integration: "prowlarr", Origin: c.Origin, Value: "wrong", Rev: "1"}
	if info := f.TestConnection(context.Background(), New(), c, spec, &wrong); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong key = %+v", info)
	}
	u.set("/prowlarr/api/v1/system/status", `[]`)
	if info := f.TestConnection(context.Background(), New(), c, spec, &s); info == nil || info.Code != integration.CodeInvalidResponse {
		t.Fatalf("not an object = %+v", info)
	}
}

// AC1
func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	for _, typ := range []string{"prowlarr.health", "prowlarr.indexers"} {
		r := fetch(t, card(t, typ, u.srv.URL), secrets{})
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", typ, r.Error)
		}
	}
	if reqs := u.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

// AC2
func TestHealth(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "prowlarr.health", u.srv.URL), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "2" {
		t.Fatalf("stat = %+v", r.Value.Stat)
	}
	var d arr.ListData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	want := []arr.ListItem{
		{Title: "Indexers unavailable due to failures for more than 6 hours: Lantern Index", Level: "warning",
			URL: "https://wiki.servarr.com/prowlarr/system#indexers-are-unavailable-due-to-failures"},
		{Title: "New update is available", Level: "info", URL: "https://wiki.servarr.com/prowlarr/system#new-update-is-available"},
		{Title: "Applications unavailable due to failures: Sonarr", Level: "error",
			URL: "https://wiki.servarr.com/prowlarr/system#applications-are-unavailable-due-to-failures"},
	}
	if !reflect.DeepEqual(d.Items, want) {
		t.Fatalf("items =\n%+v\nwant\n%+v", d.Items, want)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].path != "/api/v1/health" || reqs[0].accept != "application/json" {
		t.Fatalf("requests = %+v", reqs)
	}
	sameAsChecked(t, card(t, "prowlarr.health", u.srv.URL), r.Value)
}

// AC3
func TestIndexers(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "prowlarr.indexers", u.srv.URL+"/prowlarr"), keyFor(t, u.srv.URL))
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
	// Enabled: 1, 2, 3 (4 is off). Failing: 2 (3's block has ended, 4 is off).
	want := []integration.CountItem{{LabelKey: "indexers.enabled", Value: 3}, {LabelKey: "indexers.failing", Value: 1}}
	if !reflect.DeepEqual(d.Items, want) {
		t.Fatalf("items = %+v", d.Items)
	}
	var paths []string
	for _, q := range u.requests() {
		if q.method != http.MethodGet || q.accept != "application/json" || q.key != testKey {
			t.Errorf("request = %+v", q)
		}
		paths = append(paths, q.path)
	}
	if !reflect.DeepEqual(paths, []string{"/prowlarr/api/v1/indexer", "/prowlarr/api/v1/indexerstatus"}) {
		t.Fatalf("paths = %v", paths)
	}
	sameAsChecked(t, card(t, "prowlarr.indexers", u.srv.URL+"/prowlarr"), r.Value)
}

// AC3
func TestIndexersInvalid(t *testing.T) {
	for _, tt := range []struct{ path, body string }{
		{"/api/v1/indexer", `{"not":"an array"}`},
		{"/api/v1/indexer", `[{"id":1,`},
		{"/api/v1/indexer", `null`},
		{"/api/v1/indexerstatus", `{}`},
		{"/api/v1/indexerstatus", `[{"indexerId":1,"disabledTill":"soon"}]`},
	} {
		u := newUpstream(t)
		u.set(tt.path, tt.body)
		_, err := direct(t, card(t, "prowlarr.indexers", u.srv.URL))
		var e *integration.Error
		if !errors.As(err, &e) || e.Code != integration.CodeInvalidResponse {
			t.Errorf("%s %s: err = %v", tt.path, tt.body, err)
		}
	}
}

func TestNotConfigured(t *testing.T) {
	for _, c := range []integration.Card{
		{Type: "prowlarr.health", Options: json.RawMessage(`{}`)},
		card(t, "prowlarr.other", "http://127.0.0.1:1"),
	} {
		_, err := direct(t, c)
		var e *integration.Error
		if !errors.As(err, &e) || e.Code != integration.CodeNotConfigured {
			t.Errorf("%s: err = %v", c.Type, err)
		}
	}
}

func (u *upstream) set(path, body string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.override[path] = body
}
