package nextcloud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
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

const testKey = "nc-test-token-0123456789"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct {
	method, path, token, ocs string
	query                    url.Values
}

// upstream is a Nextcloud made of one fixture; every request must be a GET
// carrying the test token.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu      sync.Mutex
	fixture string
	status  int
	body    []byte
	seen    []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, fixture: "info.json", status: http.StatusOK}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("NC-Token"), r.Header.Get("OCS-APIRequest"), r.URL.Query()})
	name, status, body := u.fixture, u.status, u.body
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("NC-Token"); got != testKey {
		u.t.Errorf("%s: NC-Token = %q, want the test key", r.URL.Path, got)
	}
	if !strings.HasSuffix(r.URL.Path, "/ocs/v2.php/apps/serverinfo/api/v1/info") {
		http.NotFound(w, r)
		return
	}
	if body == nil {
		body = fixture(u.t, name)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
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

func card(t *testing.T, typ, rawURL string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: typ, Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}
}

// withKey stands in for the host's injector in tests that call Fetch directly.
type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("NC-Token", testKey)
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
	return secrets{"c1": {Integration: "nextcloud", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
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

// checked runs the host's value check for the card type.
func checked(t *testing.T, typ string, v integration.Value) integration.Value {
	t.Helper()
	for _, c := range New().Manifest().Cards {
		if c.Type == typ {
			out, err := integration.CheckValueWith(c.View, c.Stat, v, New().Manifest().I18n["en"])
			if err != nil {
				t.Fatalf("CheckValueWith: %v", err)
			}
			return out
		}
	}
	t.Fatalf("no card %s", typ)
	return v
}

func fetch(t *testing.T, typ string, u *upstream) (integration.Value, error) {
	t.Helper()
	return New().Fetch(context.Background(), card(t, typ, u.srv.URL), env())
}

func TestManifestIsValid(t *testing.T) {
	n := New()
	if _, err := integration.NewRegistry(n); err != nil {
		t.Fatal(err)
	}
	m := n.Manifest()
	if !m.Private {
		t.Error("nextcloud must be private: guests get sign_in_required")
	}
	if m.ID != "nextcloud" || len(m.Cards) != 2 {
		t.Fatalf("manifest = %s %+v", m.ID, m.Cards)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Origin != "" ||
		len(c.Fields) != 1 || c.Fields[0].Key != "url" || c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "NC-Token"}
	if c.Secret == nil || *c.Secret != want {
		t.Errorf("secret = %+v", c.Secret)
	}
	views := map[string]string{}
	for _, cs := range m.Cards {
		views[cs.Type] = cs.View
		got := integration.CheckCardOptions(cs, n, json.RawMessage(`{"connection":"c1"}`), "o")
		if len(got) != 0 {
			t.Errorf("%s: options problems %v", cs.Type, got)
		}
		if got := integration.CheckCardOptions(cs, n, json.RawMessage(`{}`), "o"); len(got) == 0 {
			t.Errorf("%s: a card without connection is accepted", cs.Type)
		}
	}
	if views["nextcloud.stats"] != "counts" || views["nextcloud.system"] != "gauge" {
		t.Errorf("views = %v", views)
	}
	if !m.Cards[0].Stat || m.Cards[1].Stat {
		t.Errorf("stat flags = %v %v", m.Cards[0].Stat, m.Cards[1].Stat)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"connection", "url", "urlHelp", "key", "keyHelp", "server", "stats", "system",
			"activeUsers", "files", "shares", "appUpdates", "memory", "swap", "cpu"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
}

func TestStats(t *testing.T) {
	u := newUpstream(t)
	r := fetchThroughHost(t, card(t, "nextcloud.stats", u.srv.URL), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %+v", reqs)
	}
	got := reqs[0]
	wantQuery := url.Values{"format": {"json"}, "skipApps": {"false"}}
	if got.method != http.MethodGet || got.path != "/ocs/v2.php/apps/serverinfo/api/v1/info" || got.token != testKey ||
		got.ocs != "true" || !reflect.DeepEqual(got.query, wantQuery) {
		t.Errorf("request = %+v", got)
	}
	var d integration.CountsData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	want := []integration.CountItem{
		{LabelKey: "activeUsers", Value: 5}, {LabelKey: "files", Value: 708860},
		{LabelKey: "shares", Value: 31}, {LabelKey: "appUpdates", Value: 2},
	}
	if !reflect.DeepEqual(d.Items, want) {
		t.Errorf("items = %+v, want %+v", d.Items, want)
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "5" {
		t.Errorf("stat = %+v", r.Value.Stat)
	}
}

func TestStatsSubPathAndMissingItems(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.fixture = "info-minimal.json" })
	raw := u.srv.URL + "/nextcloud/"
	v, err := New().Fetch(context.Background(), card(t, "nextcloud.stats", raw), env())
	if err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/nextcloud/ocs/v2.php/apps/serverinfo/api/v1/info" {
		t.Errorf("requests = %+v", reqs)
	}
	var d integration.CountsData
	_ = json.Unmarshal(v.Data, &d)
	want := []integration.CountItem{{LabelKey: "activeUsers", Value: 1}, {LabelKey: "files", Value: 120}}
	if !reflect.DeepEqual(d.Items, want) {
		t.Errorf("items = %+v, want %+v", d.Items, want)
	}
	checked(t, "nextcloud.stats", v)
}

func fl(f float64) *float64 { return &f }

func TestSystem(t *testing.T) {
	tests := []struct {
		fixture string
		want    []integration.GaugeItem
	}{
		{"info.json", []integration.GaugeItem{
			{LabelKey: "memory", Percent: 28, Value: fl(2.2), Unit: "GiB"},
			{LabelKey: "swap", Percent: 0, Value: fl(0), Unit: "GiB"},
			{LabelKey: "cpu", Percent: 21, Value: fl(0.85)},
		}},
		{"info-loaded.json", []integration.GaugeItem{
			{LabelKey: "memory", Percent: 90, Value: fl(0.9), Unit: "GiB", Level: "error"},
			{LabelKey: "swap", Percent: 75, Value: fl(0.7), Unit: "GiB", Level: "warning"},
			{LabelKey: "cpu", Percent: 100, Value: fl(9.5), Level: "error"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.fixture = tt.fixture })
			v, err := fetch(t, "nextcloud.system", u)
			if err != nil {
				t.Fatal(err)
			}
			var d integration.GaugeData
			if err := json.Unmarshal(checked(t, "nextcloud.system", v).Data, &d); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(d.Items, tt.want) {
				t.Errorf("items = %+v\nwant %+v", d.Items, tt.want)
			}
			reqs := u.requests()
			if len(reqs) != 1 || !reflect.DeepEqual(reqs[0].query, url.Values{"format": {"json"}}) {
				t.Errorf("requests = %+v", reqs)
			}
		})
	}
}

