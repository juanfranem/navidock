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
	"github.com/juanfranem/navidock/internal/integration/adguard"
	"github.com/juanfranem/navidock/internal/integration/pihole"
)

// dnsUpstream is one fake serving Pi-hole v6 under /ph and AdGuard Home under
// /ag, no password on either, and recording every write.
type dnsUpstream struct {
	mu     sync.Mutex
	writes []string
}

func (u *dnsUpstream) written() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.writes...)
}

func (u *dnsUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if r.Method != http.MethodGet {
		u.mu.Lock()
		u.writes = append(u.writes, r.Method+" "+r.URL.Path+" "+string(body))
		u.mu.Unlock()
		_, _ = w.Write([]byte(`{"blocking":"disabled","timer":300}`))
		return
	}
	switch r.URL.Path {
	case "/ph/api/stats/summary":
		_, _ = w.Write([]byte(`{"queries":{"total":100,"blocked":20,"percent_blocked":20}}`))
	case "/ph/api/dns/blocking":
		_, _ = w.Write([]byte(`{"blocking":"enabled","timer":null}`))
	case "/ag/control/status":
		_, _ = w.Write([]byte(`{"version":"v0.107.64","running":true,"protection_enabled":true,"protection_disabled_duration":0}`))
	case "/ag/control/stats":
		_, _ = w.Write([]byte(`{"time_units":"hours","num_dns_queries":100,"num_blocked_filtering":20}`))
	default:
		http.NotFound(w, r)
	}
}

type dnsEnv struct {
	*actionEnv
	store *config.Store
	up    *dnsUpstream
	url   string
}

func (e *dnsEnv) setSwitch(t *testing.T, sw bool) {
	t.Helper()
	d, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"c1","integration":"pihole","name":"P","allowActions":%[2]t,"options":{"url":%[3]q}},`+
		`{"id":"c2","integration":"adguard","name":"A","allowActions":%[2]t,"options":{"url":%[4]q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"cp","type":"pihole.blocked","w":1,"h":1,"options":{"connection":"c1"}},`+
		`{"id":"cps","type":"pihole.summary","w":1,"h":1,"options":{"connection":"c1"}},`+
		`{"id":"ca","type":"adguard.blocked","w":1,"h":1,"options":{"connection":"c2"}}]}]}]}`,
		config.CurrentVersion, sw, e.url+"/ph", e.url+"/ag")))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := e.store.Get()
	if _, _, err := e.store.Replace(etag, d); err != nil {
		t.Fatal(err)
	}
}

func newDNSEnv(t *testing.T, login, sw bool) *dnsEnv {
	t.Helper()
	e := &dnsEnv{up: &dnsUpstream{}}
	srv := httptest.NewServer(e.up)
	t.Cleanup(srv.Close)
	e.url = srv.URL
	reg, err := integration.NewRegistry(pihole.New(), adguard.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	e.store, err = config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	e.setSwitch(t, sw)
	clk := &testClock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	opts := Options{Version: "t", Static: builtUI, Config: e.store, Integrations: cat, Now: clk.now, Auth: testAuth(t)}
	opts.Values = integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t"})
	e.actionEnv = &actionEnv{clk: clk}
	e.h = New(opts)
	if login {
		e.cookie = enable(t, e.h, enableBody)
		e.setSwitch(t, sw) // turning login on cleared it (issue #165)
	}
	return e
}

var dnsCases = []struct {
	card, action string
	write        string // what the upstream must have received
}{
	{"cp", "pause5m", `POST /ph/api/dns/blocking {"blocking":false,"timer":300}`},
	{"cp", "pause30m", `POST /ph/api/dns/blocking {"blocking":false,"timer":1800}`},
	{"cp", "pauseIndef", `POST /ph/api/dns/blocking {"blocking":false,"timer":null}`},
	{"cp", "resumeBlocking", `POST /ph/api/dns/blocking {"blocking":true,"timer":null}`},
	{"ca", "pause5m", `POST /ag/control/protection {"enabled":false,"duration":300000}`},
	{"ca", "pause30m", `POST /ag/control/protection {"enabled":false,"duration":1800000}`},
	{"ca", "pauseIndef", `POST /ag/control/protection {"enabled":false}`},
	{"ca", "resumeBlocking", `POST /ag/control/protection {"enabled":true}`},
}

func TestDNSActionsThroughTheServer(t *testing.T) {
	for _, tt := range dnsCases {
		t.Run(tt.card+" "+tt.action, func(t *testing.T) {
			e := newDNSEnv(t, true, true)
			// The card must have served its value: only then is its target offered.
			if v := e.values(t, e.cookie, tt.card); !strings.Contains(string(v[tt.card]), `"actions"`) {
				t.Fatalf("no actions in %s", v[tt.card])
			}
			body := fmt.Sprintf(`{"target":"blocking","action":%q}`, tt.action)
			wantStatus(t, e.act(t, actReq{card: tt.card, body: body, cookie: e.cookie}), 200, "")
			if got := e.up.written(); len(got) != 1 || got[0] != tt.write {
				t.Fatalf("upstream writes %q, want [%q]", got, tt.write)
			}
			e.clk.add(2 * time.Second)
			for _, b := range []string{
				`{"target":"other","action":"pause5m"}`,
				`{"target":"blocking","action":"pauseAll"}`,
				`{"target":"blocking","action":"delete"}`,
			} {
				wantStatus(t, e.act(t, actReq{card: tt.card, body: b, cookie: e.cookie}), 403, "action_not_allowed")
				e.clk.add(2 * time.Second)
			}
			if got := e.up.written(); len(got) != 1 {
				t.Fatalf("refused requests reached the upstream: %q", got)
			}
		})
	}
}

func TestDNSSummaryCardOffersNothing(t *testing.T) {
	e := newDNSEnv(t, true, true)
	if got := string(e.values(t, e.cookie, "cps")["cps"]); strings.Contains(got, `"actions"`) {
		t.Fatalf("actions on the summary card: %s", got)
	}
	wantStatus(t, e.act(t, actReq{card: "cps", body: `{"target":"blocking","action":"pause5m"}`, cookie: e.cookie}), 403, "action_not_allowed")
	if got := e.up.written(); len(got) != 0 {
		t.Fatalf("upstream writes %q, want none", got)
	}
}

func TestDNSActionsGates(t *testing.T) {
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
		for _, c := range dnsCases {
			t.Run(tt.name+" "+c.card+" "+c.action, func(t *testing.T) {
				e := newDNSEnv(t, tt.login, tt.sw)
				cookie := e.cookie
				if !tt.cookie {
					cookie = nil
				}
				// Without a session the values themselves are refused (private integrations).
				if tt.status != 401 {
					if got := string(e.values(t, cookie, c.card)[c.card]); strings.Contains(got, `"actions"`) {
						t.Fatalf("actions listed: %s", got)
					}
				}
				body := fmt.Sprintf(`{"target":"blocking","action":%q}`, c.action)
				wantStatus(t, e.act(t, actReq{card: c.card, body: body, cookie: cookie}), tt.status, tt.code)
				if got := e.up.written(); len(got) != 0 {
					t.Fatalf("upstream writes %q, want none", got)
				}
			})
		}
	}
}
