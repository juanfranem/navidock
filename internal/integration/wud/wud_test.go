package wud

import (
	"context"
	"encoding/base64"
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

const (
	testUser = "navi"
	testPass = "s3cret-pass"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct{ method, path, auth string }

// upstream is a WUD server made of fixtures; it answers only
// GET /api/containers (optionally under a sub-path).
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu       sync.Mutex
	status   int
	body     []byte
	needAuth bool
	seen     []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization")})
	status, body, needAuth := u.status, u.body, u.needAuth
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if strings.TrimPrefix(r.URL.Path, "/wud") != "/api/containers" {
		http.NotFound(w, r)
		return
	}
	if needAuth && r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte(testUser+":"+testPass)) {
		w.Header().Set("WWW-Authenticate", `Basic realm="wud"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if status == 0 {
		status = http.StatusOK
	}
	if body == nil {
		body = fixture(u.t, "containers.json")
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

func (u *upstream) set(f func(u *upstream)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(u)
}

func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL, "username": testUser})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	c.SecretRev = "r1"
	return c
}

func cardOf(t *testing.T, rawURL string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: "wud.updates", Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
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

func passwordFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "wud", Origin: conn(t, rawURL).Origin, Value: testPass, Rev: "r1"}}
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

func checked(t *testing.T, v integration.Value) {
	t.Helper()
	got, err := integration.CheckValueWith("list", true, v, New().Manifest().I18n["en"])
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(got.Data) != string(v.Data) || got.Stat == nil || *got.Stat != *v.Stat {
		t.Errorf("CheckValue changed the value:\n%s %+v\n%s %+v", v.Data, v.Stat, got.Data, got.Stat)
	}
}

var errorCases = []struct {
	name   string
	status int
	body   string
	code   string
	upCode int
}{
	{"401", http.StatusUnauthorized, `{}`, integration.CodeUpstreamUnauthorized, 401},
	{"403", http.StatusForbidden, `{}`, integration.CodeUpstreamUnauthorized, 403},
	{"404", http.StatusNotFound, `{}`, integration.CodeUpstreamStatus, 404},
	{"500", http.StatusInternalServerError, `{}`, integration.CodeUpstreamStatus, 500},
	{"not json", http.StatusOK, `<html>login</html>`, integration.CodeInvalidResponse, 0},
	{"object, not array", http.StatusOK, `{}`, integration.CodeInvalidResponse, 0},
	{"body over 1 MiB", http.StatusOK, `[]` + strings.Repeat(" ", maxBodyBytes), integration.CodeInvalidResponse, 0},
}

// AC3
func TestManifestIsValid(t *testing.T) {
	w := New()
	if _, err := integration.NewRegistry(w); err != nil {
		t.Fatal(err)
	}
	m := w.Manifest()
	if m.ID != "wud" || m.Category != integration.CategoryServer || m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Category, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || len(c.Fields) != 2 {
		t.Fatalf("connection = %+v", c)
	}
	if s := c.Secret; s == nil || s.In != integration.SecretInBasic || s.UserField != "username" || !s.Optional {
		t.Errorf("secret = %+v", c.Secret)
	}
	if len(m.Cards) != 1 {
		t.Fatalf("cards = %+v", m.Cards)
	}
	spec := m.Cards[0]
	if spec.Type != "wud.updates" || spec.View != "list" || !spec.Stat || spec.TTL != 10*time.Minute || !integration.PrivateCard(m, spec) {
		t.Errorf("card = %+v", spec)
	}
	keys := []string{spec.LabelKey, "connection", "url", "urlHelp", "username", "usernameHelp", "password", "passwordHelp"}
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

// AC3 and AC5
func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/wud/"} {
		u := newUpstream(t)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		want := strings.TrimSuffix(path, "/") + "/api/containers"
		if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != want || reqs[0].method != http.MethodGet {
			t.Errorf("%q: requests = %+v, want GET %s", path, reqs, want)
		}
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.body = tt.status, []byte(tt.body) })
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

// AC3: Basic reaches the connection's origin only; with no password nothing
// is sent.
func TestBasicThroughHost(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.needAuth = true })
	r := fetchThroughHost(t, cardOf(t, u.srv.URL), passwordFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(testUser+":"+testPass))
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].auth != want {
		t.Errorf("requests = %+v, want auth %q", reqs, want)
	}

	open := newUpstream(t)
	r = fetchThroughHost(t, cardOf(t, open.srv.URL), secrets{})
	if r.Error != nil || r.Value == nil {
		t.Fatalf("no password: result = %+v", r)
	}
	if reqs := open.requests(); len(reqs) != 1 || reqs[0].auth != "" {
		t.Errorf("no password: requests = %+v, want no Authorization", reqs)
	}

	other := newUpstream(t)
	r = fetchThroughHost(t, cardOf(t, open.srv.URL), passwordFor(t, other.srv.URL))
	if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
		t.Errorf("password for another origin: error = %+v, want missing_secret", r.Error)
	}
	if n := len(other.requests()); n != 0 {
		t.Errorf("other origin got %d requests", n)
	}
}

// AC4
func TestUpdates(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"items":[` +
		`{"title":"Home Assistant","source":"home-assistant/home-assistant","summary":"2024.1.0 → 2024.2.1"},` +
		`{"title":"mariadb","source":"library/mariadb","summary":"latest"},` +
		`{"title":"nginx","source":"library/nginx","summary":"1.24.0 → 1.25.3"}]}`
	if string(v.Data) != want {
		t.Errorf("data =\n%s\nwant\n%s", v.Data, want)
	}
	if v.Stat == nil || v.Stat.Value != "3" {
		t.Errorf("stat = %+v, want 3", v.Stat)
	}
	if strings.Contains(string(v.Data), "example.com") {
		t.Error("upstream link in the value")
	}
	checked(t, v)

	// None needs an update: an empty list and a stat of 0.
	u.set(func(u *upstream) { u.body = []byte(`[]`) })
	v, err = New().Fetch(context.Background(), cardOf(t, u.srv.URL), env())
	if err != nil || string(v.Data) != `{"items":[]}` || v.Stat == nil || v.Stat.Value != "0" {
		t.Errorf("empty: %s %+v %v", v.Data, v.Stat, err)
	}
	checked(t, v)
}

// AC4: untrusted text is plain and capped; the list is cut but the stat counts all.
func TestUpdatesUntrusted(t *testing.T) {
	u := newUpstream(t)
	var many []map[string]any
	for i := range 60 {
		many = append(many, map[string]any{
			"name": "c\x00o\nn" + string(rune('A'+i%26)) + string(rune('a'+i/26)) + strings.Repeat("z", 300),
			"image": map[string]any{
				"name": "<b>img</b>" + strings.Repeat("i", 300),
				"tag":  map[string]any{"value": "v1" + strings.Repeat("0", 300)},
			},
			"result":          map[string]any{"tag": "v2\x07" + strings.Repeat("0", 300)},
			"updateAvailable": true,
		})
	}
	body, _ := json.Marshal(many)
	u.set(func(u *upstream) { u.body = body })
	v, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Items []struct{ Title, Source, Summary string }
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Items) != maxRows {
		t.Errorf("rows = %d, want %d", len(d.Items), maxRows)
	}
	if v.Stat == nil || v.Stat.Value != "60" {
		t.Errorf("stat = %+v, want 60", v.Stat)
	}
	for _, it := range d.Items {
		if len([]rune(it.Title)) > maxTitle || len([]rune(it.Source)) > maxTitle || len([]rune(it.Summary)) > maxSummary ||
			strings.ContainsAny(it.Title+it.Summary, "\x00\n\x07") {
			t.Errorf("item = %+v", it)
		}
	}
	checked(t, v)
}

// AC5
func TestFetchErrors(t *testing.T) {
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.body = tt.status, []byte(tt.body) })
			_, err := New().Fetch(context.Background(), cardOf(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
	_, err := New().Fetch(context.Background(), integration.Card{Type: "wud.updates", Options: json.RawMessage(`{}`)}, env())
	if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("no connection: code = %s", c)
	}
	if _, err := New().Fetch(context.Background(), integration.Card{Type: "wud.nope"}, env()); err == nil {
		t.Error("unknown card type: want an error")
	}
}

func TestBaseURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"http://192.168.1.10:3000", "http://192.168.1.10:3000"},
		{"https://wud.example.com/wud/?x=1#home", "https://wud.example.com/wud"},
		{"http://user:pass@192.168.1.10:3000/", "http://192.168.1.10:3000"},
	}
	for _, tt := range tests {
		c := conn(t, tt.in)
		got, err := baseURL(&c)
		if err != nil || got.String() != tt.want {
			t.Errorf("%q: %v %v, want %s", tt.in, got, err, tt.want)
		}
	}
}
