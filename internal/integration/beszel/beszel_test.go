package beszel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

const (
	password = "fictional-beszel-password"
	token    = "eyJhbGciOiJIUzI1NiJ9.eyJpZCI6InUxIn0.fake-signature"
	email    = "admin@example.com"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fake is a PocketBase made for Beszel: password login, then the systems
// records only with the raw token in Authorization.
type fake struct {
	t  *testing.T
	mu sync.Mutex

	body   []byte // answer of the records, the fixture when nil
	status int    // status of the records, 200 when 0
	logins []string
	auths  []string // Authorization of every records request
	urls   []string
}

func newFake(t *testing.T) (*fake, *httptest.Server) {
	f := &fake{t: t}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.urls = append(f.urls, r.URL.String())
	if strings.Contains(r.URL.String(), token) || strings.Contains(r.URL.String(), password) {
		f.t.Errorf("secret in the URL: %s", r.URL)
	}
	switch r.URL.Path {
	case "/api/collections/users/auth-with-password":
		raw, _ := io.ReadAll(r.Body)
		f.logins = append(f.logins, string(raw))
		var in map[string]string
		if json.Unmarshal(raw, &in) != nil || in["identity"] != email || in["password"] != password {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"status":400,"message":"Failed to authenticate.","data":{}}`)
			return
		}
		_, _ = fmt.Fprintf(w, `{"token":%q,"record":{"id":"u1","email":%q}}`, token, email)
	case "/api/collections/systems/records":
		f.auths = append(f.auths, r.Header.Get("Authorization"))
		if r.Header.Get("Authorization") != token {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"status":401,"message":"The request requires valid record authorization token.","data":{}}`)
			return
		}
		body := f.body
		if body == nil {
			body = fixture(f.t, "systems.json")
		}
		if f.status != 0 {
			w.WriteHeader(f.status)
		}
		_, _ = w.Write(body)
	default:
		http.NotFound(w, r)
	}
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func newConn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL, "email": email})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	c.SecretRev = "r1"
	return c
}

// hostFetch runs a card through the real fetcher, so the sign-in is the host's.
func hostFetch(t *testing.T, rawURL, options string, withSecret bool) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	c := newConn(t, rawURL)
	src := secrets{}
	if withSecret {
		src["c1"] = integration.Secret{Integration: "beszel", Origin: c.Origin, Value: password, Rev: "r1"}
	}
	fr := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	card := integration.Card{Type: "beszel.systems", Options: json.RawMessage(options), Connection: &c}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	res, ok := fr.Start(card).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return res
}

