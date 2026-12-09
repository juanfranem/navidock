package plex

import (
	"context"
	"encoding/json"
	"errors"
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

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const testToken = "tok-0123456789abcdefABCD"

// testJPEG has the first bytes of a JPEG: the host only checks magic bytes.
var testJPEG = []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00\xFF\xD9")

var fixedNow = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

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
	method, path, token string
	rawURL              string
	query               url.Values
	header              http.Header
}

// upstream is a Plex server made of fixtures. Every request must be a GET and,
// when the token is expected, carry it as a header and nowhere in the address.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu   sync.Mutex
	seen []request
	// prefix is stripped from every path (a reverse proxy's sub-path).
	prefix string
	// files replaces the fixture served for a path (or "count:<key>").
	files map[string][]byte
	// status replaces the answer's status for a path (or "count:<key>").
	status map[string]int
	// inflight and peak count the requests being served.
	inflight, peak int
	delay          time.Duration
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, files: map[string][]byte{}, status: map[string]int{}}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("X-Plex-Token"), r.URL.String(), r.URL.Query(), r.Header.Clone()})
	u.inflight++
	u.peak = max(u.peak, u.inflight)
	delay := u.delay
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		u.inflight--
		u.mu.Unlock()
	}()
	if delay > 0 {
		time.Sleep(delay)
	}
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("X-Plex-Token"); got != testToken {
		u.t.Errorf("%s: X-Plex-Token = %q, want the test token", r.URL.Path, got)
	}
	if strings.Contains(r.URL.String(), testToken) {
		u.t.Errorf("the token is in the address: %s", r.URL)
	}
	path := strings.TrimPrefix(r.URL.Path, u.prefix)
	key, name := path, ""
	switch {
	case path == "/library/sections/all" || path == "/library/sections":
		name = "sections.json"
	case path == "/status/sessions":
		name = "sessions.json"
	case path == "/photo/:/transcode":
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(testJPEG)
		return
	case strings.HasPrefix(path, "/library/sections/") && strings.HasSuffix(path, "/all"):
		sec := strings.TrimSuffix(strings.TrimPrefix(path, "/library/sections/"), "/all")
		if r.Header.Get("X-Plex-Container-Size") == "0" {
			key, name = "count:"+sec, "section-count-"+sec+".json"
		} else {
			name = map[string]string{"1": "section-latest-movies.json", "2": "section-latest-episodes.json", "3": "section-latest-albums.json"}[sec]
		}
	}
	if name == "" {
		http.NotFound(w, r)
		return
	}
	u.mu.Lock()
	body, status := u.files[key], u.status[key]
	u.mu.Unlock()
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

func cardOf(t *testing.T, typ, rawURL, options string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: typ, Options: json.RawMessage(options), Connection: &c}
}

// withToken stands in for the host's injector in tests that call Fetch
// directly: it adds the token to every request.
type withToken struct{ base http.RoundTripper }

func (k withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Plex-Token", testToken)
	return k.base.RoundTrip(r)
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	c.Transport = withToken{c.Transport}
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: func() time.Time { return fixedNow }}
}

// noNetwork is an Env whose every request fails the test: a blocked address
// must never reach the transport.
func noNetwork(t *testing.T) integration.Env {
	return integration.Env{HTTP: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Errorf("a request was sent: %s %s", r.Method, r.URL)
		return nil, errors.New("no network in this test")
	})}, Now: func() time.Time { return fixedNow }}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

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

// tokenFor is the test token saved for the connection to rawURL.
func tokenFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "plex", Origin: conn(t, rawURL).Origin, Value: testToken, Rev: "1"}}
}

// fetchThroughHost runs a fetch the way the server does: through the Fetcher,
// which injects the token (ADR 0023).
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

// checked runs the value through the host's checker for the card's view and
// fails if it changes anything.
func checked(t *testing.T, typ string, v integration.Value) {
	t.Helper()
	m := New().Manifest()
	for _, spec := range m.Cards {
		if spec.Type != typ {
			continue
		}
		got, err := integration.CheckValueWith(spec.View, spec.Stat, v, m.I18n["en"])
		if err != nil {
			t.Fatalf("CheckValueWith: %v", err)
		}
		if string(got.Data) != string(v.Data) {
			t.Errorf("CheckValueWith changed the value:\n%s\n%s", v.Data, got.Data)
		}
		return
	}
	t.Fatalf("no card %s", typ)
}

