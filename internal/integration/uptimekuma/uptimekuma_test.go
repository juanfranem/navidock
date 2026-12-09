package uptimekuma

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/juanfranem/navidock/internal/outbound"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct{ method, path, rawPath string }

// upstream is an Uptime Kuma made of fixtures.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	prefix string
	page   []byte
	beats  []byte
	status map[string]int // by path suffix: "page" or "heartbeat"
	seen   []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, page: fixture(t, "page.json"), beats: fixture(t, "heartbeat.json"), status: map[string]int{}}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.URL.EscapedPath()})
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
		u.t.Errorf("%s: no credential must be sent", r.URL.Path)
	}
	path := strings.TrimPrefix(r.URL.Path, u.prefix)
	kind, body := "", []byte(nil)
	switch path {
	case "/api/status-page/homelab":
		kind, body = "page", u.page
	case "/api/status-page/heartbeat/homelab":
		kind, body = "heartbeat", u.beats
	default:
		http.NotFound(w, r)
		return
	}
	if s := u.status[kind]; s != 0 {
		w.WriteHeader(s)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

func conn(t *testing.T, rawURL, slug string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL, "slug": slug})
	// Built by hand: a bad slug must reach Fetch even though the field rules
	// would refuse it first.
	return integration.Connection{ID: "c1", Options: opts}
}

func card(t *testing.T, rawURL, slug, options string) integration.Card {
	t.Helper()
	c := conn(t, rawURL, slug)
	return integration.Card{Type: "uptimekuma.monitors", Options: json.RawMessage(options), Connection: &c}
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

type row struct{ Name, State string }

type monitors struct {
	Summary *row
	Items   []row
}

func fetch(t *testing.T, u *upstream, options string) (integration.Value, monitors) {
	t.Helper()
	v, err := New().Fetch(context.Background(), card(t, u.srv.URL, "homelab", options), env())
	if err != nil {
		t.Fatal(err)
	}
	var m monitors
	if err := json.Unmarshal(v.Data, &m); err != nil {
		t.Fatal(err)
	}
	return v, m
}

// AC1
func TestManifestIsValid(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, impl, _ := reg.Integration("uptimekuma")
	if m.Private {
		t.Error("uptimekuma is public")
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Secret != nil || !c.Testable {
		t.Fatalf("connection = %+v", c)
	}
	keys := map[string]integration.Field{}
	for _, f := range c.Fields {
		keys[f.Key] = f
	}
	if !keys["url"].Required || keys["url"].Type != integration.FieldURL || !keys["slug"].Required || keys["slug"].Type != integration.FieldText || keys["slug"].MaxLength != 64 {
		t.Errorf("fields = %+v", c.Fields)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	spec, _, ok := reg.Lookup("uptimekuma.monitors")
	if !ok || spec.View != "status" || !spec.Stat || spec.TTL != time.Minute || spec.W != 2 || spec.H != 3 {
		t.Errorf("card spec = %+v", spec)
	}
	for opts, valid := range map[string]bool{
		`{"connection":"c1"}`:                     true,
		`{"connection":"c1","show":"problems"}`:   true,
		`{"connection":"c1","show":"all"}`:        true,
		`{"connection":"c1","show":"everything"}`: false,
	} {
		if got := len(integration.ValidateOptions(spec.Fields, json.RawMessage(opts), "options")) == 0; got != valid {
			t.Errorf("%s: valid %v, want %v", opts, got, valid)
		}
	}
	if len(m.I18n["en"]) == 0 || len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("texts en %d es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"connection", "url", "urlHelp", "slug", "slugHelp", "server", "monitors", "monitorsHelp", "show", "showAll", "showProblems"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no text %s", loc, k)
			}
		}
	}
}

