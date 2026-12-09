package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/seerr"
	"github.com/juanfranem/navidock/internal/secrets"
)

// seerrUpstream is a fake Seerr under /sr: two pending requests (ids 31 and
// 30) and one approved (id 29), and every write recorded.
type seerrUpstream struct {
	mu     sync.Mutex
	writes []string
}

func (u *seerrUpstream) written() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.writes...)
}

func (u *seerrUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if r.Method != http.MethodGet {
		u.mu.Lock()
		u.writes = append(u.writes, r.Method+" "+r.URL.Path+" "+string(body))
		u.mu.Unlock()
		_, _ = w.Write([]byte(`{"id":31,"status":2}`))
		return
	}
	switch r.URL.Path {
	case "/sr/api/v1/request":
		_, _ = w.Write([]byte(`{"results":[` +
			`{"id":31,"status":1,"type":"movie","createdAt":"2026-03-03T07:15:00.000Z","media":{"mediaType":"movie","tmdbId":1001}},` +
			`{"id":30,"status":1,"type":"movie","createdAt":"2026-03-02T07:15:00.000Z","media":{"mediaType":"movie","tmdbId":1002}},` +
			`{"id":29,"status":2,"type":"movie","createdAt":"2026-03-01T07:15:00.000Z","media":{"mediaType":"movie","tmdbId":1003}}]}`))
	case "/sr/api/v1/movie/1001":
		_, _ = w.Write([]byte(`{"title":"The Lighthouse Keepers","releaseDate":"2019-01-01"}`))
	case "/sr/api/v1/movie/1002":
		_, _ = w.Write([]byte(`{"title":"Salt and Static","releaseDate":"2017-01-01"}`))
	case "/sr/api/v1/movie/1003":
		_, _ = w.Write([]byte(`{"title":"Paper Cities","releaseDate":"2023-01-01"}`))
	default:
		http.NotFound(w, r)
	}
}

type seerrEnv struct {
	*actionEnv
	store *config.Store
	up    *seerrUpstream
	url   string
}

func (e *seerrEnv) setSwitch(t *testing.T, sw bool) {
	t.Helper()
	d, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"c1","integration":"seerr","name":"R","allowActions":%t,"options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"cr","type":"seerr.recent","w":1,"h":1,"options":{"connection":"c1","filter":"all","limit":10}},`+
		`{"id":"cc","type":"seerr.requests","w":1,"h":1,"options":{"connection":"c1"}}]}]}]}`,
		config.CurrentVersion, sw, e.url+"/sr")))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := e.store.Get()
	if _, _, err := e.store.Replace(etag, d); err != nil {
		t.Fatal(err)
	}
}

func newSeerrEnv(t *testing.T, login, sw bool) *seerrEnv {
	t.Helper()
	e := &seerrEnv{up: &seerrUpstream{}}
	srv := httptest.NewServer(e.up)
	t.Cleanup(srv.Close)
	e.url = srv.URL
	reg, err := integration.NewRegistry(seerr.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	e.store, err = config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	e.setSwitch(t, sw)
	sec := secrets.NewMemory()
	if err := sec.Set("c1", "seerr", srv.URL, false, "0123456789abcdef0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	clk := &testClock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	opts := Options{Version: "t", Static: builtUI, Config: e.store, Integrations: cat, Secrets: sec, Now: clk.now, Auth: testAuth(t)}
	opts.Values = integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	e.actionEnv = &actionEnv{clk: clk}
	e.h = New(opts)
	if login {
		e.cookie = enable(t, e.h, enableBody)
		e.setSwitch(t, sw) // turning login on cleared it (issue #165)
	}
	return e
}

func TestSeerrActionsThroughTheServer(t *testing.T) {
	for _, tt := range []struct{ action, write string }{
		{"approve", "POST /sr/api/v1/request/31/approve "},
		{"decline", "POST /sr/api/v1/request/31/decline "},
	} {
		t.Run(tt.action, func(t *testing.T) {
			e := newSeerrEnv(t, true, true)
			// Only pending requests are offered: 31 and 30, not the approved 29.
			got := string(e.values(t, e.cookie, "cr")["cr"])
			if !strings.Contains(got, `"31":["approve","decline"]`) || !strings.Contains(got, `"30":["approve","decline"]`) || strings.Contains(got, `"29"`) {
				t.Fatalf("actions in %s", got)
			}
			body := fmt.Sprintf(`{"target":"31","action":%q}`, tt.action)
			wantStatus(t, e.act(t, actReq{card: "cr", body: body, cookie: e.cookie}), 200, "")
			if w := e.up.written(); len(w) != 1 || w[0] != tt.write {
				t.Fatalf("upstream writes %q, want [%q]", w, tt.write)
			}
			e.clk.add(2 * time.Second)
			for _, b := range []string{
				`{"target":"29","action":"approve"}`,
				`{"target":"999","action":"approve"}`,
				`{"target":"31/../x","action":"decline"}`,
				`{"target":"31","action":"delete"}`,
				`{"target":"31","action":"pause"}`,
			} {
				wantStatus(t, e.act(t, actReq{card: "cr", body: b, cookie: e.cookie}), 403, "action_not_allowed")
				e.clk.add(2 * time.Second)
			}
			if w := e.up.written(); len(w) != 1 {
				t.Fatalf("refused requests reached the upstream: %q", w)
			}
		})
	}
}

func TestSeerrCountsCardOffersNothing(t *testing.T) {
	e := newSeerrEnv(t, true, true)
	_ = e.values(t, e.cookie, "cc")
	wantStatus(t, e.act(t, actReq{card: "cc", body: `{"target":"31","action":"approve"}`, cookie: e.cookie}), 403, "action_not_allowed")
	if w := e.up.written(); len(w) != 0 {
		t.Fatalf("upstream writes %q, want none", w)
	}
}

func TestSeerrActionsGates(t *testing.T) {
	tests := []struct {
		name      string
		login, sw bool
		cookie    bool
		status    int
		code      string
	}{
		{"switch off", true, false, true, 403, "actions_disabled"},
		{"login off", false, true, false, 403, "login_required"},
		{"no session", true, true, false, 401, ""},
	}
	for _, tt := range tests {
		for _, action := range []string{"approve", "decline"} {
			t.Run(tt.name+" "+action, func(t *testing.T) {
				e := newSeerrEnv(t, tt.login, tt.sw)
				cookie := e.cookie
				if !tt.cookie {
					cookie = nil
				}
				if tt.status != 401 {
					if got := string(e.values(t, cookie, "cr")["cr"]); strings.Contains(got, `"actions"`) {
						t.Fatalf("actions listed: %s", got)
					}
				}
				body := fmt.Sprintf(`{"target":"31","action":%q}`, action)
				wantStatus(t, e.act(t, actReq{card: "cr", body: body, cookie: cookie}), tt.status, tt.code)
				if w := e.up.written(); len(w) != 0 {
					t.Fatalf("upstream writes %q, want none", w)
				}
			})
		}
	}
}