func rows(t *testing.T, res integration.Result) (integration.StatusData, string) {
	t.Helper()
	if res.Error != nil || res.Value == nil {
		t.Fatalf("result %+v", res)
	}
	var d integration.StatusData
	if err := json.Unmarshal(res.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d, res.Value.Stat.Value
}

// AC9: manifest.
func TestManifest(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, impl, _ := reg.Integration("beszel")
	if m.Category != integration.CategoryMonitoring || !m.Connection.Testable {
		t.Errorf("manifest %+v", m)
	}
	if f := m.Connection.Fields; len(f) != 2 || f[1].Key != "email" || !f[1].Required {
		t.Errorf("email must be required: %+v", f)
	}
	s := m.Connection.Secret
	if s == nil || s.In != integration.SecretInSession || s.Optional || s.UserField != "email" ||
		s.Session == nil || !s.Session.AllowAuthorization || s.Session.Send.Name != "Authorization" ||
		s.Session.Login.User != "identity" || s.Session.Value.Pointer != "/token" {
		t.Errorf("secret %+v", s)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	spec, _, ok := reg.Lookup("beszel.systems")
	if !ok || spec.View != "status" || !spec.Stat || !spec.Private || spec.TTL != time.Minute || spec.W != 2 || spec.H != 3 {
		t.Errorf("card spec %+v", spec)
	}
	if p := integration.ValidateOptions(spec.Fields, json.RawMessage(`{"connection":"c1","show":"problems"}`), "options"); len(p) != 0 {
		t.Errorf("valid options refused: %v", p)
	}
	if p := integration.ValidateOptions(spec.Fields, json.RawMessage(`{"connection":"c1","show":"x"}`), "options"); len(p) == 0 {
		t.Error("show x accepted")
	}
	for _, loc := range []string{"en", "es"} {
		if len(m.I18n[loc]) < 8 {
			t.Errorf("%s has %d texts", loc, len(m.I18n[loc]))
		}
	}
}

// AC9 and AC10: the host signs in, the records come with the raw token, the
// states map, and the value passes CheckValue.
func TestFetchThroughHost(t *testing.T) {
	f, srv := newFake(t)
	res := hostFetch(t, srv.URL, `{"connection":"c1"}`, true)
	d, stat := rows(t, res)
	want := []integration.StatusRow{
		{Name: "nas", State: "ok"}, {Name: "router", State: "error"}, {Name: "laptop", State: "paused"},
		{Name: "<b>pi</b>", State: "unknown"}, {Name: "vps", State: "ok"},
	}
	if len(d.Items) != len(want) {
		t.Fatalf("items %+v", d.Items)
	}
	for i, w := range want {
		if d.Items[i].Name != w.Name || d.Items[i].State != w.State {
			t.Errorf("row %d = %+v, want %+v", i, d.Items[i], w)
		}
	}
	if d.Summary == nil || d.Summary.State != "error" || stat != "2/5" {
		t.Errorf("summary %+v stat %q", d.Summary, stat)
	}
	if len(f.logins) != 1 || f.logins[0] != fmt.Sprintf(`{"identity":%q,"password":%q}`, email, password) {
		t.Errorf("logins %v", f.logins)
	}
	if len(f.auths) != 1 || f.auths[0] != token {
		t.Errorf("Authorization %v, want the raw token", f.auths)
	}
	if n := len(f.urls); n != 2 || !strings.Contains(f.urls[1], "/api/collections/systems/records?") {
		t.Errorf("urls %v", f.urls)
	}
	if _, err := integration.CheckValue("status", true, *res.Value); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
	if strings.Contains(string(res.Value.Data), token) || strings.Contains(string(res.Value.Data), password) {
		t.Error("a secret is in the value")
	}
}

func TestShowProblems(t *testing.T) {
	_, srv := newFake(t)
	d, stat := rows(t, hostFetch(t, srv.URL, `{"connection":"c1","show":"problems"}`, true))
	if len(d.Items) != 2 || d.Items[0].Name != "router" || d.Items[1].Name != "<b>pi</b>" || stat != "2/5" {
		t.Errorf("items %+v stat %q", d.Items, stat)
	}
}

func TestMissingPasswordSendsNothing(t *testing.T) {
	f, srv := newFake(t)
	res := hostFetch(t, srv.URL, `{"connection":"c1"}`, false)
	if res.Error == nil || res.Error.Code != integration.CodeMissingSecret {
		t.Fatalf("result %+v", res)
	}
	if len(f.urls) != 0 {
		t.Errorf("requests: %v", f.urls)
	}
}

func TestWrongPasswordIsRefusedOnce(t *testing.T) {
	f, srv := newFake(t)
	reg, _ := integration.NewRegistry(New())
	c := newConn(t, srv.URL)
	src := secrets{"c1": {Integration: "beszel", Origin: c.Origin, Value: "wrong", Rev: "r1"}}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	fr := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src, Now: func() time.Time { return now }})
	for i := 0; i < 2; i++ {
		now = now.Add(5 * time.Minute)
		card := integration.Card{Type: "beszel.systems", Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}
		res, _ := fr.Start(card).Wait(t.Context())
		if res.Error == nil || res.Error.Code != integration.CodeUpstreamUnauthorized {
			t.Fatalf("attempt %d: %+v", i, res)
		}
	}
	if len(f.logins) != 1 {
		t.Errorf("%d logins, want 1 (a refused password is not retried)", len(f.logins))
	}
}

