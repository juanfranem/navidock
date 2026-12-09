package navidrome

import (
	"context"
	"crypto/md5" //nolint:gosec // Subsonic token auth is md5(password+salt)
	"encoding/hex"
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
)

const (
	testUser     = "ana"
	testPassword = "pa55-w0rd"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// upstream is a Navidrome made of fixtures. Like the real one it answers 200
// with an error body for a wrong token, and every request must be a GET that
// carries f=json, v, c and a u/s/t the test password verifies.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu    sync.Mutex
	files map[string]string // route (method name) -> fixture
	body  []byte            // replaces every fixture when set
	// status replaces the HTTP status of every answer when set.
	status int
	seen   []*http.Request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, files: map[string]string{
		"ping": "ping.json", "getNowPlaying": "now-playing.json", "getScanStatus": "scan-status.json",
		"getArtists": "artists.json", "getAlbumList2": "album-list.json",
	}}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, r.Clone(context.Background()))
	files, body, status := u.files, u.body, u.status
	u.mu.Unlock()
	q := r.URL.Query()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	for _, k := range []string{"v", "c", "f"} {
		if q.Get(k) == "" {
			u.t.Errorf("%s: missing %q", r.URL.Path, k)
		}
	}
	if q.Get("f") != "json" || q.Get("c") != "navidock" {
		u.t.Errorf("%s: f=%q c=%q", r.URL.Path, q.Get("f"), q.Get("c"))
	}
	route := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/music"), "/rest/"), ".view")
	file, ok := files[route]
	if !ok {
		http.NotFound(w, r)
		return
	}
	sum := md5.Sum([]byte(testPassword + q.Get("s"))) //nolint:gosec // see import
	if q.Get("u") != testUser || q.Get("t") != hex.EncodeToString(sum[:]) || q.Has("p") {
		file = "error-credentials.json"
	}
	if body == nil {
		body = fixture(u.t, file)
	}
	if status == 0 {
		status = http.StatusOK
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (u *upstream) set(f func(u *upstream)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(u)
}

func (u *upstream) requests() []*http.Request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]*http.Request(nil), u.seen...)
}

func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL, "user": testUser})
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

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func passwordFor(t *testing.T, rawURL, password string) secrets {
	return secrets{"c1": {Integration: "navidrome", Origin: conn(t, rawURL).Origin, Value: password, Rev: "1"}}
}

func fetcher(t *testing.T, src integration.SecretSource) *integration.Fetcher {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	return integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
}

