package audiobookshelf

import (
	"context"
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

const testToken = "eyJhbGciOiJIUzI1NiJ9.test-token"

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
	query              string
}

// upstream is an Audiobookshelf server made of fixtures. Routes are under
// /api (or /abs/api, a reverse proxy's sub-path).
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu sync.Mutex
	// status and body override every answer when set.
	status int
	body   []byte
	// libs is the body of /api/libraries.
	libs string
	// failItems lists library ids whose items answer 500.
	failItems map[string]bool
	seen      []request
	active    int
	maxActive int
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, libs: "libraries.json", failItems: map[string]bool{}}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.URL.RawQuery})
	u.active++
	u.maxActive = max(u.maxActive, u.active)
	status, body, libs, fail := u.status, u.body, u.libs, u.failItems
	u.mu.Unlock()
	defer func() { u.mu.Lock(); u.active--; u.mu.Unlock() }()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
		u.t.Errorf("%s: Authorization = %q", r.URL.Path, got)
	}
	time.Sleep(5 * time.Millisecond)
	p := strings.TrimPrefix(r.URL.Path, "/abs")
	var file string
	switch {
	case p == "/api/libraries":
		file = libs
	case p == "/api/me":
		file = "me.json"
	case p == "/api/me/items-in-progress":
		file = "items-in-progress.json"
	case strings.HasPrefix(p, "/api/libraries/") && strings.HasSuffix(p, "/items"):
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/api/libraries/"), "/items")
		if fail[id] {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		file = "items-" + id + ".json"
		if strings.HasPrefix(id, "lib_many") {
			file = "items-lib_many.json"
		}
	default:
		http.NotFound(w, r)
		return
	}
	if status == 0 {
		status = http.StatusOK
	}
	if body == nil {
		body = fixture(u.t, file)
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

func cardOf(t *testing.T, typ, rawURL, options string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: typ, Options: json.RawMessage(options), Connection: &c}
}

// withToken stands in for the host's injector in tests that call Fetch
// directly.
type withToken struct{ base http.RoundTripper }

func (k withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+testToken)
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

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func tokenFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "audiobookshelf", Origin: conn(t, rawURL).Origin, Value: testToken, Rev: "1"}}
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

type errCase struct {
	name   string
	status int
	body   []byte
	code   string
	upCode int
}

func loginPage() []byte {
	b, err := os.ReadFile(filepath.Join("testdata", "login-page.html"))
	if err != nil {
		panic(err)
	}
	return b
}

// TestRequestsAreBounded uses more valid libraries than workers, so the limit
// is what keeps the requests in flight down.
func TestRequestsAreBounded(t *testing.T) {
	for _, typ := range []string{"audiobookshelf.latest", "audiobookshelf.libraries"} {
		u := newUpstream(t)
		u.set(func(u *upstream) { u.libs = "libraries-many.json" })
		if _, err := New().Fetch(context.Background(), cardOf(t, typ, u.srv.URL, `{"connection":"c1"}`), env()); err != nil {
			t.Fatal(err)
		}
		items := 0
		for _, q := range u.requests() {
			if strings.HasSuffix(q.path, "/items") {
				items++
			}
		}
		if items != 5 {
			t.Errorf("%s: %d items requests, want 5", typ, items)
		}
		if u.maxActive > workers || u.maxActive < 2 {
			t.Errorf("%s: %d requests at once, want 2..%d", typ, u.maxActive, workers)
		}
	}
}

