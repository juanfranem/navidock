package jellyfin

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
	testKey  = "0f1e2d3c4b5a69788796a5b4c3d2e1f0"
	wantAuth = `MediaBrowser Token="` + testKey + `"`
)

// testJPEG has the first bytes of a JPEG: the host only checks magic bytes.
var testJPEG = []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00\xFF\xD9")

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// request is what the test server saw.
type request struct {
	method, path, auth, accept string
	query                      url.Values
}

// upstream is a Jellyfin server made of fixtures. Every request must be a
// GET carrying the test key; it serves /Items, /Sessions and /System/Info,
// also under the /jellyfin sub-path.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu sync.Mutex
	// items is the /Items fixture, answered with status.
	items  string
	status int
	// info is the /System/Info fixture, answered with infoStatus.
	info       string
	infoStatus int
	// sessions is the /Sessions fixture, answered with sessionsStatus.
	sessions       string
	sessionsStatus int
	// body, when set, replaces the fixture.
	body []byte
	seen []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, items: "items-mixed.json", status: http.StatusOK, info: "system-info.json", infoStatus: http.StatusOK,
		sessions: "sessions.json", sessionsStatus: http.StatusOK}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept"), r.URL.Query()})
	items, status, info, infoStatus, body := u.items, u.status, u.info, u.infoStatus, u.body
	sessions, sessionsStatus := u.sessions, u.sessionsStatus
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("Authorization"); got != wantAuth {
		u.t.Errorf("%s: Authorization = %q, want %q", r.URL.Path, got, wantAuth)
	}
	name := ""
	switch r.URL.Path {
	case "/Items", "/jellyfin/Items":
		name = items
	case "/System/Info", "/jellyfin/System/Info":
		name, status = info, infoStatus
	case "/Sessions", "/jellyfin/Sessions":
		name, status = sessions, sessionsStatus
	default:
		p := strings.TrimPrefix(r.URL.Path, "/jellyfin")
		if strings.HasPrefix(p, "/Items/") && strings.HasSuffix(p, "/Images/Primary") {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(testJPEG)
			return
		}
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

// conn resolves a connection to rawURL as the server does.
func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func card(t *testing.T, rawURL, options string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: "jellyfin.latest", Options: json.RawMessage(options), Connection: &c}
}

// withKey stands in for the host's injector in tests that call Fetch
// directly: it adds the key to every request.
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

// secrets is an in-memory integration.SecretSource.
type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

// keyFor is the test key saved for the connection to rawURL.
func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "jellyfin", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
}

// fetchThroughHost runs a fetch the way the server does: through the
// Fetcher, which injects the key (ADR 0023).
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

