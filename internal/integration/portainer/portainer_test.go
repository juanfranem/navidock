package portainer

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

const testKey = "ptr_k3y0123456789abcdefABCDEF="

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct {
	method, path, key string
	query             url.Values
}

// upstream is a Portainer made of fixtures. Every request must be a GET to
// one of the two paths and carry the test key.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	status int
	body   []byte
	seen   []request
}

const containersPath = "/api/endpoints/2/docker/containers/json"

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/portainer")
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, path, r.Header.Get("X-API-Key"), r.URL.Query()})
	status, body := u.status, u.body
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("X-API-Key"); got != testKey {
		u.t.Errorf("%s: X-API-Key = %q", r.URL.Path, got)
	}
	var name string
	switch path {
	case "/api/endpoints":
		name = "endpoints.json"
	case containersPath:
		name = "containers.json"
	default:
		u.t.Errorf("unexpected path %s", r.URL.Path)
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

func (u *upstream) answer(status int, body []byte) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.status, u.body = status, body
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
		opts = `{"connection":"c1","environment":2}`
	}
	return integration.Card{Type: typ, Options: json.RawMessage(opts), Connection: &c}
}

// withKey stands in for the host's injector in tests that call Fetch directly.
type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-API-Key", testKey)
	return k.base.RoundTrip(r)
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	c.Transport = withKey{c.Transport}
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

func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "portainer", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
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
	v, err := New().Fetch(context.Background(), card(t, typ, u.srv.URL+"/portainer", opts), env())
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

// AC6
func TestManifestIsValid(t *testing.T) {
	if _, err := integration.NewRegistry(New()); err != nil {
		t.Fatal(err)
	}
	m := New().Manifest()
	if m.ID != "portainer" || m.Private {
		t.Errorf("manifest = %s private=%v", m.ID, m.Private)
	}
	c := m.Connection
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "X-API-Key"}
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Secret == nil || *c.Secret != want {
		t.Fatalf("connection = %+v", c)
	}
	var env *integration.Field
	for _, cs := range m.Cards {
		if !cs.Stat || cs.View != "status" || cs.TTL != time.Minute {
			t.Errorf("%s: view %s stat %v ttl %v", cs.Type, cs.View, cs.Stat, cs.TTL)
		}
		for i, f := range cs.Fields {
			if f.Key == "environment" {
				env = &cs.Fields[i]
			}
		}
	}
	if len(m.Cards) != 2 || env == nil || !env.Required || env.Type != integration.FieldNumber || env.Min == nil || *env.Min != 1 {
		t.Errorf("cards %d, environment field %+v", len(m.Cards), env)
	}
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

