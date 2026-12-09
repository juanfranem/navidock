package paperless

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

const (
	testToken = "0123456789abcdef0123456789abcdef01234567"
	wantAuth  = "Token " + testToken
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct {
	method, path, auth, accept string
	query                      url.Values
}

// upstream is a Paperless-ngx server made of fixtures. Every request must be
// a GET carrying the test token.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu      sync.Mutex
	status  int
	body    []byte
	fixture map[string]string
	seen    []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, status: http.StatusOK, fixture: map[string]string{
		"/api/statistics/": "statistics.json",
		"/api/documents/":  "documents.json",
	}}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept"), r.URL.Query()})
	status, body := u.status, u.body
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("Authorization"); got != wantAuth {
		u.t.Errorf("%s: Authorization = %q, want %q", r.URL.Path, got, wantAuth)
	}
	name, ok := u.fixture[strings.TrimPrefix(r.URL.Path, "/paperless")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if body == nil {
		body = fixture(u.t, name)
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

func (u *upstream) use(path, name string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.fixture[path] = name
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

func card(t *testing.T, typ, rawURL, options string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: typ, Options: json.RawMessage(options), Connection: &c}
}

type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", wantAuth)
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
	return secrets{"c1": {Integration: "paperless", Origin: conn(t, rawURL).Origin, Value: testToken, Rev: "1"}}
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

// AC5
func TestManifestIsValid(t *testing.T) {
	p := New()
	if _, err := integration.NewRegistry(p); err != nil {
		t.Fatal(err)
	}
	m := p.Manifest()
	if m.ID != "paperless" || !m.Private {
		t.Errorf("manifest = %s private=%v", m.ID, m.Private)
	}
	c := m.Connection
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "Authorization", Prefix: "Token "}
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Secret == nil || *c.Secret != want {
		t.Fatalf("connection = %+v", c)
	}
	views := map[string]string{}
	for _, cs := range m.Cards {
		views[cs.Type] = cs.View
	}
	if len(views) != 2 || views["paperless.stats"] != "counts" || views["paperless.recent"] != "list" {
		t.Errorf("cards = %v", views)
	}
	var limit integration.Field
	for _, f := range m.Cards[1].Fields {
		if f.Key == "limit" {
			limit = f
		}
	}
	if limit.Type != integration.FieldNumber || limit.Min == nil || *limit.Min != 1 || limit.Max == nil || *limit.Max != 20 || string(limit.Default) != "5" {
		t.Errorf("limit = %+v", limit)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"connection", "url", "urlHelp", "key", "keyHelp", "stats", "recent", "server", "limit",
			"stats.documents", "stats.inbox", "stats.correspondents", "stats.tags", "stats.types"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no text %s", loc, k)
			}
		}
	}
	spec := m.Cards[1]
	for _, bad := range []string{`{"connection":"c1","limit":0}`, `{"connection":"c1","limit":21}`, `{"limit":5}`} {
		if got := integration.CheckCardOptions(spec, p, json.RawMessage(bad), "o"); len(got) == 0 {
			t.Errorf("%s accepted", bad)
		}
	}
	if got := integration.CheckCardOptions(spec, p, json.RawMessage(`{"connection":"c1","limit":20}`), "o"); len(got) != 0 {
		t.Errorf("valid options: %v", got)
	}
}