// AC1: a bad slug is invalid_options and nothing is sent.
func TestBadSlug(t *testing.T) {
	u := newUpstream(t)
	for _, slug := range []string{"../x", "", strings.Repeat("a", 65), "a b", "a/b", "a?b", "a%2Fb", "é", "a\nb"} {
		_, err := New().Fetch(context.Background(), card(t, u.srv.URL, slug, `{"connection":"c1"}`), env())
		if c, _ := code(err); c != integration.CodeInvalidOptions {
			t.Errorf("fetch %q: err = %v, want invalid_options", slug, err)
		}
		c := conn(t, u.srv.URL, slug)
		if err := New().TestConnection(context.Background(), c, env()); err == nil {
			t.Errorf("test %q: no error", slug)
		} else if cd, _ := code(err); cd != integration.CodeInvalidOptions {
			t.Errorf("test %q: err = %v, want invalid_options", slug, err)
		}
	}
	if reqs := u.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
	for _, slug := range []string{"homelab", "A_b-9", strings.Repeat("a", 64)} {
		if !slugOK(slug) {
			t.Errorf("%q must be valid", slug)
		}
	}
}

// AC2
func TestMonitors(t *testing.T) {
	u := newUpstream(t)
	v, m := fetch(t, u, `{"connection":"c1"}`)
	want := []row{{"Router", "ok"}, {"NAS", "error"}, {"DNS", "warning"}, {"Media server", "paused"}, {"Backup job", "ok"}, {"New monitor", "unknown"}}
	if len(m.Items) != len(want) {
		t.Fatalf("items = %+v", m.Items)
	}
	for i, r := range want {
		if m.Items[i] != r {
			t.Errorf("item %d = %+v, want %+v", i, m.Items[i], r)
		}
	}
	if m.Summary == nil || m.Summary.Name != "Home Lab" || m.Summary.State != "error" {
		t.Errorf("summary = %+v", m.Summary)
	}
	if v.Stat == nil || v.Stat.Value != "2/6" || v.Stat.Label != "" || v.Stat.Unit != "" {
		t.Errorf("stat = %+v", v.Stat)
	}
	reqs := u.requests()
	if len(reqs) != 2 || reqs[0].path != "/api/status-page/homelab" || reqs[1].path != "/api/status-page/heartbeat/homelab" {
		t.Errorf("requests = %+v", reqs)
	}
	checked, err := integration.CheckValueWith("status", true, v, New().Manifest().I18n["en"])
	if err != nil || string(checked.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value or failed: %v", err)
	}
	if strings.Contains(string(v.Data), "url") {
		t.Errorf("no links expected: %s", v.Data)
	}
}

func TestShowProblems(t *testing.T) {
	u := newUpstream(t)
	v, m := fetch(t, u, `{"connection":"c1","show":"problems"}`)
	want := []row{{"NAS", "error"}, {"DNS", "warning"}, {"Media server", "paused"}, {"New monitor", "unknown"}}
	if len(m.Items) != len(want) {
		t.Fatalf("items = %+v", m.Items)
	}
	for i, r := range want {
		if m.Items[i] != r {
			t.Errorf("item %d = %+v, want %+v", i, m.Items[i], r)
		}
	}
	// The stat counts every monitor, before the filter.
	if v.Stat == nil || v.Stat.Value != "2/6" {
		t.Errorf("stat = %+v", v.Stat)
	}
}

func TestSummaryStates(t *testing.T) {
	tests := []struct {
		name, beats, want string
	}{
		{"all up", `{"heartbeatList":{"1":[{"status":1}],"2":[{"status":1}],"3":[{"status":1}],"4":[{"status":1}],"5":[{"status":1}],"6":[{"status":1}]}}`, "ok"},
		{"pending", `{"heartbeatList":{"1":[{"status":1}],"3":[{"status":2}]}}`, "warning"},
		{"down wins over pending", `{"heartbeatList":{"1":[{"status":0}],"3":[{"status":2}]}}`, "error"},
		{"maintenance and none are not a problem", `{"heartbeatList":{"1":[{"status":3}]}}`, "ok"},
		{"no heartbeat object", `{}`, "ok"},
		{"unknown status number", `{"heartbeatList":{"1":[{"status":9}]}}`, "ok"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.beats = []byte(tt.beats)
			_, m := fetch(t, u, `{"connection":"c1"}`)
			if m.Summary == nil || m.Summary.State != tt.want {
				t.Errorf("summary = %+v, want %s", m.Summary, tt.want)
			}
		})
	}
}