// AC1
func TestManifestIsValid(t *testing.T) {
	p := New()
	reg, err := integration.NewRegistry(p)
	if err != nil {
		t.Fatal(err)
	}
	m := p.Manifest()
	if m.ID != "plex" || m.Private {
		t.Errorf("manifest = %s private=%v, want a public integration", m.ID, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || len(c.Fields) != 1 || c.Fields[0].Key != "url" ||
		c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	want := integration.SecretSpec{LabelKey: "token", HelpKey: "tokenHelp", In: integration.SecretInHeader, Name: "X-Plex-Token"}
	if c.Secret == nil || *c.Secret != want {
		t.Errorf("secret = %+v", c.Secret)
	}
	type card struct {
		view    string
		stat    bool
		private bool
		ttl     time.Duration
		w, h    int
	}
	wantCards := map[string]card{
		"plex.now-playing": {"progress", true, true, 30 * time.Second, 2, 2},
		"plex.latest":      {"posters", false, false, 10 * time.Minute, 4, 2},
		"plex.libraries":   {"counts", false, false, 10 * time.Minute, 2, 2},
	}
	if len(m.Cards) != len(wantCards) {
		t.Fatalf("cards = %+v", m.Cards)
	}
	for _, s := range m.Cards {
		w, ok := wantCards[s.Type]
		if !ok || (card{s.View, s.Stat, s.Private, s.TTL, s.W, s.H}) != w {
			t.Errorf("card %s = %+v", s.Type, s)
		}
		if _, _, found := reg.Lookup(s.Type); !found {
			t.Errorf("%s not registered", s.Type)
		}
		if got := integration.PrivateCard(m, s); got != w.private {
			t.Errorf("%s: PrivateCard = %v", s.Type, got)
		}
	}
	warn := map[string]string{"en": "A Plex token gives access to your whole Plex account", "es": "Un token de Plex da acceso a toda tu cuenta de Plex"}
	for loc, prefix := range warn {
		if !strings.HasPrefix(m.I18n[loc]["tokenHelp"], prefix) {
			t.Errorf("%s: tokenHelp = %q, want it to start with the account-wide warning", loc, m.I18n[loc]["tokenHelp"])
		}
		if !strings.Contains(m.I18n[loc]["tokenHelp"], "plex.tv") {
			t.Errorf("%s: tokenHelp does not say the token never goes to plex.tv", loc)
		}
	}
	if len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("en has %d texts, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
}

func TestOptionValidation(t *testing.T) {
	p := New()
	var latest integration.CardSpec
	for _, s := range p.Manifest().Cards {
		if s.Type == "plex.latest" {
			latest = s
		}
	}
	for _, tt := range []struct {
		opts string
		ok   bool
	}{
		{`{"connection":"c1"}`, true},
		{`{"connection":"c1","kind":"movies","limit":24}`, true},
		{`{"connection":"c1","kind":"music","limit":1}`, true},
		{`{"connection":"c1","kind":"shows"}`, true},
		{`{"connection":"c1","kind":"episodes"}`, false},
		{`{"connection":"c1","limit":0}`, false},
		{`{"connection":"c1","limit":25}`, false},
		{`{"kind":"all"}`, false},
	} {
		got := integration.CheckCardOptions(latest, p, json.RawMessage(tt.opts), "o")
		if (len(got) == 0) != tt.ok {
			t.Errorf("%s: problems = %v, want ok %v", tt.opts, got, tt.ok)
		}
	}
}

// AC2: addresses on plex.tv are refused before any request, by every entry
// point.
func TestPlexTVIsBlocked(t *testing.T) {
	for _, raw := range []string{
		"https://plex.tv", "https://app.plex.tv", "HTTPS://Foo.Plex.TV:443", "https://plex.tv./", "http://www.plex.tv:8080/x",
	} {
		t.Run(raw, func(t *testing.T) {
			c := cardOf(t, "plex.latest", raw, `{"connection":"c1"}`)
			e := noNetwork(t)
			for _, typ := range []string{"plex.now-playing", "plex.latest", "plex.libraries"} {
				c.Type = typ
				_, err := New().Fetch(context.Background(), c, e)
				if got, _ := code(err); got != integration.CodeBlockedAddress {
					t.Errorf("Fetch %s: %v, want blocked_address", typ, err)
				}
			}
			if got, _ := code(New().TestConnection(context.Background(), *c.Connection, e)); got != integration.CodeBlockedAddress {
				t.Errorf("TestConnection: %s, want blocked_address", got)
			}
			u, err := New().ImageURL(c, "p-101-1760000101")
			if got, _ := code(err); got != integration.CodeBlockedAddress || u != nil {
				t.Errorf("ImageURL: %v %v, want blocked_address", u, err)
			}
		})
	}
	for _, raw := range []string{
		"https://x.plex.direct:32400", "http://192.168.1.10:32400", "https://myplex.example.com", "https://notplex.tv.example.com", "https://plex.tvx",
	} {
		c := cardOf(t, "plex.libraries", raw, `{"connection":"c1"}`)
		if _, err := baseURL(c.Connection); err != nil {
			t.Errorf("%s refused: %v", raw, err)
		}
	}
}

// AC2: nothing the server reports is requested, and a redirect that leaves the
// server's address is not followed (so no other host, plex.tv included, sees a
// request, let alone the token).
func TestRedirectsLeaveNowhere(t *testing.T) {
	var mu sync.Mutex
	var foreign []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, token: r.Header.Get("X-Plex-Token"), rawURL: r.URL.String()})
		mu.Unlock()
		_, _ = w.Write(fixture(t, "sessions-empty.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != testToken {
			t.Errorf("own origin: X-Plex-Token = %q", r.Header.Get("X-Plex-Token"))
		}
		switch r.URL.Path {
		case "/status/sessions":
			http.Redirect(w, r, other.URL+"/status/sessions", http.StatusFound)
		case "/library/sections/all":
			http.Redirect(w, r, "https://app.plex.tv/desktop", http.StatusFound)
		default:
			http.Redirect(w, r, "/library/sections/all", http.StatusFound)
		}
	})
	for _, typ := range []string{"plex.now-playing", "plex.libraries"} {
		r := fetchThroughHost(t, cardOf(t, typ, u.srv.URL, `{"connection":"c1"}`), tokenFor(t, u.srv.URL))
		if r.Error == nil || r.Error.Code != integration.CodeBlockedAddress {
			t.Errorf("%s: result = %+v, want blocked_address", typ, r)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 0 {
		t.Errorf("another host got %+v", foreign)
	}
}

// AC2: through the host the token goes only to the connection's origin, as a
// header and never in an address; with no token bound nothing is sent.
func TestTokenReachesOnlyItsOriginAsAHeader(t *testing.T) {
	u := newUpstream(t)
	other := newUpstream(t)
	for _, typ := range []string{"plex.now-playing", "plex.latest", "plex.libraries"} {
		r := fetchThroughHost(t, cardOf(t, typ, u.srv.URL, `{"connection":"c1"}`), tokenFor(t, u.srv.URL))
		if r.Error != nil || r.Value == nil {
			t.Fatalf("%s: result = %+v", typ, r)
		}
		blob, _ := json.Marshal(r)
		if strings.Contains(string(blob), testToken) {
			t.Errorf("%s: the token is in the result: %s", typ, blob)
		}
	}
	reqs := u.requests()
	if len(reqs) == 0 {
		t.Fatal("no requests")
	}
	for _, q := range reqs {
		if q.method != http.MethodGet || q.token != testToken || strings.Contains(q.rawURL, testToken) {
			t.Errorf("request = %+v", q)
		}
		if q.header.Get("Accept") != "application/json" || q.header.Get("X-Plex-Product") != "NaviDock" ||
			q.header.Get("X-Plex-Client-Identifier") != "navidock" {
			t.Errorf("headers of %s = %v", q.path, q.header)
		}
	}
	// No token bound, or one bound to another origin or service: no request.
	for name, src := range map[string]integration.SecretSource{
		"no secret":                 secrets{},
		"secret for another origin": tokenFor(t, other.srv.URL),
		"secret for another service": secrets{"c1": {Integration: "aemet", Origin: conn(t, u.srv.URL).Origin,
			Value: testToken, Rev: "1"}},
	} {
		n := len(u.requests())
		r := fetchThroughHost(t, cardOf(t, "plex.libraries", u.srv.URL, `{"connection":"c1"}`), src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
		if len(u.requests()) != n || len(other.requests()) != 0 {
			t.Errorf("%s: a request was sent", name)
		}
	}
}

var plexTVAddress = regexp.MustCompile(`(?i)https?://[^\s"']*plex\.tv`)

// No plex.tv address is written anywhere in the package's code.
func TestNoPlexTVAddressInTheCode(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(src), "\n") {
			if plexTVAddress.MatchString(line) {
				t.Errorf("%s has a plex.tv address: %s", f, line)
			}
		}
	}
}

// AC3
func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/plex/"} {
		u := newUpstream(t)
		u.set(func(u *upstream) { u.prefix = strings.TrimSuffix(path, "/") })
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		reqs := u.requests()
		want := strings.TrimSuffix(path, "/") + "/library/sections/all"
		if len(reqs) != 1 || reqs[0].path != want || reqs[0].method != http.MethodGet {
			t.Fatalf("%q: requests = %+v, want GET %s", path, reqs, want)
		}
		h := reqs[0].header
		if h.Get("Accept") != "application/json" || h.Get("X-Plex-Product") != "NaviDock" || h.Get("X-Plex-Client-Identifier") != "navidock" {
			t.Errorf("headers = %v", h)
		}
	}
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	s := tokenFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), conn(t, u.srv.URL), New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test through the host = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].token != testToken {
		t.Errorf("requests = %+v", reqs)
	}
	u.set(func(u *upstream) { u.status["/library/sections/all"] = http.StatusUnauthorized })
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env()); err == nil {
		t.Error("401 accepted")
	} else if c, s := code(err); c != integration.CodeUpstreamUnauthorized || s != 401 {
		t.Errorf("401: %v (%s %d)", err, c, s)
	}
}