// AC6
func TestStats(t *testing.T) {
	tests := []struct{ name, path, fixture, want string }{
		{"inbox tag", "", "statistics.json", `{"items":[` +
			`{"labelKey":"stats.documents","value":1284,"url":"%s/documents"},` +
			`{"labelKey":"stats.inbox","value":7,"url":"%s/documents?tags__id__in=3"},` +
			`{"labelKey":"stats.correspondents","value":31},{"labelKey":"stats.tags","value":42},{"labelKey":"stats.types","value":9}]}`},
		{"no inbox tag, sub-path", "/paperless/", "statistics-no-inbox.json", `{"items":[` +
			`{"labelKey":"stats.documents","value":10,"url":"%s/documents"},` +
			`{"labelKey":"stats.inbox","value":0,"url":"%s/documents"},` +
			`{"labelKey":"stats.correspondents","value":0},{"labelKey":"stats.tags","value":0},{"labelKey":"stats.types","value":0}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.use("/api/statistics/", tt.fixture)
			raw := u.srv.URL + tt.path
			r := fetchThroughHost(t, card(t, "paperless.stats", raw, `{"connection":"c1"}`), keyFor(t, raw))
			if r.Error != nil || r.Value == nil {
				t.Fatalf("result = %+v", r)
			}
			reqs := u.requests()
			wantPath := strings.TrimSuffix(tt.path, "/") + "/api/statistics/"
			if len(reqs) != 1 || reqs[0].path != wantPath || reqs[0].method != http.MethodGet || reqs[0].auth != wantAuth || reqs[0].accept != "application/json" {
				t.Fatalf("requests = %+v, want GET %s", reqs, wantPath)
			}
			base := u.srv.URL + strings.TrimSuffix(tt.path, "/")
			want := strings.ReplaceAll(tt.want, "%s", base)
			if string(r.Value.Data) != want {
				t.Errorf("data = %s\nwant   %s", r.Value.Data, want)
			}
			if _, err := integration.CheckValue("counts", false, *r.Value); err != nil {
				t.Errorf("CheckValue: %v", err)
			}
		})
	}
}

// AC7
func TestRecent(t *testing.T) {
	u := newUpstream(t)
	raw := u.srv.URL + "/paperless"
	r := fetchThroughHost(t, card(t, "paperless.recent", raw, `{"connection":"c1","limit":7}`), keyFor(t, raw))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	wantQuery := url.Values{"ordering": {"-added"}, "page_size": {"7"}, "fields": {"id,title,created,added"}}
	if len(reqs) != 1 || reqs[0].path != "/paperless/api/documents/" || reqs[0].auth != wantAuth || !reflect.DeepEqual(reqs[0].query, wantQuery) {
		t.Fatalf("requests = %+v", reqs)
	}
	base := raw
	want := `{"items":[` +
		`{"title":"Electricity bill March","url":"` + base + `/documents/1284/details","time":"2026-03-03T07:15:00Z"},` +
		`{"title":"Rental contract","url":"` + base + `/documents/1283/details","time":"2026-03-01T19:00:00Z"},` +
		`{"title":"Tax return 2025","url":"` + base + `/documents/1281/details"}]}`
	if string(r.Value.Data) != want {
		t.Errorf("data = %s\nwant   %s", r.Value.Data, want)
	}
	if r.Value.Stat != nil {
		t.Errorf("stat = %+v", r.Value.Stat)
	}
	if _, err := integration.CheckValue("list", false, *r.Value); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

func TestRecentLimitAndDefault(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), card(t, "paperless.recent", u.srv.URL, `{"connection":"c1","limit":1}`), env())
	if err != nil || strings.Count(string(v.Data), `"title"`) != 1 {
		t.Errorf("limit 1: %s %v", v.Data, err)
	}
	if _, err := New().Fetch(context.Background(), card(t, "paperless.recent", u.srv.URL, `{"connection":"c1"}`), env()); err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); reqs[1].query.Get("page_size") != "5" {
		t.Errorf("default page_size = %q", reqs[1].query.Get("page_size"))
	}
	u.use("/api/documents/", "documents-empty.json")
	v, err = New().Fetch(context.Background(), card(t, "paperless.recent", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil || string(v.Data) != `{"items":[]}` {
		t.Errorf("empty: %s %v", v.Data, err)
	}
}

type errCase struct {
	name   string
	status int
	body   []byte
	code   string
	up     int
}

func errorCases(t *testing.T) []errCase {
	return []errCase{
		{"401", 401, []byte(`{"detail":"Invalid token."}`), integration.CodeUpstreamUnauthorized, 401},
		{"403", 403, []byte(`{}`), integration.CodeUpstreamUnauthorized, 403},
		{"404", 404, []byte(`{}`), integration.CodeUpstreamStatus, 404},
		{"500", 500, []byte(`{}`), integration.CodeUpstreamStatus, 500},
		{"login page", 200, fixture(t, "login-page.html"), integration.CodeInvalidResponse, 0},
		{"JSON array", 200, []byte(`[]`), integration.CodeInvalidResponse, 0},
		{"over 1 MiB", 200, []byte(`{"count":0` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
	}
}

// AC8
func TestFetchErrors(t *testing.T) {
	for _, typ := range []string{"paperless.stats", "paperless.recent"} {
		for _, tt := range errorCases(t) {
			t.Run(typ+" "+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				u.answer(tt.status, tt.body)
				_, err := New().Fetch(context.Background(), card(t, typ, u.srv.URL, `{"connection":"c1"}`), env())
				if c, s := code(err); c != tt.code || s != tt.up {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.up)
				}
			})
		}
	}
	for name, tt := range map[string]struct {
		typ  string
		body []byte
	}{
		"documents without results": {"paperless.recent", fixture(t, "documents-no-results.json")},
		"statistics without totals": {"paperless.stats", []byte(`{"tag_count":1}`)},
		"statistics negative":       {"paperless.stats", []byte(`{"documents_total":-1,"documents_inbox":0,"tag_count":0,"correspondent_count":0,"document_type_count":0}`)},
	} {
		t.Run(name, func(t *testing.T) {
			u := newUpstream(t)
			u.answer(200, tt.body)
			_, err := New().Fetch(context.Background(), card(t, tt.typ, u.srv.URL, `{"connection":"c1"}`), env())
			if c, _ := code(err); c != integration.CodeInvalidResponse {
				t.Errorf("err = %v, want invalid_response", err)
			}
		})
	}
	_, err := New().Fetch(context.Background(), integration.Card{Type: "paperless.stats", Options: json.RawMessage(`{}`)}, env())
	if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("no connection: %v", err)
	}
}

func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env()); err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/api/statistics/" || reqs[0].method != http.MethodGet {
		t.Errorf("requests = %+v", reqs)
	}
	for _, tt := range errorCases(t) {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.answer(tt.status, tt.body)
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.up {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.up)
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
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].auth != wantAuth {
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
		r := fetchThroughHost(t, card(t, "paperless.stats", u.srv.URL, `{"connection":"c1"}`), src)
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
	var foreign []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = w.Write(fixture(t, "statistics.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	r := fetchThroughHost(t, card(t, "paperless.stats", u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
	if r.Error != nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0] != "" {
		t.Errorf("other host saw %q, want one request without Authorization", foreign)
	}
}

// The inbox count covers every inbox tag, so the link lists them all; the
// single inbox_tag of older versions is the fallback.
func TestStatsInboxLinkCoversEveryInboxTag(t *testing.T) {
	base, _ := url.Parse("http://paperless.lan")
	tests := []struct{ name, body, want string }{
		{"two tags", `{"documents_total":9,"documents_inbox":7,"inbox_tag":3,"inbox_tags":[3,8]}`, "http://paperless.lan/documents?tags__id__in=3,8"},
		{"old version", `{"documents_total":9,"documents_inbox":7,"inbox_tag":3}`, "http://paperless.lan/documents?tags__id__in=3"},
		{"bad ids", `{"documents_total":9,"documents_inbox":0,"inbox_tags":[0,-1]}`, "http://paperless.lan/documents"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseStats([]byte(tt.body), base)
			if err != nil {
				t.Fatal(err)
			}
			if got.Items[1].URL != tt.want {
				t.Errorf("inbox link = %q, want %q", got.Items[1].URL, tt.want)
			}
		})
	}
}
