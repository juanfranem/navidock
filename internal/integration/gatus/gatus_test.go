package gatus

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

const testToken = "fictional-gatus-gateway-token"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct{ method, path, rawQuery, auth string }

// upstream is a Gatus made of a fixture.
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
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")})
	status, body := u.status, u.body
	u.mu.Unlock()
	if strings.Contains(r.URL.String(), testToken) {
		u.t.Errorf("token in the URL: %s", r.URL)
	}
	if !strings.HasSuffix(r.URL.Path, "/api/v1/endpoints/statuses") {
		http.NotFound(w, r)
		return
	}
	if body == nil {
		body = fixture(u.t, "statuses.json")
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
	return integration.Card{Type: "gatus.endpoints", Options: json.RawMessage(options), Connection: &c}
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

// AC1
func TestManifestIsValid(t *testing.T) {
	g := New()
	if _, err := integration.NewRegistry(g); err != nil {
		t.Fatal(err)
	}
	m := g.Manifest()
	if m.ID != "gatus" || m.Category != integration.CategoryMonitoring || m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Category, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || len(c.Fields) != 1 {
		t.Fatalf("connection = %+v", c)
	}
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer ", Optional: true}
	if c.Secret == nil || *c.Secret != want {
		t.Errorf("secret = %+v", c.Secret)
	}
	if len(m.Cards) != 1 || m.Cards[0].Type != "gatus.endpoints" || m.Cards[0].View != "status" || !m.Cards[0].Stat || !integration.PrivateCard(m, m.Cards[0]) {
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

// AC1
func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+"/status/"), env()); err != nil {
		t.Fatal(err)
	}
	if r := u.requests(); len(r) != 1 || r[0].path != "/status/api/v1/endpoints/statuses" || r[0].method != http.MethodGet || r[0].rawQuery != "page=1&pageSize=1" {
		t.Errorf("requests = %+v", r)
	}
	u.set(func(u *upstream) { u.body = []byte(`{}`) })
	if c := code(New().TestConnection(context.Background(), conn(t, u.srv.URL), env())); c != integration.CodeInvalidResponse {
		t.Errorf("code = %q", c)
	}
}

// AC2
func TestEndpoints(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	d, got := rows(t, v)
	want := []row{{"core/Web", "ok"}, {"core/DNS", "error"}, {"<b>Blog</b>", "ok"}, {"lab/Fresh", "unknown"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
	if d.Summary == nil || d.Summary.State != "error" || v.Stat == nil || v.Stat.Value != "2/4" {
		t.Errorf("summary = %+v stat = %+v", d.Summary, v.Stat)
	}
	checked(t, v)

	v, err = New().Fetch(context.Background(), cardOf(t, u.srv.URL, `{"connection":"c1","show":"problems"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if _, got := rows(t, v); !reflect.DeepEqual(got, []row{{"core/DNS", "error"}, {"lab/Fresh", "unknown"}}) {
		t.Errorf("problems = %+v", got)
	}
	if v.Stat == nil || v.Stat.Value != "2/4" {
		t.Errorf("stat = %+v", v.Stat)
	}
}

// AC2
func TestNamesAreCutAndRowsCapped(t *testing.T) {
	u := newUpstream(t)
	var eps []map[string]any
	for range 80 {
		eps = append(eps, map[string]any{"name": strings.Repeat("é", 500) + "\u0007", "group": "g", "results": []map[string]any{{"success": true}}})
	}
	body, _ := json.Marshal(eps)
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
	if v.Stat == nil || v.Stat.Value != "80/80" {
		t.Errorf("stat = %+v", v.Stat)
	}
	checked(t, v)
}

// AC3
func TestTokenThroughHost(t *testing.T) {
	u := newUpstream(t)
	c := cardOf(t, u.srv.URL, `{"connection":"c1"}`)
	if r := fetchThroughHost(t, c, secrets{}); r.Error != nil || r.Value == nil {
		t.Fatalf("no secret: %+v", r)
	}
	if r := u.requests(); len(r) != 1 || r[0].auth != "" {
		t.Fatalf("requests = %+v", r)
	}
	src := secrets{"c1": {Integration: "gatus", Origin: conn(t, u.srv.URL).Origin, Value: testToken, Rev: "1"}}
	if r := fetchThroughHost(t, c, src); r.Error != nil || r.Value == nil {
		t.Fatalf("secret: %+v", r)
	}
	if r := u.requests(); len(r) != 2 || r[1].auth != "Bearer "+testToken {
		t.Errorf("requests = %+v", r)
	}
	other := newUpstream(t)
	oc := cardOf(t, other.srv.URL, `{"connection":"c1"}`)
	_ = fetchThroughHost(t, oc, src)
	if r := other.requests(); len(r) > 1 || len(r) == 1 && r[0].auth != "" {
		t.Errorf("token reached another origin: %+v", r)
	}
}

// AC3
func TestFetchErrors(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
		code   string
	}{
		{"401", 401, `[]`, integration.CodeUpstreamUnauthorized},
		{"403", 403, `[]`, integration.CodeUpstreamUnauthorized},
		{"404", 404, `[]`, integration.CodeUpstreamStatus},
		{"500", 500, `[]`, integration.CodeUpstreamStatus},
		{"not JSON", 200, `<html>`, integration.CodeInvalidResponse},
		{"object", 200, `{"a":1}`, integration.CodeInvalidResponse},
		{"null", 200, `null`, integration.CodeInvalidResponse},
		{"over 2 MiB", 200, `[]` + strings.Repeat(" ", maxBodyBytes), integration.CodeInvalidResponse},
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
		"no connection": {Type: "gatus.endpoints", Options: json.RawMessage(`{}`)},
		"unknown type":  {Type: "gatus.nope"},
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
