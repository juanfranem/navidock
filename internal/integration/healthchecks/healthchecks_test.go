package healthchecks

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
	"github.com/juanfranem/navidock/internal/outbound"
)

const testKey = "fictionalReadOnlyKey0123456789ab"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct{ method, path, rawQuery, key string }

// upstream is a Healthchecks made of a fixture.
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
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("X-Api-Key")})
	status, body := u.status, u.body
	u.mu.Unlock()
	if strings.Contains(r.URL.String(), testKey) {
		u.t.Errorf("key in the URL: %s", r.URL)
	}
	if !strings.HasSuffix(r.URL.Path, "/api/v3/checks/") {
		http.NotFound(w, r)
		return
	}
	if body == nil {
		body = fixture(u.t, "checks.json")
	}
	if status == 0 {
		status = http.StatusOK
	}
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

func cardOf(t *testing.T, rawURL, options string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: "healthchecks.checks", Options: json.RawMessage(options), Connection: &c}
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func code(err error) string {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "healthchecks", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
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

type row struct{ Name, State string }

func rows(t *testing.T, v integration.Value) (integration.StatusData, []row) {
	t.Helper()
	var d integration.StatusData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	var out []row
	for _, it := range d.Items {
		out = append(out, row{it.Name, it.State})
	}
	return d, out
}

func checked(t *testing.T, v integration.Value) {
	t.Helper()
	got, err := integration.CheckValueWith("status", true, v, New().Manifest().I18n["en"])
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(got.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, got.Data)
	}
}

// AC4
func TestManifestIsValid(t *testing.T) {
	h := New()
	if _, err := integration.NewRegistry(h); err != nil {
		t.Fatal(err)
	}
	m := h.Manifest()
	if m.ID != "healthchecks" || m.Category != integration.CategoryMonitoring || m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Category, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || len(c.Fields) != 1 {
		t.Fatalf("connection = %+v", c)
	}
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "X-Api-Key"}
	if c.Secret == nil || *c.Secret != want {
		t.Errorf("secret = %+v", c.Secret)
	}
	if len(m.Cards) != 1 || m.Cards[0].Type != "healthchecks.checks" || m.Cards[0].View != "status" || !m.Cards[0].Stat || !integration.PrivateCard(m, m.Cards[0]) {
		t.Fatalf("cards = %+v", m.Cards)
	}
	keys := []string{m.Cards[0].LabelKey, "connection", "url", "urlHelp", "key", "keyHelp"}
	for _, f := range m.Cards[0].Fields {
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

// AC4
func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+"/hc/"), env()); err != nil {
		t.Fatal(err)
	}
	if r := u.requests(); len(r) != 1 || r[0].path != "/hc/api/v3/checks/" || r[0].method != http.MethodGet {
		t.Errorf("requests = %+v", r)
	}
	for name, tt := range map[string]struct {
		status int
		body   string
		code   string
	}{
		"401":       {401, `{"error":"wrong api key"}`, integration.CodeUpstreamUnauthorized},
		"500":       {500, ``, integration.CodeUpstreamStatus},
		"no checks": {200, `{}`, integration.CodeInvalidResponse},
	} {
		u.set(func(u *upstream) { u.status, u.body = tt.status, []byte(tt.body) })
		if c := code(New().TestConnection(context.Background(), conn(t, u.srv.URL), env())); c != tt.code {
			t.Errorf("%s: code = %q, want %s", name, c, tt.code)
		}
	}
}

// AC4
func TestKeyThroughHost(t *testing.T) {
	u := newUpstream(t)
	c := cardOf(t, u.srv.URL, `{"connection":"c1"}`)
	if r := fetchThroughHost(t, c, keyFor(t, u.srv.URL)); r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].key != testKey {
		t.Fatalf("requests = %+v", reqs)
	}
	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{"no secret": secrets{}, "other origin": keyFor(t, other.srv.URL)} {
		r := fetchThroughHost(t, c, src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
	}
	if n := len(u.requests()) + len(other.requests()); n != 1 {
		t.Errorf("requests = %d, want only the first fetch's 1", n)
	}
}

// AC5
func TestChecks(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	d, got := rows(t, v)
	want := []row{{"Backup", "ok"}, {"Nightly <i>sync</i>", "warning"}, {"Cert renewal", "error"}, {"Old job", "paused"}, {"Just created", "unknown"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
	if d.Summary == nil || d.Summary.State != "error" || v.Stat == nil || v.Stat.Value != "2/6" {
		t.Errorf("summary = %+v stat = %+v", d.Summary, v.Stat)
	}
	checked(t, v)

	v, err = New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1","show":"problems"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if _, got := rows(t, v); !reflect.DeepEqual(got, []row{{"Nightly <i>sync</i>", "warning"}, {"Cert renewal", "error"}, {"Just created", "unknown"}}) {
		t.Errorf("problems = %+v", got)
	}
}

// AC5
func TestNamesAreCutAndRowsCapped(t *testing.T) {
	u := newUpstream(t)
	var cs []map[string]any
	for range 80 {
		cs = append(cs, map[string]any{"name": strings.Repeat("é", 500) + "\u0007", "status": "up"})
	}
	body, _ := json.Marshal(map[string]any{"checks": cs})
	u.set(func(u *upstream) { u.body = body })
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	d, _ := rows(t, v)
	if len(d.Items) != maxRows {
		t.Fatalf("rows = %d, want %d", len(d.Items), maxRows)
	}
	if n := len([]rune(d.Items[0].Name)); n != 100 {
		t.Errorf("name runes = %d", n)
	}
	checked(t, v)
}

// AC5
func TestFetchErrors(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
		code   string
	}{
		{"401", 401, `{}`, integration.CodeUpstreamUnauthorized},
		{"403", 403, `{}`, integration.CodeUpstreamUnauthorized},
		{"404", 404, `{}`, integration.CodeUpstreamStatus},
		{"500", 500, `{}`, integration.CodeUpstreamStatus},
		{"not JSON", 200, `<html>`, integration.CodeInvalidResponse},
		{"no checks field", 200, `{"other":1}`, integration.CodeInvalidResponse},
		{"over 2 MiB", 200, `{"checks":[]}` + strings.Repeat(" ", maxBodyBytes), integration.CodeInvalidResponse},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.body = tt.status, []byte(tt.body) })
			_, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1"}`), env())
			if c := code(err); c != tt.code {
				t.Errorf("err = %v, want %s", err, tt.code)
			}
		})
	}
	u := newUpstream(t)
	for name, c := range map[string]integration.Card{
		"no connection": {Type: "healthchecks.checks", Options: json.RawMessage(`{}`)},
		"unknown type":  {Type: "healthchecks.nope"},
		"bad show":      cardOf(t, u.srv.URL, `{"connection":"c1","show":"x"}`),
	} {
		if _, err := New().Fetch(context.Background(), c, env()); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if n := len(u.requests()); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
}
