package technitium

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const token = "tk-0123456789abcdef0123456789abcdef"

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type rec struct{ method, path, query, auth string }

// fake is a Technitium server: every answer is HTTP 200 with a JSON status.
type fake struct {
	mu     sync.Mutex
	reqs   []rec
	day    string // body for type=LastDay
	hour   string // body for type=LastHour
	status int    // HTTP status of every answer, when set
	raw    string // overrides every body, when set
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, rec{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")})
	if r.URL.Path != "/api/dashboard/stats/get" || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	if f.status != 0 {
		http.Error(w, "x", f.status)
		return
	}
	body := f.day
	if r.URL.Query().Get("type") == "LastHour" {
		body = f.hour
	}
	if r.Header.Get("Authorization") != "Bearer "+token {
		body = `{"status":"invalid-token","errorMessage":"Invalid token or session expired."}`
	}
	if f.raw != "" {
		body = f.raw
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

func (f *fake) requests() []rec {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]rec(nil), f.reqs...)
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	t    *testing.T
	f    *fake
	srv  *httptest.Server
	fr   *integration.Fetcher
	reg  *integration.Registry
	conn integration.Connection
	src  secrets
}

func newRig(t *testing.T) *rig {
	t.Helper()
	f := &fake{day: read(t, "stats-lastday.json"), hour: read(t, "stats-lasthour.json")}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("technitium")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q}`, srv.URL)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, reg: reg, conn: conn}
	r.src = secrets{"c1": {Integration: "technitium", Origin: conn.Origin, Value: token, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src,
		Now: func() time.Time { return time.Date(2026, 12, 10, 8, 30, 0, 0, time.UTC) },
	})
	return r
}

func (r *rig) fetch(typ, options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: typ, Options: json.RawMessage(options), Connection: &conn}
	res, ok := r.fr.Refresh(r.reg, card).Wait(r.t.Context())
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	return res
}

func (r *rig) data(typ, options string) integration.Value {
	r.t.Helper()
	res := r.fetch(typ, options)
	if res.Error != nil || res.Value == nil {
		r.t.Fatalf("%s: result %+v", typ, res.Error)
	}
	spec, _, _ := r.reg.Lookup(typ)
	m, _, _ := r.reg.Integration("technitium")
	if _, err := integration.CheckValueWith(spec.View, spec.Stat, *res.Value, m.I18n["en"]); err != nil {
		r.t.Fatalf("%s: CheckValueWith: %v", typ, err)
	}
	return *res.Value
}

func code(res integration.Result) string {
	if res.Error == nil {
		return ""
	}
	return res.Error.Code
}

const conf = `{"connection":"c1"}`

// AC1
func TestManifestIsValid(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, impl, _ := reg.Integration("technitium")
	if m.Private || m.Category != integration.CategoryNetwork {
		t.Errorf("private=%v category=%s", m.Private, m.Category)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || !c.Testable || len(c.Fields) != 1 {
		t.Fatalf("connection = %+v", c)
	}
	if s := c.Secret; s == nil || s.In != integration.SecretInHeader || s.Name != "Authorization" || s.Prefix != "Bearer " || s.Optional {
		t.Errorf("secret = %+v", s)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	want := map[string]struct {
		view string
		stat bool
		ttl  time.Duration
	}{
		"technitium.summary":  {"counts", true, time.Minute},
		"technitium.activity": {"chart", false, 5 * time.Minute},
	}
	for typ, w := range want {
		spec, _, ok := reg.Lookup(typ)
		if !ok || spec.View != w.view || spec.Stat != w.stat || spec.TTL != w.ttl || spec.W != 2 || spec.H != 2 {
			t.Errorf("%s: spec %+v", typ, spec)
		}
	}
	spec, _, _ := reg.Lookup("technitium.activity")
	for opts, valid := range map[string]bool{
		`{"connection":"c1"}`:                    true,
		`{"connection":"c1","series":"total"}`:   true,
		`{"connection":"c1","series":"blocked"}`: true,
		`{"connection":"c1","series":"other"}`:   false,
	} {
		if got := len(integration.ValidateOptions(spec.Fields, json.RawMessage(opts), "options")) == 0; got != valid {
			t.Errorf("%s: valid %v, want %v", opts, got, valid)
		}
	}
	if len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("texts: en %d, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
	for k, v := range m.I18n["en"] {
		if m.I18n["es"][k] == "" || v == "" {
			t.Errorf("text %s missing in es", k)
		}
	}
	if h := m.I18n["en"]["tokenHelp"]; !strings.Contains(h, "Dashboard: View") || !strings.Contains(h, "15.0") {
		t.Errorf("tokenHelp = %q", h)
	}
}

// AC2
func TestBearerFromTheHost(t *testing.T) {
	r := newRig(t)
	v := r.data("technitium.summary", conf)
	reqs := r.f.requests()
	if len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].auth != "Bearer "+token ||
		reqs[0].query != "type=LastDay&utc=true" {
		t.Errorf("requests %+v", reqs)
	}
	if strings.Contains(reqs[0].query, token) {
		t.Error("the token is in the URL")
	}
	if b, _ := json.Marshal(v); strings.Contains(string(b), token) {
		t.Error("the token reached the value")
	}
}

func TestBearerNotSentToAnotherHost(t *testing.T) {
	r := newRig(t)
	var mu sync.Mutex
	var foreign []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		foreign = append(foreign, req.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = w.Write([]byte(read(t, "stats-lastday.json")))
	}))
	defer other.Close()
	r.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, other.URL+req.URL.Path, http.StatusFound)
	})
	if res := r.fetch("technitium.summary", conf); res.Error != nil {
		t.Fatalf("result %+v", res.Error)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0] != "" {
		t.Errorf("the other server saw Authorization %q", foreign)
	}
}

func TestNoSecretNoRequest(t *testing.T) {
	r := newRig(t)
	delete(r.src, "c1")
	res := r.fetch("technitium.summary", conf)
	if code(res) != integration.CodeMissingSecret || len(r.f.requests()) != 0 {
		t.Errorf("code %q, requests %+v", code(res), r.f.requests())
	}
}

// AC3
func TestErrors(t *testing.T) {
	for _, c := range []struct {
		name   string
		body   string
		status int
		want   string
		perm   string
	}{
		{"invalid token", "file:" + "invalid-token.json", 0, integration.CodeUpstreamUnauthorized, ""},
		{"access denied", "file:" + "access-denied.json", 0, integration.CodeMissingPermission, "Dashboard: View"},
		{"other error", "file:" + "error.json", 0, integration.CodeInvalidResponse, ""},
		{"2fa", "file:" + "2fa-required.json", 0, integration.CodeInvalidResponse, ""},
		{"no status", `{"response":{}}`, 0, integration.CodeInvalidResponse, ""},
		{"not JSON", `<html>`, 0, integration.CodeInvalidResponse, ""},
		{"too big", `{"status":"ok","pad":"` + strings.Repeat("a", 1<<20) + `"}`, 0, integration.CodeInvalidResponse, ""},
		{"401", "", 401, integration.CodeUpstreamUnauthorized, ""},
		{"403", "", 403, integration.CodeUpstreamUnauthorized, ""},
		{"404", "", 404, integration.CodeUpstreamStatus, ""},
		{"500", "", 500, integration.CodeUpstreamStatus, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, typ := range []string{"technitium.summary", "technitium.activity"} {
				r := newRig(t)
				body := c.body
				if name, ok := strings.CutPrefix(body, "file:"); ok {
					body = read(t, name)
				}
				r.f.raw, r.f.status = body, c.status
				res := r.fetch(typ, conf)
				if code(res) != c.want || res.Error.Permission != c.perm {
					t.Errorf("%s: code %q permission %q, want %q %q", typ, code(res), res.Error.Permission, c.want, c.perm)
				}
			}
		})
	}
}

func TestTestConnection(t *testing.T) {
	conn := func(r *rig) integration.Connection { return r.conn }
	good := func(r *rig) *integration.Secret { s := r.src["c1"]; s.Rev = ""; return &s }
	t.Run("ok uses LastHour", func(t *testing.T) {
		r := newRig(t)
		if info := r.fr.TestConnection(t.Context(), New(), conn(r), New().Manifest().Connection.Secret, good(r)); info != nil {
			t.Fatalf("test: %+v", info)
		}
		if q := r.f.requests(); len(q) != 1 || q[0].query != "type=LastHour&utc=true" || q[0].auth != "Bearer "+token {
			t.Errorf("requests %+v", q)
		}
	})
	t.Run("hour without totalQueries", func(t *testing.T) {
		r := newRig(t)
		r.f.hour = `{"status":"ok","response":{"stats":{}}}`
		if info := r.fr.TestConnection(t.Context(), New(), conn(r), New().Manifest().Connection.Secret, good(r)); info == nil {
			t.Error("expected a failure")
		}
	})
	t.Run("wrong token", func(t *testing.T) {
		r := newRig(t)
		s := good(r)
		s.Value = "other"
		if info := r.fr.TestConnection(t.Context(), New(), conn(r), New().Manifest().Connection.Secret, s); info == nil {
			t.Error("expected a failure")
		}
	})
}