func TestPage2x(t *testing.T) {
	u := newUpstream(t)
	u.page = fixture(t, "page-2x.json")
	_, m := fetch(t, u, `{"connection":"c1"}`)
	if len(m.Items) != 2 || m.Items[0].Name != "Router" || m.Items[1].State != "error" {
		t.Errorf("items = %+v", m.Items)
	}
}

func TestNoTitleUsesSlug(t *testing.T) {
	u := newUpstream(t)
	u.page = []byte(`{"config":{},"publicGroupList":[]}`)
	_, m := fetch(t, u, `{"connection":"c1"}`)
	if m.Summary == nil || m.Summary.Name != "homelab" || len(m.Items) != 0 {
		t.Errorf("result = %+v", m)
	}
}

func TestManyMonitors(t *testing.T) {
	var list []string
	for i := 1; i <= 80; i++ {
		list = append(list, fmt.Sprintf(`{"id":%d,"name":"m%d"}`, i, i))
	}
	u := newUpstream(t)
	u.page = []byte(`{"config":{"title":"T"},"publicGroupList":[{"monitorList":[` + strings.Join(list, ",") + `]}]}`)
	v, m := fetch(t, u, `{"connection":"c1"}`)
	if len(m.Items) != 50 || v.Stat.Value != "2/80" {
		t.Errorf("%d items, stat %+v", len(m.Items), v.Stat)
	}
	if _, err := integration.CheckValue("status", true, v); err != nil {
		t.Error(err)
	}
}

// AC3
func TestFetchErrors(t *testing.T) {
	big := []byte(`{"publicGroupList":[]` + strings.Repeat(" ", maxBodyBytes) + `}`)
	tests := []struct {
		name  string
		setup func(*upstream)
		code  string
		up    int
	}{
		{"unknown slug 404", func(u *upstream) { u.status["page"] = 404 }, integration.CodeUpstreamStatus, 404},
		{"page 500", func(u *upstream) { u.status["page"] = 500 }, integration.CodeUpstreamStatus, 500},
		{"page 502", func(u *upstream) { u.status["page"] = 502 }, integration.CodeUpstreamStatus, 502},
		{"heartbeat 500", func(u *upstream) { u.status["heartbeat"] = 500 }, integration.CodeUpstreamStatus, 500},
		{"heartbeat 404", func(u *upstream) { u.status["heartbeat"] = 404 }, integration.CodeUpstreamStatus, 404},
		{"page over 2 MiB", func(u *upstream) { u.page = big }, integration.CodeInvalidResponse, 0},
		{"heartbeat over 2 MiB", func(u *upstream) { u.beats = []byte(`{"heartbeatList":{}` + strings.Repeat(" ", maxBodyBytes) + `}`) }, integration.CodeInvalidResponse, 0},
		{"page not JSON", func(u *upstream) { u.page = []byte("<html>Login</html>") }, integration.CodeInvalidResponse, 0},
		{"heartbeat not JSON", func(u *upstream) { u.beats = []byte("<html>") }, integration.CodeInvalidResponse, 0},
		{"no publicGroupList", func(u *upstream) { u.page = []byte(`{"config":{"title":"x"}}`) }, integration.CodeInvalidResponse, 0},
		{"publicGroupList null", func(u *upstream) { u.page = []byte(`{"publicGroupList":null}`) }, integration.CodeInvalidResponse, 0},
		{"publicGroupList a string", func(u *upstream) { u.page = []byte(`{"publicGroupList":"x"}`) }, integration.CodeInvalidResponse, 0},
		{"page an array", func(u *upstream) { u.page = []byte(`[]`) }, integration.CodeInvalidResponse, 0},
		{"heartbeat an array", func(u *upstream) { u.beats = []byte(`[]`) }, integration.CodeInvalidResponse, 0},
		{"heartbeatList a string", func(u *upstream) { u.beats = []byte(`{"heartbeatList":"x"}`) }, integration.CodeInvalidResponse, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			tt.setup(u)
			_, err := New().Fetch(context.Background(), card(t, u.srv.URL, "homelab", `{"connection":"c1"}`), env())
			if c, s := code(err); c != tt.code || s != tt.up {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.up)
			}
		})
	}
}