func TestSystemNothingKnown(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.fixture = "info-minimal.json" })
	_, err := fetch(t, "nextcloud.system", u)
	if c, _ := code(err); c != integration.CodeInvalidResponse {
		t.Errorf("err = %v, want invalid_response", err)
	}
}

var errorCases = []struct {
	name    string
	status  int
	fixture string
	body    []byte
	code    string
	upCode  int
}{
	{"401", http.StatusUnauthorized, "no-data.json", nil, integration.CodeUpstreamUnauthorized, 401},
	{"403", http.StatusForbidden, "no-data.json", nil, integration.CodeUpstreamUnauthorized, 403},
	{"404", http.StatusNotFound, "no-data.json", nil, integration.CodeUpstreamStatus, 404},
	{"500", http.StatusInternalServerError, "no-data.json", nil, integration.CodeUpstreamStatus, 500},
	{"login page with 200", http.StatusOK, "login-page.html", nil, integration.CodeInvalidResponse, 0},
	{"data is not an object", http.StatusOK, "no-data.json", nil, integration.CodeInvalidResponse, 0},
	{"JSON array", http.StatusOK, "", []byte(`[]`), integration.CodeInvalidResponse, 0},
	{"body over 1 MiB", http.StatusOK, "", []byte(`{"ocs":{"data":{}}` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
}

func TestFetchErrors(t *testing.T) {
	for _, typ := range []string{"nextcloud.stats", "nextcloud.system"} {
		for _, tt := range errorCases {
			t.Run(typ+"/"+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				u.set(func(u *upstream) { u.status, u.fixture, u.body = tt.status, tt.fixture, tt.body })
				_, err := fetch(t, typ, u)
				if c, s := code(err); c != tt.code || s != tt.upCode {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
				}
			})
		}
	}
}

func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env()); err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].ocs != "true" ||
		!reflect.DeepEqual(reqs[0].query, url.Values{"format": {"json"}}) {
		t.Errorf("requests = %+v", reqs)
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.fixture, u.body = tt.status, tt.fixture, tt.body })
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

func TestTestConnectionThroughHost(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	s := keyFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), conn(t, u.srv.URL), New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].token != testKey {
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
		r := fetchThroughHost(t, card(t, "nextcloud.stats", u.srv.URL), src)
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
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, token: r.Header.Get("NC-Token")})
		mu.Unlock()
		_, _ = w.Write(fixture(t, "info.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path+"?"+r.URL.RawQuery, http.StatusFound)
	})
	r := fetchThroughHost(t, card(t, "nextcloud.stats", u.srv.URL), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0].token != "" {
		t.Errorf("other host saw %+v, want one request without the token", foreign)
	}
}
