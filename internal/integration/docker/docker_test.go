package docker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

var hexID = regexp.MustCompile(`^[0-9A-Fa-f]{12,64}$`)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct {
	method, path, rawQuery string
	header                 http.Header
	body                   int64
}

// proxy is a Docker socket proxy made of fixtures. It records every request
// and fails the test of any request that is not `GET /containers/json` with
// the query of the spec, or that carries credentials or a body (AC2): the
// check runs in every test of the package that uses it.
type proxy struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	status int
	body   []byte
	seen   []request
}

func newProxy(t *testing.T) *proxy {
	t.Helper()
	p := &proxy{t: t}
	p.srv = httptest.NewServer(http.HandlerFunc(p.serve))
	t.Cleanup(p.srv.Close)
	return p
}

// prefix is a sub-path the proxy lives under, to prove it is kept.
const prefix = "/docker-proxy"

func (p *proxy) serve(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, prefix)
	sent, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	p.seen = append(p.seen, request{r.Method, path, r.URL.RawQuery, r.Header.Clone(), int64(len(sent))})
	status, body := p.status, p.body
	p.mu.Unlock()
	if r.Method != http.MethodGet {
		p.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if path != "/containers/json" {
		p.t.Errorf("unexpected path %s", r.URL.Path)
		w.WriteHeader(http.StatusForbidden)
		return
	}
	switch r.URL.RawQuery {
	case "all=true", "all=false", "all=true&limit=1":
	default:
		p.t.Errorf("unexpected query %q", r.URL.RawQuery)
	}
	for _, h := range []string{"Authorization", "Cookie", "Proxy-Authorization", "X-Api-Key"} {
		if v := r.Header.Get(h); v != "" {
			p.t.Errorf("request carries %s: %q", h, v)
		}
	}
	if len(sent) > 0 || r.ContentLength > 0 {
		p.t.Errorf("request has a body of %d bytes", len(sent))
	}
	if body == nil {
		name := "containers.json"
		if r.URL.Query().Get("all") == "false" {
			name = "containers-running.json"
		}
		body = fixture(p.t, name)
	}
	if status == 0 {
		status = http.StatusOK
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (p *proxy) requests() []request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]request(nil), p.seen...)
}

func (p *proxy) answer(status int, body []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status, p.body = status, body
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

func card(t *testing.T, rawURL, opts string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	if opts == "" {
		opts = `{"connection":"c1"}`
	}
	return integration.Card{Type: "docker.containers", Options: json.RawMessage(opts), Connection: &c}
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func code(err error) (code, permission string, status int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Permission, e.Status
	}
	return "", "", 0
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func fetchThroughHost(t *testing.T, c integration.Card) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: secrets{}})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

type statusOut struct {
	Summary integration.StatusRow
	Items   []integration.StatusRow
	Stat    string
	Label   string
}

