package seerr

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
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const (
	testKey = "seerr-test-key-0123456789abcdef"
	keyName = "X-Api-Key"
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
	method, path, key string
	query             url.Values
}

// upstream is a Seerr server made of fixtures. Every request must be a GET
// carrying the test key. It counts how many title requests run at once.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	status int
	body   []byte
	list   string // fixture for GET /api/v1/request; "" = by filter
	seen   []request

	inflight, peak atomic.Int32
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, status: http.StatusOK}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get(keyName), r.URL.Query()})
	status, body, list := u.status, u.body, u.list
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get(keyName); got != testKey {
		u.t.Errorf("%s: %s = %q, want the test key", r.URL.Path, keyName, got)
	}
	path := strings.TrimPrefix(r.URL.Path, "/seerr")
	name := ""
	switch {
	case path == "/api/v1/request/count":
		name = "count.json"
	case path == "/api/v1/request":
		name = list
		if name == "" {
			name = "requests-all.json"
			if r.URL.Query().Get("filter") == "pending" {
				name = "requests-pending.json"
			}
		}
	case strings.HasPrefix(path, "/api/v1/movie/"):
		name = "movie-" + strings.TrimPrefix(path, "/api/v1/movie/") + ".json"
	case strings.HasPrefix(path, "/api/v1/tv/"):
		name = "tv-" + strings.TrimPrefix(path, "/api/v1/tv/") + ".json"
	}
	if strings.Contains(path, "/movie/") || strings.Contains(path, "/tv/") {
		n := u.inflight.Add(1)
		defer u.inflight.Add(-1)
		for {
			p := u.peak.Load()
			if n <= p || u.peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if body == nil && status == http.StatusOK {
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if name == "" || err != nil {
			http.NotFound(w, r)
			return
		}
		body = b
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

func (u *upstream) useList(name string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.list = name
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
	r.Header.Set(keyName, testKey)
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
	return secrets{"c1": {Integration: "seerr", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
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

type item struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Source  string `json:"source"`
	Time    string `json:"time"`
	Summary string `json:"summary"`
	Level   string `json:"level"`
}

func items(t *testing.T, v integration.Value) []item {
	t.Helper()
	var d struct {
		Items []item `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

// AC1
func TestManifestIsValid(t *testing.T) {
	p := New()
	if _, err := integration.NewRegistry(p); err != nil {
		t.Fatal(err)
	}
	m := p.Manifest()
	if m.ID != "seerr" || !m.Private {
		t.Errorf("manifest = %s private=%v", m.ID, m.Private)
	}
	c := m.Connection
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "X-Api-Key"}
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Secret == nil || *c.Secret != want || c.Secret.Optional {
		t.Fatalf("connection = %+v", c)
	}
	specs := map[string]integration.CardSpec{}
	for _, cs := range m.Cards {
		specs[cs.Type] = cs
	}
	req, rec := specs["seerr.requests"], specs["seerr.recent"]
	if len(specs) != 2 || req.View != "counts" || !req.Stat || rec.View != "list" || rec.Stat {
		t.Errorf("cards = %+v", specs)
	}
	if req.TTL != 5*time.Minute || rec.TTL != 5*time.Minute || req.W != 2 || req.H != 1 || rec.W != 2 || rec.H != 2 {
		t.Errorf("sizes and TTL: %+v %+v", req, rec)
	}
	fields := map[string]integration.Field{}
	for _, f := range rec.Fields {
		fields[f.Key] = f
	}
	limit, filter, users := fields["limit"], fields["filter"], fields["showUsers"]
	if limit.Type != integration.FieldNumber || limit.Min == nil || *limit.Min != 1 || limit.Max == nil || *limit.Max != 10 || string(limit.Default) != "5" {
		t.Errorf("limit = %+v", limit)
	}
	if filter.Type != integration.FieldSelect || string(filter.Default) != `"pending"` || len(filter.Choices) != 2 || filter.Choices[0].Value != "pending" || filter.Choices[1].Value != "all" {
		t.Errorf("filter = %+v", filter)
	}
	if users.Type != integration.FieldBoolean || string(users.Default) != "false" || users.HelpKey == "" {
		t.Errorf("showUsers = %+v", users)
	}
	keys := []string{"connection", "url", "urlHelp", "key", "keyHelp", "server", "requests", "requestsHelp", "recent", "recentHelp",
		"limit", "filter", "filterPending", "filterAll", "showUsers", "showUsersHelp",
		"count.pending", "count.approved", "count.processing", "count.available", "count.declined"}
	for _, loc := range []string{"en", "es"} {
		for _, k := range keys {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no text %s", loc, k)
			}
		}
	}
	if h := m.I18n["en"]["showUsersHelp"]; !strings.Contains(strings.ToLower(h), "who") {
		t.Errorf("showUsersHelp does not say who is shown: %q", h)
	}
	for _, bad := range []string{`{"connection":"c1","limit":0}`, `{"connection":"c1","limit":11}`, `{"connection":"c1","filter":"declined"}`, `{"limit":5}`} {
		if got := integration.CheckCardOptions(rec, p, json.RawMessage(bad), "o"); len(got) == 0 {
			t.Errorf("%s accepted", bad)
		}
	}
	if got := integration.CheckCardOptions(rec, p, json.RawMessage(`{"connection":"c1","limit":10,"filter":"all","showUsers":true}`), "o"); len(got) != 0 {
		t.Errorf("valid options: %v", got)
	}
}

// AC2
func TestKeyReachesOriginOnly(t *testing.T) {
	u := newUpstream(t)
	raw := u.srv.URL + "/seerr"
	r := fetchThroughHost(t, card(t, "seerr.requests", raw, `{"connection":"c1"}`), keyFor(t, raw))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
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
		for _, typ := range []string{"seerr.requests", "seerr.recent"} {
			r := fetchThroughHost(t, card(t, typ, u.srv.URL, `{"connection":"c1"}`), src)
			if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
				t.Errorf("%s %s: error = %+v, want missing_secret", name, typ, r.Error)
			}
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
		foreign = append(foreign, r.Header.Get(keyName))
		mu.Unlock()
		_, _ = w.Write(fixture(t, "count.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	r := fetchThroughHost(t, card(t, "seerr.requests", u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
	if r.Error != nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0] != "" {
		t.Errorf("other host saw %q, want one request without %s", foreign, keyName)
	}
}

// AC3
func TestRequests(t *testing.T) {
	u := newUpstream(t)
	raw := u.srv.URL + "/seerr"
	r := fetchThroughHost(t, card(t, "seerr.requests", raw, `{"connection":"c1"}`), keyFor(t, raw))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].path != "/seerr/api/v1/request/count" || reqs[0].method != http.MethodGet {
		t.Fatalf("requests = %+v", reqs)
	}
	want := `{"items":[` +
		`{"labelKey":"count.pending","value":4,"url":"` + raw + `/requests?filter=pending"},` +
		`{"labelKey":"count.approved","value":31,"url":"` + raw + `/requests?filter=approved"},` +
		`{"labelKey":"count.processing","value":6,"url":"` + raw + `/requests?filter=processing"},` +
		`{"labelKey":"count.available","value":13,"url":"` + raw + `/requests?filter=available"},` +
		`{"labelKey":"count.declined","value":3,"url":"` + raw + `/requests"}]}`
	if string(r.Value.Data) != want {
		t.Errorf("data = %s\nwant   %s", r.Value.Data, want)
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "4" || r.Value.Stat.Label != "" || r.Value.Stat.Unit != "" {
		t.Errorf("stat = %+v", r.Value.Stat)
	}
	if _, err := integration.CheckValueWith("counts", true, *r.Value, New().Manifest().I18n["en"]); err != nil {
		t.Errorf("CheckValueWith: %v", err)
	}
}

func TestRequestsPartialCounts(t *testing.T) {
	u := newUpstream(t)
	u.answer(200, fixture(t, "count-partial.json"))
	v, err := New().Fetch(context.Background(), card(t, "seerr.requests", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"items":[` +
		`{"labelKey":"count.pending","value":2,"url":"` + u.srv.URL + `/requests?filter=pending"},` +
		`{"labelKey":"count.declined","value":0,"url":"` + u.srv.URL + `/requests"}]}`
	if string(v.Data) != want || v.Stat == nil || v.Stat.Value != "2" {
		t.Errorf("value = %s %+v", v.Data, v.Stat)
	}
}

// AC4
func TestRecent(t *testing.T) {
	u := newUpstream(t)
	raw := u.srv.URL + "/seerr"
	r := fetchThroughHost(t, card(t, "seerr.recent", raw, `{"connection":"c1","filter":"all","limit":10}`), keyFor(t, raw))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	wantQuery := url.Values{"take": {"10"}, "skip": {"0"}, "filter": {"all"}, "sort": {"added"}}
	if reqs[0].path != "/seerr/api/v1/request" || !reflect.DeepEqual(reqs[0].query, wantQuery) {
		t.Fatalf("list request = %+v", reqs[0])
	}
	titles := map[string]bool{}
	for _, q := range reqs[1:] {
		titles[q.path] = true
		if q.method != http.MethodGet || q.key != testKey {
			t.Errorf("title request = %+v", q)
		}
	}
	// 36, 35, 33, 32 and 31 have an id; 34 has none and gets no request.
	wantTitles := []string{"/seerr/api/v1/tv/2002", "/seerr/api/v1/movie/1003", "/seerr/api/v1/movie/9999", "/seerr/api/v1/tv/2001", "/seerr/api/v1/movie/1001"}
	if len(reqs) != 1+len(wantTitles) {
		t.Errorf("%d requests, want %d: %+v", len(reqs), 1+len(wantTitles), reqs)
	}
	for _, p := range wantTitles {
		if !titles[p] {
			t.Errorf("no request for %s", p)
		}
	}
	if peak := u.peak.Load(); peak > 2 || peak < 2 {
		t.Errorf("title requests at once = %d, want 2", peak)
	}
	want := []item{
		{Title: "Paper Cities", URL: raw + "/tv/2002", Source: "2023 · 4K", Time: "2026-03-05T10:00:00Z"},
		{Title: "Salt and Static", URL: raw + "/movie/1003", Source: "2017", Time: "2026-03-04T10:00:00Z", Level: "warning"},
		{Title: "Harbor Lights", URL: raw + "/tv/2001", Source: "2021", Time: "2026-03-01T10:00:00Z"},
		{Title: "The Lighthouse Keepers", URL: raw + "/movie/1001", Source: "2019", Time: "2026-02-28T10:00:00Z"},
	}
	if got := items(t, *r.Value); !reflect.DeepEqual(got, want) {
		t.Errorf("items = %+v\nwant    %+v", got, want)
	}
	if r.Value.Stat != nil {
		t.Errorf("stat = %+v", r.Value.Stat)
	}
	if _, err := integration.CheckValueWith("list", false, *r.Value, New().Manifest().I18n["en"]); err != nil {
		t.Errorf("CheckValueWith: %v", err)
	}
}

func TestRecentPendingDefaults(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), card(t, "seerr.recent", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	reqs := u.requests()
	want := url.Values{"take": {"5"}, "skip": {"0"}, "filter": {"pending"}, "sort": {"added"}}
	if !reflect.DeepEqual(reqs[0].query, want) {
		t.Errorf("query = %v, want %v", reqs[0].query, want)
	}
	got := items(t, v)
	if len(got) != 3 || got[0].Title != "The Lighthouse Keepers" || got[1].Title != "Harbor Lights" || got[1].Source != "2021 · 4K" || got[2].Title != "Midnight Orchard" {
		t.Errorf("items = %+v", got)
	}
	if got[2].URL != u.srv.URL+"/movie/1002" || got[2].Level != "" {
		t.Errorf("movie fallback from media.mediaType: %+v", got[2])
	}
	u.useList("requests-empty.json")
	v, err = New().Fetch(context.Background(), card(t, "seerr.recent", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil || string(v.Data) != `{"items":[]}` {
		t.Errorf("empty: %s %v", v.Data, err)
	}
}

// AC5
func TestRecentUsersAreOptIn(t *testing.T) {
	u := newUpstream(t)
	off, err := New().Fetch(context.Background(), card(t, "seerr.recent", u.srv.URL, `{"connection":"c1","filter":"all","limit":10}`), env())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Alice", "Bob", "Example", "summary", "alice@"} {
		if strings.Contains(string(off.Data), s) {
			t.Errorf("showUsers off: value holds %q: %s", s, off.Data)
		}
	}
	on, err := New().Fetch(context.Background(), card(t, "seerr.recent", u.srv.URL, `{"connection":"c1","filter":"all","limit":10,"showUsers":true}`), env())
	if err != nil {
		t.Fatal(err)
	}
	got := items(t, on)
	if len(got) != 4 || got[0].Summary != "Bob Example" || got[1].Summary != "Alice Example" || got[3].Summary != "Alice Example" {
		t.Errorf("summaries = %+v", got)
	}
	if strings.Contains(string(on.Data), "alice@") {
		t.Errorf("value holds an e-mail address: %s", on.Data)
	}
	if _, err := integration.CheckValueWith("list", false, on, New().Manifest().I18n["en"]); err != nil {
		t.Errorf("CheckValueWith: %v", err)
	}
}

func TestRecentNeverShowsEmailAddresses(t *testing.T) {
	u := newUpstream(t)
	u.useList("requests-email.json")
	v, err := New().Fetch(context.Background(), card(t, "seerr.recent", u.srv.URL, `{"connection":"c1","showUsers":true}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(v.Data), "@") {
		t.Errorf("value holds an address: %s", v.Data)
	}
	got := items(t, v)
	if len(got) != 3 || got[0].Summary != "" || got[1].Summary != "" || got[2].Summary != "Bob Example" {
		t.Errorf("items = %+v", got)
	}
}

func TestRecentAtMostLimit(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), card(t, "seerr.recent", u.srv.URL, `{"connection":"c1","filter":"all","limit":2}`), env())
	if err != nil {
		t.Fatal(err)
	}
	reqs := u.requests()
	if reqs[0].query.Get("take") != "2" || len(reqs) != 3 {
		t.Errorf("requests = %+v", reqs)
	}
	if got := items(t, v); len(got) != 2 || got[1].Title != "Salt and Static" {
		t.Errorf("items = %+v", got)
	}
}

func TestRecentLinksOnlyFromIDs(t *testing.T) {
	u := newUpstream(t)
	body := `{"results":[{"id":1,"status":1,"type":"movie","createdAt":"2026-03-01T00:00:00Z","media":{"tmdbId":1001}},` +
		`{"id":2,"status":1,"type":"movie","createdAt":"2026-03-01T00:00:00Z","media":{"tmdbId":-5}},` +
		`{"id":3,"status":1,"type":"book","createdAt":"2026-03-01T00:00:00Z","media":{"tmdbId":1001}}]}`
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/movie/") {
			_, _ = w.Write([]byte(`{"title":"X <script>","releaseDate":"20"}`))
			return
		}
		_, _ = w.Write([]byte(body))
	})
	v, err := New().Fetch(context.Background(), card(t, "seerr.recent", u.srv.URL, `{"connection":"c1","filter":"all"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	got := items(t, v)
	if len(got) != 1 || got[0].URL != u.srv.URL+"/movie/1001" || got[0].Source != "" {
		t.Errorf("items = %+v", got)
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
		{"401", 401, []byte(`{}`), integration.CodeUpstreamUnauthorized, 401},
		{"403", 403, fixture(t, "error-403.json"), integration.CodeUpstreamUnauthorized, 403},
		{"404", 404, []byte(`{}`), integration.CodeUpstreamStatus, 404},
		{"500", 500, []byte(`{}`), integration.CodeUpstreamStatus, 500},
		{"login page", 200, fixture(t, "login-page.html"), integration.CodeInvalidResponse, 0},
		{"JSON array", 200, []byte(`[]`), integration.CodeInvalidResponse, 0},
		{"over 1 MiB", 200, []byte(`{"pending":0` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
	}
}

// AC6
func TestFetchErrors(t *testing.T) {
	for _, typ := range []string{"seerr.requests", "seerr.recent"} {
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
		"list without results":  {"seerr.recent", fixture(t, "requests-no-results.json")},
		"count without pending": {"seerr.requests", []byte(`{"total":1,"approved":1}`)},
		"count pending text":    {"seerr.requests", []byte(`{"pending":"4"}`)},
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
	_, err := New().Fetch(context.Background(), integration.Card{Type: "seerr.requests", Options: json.RawMessage(`{}`)}, env())
	if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("no connection: %v", err)
	}
}

func TestTitleFailureDoesNotFailTheCard(t *testing.T) {
	for _, status := range []int{404, 500, 403} {
		u := newUpstream(t)
		u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/v1/request") {
				_, _ = w.Write(fixture(t, "requests-pending.json"))
				return
			}
			w.WriteHeader(status)
		})
		v, err := New().Fetch(context.Background(), card(t, "seerr.recent", u.srv.URL, `{"connection":"c1"}`), env())
		if err != nil || string(v.Data) != `{"items":[]}` {
			t.Errorf("title status %d: %s %v", status, v.Data, err)
		}
	}
}

func TestFetchStopsWithContext(t *testing.T) {
	u := newUpstream(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New().Fetch(ctx, card(t, "seerr.recent", u.srv.URL, `{"connection":"c1"}`), env()); err == nil {
		t.Error("cancelled fetch succeeded")
	}
}

func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env()); err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/api/v1/request/count" || reqs[0].method != http.MethodGet {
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
	u = newUpstream(t)
	u.answer(200, []byte(`{"total":3}`))
	if c, _ := code(New().TestConnection(context.Background(), conn(t, u.srv.URL), env())); c != integration.CodeInvalidResponse {
		t.Errorf("count without pending: %s", c)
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
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].key != testKey {
		t.Errorf("requests = %+v", reqs)
	}
}
