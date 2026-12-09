package proxmox

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const testToken = "user@pve!nd=0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct {
	method, path, auth string
	query              url.Values
}

// upstream is a Proxmox server made of fixtures. Every request must be a GET
// carrying the test token.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu      sync.Mutex
	status  map[string]int    // path -> status (default 200)
	body    map[string][]byte // path -> body (default: the fixture)
	fixture map[string]string
	seen    []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, status: map[string]int{}, body: map[string][]byte{}, fixture: map[string]string{
		"/api2/json/version":           "version.json",
		"/api2/json/nodes":             "nodes.json",
		"/api2/json/cluster/resources": "resources-vm.json",
	}}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/pve")
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, path, r.Header.Get("Authorization"), r.URL.Query()})
	status, body := u.status[path], u.body[path]
	name, ok := u.fixture[path]
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("Authorization"); got != "PVEAPIToken="+testToken {
		u.t.Errorf("%s: Authorization = %q", r.URL.Path, got)
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	if body == nil {
		body = fixture(u.t, name)
	}
	if status == 0 {
		status = http.StatusOK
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

// answer replaces what path says.
func (u *upstream) answer(path string, status int, body []byte) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.status[path], u.body[path] = status, body
}

func (u *upstream) use(path, name string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.fixture[path], u.body[path] = name, nil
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

func card(t *testing.T, typ, rawURL, opts string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	if opts == "" {
		opts = `{"connection":"c1"}`
	}
	return integration.Card{Type: typ, Options: json.RawMessage(opts), Connection: &c}
}

// withToken stands in for the host's injector in tests that call Fetch directly.
type withToken struct{ base http.RoundTripper }

func (k withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "PVEAPIToken="+testToken)
	return k.base.RoundTrip(r)
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	c.Transport = withToken{c.Transport}
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func code(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

func permissionOf(err error) string {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Permission
	}
	return ""
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func tokenFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "proxmox", Origin: conn(t, rawURL).Origin, Value: testToken, Rev: "1"}}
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

type statusOut struct {
	Summary integration.StatusRow
	Items   []integration.StatusRow
	Stat    string
}

func fetch(t *testing.T, typ string, u *upstream, opts string) (statusOut, error) {
	t.Helper()
	v, err := New().Fetch(context.Background(), card(t, typ, u.srv.URL+"/pve", opts), env())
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
	return statusOut{d.Summary, d.Items, v.Stat.Value}, nil
}

// AC2
func TestManifestIsValid(t *testing.T) {
	if _, err := integration.NewRegistry(New()); err != nil {
		t.Fatal(err)
	}
	m := New().Manifest()
	if m.ID != "proxmox" || m.Private {
		t.Errorf("manifest = %s private=%v", m.ID, m.Private)
	}
	c := m.Connection
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "Authorization", Prefix: "PVEAPIToken="}
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Secret == nil || *c.Secret != want {
		t.Fatalf("connection = %+v", c)
	}
	views := map[string]string{}
	for _, cs := range m.Cards {
		views[cs.Type] = cs.View
		if cs.Private != (cs.Type == "proxmox.nodes") {
			t.Errorf("%s: private = %v, only proxmox.nodes is private (ADR 0065)", cs.Type, cs.Private)
		}
		if !cs.Stat || cs.TTL != time.Minute {
			t.Errorf("%s: stat %v ttl %v", cs.Type, cs.Stat, cs.TTL)
		}
	}
	if len(views) != 2 || views["proxmox.nodes"] != "status" || views["proxmox.guests"] != "status" {
		t.Errorf("cards = %v", views)
	}
	// Every text exists in en and es.
	keys := []string{c.LabelKey, c.Secret.LabelKey, c.Secret.HelpKey}
	for _, f := range c.Fields {
		keys = append(keys, f.LabelKey, f.HelpKey)
	}
	for _, cs := range m.Cards {
		keys = append(keys, cs.LabelKey)
		for _, f := range cs.Fields {
			keys = append(keys, f.LabelKey, f.HelpKey)
			for _, ch := range f.Choices {
				keys = append(keys, ch.LabelKey)
			}
		}
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range keys {
			if k != "" && m.I18n[loc][k] == "" {
				t.Errorf("%s: no text for %q", loc, k)
			}
		}
	}
	if len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("en has %d texts, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
}

// AC3
func TestNodes(t *testing.T) {
	u := newUpstream(t)
	got, err := fetch(t, "proxmox.nodes", u, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Stat != "1/3" {
		t.Errorf("stat = %q", got.Stat)
	}
	if got.Summary.State != "ok" || got.Summary.Name != "127.0.0.1" {
		t.Errorf("summary = %+v", got.Summary)
	}
	if len(got.Items) != 3 {
		t.Fatalf("items = %+v", got.Items)
	}
	pve1, pve2, pve3 := got.Items[0], got.Items[1], got.Items[2]
	if pve1.Name != "pve1" || pve1.State != "ok" || pve1.Usage == nil || pve1.Usage.Used != 17179869184 || pve1.Usage.Total != 34359738368 {
		t.Errorf("pve1 = %+v", pve1)
	}
	if pve2.Name != "pve2" || pve2.State != "error" || pve2.Usage != nil {
		t.Errorf("pve2 = %+v", pve2)
	}
	if pve3.Name != "Pve3" || pve3.State != "unknown" {
		t.Errorf("pve3 = %+v", pve3)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].path != "/api2/json/nodes" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestNodesAllOffline(t *testing.T) {
	u := newUpstream(t)
	u.answer("/api2/json/nodes", 200, []byte(`{"data":[{"node":"a","status":"offline","maxmem":100},{"node":"b","status":"offline","maxmem":100}]}`))
	got, err := fetch(t, "proxmox.nodes", u, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary.State != "error" || got.Stat != "0/2" {
		t.Errorf("summary %+v stat %s", got.Summary, got.Stat)
	}
}

func TestNodesMissingPermission(t *testing.T) {
	for _, name := range []string{"nodes-empty.json", "nodes-no-stats.json"} {
		t.Run(name, func(t *testing.T) {
			u := newUpstream(t)
			u.use("/api2/json/nodes", name)
			_, err := fetch(t, "proxmox.nodes", u, "")
			if c, _ := code(err); c != integration.CodeMissingPermission || permissionOf(err) != "Sys.Audit" {
				t.Fatalf("err = %v, want missing_permission Sys.Audit", err)
			}
		})
	}
}

// AC4
func TestGuests(t *testing.T) {
	tests := []struct {
		name, opts string
		want       []string // name:state in order
		stat       string
	}{
		{"all", ``, []string{"Dns:running", "web:running", "105:stopped", "backup-vm:stopped", "hibernated:paused", "odd:unknown", "paused-vm:paused"}, "2/7"},
		{"running only", `{"connection":"c1","show":"running"}`, []string{"Dns:running", "web:running"}, "2/7"},
		{"qemu", `{"connection":"c1","kind":"qemu"}`, []string{"web:running", "backup-vm:stopped", "hibernated:paused", "odd:unknown", "paused-vm:paused"}, "1/5"},
		{"lxc", `{"connection":"c1","kind":"lxc"}`, []string{"Dns:running", "105:stopped"}, "1/2"},
		{"node", `{"connection":"c1","node":"pve2"}`, []string{"105:stopped", "backup-vm:stopped", "paused-vm:paused"}, "0/3"},
		{"node, kind and show", `{"connection":"c1","node":"pve1","kind":"qemu","show":"running"}`, []string{"web:running"}, "1/3"},
		{"node is exact", `{"connection":"c1","node":"PVE1"}`, nil, "0/0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			got, err := fetch(t, "proxmox.guests", u, tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, r := range got.Items {
				names = append(names, r.Name+":"+r.State)
			}
			if strings.Join(names, " ") != strings.Join(tt.want, " ") || got.Stat != tt.stat {
				t.Errorf("rows = %v stat %s, want %v stat %s", names, got.Stat, tt.want, tt.stat)
			}
			reqs := u.requests()
			if len(reqs) != 1 || reqs[0].path != "/api2/json/cluster/resources" || reqs[0].query.Get("type") != "vm" || len(reqs[0].query) != 1 {
				t.Errorf("requests = %+v", reqs)
			}
		})
	}
}

func TestGuestsUsageOnlyWhileRunning(t *testing.T) {
	u := newUpstream(t)
	got, err := fetch(t, "proxmox.guests", u, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range got.Items {
		switch r.Name {
		case "web":
			if r.Usage == nil || r.Usage.Used != 2147483648 || r.Usage.Total != 4294967296 {
				t.Errorf("web = %+v", r.Usage)
			}
		case "paused-vm", "backup-vm":
			if r.Usage != nil {
				t.Errorf("%s has usage %+v", r.Name, r.Usage)
			}
		}
	}
	if got.Summary.State != "ok" {
		t.Errorf("summary = %+v", got.Summary)
	}
}

func TestGuestsEmptyIsValid(t *testing.T) {
	u := newUpstream(t)
	u.answer("/api2/json/cluster/resources", 200, []byte(`{"data":[]}`))
	got, err := fetch(t, "proxmox.guests", u, "")
	if err != nil || len(got.Items) != 0 || got.Stat != "0/0" || got.Summary.State != "ok" {
		t.Errorf("got %+v err %v", got, err)
	}
}

func TestGuestsForbidden(t *testing.T) {
	u := newUpstream(t)
	u.answer("/api2/json/cluster/resources", http.StatusForbidden, []byte(`{"data":null}`))
	_, err := fetch(t, "proxmox.guests", u, "")
	if c, _ := code(err); c != integration.CodeMissingPermission || permissionOf(err) != "VM.Audit" {
		t.Fatalf("err = %v, want missing_permission VM.Audit", err)
	}
}

// AC5
var errorCases = []struct {
	name   string
	status int
	body   []byte
	code   string
	upCode int
}{
	{"401", 401, []byte(`{"data":null}`), integration.CodeUpstreamUnauthorized, 401},
	{"404", 404, nil, integration.CodeUpstreamStatus, 404},
	{"500", 500, nil, integration.CodeUpstreamStatus, 500},
	{"503", 503, nil, integration.CodeUpstreamStatus, 503},
	{"login page", 200, []byte(`<html>Proxmox login</html>`), integration.CodeInvalidResponse, 0},
	{"no data", 200, []byte(`{"errors":{}}`), integration.CodeInvalidResponse, 0},
	{"null data", 200, []byte(`{"data":null}`), integration.CodeInvalidResponse, 0},
	{"data of the wrong type", 200, []byte(`{"data":"x"}`), integration.CodeInvalidResponse, 0},
	{"body over 2 MiB", 200, []byte(`{"data":[]}` + strings.Repeat(" ", maxBodyBytes)), integration.CodeInvalidResponse, 0},
}

func TestFetchErrors(t *testing.T) {
	for _, typ := range []string{"proxmox.nodes", "proxmox.guests"} {
		for _, tt := range errorCases {
			t.Run(typ+"/"+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				for _, p := range []string{"/api2/json/nodes", "/api2/json/cluster/resources"} {
					u.answer(p, tt.status, tt.body)
				}
				_, err := fetch(t, typ, u, "")
				if c, s := code(err); c != tt.code || s != tt.upCode {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
				}
			})
		}
	}
}

func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+"/pve"), env()); err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != "/api2/json/version" {
		t.Errorf("requests = %+v", reqs)
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.answer("/api2/json/version", tt.status, tt.body)
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL+"/pve"), env())
			if tt.name == "data of the wrong type" {
				if c, _ := code(err); c != integration.CodeInvalidResponse {
					t.Errorf("err = %v", err)
				}
				return
			}
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