// AC3: only GET, only the two paths, the slug path-escaped, a sub-path kept.
func TestRequestsAreGetOnTwoPaths(t *testing.T) {
	u := newUpstream(t)
	u.prefix = "/status"
	raw := u.srv.URL + "/status/?x=1#f"
	if _, err := New().Fetch(context.Background(), card(t, raw, "homelab", `{"connection":"c1"}`), env()); err != nil {
		t.Fatal(err)
	}
	reqs := u.requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %+v", reqs)
	}
	for i, p := range []string{"/status/api/status-page/homelab", "/status/api/status-page/heartbeat/homelab"} {
		if reqs[i].method != http.MethodGet || reqs[i].path != p {
			t.Errorf("request %d = %+v, want GET %s", i, reqs[i], p)
		}
	}
	if got := pagePath("a_b-C9"); got != "api/status-page/a_b-C9" {
		t.Errorf("pagePath = %q", got)
	}
}

func TestNotConfigured(t *testing.T) {
	_, err := New().Fetch(context.Background(), integration.Card{Type: "uptimekuma.monitors", Options: json.RawMessage(`{}`)}, env())
	if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("err = %v", err)
	}
	c := integration.Connection{Options: json.RawMessage(`{"url":"ftp://x","slug":"homelab"}`)}
	_, err = New().Fetch(context.Background(), integration.Card{Type: "uptimekuma.monitors", Options: json.RawMessage(`{}`), Connection: &c}, env())
	if cd, _ := code(err); cd != integration.CodeNotConfigured {
		t.Errorf("err = %v", err)
	}
	_, err = New().Fetch(context.Background(), integration.Card{Type: "uptimekuma.other", Options: json.RawMessage(`{}`)}, env())
	if cd, _ := code(err); cd != integration.CodeNotConfigured {
		t.Errorf("err = %v", err)
	}
}

// AC3: the test asks for the status page only.
func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL, "homelab"), env()); err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/api/status-page/homelab" || reqs[0].method != http.MethodGet {
		t.Errorf("requests = %+v", reqs)
	}
	for name, setup := range map[string]func(*upstream){
		"404":                func(u *upstream) { u.status["page"] = 404 },
		"no publicGroupList": func(u *upstream) { u.page = []byte(`{"config":{}}`) },
		"not JSON":           func(u *upstream) { u.page = []byte("x") },
	} {
		u := newUpstream(t)
		setup(u)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL, "homelab"), env()); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// An address with user info sends no Authorization header (the fake fails the
// test on any).
func TestAddressUserInfoIsDropped(t *testing.T) {
	u := newUpstream(t)
	withInfo := strings.Replace(u.srv.URL, "http://", "http://ana:hunter2@", 1)
	if _, err := New().Fetch(context.Background(), card(t, withInfo, "homelab", `{"connection":"c1"}`), env()); err != nil {
		t.Fatal(err)
	}
	if err := New().TestConnection(context.Background(), conn(t, withInfo, "homelab"), env()); err != nil {
		t.Fatal(err)
	}
	if len(u.requests()) != 3 {
		t.Fatalf("requests = %+v", u.requests())
	}
}

// The host adds no credential to an Uptime Kuma connection, and the same
// fetch works through the host's fetcher.
func TestThroughHost(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("uptimekuma")
	opts, _ := json.Marshal(map[string]string{"url": u.srv.URL, "slug": "homelab"})
	c, err := integration.ResolveConnection(m.Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(integration.Card{Type: "uptimekuma.monitors", Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}).Wait(ctx)
	if !ok || r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
}