// AC10: errors and limits, with Fetch called directly (no sign-in needed: the
// fake accepts the token the test sets).
func directFetch(t *testing.T, _ *fake, srvURL, options string) (integration.Value, error) {
	t.Helper()
	c := newConn(t, srvURL)
	card := integration.Card{Type: "beszel.systems", Options: json.RawMessage(options), Connection: &c}
	return New().Fetch(t.Context(), card, tokenEnv())
}

// tokenEnv is an Env whose client adds the token the host would add.
func tokenEnv() integration.Env {
	cl := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	cl.Transport = tokenTransport{cl.Transport}
	return integration.Env{HTTP: cl, UserAgent: "NaviDock-test", Now: time.Now}
}

type tokenTransport struct{ inner http.RoundTripper }

func (t tokenTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", token)
	if t.inner == nil {
		return http.DefaultTransport.RoundTrip(r)
	}
	return t.inner.RoundTrip(r)
}

func code(err error) string {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestErrors(t *testing.T) {
	big := `{"items":[` + strings.Repeat(`{"name":"x","status":"up"},`, 100000) + `{"name":"y","status":"up"}]}`
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"401", 401, `{}`, integration.CodeUpstreamUnauthorized},
		{"403", 403, `{}`, integration.CodeUpstreamUnauthorized},
		{"404", 404, `{}`, integration.CodeUpstreamStatus},
		{"500", 500, `{}`, integration.CodeUpstreamStatus},
		{"not JSON", 200, `<html>`, integration.CodeInvalidResponse},
		{"no items", 200, `{"page":1}`, integration.CodeInvalidResponse},
		{"items not an array", 200, `{"items":{}}`, integration.CodeInvalidResponse},
		{"over 2 MiB", 200, big, integration.CodeInvalidResponse},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, srv := newFake(t)
			f.status, f.body = tt.status, []byte(tt.body)
			_, err := directFetch(t, f, srv.URL, `{"connection":"c1"}`)
			if got := code(err); got != tt.want {
				t.Fatalf("code %q (%v), want %q", got, err, tt.want)
			}
		})
	}
	t.Run("unusable address", func(t *testing.T) {
		c := integration.Connection{Options: json.RawMessage(`{"url":"ftp://x"}`)}
		card := integration.Card{Type: "beszel.systems", Options: json.RawMessage(`{}`), Connection: &c}
		_, err := New().Fetch(t.Context(), card, integration.Env{})
		if code(err) != integration.CodeNotConfigured {
			t.Fatalf("got %v", err)
		}
	})
}

func TestLimitsAndText(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"items":[`)
	for i := 0; i < 60; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"name":"sys-%d","status":"up"}`, i)
	}
	b.WriteString(`,{"name":"` + strings.Repeat("n", 150) + "\\u0007\\n" + `x","status":"down"}]}`)
	f, srv := newFake(t)
	f.body = []byte(b.String())
	v, err := directFetch(t, f, srv.URL, `{"connection":"c1"}`)
	if err != nil {
		t.Fatal(err)
	}
	var d integration.StatusData
	_ = json.Unmarshal(v.Data, &d)
	if len(d.Items) != 50 || v.Stat.Value != "60/61" {
		t.Errorf("%d rows, stat %q", len(d.Items), v.Stat.Value)
	}
	v, _ = directFetch(t, f, srv.URL, `{"connection":"c1","show":"problems"}`)
	_ = json.Unmarshal(v.Data, &d)
	if len(d.Items) != 1 || len([]rune(d.Items[0].Name)) != 100 || strings.ContainsAny(d.Items[0].Name, "\x07\n") {
		t.Errorf("problem rows %+v", d.Items)
	}
}

func TestConnectionTest(t *testing.T) {
	f, srv := newFake(t)
	c := newConn(t, srv.URL)
	env := tokenEnv()
	if err := New().TestConnection(t.Context(), c, env); err != nil {
		t.Fatal(err)
	}
	f.status = 403
	if err := New().TestConnection(t.Context(), c, env); code(err) != integration.CodeUpstreamUnauthorized {
		t.Fatalf("got %v", err)
	}
}