func fetch(t *testing.T, p *proxy, opts string) (statusOut, error) {
	t.Helper()
	v, err := New().Fetch(context.Background(), card(t, p.srv.URL+prefix, opts), env())
	if err != nil {
		return statusOut{}, err
	}
	if _, cerr := integration.CheckValueWith("status", true, v, nil); cerr != nil {
		t.Fatalf("CheckValueWith: %v", cerr)
	}
	var d struct {
		Summary integration.StatusRow   `json:"summary"`
		Items   []integration.StatusRow `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return statusOut{d.Summary, d.Items, v.Stat.Value, v.Stat.Label}, nil
}

// AC1
func TestManifestIsValid(t *testing.T) {
	if _, err := integration.NewRegistry(New()); err != nil {
		t.Fatal(err)
	}
	m := New().Manifest()
	if m.ID != "docker" || m.Private {
		t.Errorf("manifest = %s private=%v", m.ID, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Secret != nil {
		t.Fatalf("connection = %+v: want a url, InsecureTLS and no secret", c)
	}
	if len(c.Fields) != 1 || c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Errorf("connection fields = %+v", c.Fields)
	}
	if len(m.Cards) != 1 {
		t.Fatalf("cards = %d", len(m.Cards))
	}
	cs := m.Cards[0]
	if cs.Type != "docker.containers" || cs.View != "status" || !cs.Stat || cs.TTL != 30*time.Second || cs.W != 2 || cs.H != 3 {
		t.Errorf("card = %+v", cs)
	}
	keys := []string{c.LabelKey}
	for _, f := range c.Fields {
		keys = append(keys, f.LabelKey, f.HelpKey)
	}
	keys = append(keys, cs.LabelKey)
	for _, f := range cs.Fields {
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
		for _, want := range []string{"CONTAINERS=1", "docker"} {
			if h := m.I18n[loc]["urlHelp"]; !strings.Contains(strings.ToLower(h), strings.ToLower(want)) {
				t.Errorf("%s: urlHelp lacks %q: %q", loc, want, h)
			}
		}
	}
	if len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("en has %d texts, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
	if !strings.Contains(m.I18n["en"]["urlHelp"], "Never the Docker socket or the Docker daemon's own port.") {
		t.Errorf("urlHelp = %q", m.I18n["en"]["urlHelp"])
	}
}

// AC3
func TestContainers(t *testing.T) {
	p := newProxy(t)
	got, err := fetch(t, p, "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range got.Items {
		names = append(names, r.Name+":"+r.State)
		if !hexID.MatchString(r.ID) || r.URL != "" {
			t.Errorf("%s: id %q url %q: a proxy has no web UI; the id is the action target", r.Name, r.ID, r.URL)
		}
	}
	want := "authelia:running bookstack:warning cadvisor:paused db-1:warning gitea:stopped going-away:stopped mystery:unknown " +
		"new-app:stopped old-proxy:error"
	if strings.Join(names, " ") != want {
		t.Errorf("rows %v", names)
	}
	// 9 valid containers (the non-hex id is skipped), 2 running.
	if got.Stat != "2/9" || got.Label != "127.0.0.1" || got.Summary.State != "ok" || got.Summary.Name != "127.0.0.1" {
		t.Errorf("stat %q label %q summary %+v", got.Stat, got.Label, got.Summary)
	}
	reqs := p.requests()
	if len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != "/containers/json" || reqs[0].rawQuery != "all=true" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestContainersShowRunning(t *testing.T) {
	p := newProxy(t)
	got, err := fetch(t, p, `{"connection":"c1","show":"running"}`)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range got.Items {
		names = append(names, r.Name+":"+r.State)
	}
	if strings.Join(names, " ") != "authelia:running bookstack:warning" || got.Stat != "2/2" {
		t.Errorf("rows %v stat %s", names, got.Stat)
	}
	if reqs := p.requests(); len(reqs) != 1 || reqs[0].rawQuery != "all=false" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestSummaryStates(t *testing.T) {
	for _, tt := range []struct {
		name, body, show, state, stat string
		rows                          int
	}{
		{"none running", `[{"Id":"aaaaaaaaaaaa","Names":["/a"],"State":"exited","Status":"Exited"}]`, "", "error", "0/1", 1},
		{"none running, only running shown", `[{"Id":"aaaaaaaaaaaa","Names":["/a"],"State":"exited","Status":"Exited"}]`, "running", "error", "0/1", 0},
		{"empty host", `[]`, "", "ok", "0/0", 0},
		{"one running", `[{"Id":"aaaaaaaaaaaa","Names":["/a"],"State":"running","Status":"Up"},{"Id":"bbbbbbbbbbbb","Names":["/b"],"State":"exited","Status":"Exited"}]`, "", "ok", "1/2", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := newProxy(t)
			p.answer(200, []byte(tt.body))
			opts := `{"connection":"c1","show":"` + tt.show + `"}`
			got, err := fetch(t, p, opts)
			if err != nil || got.Summary.State != tt.state || got.Stat != tt.stat || len(got.Items) != tt.rows {
				t.Errorf("got %+v err %v", got, err)
			}
		})
	}
}

func TestEmptyFixture(t *testing.T) {
	p := newProxy(t)
	p.answer(200, fixture(t, "containers-empty.json"))
	got, err := fetch(t, p, "")
	if err != nil || got.Stat != "0/0" || len(got.Items) != 0 || got.Summary.State != "ok" {
		t.Errorf("got %+v err %v", got, err)
	}
}

func TestMoreThanFiftyRowsCountBeforeTheCut(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("[")
	for i := 0; i < 60; i++ {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString(`{"Id":"` + strings.Repeat(string(rune('a'+i%6)), 11) + string(rune('0'+i/10)) + `","Names":["/c` + string(rune('0'+i/10)) + string(rune('0'+i%10)) + `"],"State":"running","Status":"Up"}`)
	}
	sb.WriteString("]")
	p := newProxy(t)
	p.answer(200, []byte(sb.String()))
	got, err := fetch(t, p, "")
	if err != nil || len(got.Items) != 50 || got.Stat != "60/60" {
		t.Errorf("rows %d stat %s err %v", len(got.Items), got.Stat, err)
	}
}

// AC2: every request of Fetch and Test is the one GET, and the proxy fails
// the test of any other (see proxy.serve).
func TestRequestsAreOnlyTheListing(t *testing.T) {
	p := newProxy(t)
	if _, err := fetch(t, p, ""); err != nil {
		t.Fatal(err)
	}
	if err := New().TestConnection(context.Background(), conn(t, p.srv.URL+prefix), env()); err != nil {
		t.Fatal(err)
	}
	reqs := p.requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %+v", reqs)
	}
	for i, q := range []string{"all=true", "all=true&limit=1"} {
		r := reqs[i]
		if r.method != http.MethodGet || r.path != "/containers/json" || r.rawQuery != q || r.body > 0 {
			t.Errorf("request %d = %+v, want GET /containers/json?%s with no body", i, r, q)
		}
		for _, h := range []string{"Authorization", "Cookie", "Proxy-Authorization"} {
			if v := r.header.Get(h); v != "" {
				t.Errorf("request %d sends %s %q", i, h, v)
			}
		}
	}
}

// AC4
var errorCases = []struct {
	name       string
	status     int
	body       []byte
	code, perm string
	upStatus   int
}{
	{"403 section off", 403, []byte("403 Forbidden\n"), integration.CodeMissingPermission, "CONTAINERS", 403},
	{"404", 404, []byte(`{"message":"page not found"}`), integration.CodeUpstreamStatus, "", 404},
	{"500", 500, nil, integration.CodeUpstreamStatus, "", 500},
	{"502", 502, nil, integration.CodeUpstreamStatus, "", 502},
	{"html page", 200, []byte(`<html>proxy</html>`), integration.CodeInvalidResponse, "", 0},
	{"an object", 200, []byte(`{"message":"x"}`), integration.CodeInvalidResponse, "", 0},
	{"null", 200, []byte(`null`), integration.CodeInvalidResponse, "", 0},
	{"body over 4 MiB", 200, []byte(`[]` + strings.Repeat(" ", maxBodyBytes)), integration.CodeInvalidResponse, "", 0},
}

func TestFetchErrors(t *testing.T) {
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			p := newProxy(t)
			p.answer(tt.status, tt.body)
			_, err := fetch(t, p, "")
			if c, perm, s := code(err); c != tt.code || perm != tt.perm || s != tt.upStatus {
				t.Errorf("err = %v (%s %q %d), want %s %q %d", err, c, perm, s, tt.code, tt.perm, tt.upStatus)
			}
		})
	}
}

func TestTestConnection(t *testing.T) {
	p := newProxy(t)
	if err := New().TestConnection(context.Background(), conn(t, p.srv.URL+prefix), env()); err != nil {
		t.Fatal(err)
	}
	if reqs := p.requests(); len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != "/containers/json" || reqs[0].rawQuery != "all=true&limit=1" {
		t.Errorf("requests = %+v", reqs)
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			p := newProxy(t)
			p.answer(tt.status, tt.body)
			err := New().TestConnection(context.Background(), conn(t, p.srv.URL+prefix), env())
			if c, perm, s := code(err); c != tt.code || perm != tt.perm || s != tt.upStatus {
				t.Errorf("err = %v (%s %q %d), want %s %q %d", err, c, perm, s, tt.code, tt.perm, tt.upStatus)
			}
		})
	}
}

// A refused section reaches the card as missing_permission with the name.
func TestMissingPermissionThroughHost(t *testing.T) {
	p := newProxy(t)
	p.answer(403, fixture(t, "forbidden.txt"))
	r := fetchThroughHost(t, card(t, p.srv.URL+prefix, ""))
	if r.Error == nil || r.Error.Code != integration.CodeMissingPermission || r.Error.Permission != "CONTAINERS" {
		t.Errorf("error = %+v", r.Error)
	}
}

// No secret: the connection works with none bound and sends no header.
func TestNoSecretNeeded(t *testing.T) {
	p := newProxy(t)
	r := fetchThroughHost(t, card(t, p.srv.URL+prefix, ""))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	if reqs := p.requests(); len(reqs) != 1 {
		t.Errorf("requests = %+v", reqs)
	}
}

// AC4: the host's outbound rules apply; no request leaves for a link-local or
// metadata address.
func TestBlockedAddress(t *testing.T) {
	for _, addr := range []string{"http://169.254.169.254", "http://169.254.169.254:2375/proxy", "http://[fe80::1]:2375", "http://[fd00:ec2::254]"} {
		r := fetchThroughHost(t, card(t, addr, ""))
		if r.Error == nil || r.Error.Code != integration.CodeBlockedAddress {
			t.Errorf("%s: error = %+v, want blocked_address", addr, r.Error)
		}
	}
}

// AC4: the connection Test goes through the same outbound rules (and gets the
// missing_permission of a refused section).
func TestConnectionTestThroughHost(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: secrets{}})
	for _, addr := range []string{"http://169.254.169.254", "http://[fe80::1]:2375"} {
		if info := f.TestConnection(context.Background(), New(), conn(t, addr), nil, nil); info == nil || info.Code != integration.CodeBlockedAddress {
			t.Errorf("%s: test = %+v, want blocked_address", addr, info)
		}
	}
	p := newProxy(t)
	if info := f.TestConnection(context.Background(), New(), conn(t, p.srv.URL+prefix), nil, nil); info != nil {
		t.Errorf("test = %+v", info)
	}
	p.answer(403, fixture(t, "forbidden.txt"))
	if info := f.TestConnection(context.Background(), New(), conn(t, p.srv.URL+prefix), nil, nil); info == nil || info.Code != integration.CodeMissingPermission || info.Permission != "CONTAINERS" {
		t.Errorf("refused section: test = %+v", info)
	}
}

// Only http(s) URLs: no unix socket, no file path, no credentials. Nothing is
// requested and nothing is dialled.
func TestOnlyHTTPAddresses(t *testing.T) {
	p := newProxy(t)
	for _, raw := range []string{
		"unix:///var/run/docker.sock", "unix://var/run/docker.sock", "http+unix://%2Fvar%2Frun%2Fdocker.sock",
		"/var/run/docker.sock", "docker.sock", "file:///var/run/docker.sock", "npipe:////./pipe/docker_engine",
		"tcp://127.0.0.1:2375", "ftp://example.com", "ws://example.com", "", "http://", "https:///containers",
		"http://user:pass@" + strings.TrimPrefix(p.srv.URL, "http://"), "http://:secret@" + strings.TrimPrefix(p.srv.URL, "http://"),
	} {
		opts, _ := json.Marshal(map[string]string{"url": raw})
		c := integration.Connection{ID: "c1", Options: opts}
		cd := integration.Card{Type: "docker.containers", Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}
		_, err := New().Fetch(context.Background(), cd, env())
		if cd, _, _ := code(err); cd != integration.CodeNotConfigured {
			t.Errorf("Fetch %q: err = %v, want not_configured", raw, err)
		}
		err = New().TestConnection(context.Background(), c, env())
		if cd, _, _ := code(err); cd != integration.CodeNotConfigured {
			t.Errorf("Test %q: err = %v, want not_configured", raw, err)
		}
		if _, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false); err == nil && !strings.HasPrefix(raw, "http") {
			t.Errorf("ResolveConnection accepted %q", raw)
		}
	}
	if reqs := p.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
	if _, err := baseURL(nil); err == nil {
		t.Error("baseURL(nil) = nil error")
	}
}

func TestSubPathIsKeptAndTrailingSlashDropped(t *testing.T) {
	u, err := baseURL(&integration.Connection{Options: json.RawMessage(`{"url":"https://h.lan:2375/proxy/?a=b#f"}`)})
	if err != nil || u.String() != "https://h.lan:2375/proxy" {
		t.Errorf("baseURL = %v, %v", u, err)
	}
	p := newProxy(t)
	if _, err := fetch(t, p, ""); err != nil {
		t.Fatal(err)
	}
	// serve strips prefix; a request outside it would have failed the path check.
	if reqs := p.requests(); len(reqs) != 1 {
		t.Errorf("requests = %+v", reqs)
	}
}

// Container ids from upstream never enter a path or a link: only an
// invalid-id entry is skipped and no row carries a link or an id.
func TestUpstreamIDsNeverReachPathsOrLinks(t *testing.T) {
	p := newProxy(t)
	got, err := fetch(t, p, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range got.Items {
		if r.Name == "bad-id" {
			t.Error("an entry with a non-hex id was listed")
		}
		if !hexID.MatchString(r.ID) || r.URL != "" {
			t.Errorf("%s has id %q (want 12-64 hex) or link %q", r.Name, r.ID, r.URL)
		}
	}
	for _, r := range p.requests() {
		if r.path != "/containers/json" {
			t.Errorf("request path %q", r.path)
		}
	}
}

// Upstream text is cleaned by the host and stays plain text: control and
// bidirectional characters are removed, markup is not interpreted (the UI
// renders names as text).
func TestUpstreamTextIsCleaned(t *testing.T) {
	p := newProxy(t)
	p.answer(200, []byte(`[{"Id":"aaaaaaaaaaaa","Names":["/evil\u001b[31m\u202e\u0000<img src=x onerror=alert(1)>"],"State":"running","Status":"Up"}]`))
	r := fetchThroughHost(t, card(t, p.srv.URL+prefix, ""))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	var d struct {
		Items []integration.StatusRow `json:"items"`
	}
	if err := json.Unmarshal(r.Value.Data, &d); err != nil || len(d.Items) != 1 {
		t.Fatalf("data = %s err %v", r.Value.Data, err)
	}
	for _, c := range d.Items[0].Name {
		if unicode.IsControl(c) || c == '\u202e' {
			t.Errorf("name %q keeps %U", d.Items[0].Name, c)
		}
	}
	if d.Items[0].URL != "" {
		t.Errorf("link %q", d.Items[0].URL)
	}
}

// A redirect to another host is followed by the host's client only under its
// rules, and no credentials exist to leak: the other host sees no auth header.
func TestRedirectCarriesNothing(t *testing.T) {
	var mu sync.Mutex
	var foreign []http.Header
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, r.Header.Clone())
		mu.Unlock()
		_, _ = w.Write(fixture(t, "containers-empty.json"))
	}))
	defer other.Close()
	p := newProxy(t)
	p.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path+"?"+r.URL.RawQuery, http.StatusFound)
	})
	u, _ := url.Parse(p.srv.URL)
	r := fetchThroughHost(t, card(t, u.String(), ""))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0].Get("Authorization") != "" || foreign[0].Get("Cookie") != "" {
		t.Errorf("other host saw %+v", foreign)
	}
}

func TestUnknownCardType(t *testing.T) {
	p := newProxy(t)
	c := card(t, p.srv.URL, "")
	c.Type = "docker.images"
	_, err := New().Fetch(context.Background(), c, env())
	if cd, _, _ := code(err); cd != integration.CodeNotConfigured {
		t.Errorf("err = %v", err)
	}
	if reqs := p.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v", reqs)
	}
}