var errorCases = []errCase{
	{"401", http.StatusUnauthorized, []byte(`{}`), integration.CodeUpstreamUnauthorized, 401},
	{"403", http.StatusForbidden, []byte(`{}`), integration.CodeUpstreamUnauthorized, 403},
	{"404", http.StatusNotFound, []byte(`{}`), integration.CodeUpstreamStatus, 404},
	{"500", http.StatusInternalServerError, []byte(`{}`), integration.CodeUpstreamStatus, 500},
	{"login page with 200", http.StatusOK, loginPage(), integration.CodeInvalidResponse, 0},
	{"no array", http.StatusOK, []byte(`{}`), integration.CodeInvalidResponse, 0},
	{"body over 1 MiB", http.StatusOK, []byte(`{"libraries":[]` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
}

func TestManifestIsValid(t *testing.T) {
	a := New()
	if _, err := integration.NewRegistry(a); err != nil {
		t.Fatal(err)
	}
	m := a.Manifest()
	if m.ID != "audiobookshelf" || m.Category != integration.CategoryMedia || m.Private {
		t.Errorf("manifest = %s %s private=%v", m.ID, m.Category, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || len(c.Fields) != 1 || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	wantSecret := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer "}
	if c.Secret == nil || *c.Secret != wantSecret {
		t.Errorf("secret = %+v", c.Secret)
	}
	want := map[string]struct {
		view    string
		ttl     time.Duration
		private bool
	}{
		"audiobookshelf.latest":      {"list", 10 * time.Minute, false},
		"audiobookshelf.libraries":   {"counts", 30 * time.Minute, false},
		"audiobookshelf.in-progress": {"progress", time.Minute, true},
	}
	if len(m.Cards) != len(want) {
		t.Fatalf("cards = %+v", m.Cards)
	}
	for _, spec := range m.Cards {
		w, ok := want[spec.Type]
		if !ok || spec.View != w.view || spec.TTL != w.ttl || spec.Private != w.private || integration.PrivateCard(m, spec) != w.private {
			t.Errorf("card = %+v, want %+v", spec, w)
		}
		keys := []string{spec.LabelKey}
		for _, f := range spec.Fields {
			keys = append(keys, f.LabelKey, f.HelpKey)
		}
		keys = append(keys, "connection", "url", "urlHelp", "key", "keyHelp")
		for _, loc := range []string{"en", "es"} {
			for _, k := range keys {
				if k != "" && m.I18n[loc][k] == "" {
					t.Errorf("%s: no text for %q", loc, k)
				}
			}
		}
	}
}

func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/abs/"} {
		u := newUpstream(t)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		reqs := u.requests()
		want := strings.TrimSuffix(path, "/") + "/api/libraries"
		if len(reqs) != 1 || reqs[0].path != want || reqs[0].method != http.MethodGet {
			t.Errorf("%q: requests = %+v, want GET %s", path, reqs, want)
		}
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.body = tt.status, tt.body })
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

func TestTokenThroughHost(t *testing.T) {
	u := newUpstream(t)
	r := fetchThroughHost(t, cardOf(t, "audiobookshelf.libraries", u.srv.URL, `{"connection":"c1"}`), tokenFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	for _, q := range u.requests() {
		if q.auth != "Bearer "+testToken {
			t.Errorf("%s: Authorization = %q", q.path, q.auth)
		}
	}
}

func TestNoTokenNoRequest(t *testing.T) {
	u := newUpstream(t)
	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                 secrets{},
		"secret for another origin": tokenFor(t, other.srv.URL),
	} {
		r := fetchThroughHost(t, cardOf(t, "audiobookshelf.latest", u.srv.URL, `{"connection":"c1"}`), src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
	}
	if reqs := append(u.requests(), other.requests()...); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

func TestBaseURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"http://192.168.1.10:13378", "http://192.168.1.10:13378"},
		{"http://192.168.1.10:13378/", "http://192.168.1.10:13378"},
		{"https://audio.example.com/abs/?x=1#home", "https://audio.example.com/abs"},
		{"http://user:pass@192.168.1.10:13378", "http://192.168.1.10:13378"},
	}
	for _, tt := range tests {
		c := conn(t, tt.in)
		got, err := baseURL(&c)
		if err != nil || got.String() != tt.want {
			t.Errorf("%q: %v %v, want %s", tt.in, got, err, tt.want)
		}
	}
	if _, err := baseURL(nil); err == nil {
		t.Error("no connection: want an error")
	}
}

func checked(t *testing.T, view string, v integration.Value) {
	t.Helper()
	got, err := integration.CheckValue(view, false, v)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(got.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, got.Data)
	}
}

func TestLatest(t *testing.T) {
	for _, path := range []string{"", "/abs"} {
		u := newUpstream(t)
		v, err := New().Fetch(context.Background(), cardOf(t, "audiobookshelf.latest", u.srv.URL+path, `{"connection":"c1","limit":3}`), env())
		if err != nil {
			t.Fatal(err)
		}
		want := `{"items":[` +
			`{"title":"The Lantern Road","url":"` + u.srv.URL + path + `/item/li_book_a","source":"Ada Example","time":"2023-11-14T22:18:20Z"},` +
			`{"title":"Tiny Radio","url":"` + u.srv.URL + path + `/item/li_pod_a","source":"Radio Example","time":"2023-11-14T22:16:40Z"},` +
			`{"title":"Salt and Iron","url":"` + u.srv.URL + path + `/item/li_book_b","time":"2023-11-14T22:15:00Z"}]}`
		if string(v.Data) != want {
			t.Errorf("%q: data =\n%s\nwant\n%s", path, v.Data, want)
		}
		checked(t, "list", v)
		var paths []string
		for _, q := range u.requests() {
			paths = append(paths, q.path)
			if strings.HasSuffix(q.path, "/items") && q.query != "desc=1&limit=3&minified=1&sort=addedAt" {
				t.Errorf("query = %q", q.query)
			}
		}
		// The library with a path-like id is never requested.
		for _, p := range paths {
			if strings.Contains(p, "admin") || strings.Contains(p, "noname") {
				t.Errorf("requested %s", p)
			}
		}
		if len(paths) != 3 {
			t.Errorf("requests = %v, want libraries + 2 libraries' items", paths)
		}
		if u.maxActive > workers {
			t.Errorf("%d requests at once, want at most %d", u.maxActive, workers)
		}
	}
	// limit cuts; default limit applies.
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "audiobookshelf.latest", u.srv.URL, `{"connection":"c1","limit":1}`), env())
	if err != nil || strings.Count(string(v.Data), `"title"`) != 1 {
		t.Errorf("limit 1: %s %v", v.Data, err)
	}
	if _, err := New().Fetch(context.Background(), cardOf(t, "audiobookshelf.latest", u.srv.URL, `{"connection":"c1"}`), env()); err != nil {
		t.Errorf("no limit: %v", err)
	}
}