// fetchThroughHost runs a fetch the way the server does: through the
// Fetcher, which adds u, s and t (ADR 0062 addendum).
func fetchThroughHost(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := fetcher(t, src).Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

func list(t *testing.T, r integration.Result) []map[string]any {
	t.Helper()
	if r.Error != nil {
		t.Fatalf("error %+v", r.Error)
	}
	var d struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func TestManifest(t *testing.T) {
	m := New().Manifest()
	if is := integration.CheckManifest(m, integration.CheckOptions{RequireLocales: []string{"en", "es"}, Views: integration.Views()}); len(is) != 0 {
		t.Fatalf("manifest problems: %v", is)
	}
	if m.Connection.Secret.In != integration.SecretInSubsonic || m.Connection.Secret.UserField != "user" {
		t.Fatalf("secret %+v", m.Connection.Secret)
	}
}

// AC1: the connection test pings and maps Subsonic errors.
func TestTestConnection(t *testing.T) {
	tests := []struct {
		name     string
		password string
		file     string
		status   int
		wantCode string
		wantHTTP int
	}{
		{"works", testPassword, "", 0, "", 0},
		{"wrong password: code 40", "nope", "", 0, integration.CodeUpstreamUnauthorized, 0},
		{"wrong credentials in the body", testPassword, "error-credentials.json", 0, integration.CodeUpstreamUnauthorized, 0},
		{"code 70", testPassword, "error-not-found.json", 0, integration.CodeUpstreamStatus, 404},
		{"another failure", testPassword, "error-generic.json", 0, integration.CodeInvalidResponse, 0},
		{"HTTP 500", testPassword, "", 500, integration.CodeUpstreamStatus, 500},
		{"not a subsonic answer", testPassword, "scan-status.json", 0, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			up := newUpstream(t)
			up.set(func(u *upstream) {
				if tt.file != "" {
					u.body = fixture(t, tt.file)
				}
				u.status = tt.status
			})
			c := conn(t, up.srv.URL)
			spec := *New().Manifest().Connection.Secret
			secret := &integration.Secret{Integration: "navidrome", Origin: c.Origin, Value: tt.password}
			info := fetcher(t, passwordFor(t, up.srv.URL, tt.password)).TestConnection(t.Context(), New(), c, &spec, secret)
			if tt.name == "not a subsonic answer" {
				// A fixture of another call still has the envelope and status ok.
				if info != nil {
					t.Fatalf("got %+v", info)
				}
				return
			}
			if tt.wantCode == "" {
				if info != nil {
					t.Fatalf("got %+v", info)
				}
				return
			}
			if info == nil || info.Code != tt.wantCode {
				t.Fatalf("got %+v, want %s", info, tt.wantCode)
			}
			if tt.wantHTTP != 0 && info.Status != tt.wantHTTP {
				t.Fatalf("status %d, want %d", info.Status, tt.wantHTTP)
			}
		})
	}
}

func TestTestConnectionNoEnvelope(t *testing.T) {
	up := newUpstream(t)
	up.set(func(u *upstream) { u.body = []byte(`<html>login</html>`) })
	c := conn(t, up.srv.URL)
	spec := *New().Manifest().Connection.Secret
	secret := &integration.Secret{Integration: "navidrome", Origin: c.Origin, Value: testPassword}
	info := fetcher(t, passwordFor(t, up.srv.URL, testPassword)).TestConnection(t.Context(), New(), c, &spec, secret)
	if info == nil || info.Code != integration.CodeInvalidResponse {
		t.Fatalf("got %+v", info)
	}
}

// AC2: now playing.
func TestNowPlaying(t *testing.T) {
	up := newUpstream(t)
	src := passwordFor(t, up.srv.URL, testPassword)
	t.Run("user names left out", func(t *testing.T) {
		r := fetchThroughHost(t, cardOf(t, "navidrome.now-playing", up.srv.URL, `{"showUsers":false}`), src)
		items := list(t, r)
		if len(items) != 2 {
			t.Fatalf("items %v", items)
		}
		raw := string(r.Value.Data)
		if strings.Contains(raw, "luis") || strings.Contains(raw, "ana ") {
			t.Fatalf("user names in %s", raw)
		}
		if items[0]["title"] != "Roygbiv" || items[0]["subtitle"] != "DSub" || items[0]["summary"] != "Boards of Canada · Music Has the Right to Children" {
			t.Fatalf("first %v", items[0])
		}
		if items[0]["state"] != "active" || items[0]["url"] != up.srv.URL+"/app/#/album/al-1/show" {
			t.Fatalf("first %v", items[0])
		}
		if _, bad := items[1]["url"]; bad {
			t.Fatalf("a link from an unsafe id: %v", items[1])
		}
		if r.Value.Stat == nil || r.Value.Stat.Value != "2" {
			t.Fatalf("stat %+v", r.Value.Stat)
		}
	})
	t.Run("showUsers", func(t *testing.T) {
		r := fetchThroughHost(t, cardOf(t, "navidrome.now-playing", up.srv.URL, `{"showUsers":true}`), src)
		items := list(t, r)
		if items[0]["subtitle"] != "ana · DSub" {
			t.Fatalf("first %v", items[0])
		}
	})
	t.Run("nothing playing", func(t *testing.T) {
		up.set(func(u *upstream) { u.body = fixture(t, "now-playing-empty.json") })
		defer up.set(func(u *upstream) { u.body = nil })
		r := fetchThroughHost(t, cardOf(t, "navidrome.now-playing", up.srv.URL, `{}`), src)
		if items := list(t, r); len(items) != 0 {
			t.Fatalf("items %v", items)
		}
	})
}

// AC3: library counts.
func TestLibrary(t *testing.T) {
	up := newUpstream(t)
	r := fetchThroughHost(t, cardOf(t, "navidrome.library", up.srv.URL, `{}`), passwordFor(t, up.srv.URL, testPassword))
	items := list(t, r)
	want := map[string]float64{"artists": 3, "albums": 9, "songs": 8421}
	if len(items) != len(want) {
		t.Fatalf("items %v", items)
	}
	for _, it := range items {
		key, _ := it["labelKey"].(string)
		if it["value"] != want[key] {
			t.Fatalf("%s = %v, want %v", key, it["value"], want[key])
		}
	}
}

func TestLibraryErrors(t *testing.T) {
	up := newUpstream(t)
	src := passwordFor(t, up.srv.URL, testPassword)
	up.set(func(u *upstream) { u.body = fixture(t, "error-credentials.json") })
	r := fetchThroughHost(t, cardOf(t, "navidrome.library", up.srv.URL, `{}`), src)
	if r.Error == nil || r.Error.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("got %+v", r.Error)
	}
}

