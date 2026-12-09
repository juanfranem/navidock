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
	"github.com/juanfranem/navidock/internal/integration/docker"
	"github.com/juanfranem/navidock/internal/integration/portainer"
	"github.com/juanfranem/navidock/internal/secrets"
)

// engineUpstream is a fake Docker Engine (behind a proxy or Portainer's Docker
// proxy) with one running, one stopped and one paused container; the writes
// are recorded and a non-GET answers 204.
type engineUpstream struct {
	mu     sync.Mutex
	writes []string
}

func (u *engineUpstream) written() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.writes...)
}

func (u *engineUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if r.Method != http.MethodGet {
		u.mu.Lock()
		u.writes = append(u.writes, r.Method+" "+r.URL.Path+" "+string(body))
		u.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/containers/json") {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte(`[` +
		`{"Id":"` + strings.Repeat("a", 64) + `","Names":["/web"],"State":"running","Status":"Up 2 hours"},` +
		`{"Id":"` + strings.Repeat("b", 64) + `","Names":["/old"],"State":"exited","Status":"Exited (0) 3 days ago"},` +
		`{"Id":"` + strings.Repeat("c", 64) + `","Names":["/frozen"],"State":"paused","Status":"Up (Paused)"}]`))
}

type engineEnv struct {
	*actionEnv
	up *engineUpstream
}

// newEngineEnv builds a board with one container card of kind "docker" or
// "portainer" (environment 2) for the fake engine.
func newEngineEnv(t *testing.T, kind string, login, sw bool) *engineEnv {
	t.Helper()
	e := &engineEnv{up: &engineUpstream{}}
	srv := httptest.NewServer(e.up)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(docker.New(), portainer.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	cardOpts := `{"connection":"c1","show":"all"}`
	if kind == "portainer" {
		cardOpts = `{"connection":"c1","environment":2,"show":"all"}`
	}
	d, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"c1","integration":%q,"name":"E","allowActions":%t,"options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"cc","type":"%s.containers","w":1,"h":1,"options":%s}]}]}]}`,
		config.CurrentVersion, kind, sw, srv.URL+"/e", kind, cardOpts)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err := store.Replace(etag, d); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	if kind == "portainer" {
		if err := sec.Set("c1", "portainer", srv.URL, false, "0123456789abcdef0123456789abcdef"); err != nil {
			t.Fatal(err)
		}
	}
	clk := &testClock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	opts := Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Secrets: sec, Now: clk.now, Auth: testAuth(t)}
	opts.Values = integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	e.actionEnv = &actionEnv{clk: clk}
	e.h = New(opts)
	if login {
		e.cookie = enable(t, e.h, enableBody)
		// Turning login on cleared the switch (issue #165): set it again.
		_, etag := store.Get()
		if _, _, err := store.Replace(etag, d); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func TestContainerActionsThroughTheServer(t *testing.T) {
	for _, kind := range []string{"docker", "portainer"} {
		path := "/e/containers/"
		if kind == "portainer" {
			path = "/e/api/endpoints/2/docker/containers/"
		}
		for _, tt := range []struct{ target, action string }{
			{strings.Repeat("a", 64), "stop"},
			{strings.Repeat("a", 64), "restart"},
			{strings.Repeat("b", 64), "start"},
		} {
			t.Run(kind+" "+tt.action, func(t *testing.T) {
				e := newEngineEnv(t, kind, true, true)
				got := string(e.values(t, e.cookie, "cc")["cc"])
				if !strings.Contains(got, `"`+strings.Repeat("a", 64)+`":["stop","restart"]`) ||
					!strings.Contains(got, `"`+strings.Repeat("b", 64)+`":["start"]`) || strings.Contains(got, strings.Repeat("c", 64)+`":`) {
					t.Fatalf("actions in %s", got)
				}
				body := fmt.Sprintf(`{"target":%q,"action":%q}`, tt.target, tt.action)
				wantStatus(t, e.act(t, actReq{card: "cc", body: body, cookie: e.cookie}), 200, "")
				want := "POST " + path + tt.target + "/" + tt.action + " "
				if w := e.up.written(); len(w) != 1 || w[0] != want {
					t.Fatalf("upstream writes %q, want [%q]", w, want)
				}
				e.clk.add(2 * time.Second)
				for _, b := range []string{
					fmt.Sprintf(`{"target":%q,"action":"start"}`, strings.Repeat("a", 64)), // running: not offered
					fmt.Sprintf(`{"target":%q,"action":"stop"}`, strings.Repeat("b", 64)),  // stopped: not offered
					fmt.Sprintf(`{"target":%q,"action":"start"}`, strings.Repeat("c", 64)), // paused
					`{"target":"dddddddddddd","action":"stop"}`,                            // not on the card
					`{"target":"web","action":"stop"}`,                                     // names are no targets
					fmt.Sprintf(`{"target":%q,"action":"delete"}`, strings.Repeat("a", 64)),
					fmt.Sprintf(`{"target":%q,"action":"pause"}`, strings.Repeat("a", 64)),
				} {
					wantStatus(t, e.act(t, actReq{card: "cc", body: b, cookie: e.cookie}), 403, "action_not_allowed")
					e.clk.add(2 * time.Second)
				}
				if w := e.up.written(); len(w) != 1 {
					t.Fatalf("refused requests reached the upstream: %q", w)
				}
			})
		}
	}
}

func TestContainerActionsGates(t *testing.T) {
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
	for _, kind := range []string{"docker", "portainer"} {
		for _, tt := range tests {
			t.Run(kind+" "+tt.name, func(t *testing.T) {
				e := newEngineEnv(t, kind, tt.login, tt.sw)
				cookie := e.cookie
				if !tt.cookie {
					cookie = nil
				}
				if tt.status != 401 {
					if got := string(e.values(t, cookie, "cc")["cc"]); strings.Contains(got, `"actions"`) {
						t.Fatalf("actions listed: %s", got)
					}
				}
				body := fmt.Sprintf(`{"target":%q,"action":"stop"}`, strings.Repeat("a", 64))
				wantStatus(t, e.act(t, actReq{card: "cc", body: body, cookie: cookie}), tt.status, tt.code)
				if w := e.up.written(); len(w) != 0 {
					t.Fatalf("upstream writes %q, want none", w)
				}
			})
		}
	}
}