// AC7
func TestEnvironments(t *testing.T) {
	u := newUpstream(t)
	got, err := fetch(t, "portainer.environments", u, `{"connection":"c1"}`)
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ name, state, url string }
	base := u.srv.URL + "/portainer/#!/"
	want := []row{
		{"Agent-NAS", "ok", base + "2/docker/dashboard"},
		{"edge-garage", "error", base + "3/docker/dashboard"},
		{"primary", "ok", base + "1/docker/dashboard"},
		{"provisioning-host", "unknown", base + "4/docker/dashboard"},
		{"weird", "unknown", base + "6/docker/dashboard"},
	}
	if len(got.Items) != len(want) {
		t.Fatalf("items = %+v", got.Items)
	}
	for i, w := range want {
		if g := (row{got.Items[i].Name, got.Items[i].State, got.Items[i].URL}); g != w {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
	}
	if got.Stat != "2/5" || got.Summary.State != "ok" || got.Summary.Name != "127.0.0.1" {
		t.Errorf("stat %q summary %+v", got.Stat, got.Summary)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].path != "/api/endpoints" || reqs[0].method != http.MethodGet || reqs[0].query.Encode() != "excludeSnapshots=true" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestEnvironmentsAllDown(t *testing.T) {
	u := newUpstream(t)
	u.answer(200, []byte(`[{"Id":1,"Name":"a","Type":1,"Status":2}]`))
	got, err := fetch(t, "portainer.environments", u, `{"connection":"c1"}`)
	if err != nil || got.Summary.State != "error" || got.Stat != "0/1" {
		t.Errorf("got %+v err %v", got, err)
	}
	u.answer(200, []byte(`[]`))
	got, err = fetch(t, "portainer.environments", u, `{"connection":"c1"}`)
	if err != nil || got.Summary.State != "ok" || got.Stat != "0/0" || len(got.Items) != 0 {
		t.Errorf("empty: got %+v err %v", got, err)
	}
}

func TestContainers(t *testing.T) {
	u := newUpstream(t)
	got, err := fetch(t, "portainer.containers", u, "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range got.Items {
		names = append(names, r.Name+":"+r.State)
	}
	want := "authelia:running bookstack:warning cadvisor:paused db-1:warning gitea:stopped old-proxy:error"
	if strings.Join(names, " ") != want || got.Stat != "2/6" {
		t.Errorf("rows %v stat %s", names, got.Stat)
	}
	wantURL := u.srv.URL + "/portainer/#!/2/docker/containers/" + strings.Repeat("1", 64)
	if got.Items[0].URL != wantURL {
		t.Errorf("link = %q, want %q", got.Items[0].URL, wantURL)
	}
	for _, r := range got.Items {
		if r.ID != "" {
			t.Errorf("%s: id %q leaks the container id as an action target", r.Name, r.ID)
		}
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].path != containersPath || reqs[0].query.Encode() != "all=true" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestContainersShowRunning(t *testing.T) {
	u := newUpstream(t)
	got, err := fetch(t, "portainer.containers", u, `{"connection":"c1","environment":2,"show":"running"}`)
	if err != nil {
		t.Fatal(err)
	}
	// The fixture still holds stopped ones: the card filters as well.
	var names []string
	for _, r := range got.Items {
		names = append(names, r.Name)
	}
	if strings.Join(names, " ") != "authelia bookstack" || got.Stat != "2/6" {
		t.Errorf("rows %v stat %s", names, got.Stat)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].query.Encode() != "all=false" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestContainersBadEnvironment(t *testing.T) {
	u := newUpstream(t)
	for _, opts := range []string{`{"connection":"c1"}`, `{"connection":"c1","environment":0}`, `{"connection":"c1","environment":-3}`, `{"connection":"c1","environment":"2/../x"}`} {
		_, err := fetch(t, "portainer.containers", u, opts)
		if c, _ := code(err); c != integration.CodeNotConfigured {
			t.Errorf("%s: err = %v", opts, err)
		}
	}
	if reqs := u.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

// AC8
var errorCases = []struct {
	name   string
	status int
	body   []byte
	code   string
	upCode int
}{
	{"401", 401, nil, integration.CodeUpstreamUnauthorized, 401},
	{"403", 403, nil, integration.CodeUpstreamUnauthorized, 403},
	{"404 unknown environment", 404, []byte(`{"message":"not found"}`), integration.CodeUpstreamStatus, 404},
	{"500", 500, nil, integration.CodeUpstreamStatus, 500},
	{"502", 502, nil, integration.CodeUpstreamStatus, 502},
	{"login page", 200, []byte(`<html>Portainer</html>`), integration.CodeInvalidResponse, 0},
	{"an object", 200, []byte(`{"message":"x"}`), integration.CodeInvalidResponse, 0},
	{"null", 200, []byte(`null`), integration.CodeInvalidResponse, 0},
	{"body over 4 MiB", 200, []byte(`[]` + strings.Repeat(" ", maxBodyBytes)), integration.CodeInvalidResponse, 0},
}

func TestFetchErrors(t *testing.T) {
	for _, typ := range []string{"portainer.environments", "portainer.containers"} {
		for _, tt := range errorCases {
			t.Run(typ+"/"+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				u.answer(tt.status, tt.body)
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
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+"/portainer"), env()); err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != "/api/endpoints" || reqs[0].query.Encode() != "excludeSnapshots=true" {
		t.Errorf("requests = %+v", reqs)
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.answer(tt.status, tt.body)
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL+"/portainer"), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

// AC6: the key reaches only the bound origin.
func TestKeyThroughHost(t *testing.T) {
	u := newUpstream(t)
	r := fetchThroughHost(t, card(t, "portainer.containers", u.srv.URL+"/portainer", ""), keyFor(t, u.srv.URL+"/portainer"))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].key != testKey {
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
	s := keyFor(t, u.srv.URL+"/portainer")["c1"]
	if info := f.TestConnection(context.Background(), New(), conn(t, u.srv.URL+"/portainer"), New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].key != testKey {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                 secrets{},
		"secret for another origin": keyFor(t, other.srv.URL),
	} {
		r := fetchThroughHost(t, card(t, "portainer.environments", u.srv.URL+"/portainer", `{"connection":"c1"}`), src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
	}
	if reqs := append(u.requests(), other.requests()...); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

func TestRedirectToAnotherHostCarriesNoKey(t *testing.T) {
	var mu sync.Mutex
	var foreign []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, key: r.Header.Get("X-API-Key")})
		mu.Unlock()
		_, _ = w.Write(fixture(t, "endpoints.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	r := fetchThroughHost(t, card(t, "portainer.environments", u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0].key != "" {
		t.Errorf("other host saw %+v, want one request without the key", foreign)
	}
}