// AC4: newest albums.
func TestRecent(t *testing.T) {
	up := newUpstream(t)
	src := passwordFor(t, up.srv.URL, testPassword)
	r := fetchThroughHost(t, cardOf(t, "navidrome.recent", up.srv.URL, `{"limit":3}`), src)
	items := list(t, r)
	if len(items) != 3 {
		t.Fatalf("items %v", items)
	}
	if items[0]["title"] != "Music Has the Right to Children" || items[0]["source"] != "Boards of Canada" ||
		items[0]["time"] != "2026-11-30T10:15:00Z" || items[0]["url"] != up.srv.URL+"/app/#/album/al-1/show" {
		t.Fatalf("first %v", items[0])
	}
	if _, bad := items[2]["url"]; bad {
		t.Fatalf("a link from an unsafe id: %v", items[2])
	}
	if _, bad := items[2]["time"]; bad {
		t.Fatalf("a time from a bad date: %v", items[2])
	}
	var last *http.Request
	for _, q := range up.requests() {
		if strings.HasSuffix(q.URL.Path, "getAlbumList2") || strings.HasSuffix(q.URL.Path, "getAlbumList2.view") {
			last = q
		}
	}
	if last == nil || last.URL.Query().Get("type") != "newest" || last.URL.Query().Get("size") != "3" {
		t.Fatalf("request %v", last)
	}

	t.Run("empty", func(t *testing.T) {
		up.set(func(u *upstream) { u.body = fixture(t, "album-list-empty.json") })
		defer up.set(func(u *upstream) { u.body = nil })
		if items := list(t, fetchThroughHost(t, cardOf(t, "navidrome.recent", up.srv.URL, `{}`), src)); len(items) != 0 {
			t.Fatalf("items %v", items)
		}
	})
	t.Run("bad options", func(t *testing.T) {
		for _, opt := range []string{`{"limit":-1}`, `{"limit":99}`, `{"limit":"x"}`} {
			r := fetchThroughHost(t, cardOf(t, "navidrome.recent", up.srv.URL, opt), src)
			if r.Error == nil || r.Error.Code != integration.CodeNotConfigured {
				t.Fatalf("%s: %+v", opt, r.Error)
			}
		}
	})
}

// AC5: the secret is added by the host; without one nothing is sent.
func TestSecretHandling(t *testing.T) {
	t.Run("missing secret: missing_secret and no request", func(t *testing.T) {
		up := newUpstream(t)
		for _, typ := range []string{"navidrome.now-playing", "navidrome.library", "navidrome.recent"} {
			r := fetchThroughHost(t, cardOf(t, typ, up.srv.URL, `{}`), secrets{})
			if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
				t.Fatalf("%s: %+v", typ, r.Error)
			}
		}
		if n := len(up.requests()); n != 0 {
			t.Fatalf("%d requests went out", n)
		}
	})
	t.Run("wrong password", func(t *testing.T) {
		up := newUpstream(t)
		r := fetchThroughHost(t, cardOf(t, "navidrome.recent", up.srv.URL, `{}`), passwordFor(t, up.srv.URL, "wrong"))
		if r.Error == nil || r.Error.Code != integration.CodeUpstreamUnauthorized {
			t.Fatalf("got %+v", r.Error)
		}
	})
	t.Run("the password is never in a URL, the salt changes", func(t *testing.T) {
		up := newUpstream(t)
		src := passwordFor(t, up.srv.URL, testPassword)
		fetchThroughHost(t, cardOf(t, "navidrome.library", up.srv.URL, `{}`), src)
		salts := map[string]bool{}
		reqs := up.requests()
		for _, r := range reqs {
			if strings.Contains(r.URL.String(), testPassword) {
				t.Fatalf("password in %s", r.URL)
			}
			salts[r.URL.Query().Get("s")] = true
		}
		if len(reqs) < 2 || len(salts) != len(reqs) {
			t.Fatalf("%d requests, %d distinct salts", len(reqs), len(salts))
		}
	})
	t.Run("an answer that echoes the password is refused", func(t *testing.T) {
		up := newUpstream(t)
		up.set(func(u *upstream) {
			u.body = []byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","nowPlaying":{"entry":[{"id":"1","title":"` + testPassword + `","username":"x"}]}}}`)
		})
		r := fetchThroughHost(t, cardOf(t, "navidrome.now-playing", up.srv.URL, `{}`), passwordFor(t, up.srv.URL, testPassword))
		if r.Error == nil || r.Error.Code != integration.CodeInvalidValue {
			t.Fatalf("got %+v", r.Error)
		}
	})
	t.Run("a connection without a user", func(t *testing.T) {
		c := conn(t, "http://127.0.0.1:1")
		if _, err := integration.ResolveConnection(New().Manifest().Connection, "c1", json.RawMessage(`{"url":"http://127.0.0.1:1"}`), false); err == nil {
			t.Fatalf("a connection without user resolved: %+v", c)
		}
	})
}

func TestUnknownCard(t *testing.T) {
	_, err := New().Fetch(t.Context(), integration.Card{Type: "navidrome.nope"}, integration.Env{})
	var e *integration.Error
	if !errors.As(err, &e) || e.Code != integration.CodeNotConfigured {
		t.Fatalf("got %v", err)
	}
}

func TestReverseProxySubPath(t *testing.T) {
	up := newUpstream(t)
	// Reached under /music, a reverse proxy's sub-path.
	r := fetchThroughHost(t, cardOf(t, "navidrome.recent", up.srv.URL+"/music/", `{}`), passwordFor(t, up.srv.URL, testPassword))
	items := list(t, r)
	if len(items) == 0 || items[0]["url"] != up.srv.URL+"/music/app/#/album/al-1/show" {
		t.Fatalf("items %v", items)
	}
}