// errCase is an upstream answer and the error it maps to.
type errCase struct {
	name   string
	status int
	body   []byte
	code   string
	upCode int
}

func errorCases(t *testing.T) []errCase {
	return []errCase{
		{"401", 401, fixture(t, "unauthorized.html"), integration.CodeUpstreamUnauthorized, 401},
		{"403", 403, []byte(`{}`), integration.CodeUpstreamUnauthorized, 403},
		{"404", 404, []byte(`{}`), integration.CodeUpstreamStatus, 404},
		{"503 while starting", 503, []byte(`{}`), integration.CodeUpstreamStatus, 503},
		{"500", 500, []byte(`{}`), integration.CodeUpstreamStatus, 500},
		{"XML answer", 200, []byte(`<?xml version="1.0"?><MediaContainer size="0"/>`), integration.CodeInvalidResponse, 0},
		{"HTML answer", 200, fixture(t, "unauthorized.html"), integration.CodeInvalidResponse, 0},
		{"JSON without MediaContainer", 200, []byte(`{"error":"x"}`), integration.CodeInvalidResponse, 0},
		{"MediaContainer null", 200, []byte(`{"MediaContainer":null}`), integration.CodeInvalidResponse, 0},
		{"MediaContainer a list", 200, []byte(`{"MediaContainer":[]}`), integration.CodeInvalidResponse, 0},
		{"JSON array", 200, []byte(`[]`), integration.CodeInvalidResponse, 0},
		{"body over 4 MiB", 200, []byte(`{"MediaContainer":{}` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
	}
}

// AC8: the same answers map to the same errors for every card and the test.
func TestErrors(t *testing.T) {
	paths := map[string]string{
		"plex.now-playing": "/status/sessions",
		"plex.latest":      "/library/sections/all",
		"plex.libraries":   "/library/sections/all",
	}
	for _, tt := range errorCases(t) {
		for typ, path := range paths {
			t.Run(tt.name+" "+typ, func(t *testing.T) {
				u := newUpstream(t)
				u.set(func(u *upstream) {
					u.status[path], u.files[path] = tt.status, tt.body
					// The listing's fallback answers the same.
					u.status["/library/sections"], u.files["/library/sections"] = tt.status, tt.body
				})
				_, err := New().Fetch(context.Background(), cardOf(t, typ, u.srv.URL, `{"connection":"c1"}`), env())
				if c, s := code(err); c != tt.code || s != tt.upCode {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
				}
				for _, q := range u.requests() {
					if q.method != http.MethodGet {
						t.Errorf("%s request", q.method)
					}
				}
			})
		}
		t.Run(tt.name+" test", func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) {
				u.status["/library/sections/all"], u.files["/library/sections/all"] = tt.status, tt.body
				u.status["/library/sections"], u.files["/library/sections"] = tt.status, tt.body
			})
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

func TestBadConnection(t *testing.T) {
	_, err := New().Fetch(context.Background(), integration.Card{Type: "plex.libraries", Options: json.RawMessage(`{}`)}, env())
	if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("no connection: %v", err)
	}
	c := cardOf(t, "plex.latest", "http://127.0.0.1:1", `{"connection":"c1","kind":"books"}`)
	if _, err := New().Fetch(context.Background(), c, env()); err == nil {
		t.Error("an unknown kind was accepted")
	}
}