func listOf(t *testing.T, v integration.Value) []listItem {
	t.Helper()
	var d struct {
		Items []listItem `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func TestManifestIsValid(t *testing.T) {
	j := New()
	if _, err := integration.NewRegistry(j); err != nil {
		t.Fatal(err)
	}
	m := j.Manifest()
	if m.ID != "jellyfin" || m.Version != "1.3.0" {
		t.Errorf("manifest = %s %s", m.ID, m.Version)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Origin != "" ||
		len(c.Fields) != 1 || c.Fields[0].Key != "url" || c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	wantSecret := integration.SecretSpec{
		LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "Authorization",
		Prefix: `MediaBrowser Token="`, Suffix: `"`,
	}
	if c.Secret == nil || *c.Secret != wantSecret {
		t.Errorf("secret = %+v", c.Secret)
	}
	if len(m.Cards) != 4 {
		t.Fatalf("cards = %+v", m.Cards)
	}
	spec := m.Cards[0]
	if spec.Type != "jellyfin.latest" || spec.View != "list" || spec.Stat || spec.TTL != 10*time.Minute || spec.W != 2 || spec.H != 2 {
		t.Errorf("card = %+v", spec)
	}
	keys := map[string]integration.Field{}
	for _, f := range spec.Fields {
		keys[f.Key] = f
	}
	if f := keys["connection"]; f.Type != integration.FieldConnection || !f.Required {
		t.Errorf("connection field = %+v", f)
	}
	kind := keys["kind"]
	var choices []string
	for _, ch := range kind.Choices {
		choices = append(choices, ch.Value)
	}
	if kind.Type != integration.FieldSelect || string(kind.Default) != `"all"` ||
		!reflect.DeepEqual(choices, []string{"all", "movies", "episodes", "albums"}) {
		t.Errorf("kind field = %+v", kind)
	}
	limit := keys["limit"]
	if limit.Type != integration.FieldNumber || limit.Min == nil || *limit.Min != 1 || limit.Max == nil || *limit.Max != 20 ||
		string(limit.Default) != "10" {
		t.Errorf("limit field = %+v", limit)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"keyHelp", "urlHelp", "cardHelp"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
}

func TestOptionValidation(t *testing.T) {
	j := New()
	spec := j.Manifest().Cards[0]
	tests := []struct {
		opts string
		ok   bool
	}{
		{`{"connection":"c1"}`, true},
		{`{"connection":"c1","kind":"movies","limit":20}`, true},
		{`{"connection":"c1","kind":"albums","limit":1}`, true},
		{`{"connection":"c1","kind":"books"}`, false},
		{`{"connection":"c1","limit":0}`, false},
		{`{"connection":"c1","limit":21}`, false},
		{`{"kind":"all"}`, false},
	}
	for _, tt := range tests {
		got := integration.CheckCardOptions(spec, j, json.RawMessage(tt.opts), "o")
		if (len(got) == 0) != tt.ok {
			t.Errorf("%s: problems = %v, want ok %v", tt.opts, got, tt.ok)
		}
	}
}

func TestRequest(t *testing.T) {
	query := func(types, limit string) url.Values {
		return url.Values{
			"recursive": {"true"}, "sortBy": {"DateCreated"}, "sortOrder": {"Descending"}, "isMissing": {"false"},
			"fields": {"DateCreated"}, "enableTotalRecordCount": {"false"},
			"includeItemTypes": {types}, "limit": {limit},
		}
	}
	all := "Movie,Episode,MusicAlbum"
	tests := []struct {
		name, path, options string
		wantPath            string
		wantQuery           url.Values
	}{
		{"defaults", "", `{"connection":"c1"}`, "/Items", query(all, "10")},
		{"movies", "/", `{"connection":"c1","kind":"movies","limit":3}`, "/Items", query("Movie", "3")},
		{"episodes", "", `{"connection":"c1","kind":"episodes","limit":20}`, "/Items", query("Episode", "20")},
		{"albums", "", `{"connection":"c1","kind":"albums","limit":1}`, "/Items", query("MusicAlbum", "1")},
		{"all", "", `{"connection":"c1","kind":"all"}`, "/Items", query(all, "10")},
		{"sub-path", "/jellyfin", `{"connection":"c1"}`, "/jellyfin/Items", query(all, "10")},
		{"sub-path, slash, query and fragment", "/jellyfin/?x=1#home", `{"connection":"c1"}`, "/jellyfin/Items", query(all, "10")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			raw := u.srv.URL + tt.path
			r := fetchThroughHost(t, card(t, raw, tt.options), keyFor(t, raw))
			if r.Error != nil || r.Value == nil {
				t.Fatalf("result = %+v", r)
			}
			reqs := u.requests()
			if len(reqs) != 1 {
				t.Fatalf("requests = %+v, want 1", reqs)
			}
			got := reqs[0]
			if got.method != http.MethodGet || got.path != tt.wantPath || got.auth != wantAuth || got.accept != "application/json" {
				t.Errorf("request = %+v", got)
			}
			if !reflect.DeepEqual(got.query, tt.wantQuery) {
				t.Errorf("query = %v, want %v", got.query, tt.wantQuery)
			}
		})
	}
}

// errCase is an upstream answer and the error it maps to.
type errCase struct {
	name    string
	status  int
	fixture string
	body    []byte
	code    string
	upCode  int
}

// errorCases are the answers both Fetch and TestConnection map to errors.
var errorCases = []errCase{
	{"401", http.StatusUnauthorized, "items-empty.json", nil, integration.CodeUpstreamUnauthorized, 401},
	{"403", http.StatusForbidden, "items-empty.json", nil, integration.CodeUpstreamUnauthorized, 403},
	{"404", http.StatusNotFound, "items-empty.json", nil, integration.CodeUpstreamStatus, 404},
	{"500", http.StatusInternalServerError, "items-empty.json", nil, integration.CodeUpstreamStatus, 500},
	{"login page with 200", http.StatusOK, "login-page.html", nil, integration.CodeInvalidResponse, 0},
	{"JSON array", http.StatusOK, "", []byte(`[]`), integration.CodeInvalidResponse, 0},
	{"body over 1 MiB", http.StatusOK, "", []byte(`{"Items":[]` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
}

func TestFetchErrors(t *testing.T) {
	cases := append(errorCases, errCase{"no Items array", http.StatusOK, "items-no-array.json", nil, integration.CodeInvalidResponse, 0})
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.items, u.body = tt.status, tt.fixture, tt.body })
			_, err := New().Fetch(context.Background(), card(t, u.srv.URL, `{"connection":"c1"}`), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

func TestMapping(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), card(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	got := listOf(t, v)
	for i := range got {
		got[i].URL = "" // links: TestLinks
	}
	want := []listItem{
		{Title: "The Lantern Keeper", Source: "2025", Time: "2026-12-06T21:15:42Z"},
		{Title: "Harbor Lights", Source: "S02E05 · The Fog Bell", Time: "2026-12-06T20:00:00Z"},
		{Title: "Harbor Lights", Source: "Behind the Lights", Time: "2026-12-05T10:30:00Z"},
		{Title: "Quiet Tides", Source: "The Paper Moons", Time: "2026-12-04T07:00:00Z"},
		{Title: "Lantern Collection"}, // a BoxSet with an unparseable date
		// the item without a Name is skipped
		{Title: "Paper Planets", Time: "2026-12-02T12:00:00Z"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("items =\n%+v\nwant\n%+v", got, want)
	}
	checked, err := integration.CheckValue("list", false, v)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(checked.Data) != string(v.Data) || checked.Stat != nil {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
	}

	v, err = New().Fetch(context.Background(), card(t, u.srv.URL, `{"connection":"c1","limit":2}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if got := listOf(t, v); len(got) != 2 || got[1].Source != "S02E05 · The Fog Bell" {
		t.Errorf("limit 2: items = %+v", got)
	}
}

func TestItemMapping(t *testing.T) {
	two, five, year := 2, 5, 2019
	tests := []struct {
		name string
		in   item
		want listItem
		ok   bool
	}{
		{"movie with year", item{Type: "Movie", Name: "Night Ferry", ProductionYear: &year}, listItem{Title: "Night Ferry", Source: "2019"}, true},
		{"movie without year", item{Type: "Movie", Name: "Night Ferry"}, listItem{Title: "Night Ferry"}, true},
		{"episode", item{Type: "Episode", Name: "Pilot", SeriesName: "Dune Patrol", ParentIndexNumber: &two, IndexNumber: &five},
			listItem{Title: "Dune Patrol", Source: "S02E05 · Pilot"}, true},
		{"episode, season only", item{Type: "Episode", Name: "Pilot", SeriesName: "Dune Patrol", ParentIndexNumber: &two},
			listItem{Title: "Dune Patrol", Source: "Pilot"}, true},
		{"episode, number only", item{Type: "Episode", Name: "Pilot", SeriesName: "Dune Patrol", IndexNumber: &five},
			listItem{Title: "Dune Patrol", Source: "Pilot"}, true},
		{"episode without series", item{Type: "Episode", Name: "Pilot", ParentIndexNumber: &two, IndexNumber: &five},
			listItem{Title: "Pilot", Source: "S02E05 · Pilot"}, true},
		{"album", item{Type: "MusicAlbum", Name: "Low Tide", AlbumArtist: "Sand Choir"}, listItem{Title: "Low Tide", Source: "Sand Choir"}, true},
		{"other type", item{Type: "Audio", Name: "Track One", AlbumArtist: "Sand Choir", ProductionYear: &year}, listItem{Title: "Track One"}, true},
		{"no name", item{Type: "Movie", ProductionYear: &year}, listItem{}, false},
		{"blank name", item{Type: "Movie", Name: "  "}, listItem{}, false},
		{"7-digit fraction", item{Type: "Movie", Name: "A", DateCreated: "2026-01-02T03:04:05.1234567Z"}, listItem{Title: "A", Time: "2026-01-02T03:04:05Z"}, true},
		{"no zone", item{Type: "Movie", Name: "A", DateCreated: "2026-01-02T03:04:05.1234567"}, listItem{Title: "A", Time: "2026-01-02T03:04:05Z"}, true},
		{"bad date", item{Type: "Movie", Name: "A", DateCreated: "yesterday"}, listItem{Title: "A"}, true},
	}
	for _, tt := range tests {
		got, ok := toListItem(tt.in, nil)
		if ok != tt.ok || got != tt.want {
			t.Errorf("%s: got %+v %v, want %+v %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestLinks(t *testing.T) {
	const server = "&serverId=f0e1d2c3b4a5968778695a4b3c2d1e0f"
	for _, path := range []string{"", "/jellyfin"} {
		u := newUpstream(t)
		base := u.srv.URL + path
		v, err := New().Fetch(context.Background(), card(t, base+"/?tab=1#home", `{"connection":"c1"}`), env())
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, it := range listOf(t, v) {
			got = append(got, it.URL)
		}
		want := []string{
			base + "/web/#/details?id=a1b2c3d4e5f60718293a4b5c6d7e8f90" + server,
			base + "/web/#/details?id=0123456789abcdef0123456789abcdef" + server,
			base + "/web/#/details?id=3f2504e0-4f89-11d3-9a0c-0305e82c3301" + server,
			base + "/web/#/details?id=BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB" + server,
			base + "/web/#/details?id=cccccccccccccccccccccccccccccccc" + server,
			"", // malformed Id
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("base %q: links =\n%q\nwant\n%q", base, got, want)
		}
	}
}

func TestItemLink(t *testing.T) {
	base, _ := url.Parse("http://192.168.1.10:8096/media")
	const id = "0123456789abcdef0123456789abcdef"
	tests := []struct{ id, server, want string }{
		{id, "s1", "http://192.168.1.10:8096/media/web/#/details?id=" + id + "&serverId=s1"},
		{id, "", "http://192.168.1.10:8096/media/web/#/details?id=" + id},
		{id, "a b&c=#d", "http://192.168.1.10:8096/media/web/#/details?id=" + id + "&serverId=a+b%26c%3D%23d"},
		{"3F2504E0-4F89-11D3-9A0C-0305E82C3301", "", "http://192.168.1.10:8096/media/web/#/details?id=3F2504E0-4F89-11D3-9A0C-0305E82C3301"},
		{id[:31], "s1", ""},
		{id + "0", "s1", ""},
		{"gggggggggggggggggggggggggggggggg", "s1", ""},
		{"3f2504e04f89-11d3-9a0c-0305e82c3301", "s1", ""},
		{"3f2504e0-4f89-11d3-9a0c-0305e82c330", "s1", ""},
		{"", "s1", ""},
		{"javascript:alert(1)", "s1", ""},
	}
	for _, tt := range tests {
		got, _ := toListItem(item{Type: "Movie", Name: "A", ID: tt.id, ServerID: tt.server}, base)
		if got.URL != tt.want {
			t.Errorf("id %q server %q: url = %q, want %q", tt.id, tt.server, got.URL, tt.want)
		}
	}
}

func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/jellyfin/"} {
		u := newUpstream(t)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		reqs := u.requests()
		want := strings.TrimSuffix(path, "/") + "/System/Info"
		if len(reqs) != 1 || reqs[0].path != want || reqs[0].method != http.MethodGet || reqs[0].accept != "application/json" {
			t.Errorf("%q: requests = %+v, want GET %s", path, reqs, want)
		}
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.infoStatus, u.info, u.body = tt.status, tt.fixture, tt.body })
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
	c := conn(t, u.srv.URL)
	s := keyFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), c, New().Manifest().Connection.Secret, &s); info != nil {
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
		"no secret":                  secrets{},
		"secret for another origin":  keyFor(t, other.srv.URL),
		"secret for another service": secrets{"c1": {Integration: "aemet", Origin: conn(t, u.srv.URL).Origin, Value: testKey, Rev: "1"}},
	} {
		r := fetchThroughHost(t, card(t, u.srv.URL, `{"connection":"c1"}`), src)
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
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization")})
		mu.Unlock()
		_, _ = w.Write(fixture(t, "items-empty.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != wantAuth {
			t.Errorf("own origin: Authorization = %q", r.Header.Get("Authorization"))
		}
		http.Redirect(w, r, other.URL+"/Items?"+r.URL.RawQuery, http.StatusFound)
	})
	r := fetchThroughHost(t, card(t, u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0].path != "/Items" || foreign[0].method != http.MethodGet {
		t.Fatalf("other host saw %+v, want one GET /Items", foreign)
	}
	if foreign[0].auth != "" {
		t.Errorf("other host got Authorization %q", foreign[0].auth)
	}
}

func TestEmptyList(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.items = "items-empty.json" })
	v, err := New().Fetch(context.Background(), card(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != `{"items":[]}` || v.Stat != nil {
		t.Errorf("value = %s %+v", v.Data, v.Stat)
	}
	if _, err := integration.CheckValue("list", false, v); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}