// AC2: the host injects the whole header value; nothing without a secret.
func TestTokenThroughHost(t *testing.T) {
	u := newUpstream(t)
	r := fetchThroughHost(t, card(t, "proxmox.nodes", u.srv.URL+"/pve", ""), tokenFor(t, u.srv.URL+"/pve"))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].auth != "PVEAPIToken="+testToken {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestTestConnectionThroughHost(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	s := tokenFor(t, u.srv.URL+"/pve")["c1"]
	if info := f.TestConnection(context.Background(), New(), conn(t, u.srv.URL+"/pve"), New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].auth != "PVEAPIToken="+testToken {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestNoTokenNoRequest(t *testing.T) {
	u := newUpstream(t)
	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                 secrets{},
		"secret for another origin": tokenFor(t, other.srv.URL),
	} {
		r := fetchThroughHost(t, card(t, "proxmox.nodes", u.srv.URL+"/pve", ""), src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
	}
	if reqs := append(u.requests(), other.requests()...); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

func TestRedirectToAnotherHostCarriesNoToken(t *testing.T) {
	var mu sync.Mutex
	var foreign []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization")})
		mu.Unlock()
		_, _ = w.Write(fixture(t, "nodes.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	r := fetchThroughHost(t, card(t, "proxmox.nodes", u.srv.URL, ""), tokenFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0].auth != "" {
		t.Errorf("other host saw %+v, want one request without the token", foreign)
	}
}