func TestLatestFailures(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.failItems["lib_pods02"] = true })
	v, err := New().Fetch(context.Background(), cardOf(t, "audiobookshelf.latest", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil || strings.Contains(string(v.Data), "Tiny Radio") || !strings.Contains(string(v.Data), "Lantern") {
		t.Errorf("one library failing: %s %v", v.Data, err)
	}
	u.set(func(u *upstream) { u.failItems["lib_books01"] = true })
	_, err = New().Fetch(context.Background(), cardOf(t, "audiobookshelf.latest", u.srv.URL, `{"connection":"c1"}`), env())
	if c, s := code(err); c != integration.CodeUpstreamStatus || s != 500 {
		t.Errorf("all failing: %v", err)
	}
	for _, o := range []string{`{"limit":21}`, `{"limit":-1}`, `[]`} {
		_, err := New().Fetch(context.Background(), cardOf(t, "audiobookshelf.latest", u.srv.URL, o), env())
		if c, _ := code(err); c != integration.CodeNotConfigured {
			t.Errorf("options %s: %v", o, err)
		}
	}
}

func TestLibraries(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "audiobookshelf.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"items":[{"label":"Audiobooks","value":42},{"label":"Podcasts","value":7}]}`
	if string(v.Data) != want {
		t.Errorf("data = %s, want %s", v.Data, want)
	}
	checked(t, "counts", v)
	for _, q := range u.requests() {
		if strings.HasSuffix(q.path, "/items") && q.query != "limit=1&minified=1" {
			t.Errorf("query = %q", q.query)
		}
	}
	if u.maxActive > workers {
		t.Errorf("%d requests at once", u.maxActive)
	}
	u.set(func(u *upstream) { u.failItems["lib_pods02"] = true })
	v, err = New().Fetch(context.Background(), cardOf(t, "audiobookshelf.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil || string(v.Data) != `{"items":[{"label":"Audiobooks","value":42}]}` {
		t.Errorf("one failing: %s %v", v.Data, err)
	}
	u.set(func(u *upstream) { u.failItems["lib_books01"] = true })
	_, err = New().Fetch(context.Background(), cardOf(t, "audiobookshelf.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if c, s := code(err); c != integration.CodeUpstreamStatus || s != 500 {
		t.Errorf("all failing: %v", err)
	}
}

func TestInProgress(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "audiobookshelf.in-progress", u.srv.URL+"/abs", `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	base := u.srv.URL + "/abs/item/"
	want := `{"items":[` +
		`{"title":"The Lantern Road","subtitle":"Ada Example","url":"` + base + `li_book_a","progress":42},` +
		`{"title":"Tiny Radio","subtitle":"Radio Example","summary":"Episode 12: Static","url":"` + base + `li_pod_a","progress":90},` +
		`{"title":"No Progress Row","url":"` + base + `li_book_new"}]}`
	if string(v.Data) != want {
		t.Errorf("data =\n%s\nwant\n%s", v.Data, want)
	}
	checked(t, "progress", v)
}

func TestInProgressIsPrivate(t *testing.T) {
	m := New().Manifest()
	for _, c := range m.Cards {
		if got := integration.PrivateCard(m, c); got != (c.Type == "audiobookshelf.in-progress") {
			t.Errorf("%s private = %v", c.Type, got)
		}
	}
}

func TestFetchErrors(t *testing.T) {
	for _, typ := range []string{"audiobookshelf.latest", "audiobookshelf.libraries", "audiobookshelf.in-progress"} {
		for _, tt := range errorCases {
			t.Run(typ+" "+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				u.set(func(u *upstream) { u.status, u.body = tt.status, tt.body })
				_, err := New().Fetch(context.Background(), cardOf(t, typ, u.srv.URL, `{"connection":"c1"}`), env())
				if c, s := code(err); c != tt.code || s != tt.upCode {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
				}
			})
		}
		_, err := New().Fetch(context.Background(), integration.Card{Type: typ, Options: json.RawMessage(`{}`)}, env())
		if c, _ := code(err); c != integration.CodeNotConfigured {
			t.Errorf("%s without a connection: %v", typ, err)
		}
	}
	if _, err := New().Fetch(context.Background(), integration.Card{Type: "audiobookshelf.nope"}, env()); err == nil {
		t.Error("unknown card type: want an error")
	}
}

func TestRedirectToAnotherHostCarriesNoToken(t *testing.T) {
	var mu sync.Mutex
	var foreign []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization")})
		mu.Unlock()
		_, _ = w.Write([]byte(`{"libraries":[]}`))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/api/libraries", http.StatusFound)
	})
	r := fetchThroughHost(t, cardOf(t, "audiobookshelf.libraries", u.srv.URL, `{"connection":"c1"}`), tokenFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0].auth != "" {
		t.Fatalf("other host saw %+v, want one GET without the token", foreign)
	}
}
