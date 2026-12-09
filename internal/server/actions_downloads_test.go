package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/qbittorrent"
	"github.com/juanfranem/navidock/internal/integration/sabnzbd"
	"github.com/juanfranem/navidock/internal/integration/transmission"
	"github.com/juanfranem/navidock/internal/secrets"
)

const (
	dlHash = "0000000000000000000000000000000000000001"
	dlNzo  = "SABnzbd_nzo_aaaa1"
)

// downloadsUpstream is one fake serving the three clients on distinct paths
// and recording the writes (everything that is not a read) they receive.
type downloadsUpstream struct {
	mu     sync.Mutex
	writes []string
}

func (u *downloadsUpstream) record(s string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.writes = append(u.writes, s)
}

func (u *downloadsUpstream) written() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.writes...)
}

func (u *downloadsUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.URL.Path == "/qb/api/v2/torrents/info":
		_, _ = fmt.Fprintf(w, `[{"hash":%q,"name":"a","progress":0.5,"state":"downloading","eta":10,"dlspeed":1}]`, dlHash)
	case r.URL.Path == "/qb/api/v2/transfer/info":
		_, _ = w.Write([]byte(`{"dl_info_speed":1,"up_info_speed":1}`))
	case r.URL.Path == "/qb/api/v2/app/webapiVersion":
		_, _ = w.Write([]byte("2.11.2"))
	case strings.HasPrefix(r.URL.Path, "/qb/api/v2/torrents/"):
		u.record(r.Method + " " + r.URL.Path + " " + string(body))
		_, _ = w.Write([]byte("Ok."))
	case r.URL.Path == "/tr/transmission/rpc":
		if r.Header.Get("X-Transmission-Session-Id") == "" {
			w.Header().Set("X-Transmission-Session-Id", "tok")
			http.Error(w, "409", http.StatusConflict)
			return
		}
		if strings.Contains(string(body), `"torrent-get"`) {
			_, _ = fmt.Fprintf(w, `{"result":"success","arguments":{"torrents":[{"hashString":%q,"name":"a","percentDone":0.5,"status":4,"eta":10,"rateDownload":1,"rateUpload":0,"error":0,"errorString":"","leftUntilDone":5}]}}`, dlHash)
			return
		}
		u.record(r.Method + " " + r.URL.Path + " " + string(body))
		_, _ = w.Write([]byte(`{"result":"success","arguments":{}}`))
	case r.URL.Path == "/sab/api":
		q := r.URL.Query()
		if q.Get("mode") == "queue" && q.Get("name") == "" {
			_, _ = fmt.Fprintf(w, `{"queue":{"paused":false,"kbpersec":"1","slots":[{"nzo_id":%q,"filename":"a","status":"Downloading","percentage":"50","timeleft":"0:00:10"}]}}`, dlNzo)
			return
		}
		q.Del("apikey")
		u.record(r.Method + " " + r.URL.Path + "?" + q.Encode())
		_, _ = w.Write([]byte(`{"status":true}`))
	default:
		http.NotFound(w, r)
	}
}

// downloadsEnv is a server with the three download clients, one card each.
type downloadsEnv struct {
	*actionEnv
	store *config.Store
	up    *downloadsUpstream
	url   string
}

func (e *downloadsEnv) setSwitch(t *testing.T, sw bool) {
	t.Helper()
	d, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"c1","integration":"qbittorrent","name":"Q","allowActions":%[2]t,"options":{"url":%[3]q}},`+
		`{"id":"c2","integration":"transmission","name":"T","allowActions":%[2]t,"options":{"url":%[4]q}},`+
		`{"id":"c3","integration":"sabnzbd","name":"S","allowActions":%[2]t,"options":{"url":%[5]q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":1,"cards":[`+
		`{"id":"cq","type":"qbittorrent.torrents","w":1,"h":1,"options":{"connection":"c1"}},`+
		`{"id":"ct","type":"transmission.torrents","w":1,"h":1,"options":{"connection":"c2"}},`+
		`{"id":"cs","type":"sabnzbd.queue","w":1,"h":1,"options":{"connection":"c3"}}]}]}]}`,
		config.CurrentVersion, sw, e.url+"/qb", e.url+"/tr", e.url+"/sab")))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := e.store.Get()
	if _, _, err := e.store.Replace(etag, d); err != nil {
		t.Fatal(err)
	}
}

func newDownloadsEnv(t *testing.T, login bool, sw bool) *downloadsEnv {
	t.Helper()
	e := &downloadsEnv{up: &downloadsUpstream{}}
	srv := httptest.NewServer(e.up)
	t.Cleanup(srv.Close)
	e.url = srv.URL
	reg, err := integration.NewRegistry(qbittorrent.New(), transmission.New(), sabnzbd.New())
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
	if err := sec.Set("c3", "sabnzbd", srv.URL, false, "0123456789abcdef0123456789abcdef"); err != nil {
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

var downloadsCases = []struct {
	card, target, action string
	write                string // what the upstream must have received
}{
	{"cq", dlHash, "pause", "POST /qb/api/v2/torrents/stop hashes=" + dlHash},
	{"cq", "queue", "resumeAll", "POST /qb/api/v2/torrents/start hashes=all"},
	{"ct", dlHash, "pause", `POST /tr/transmission/rpc {"arguments":{"ids":["` + dlHash + `"]},"method":"torrent-stop"}`},
	{"ct", "queue", "resumeAll", `POST /tr/transmission/rpc {"arguments":{},"method":"torrent-start"}`},
	{"cs", dlNzo, "pause", "GET /sab/api?" + url.Values{"mode": {"queue"}, "name": {"pause"}, "value": {dlNzo}, "output": {"json"}}.Encode()},
	{"cs", "queue", "pauseAll", "GET /sab/api?mode=pause&output=json"},
}

func TestDownloadActionsThroughTheServer(t *testing.T) {
	for _, tt := range downloadsCases {
		t.Run(tt.card+" "+tt.action, func(t *testing.T) {
			e := newDownloadsEnv(t, true, true)
			// The card must have served its value: only its rows are targets.
			if v := e.values(t, e.cookie, tt.card); !strings.Contains(string(v[tt.card]), `"actions"`) {
				t.Fatalf("no actions in %s", v[tt.card])
			}
			body := fmt.Sprintf(`{"target":%q,"action":%q}`, tt.target, tt.action)
			wantStatus(t, e.act(t, actReq{card: tt.card, body: body, cookie: e.cookie}), 200, "")
			if got := e.up.written(); len(got) != 1 || got[0] != tt.write {
				t.Fatalf("upstream writes %q, want [%q]", got, tt.write)
			}
			// A target the card did not serve, and an action it does not offer, send nothing.
			e.clk.add(2 * time.Second)
			for _, b := range []string{
				`{"target":"` + strings.Repeat("f", 40) + `","action":"pause"}`,
				`{"target":"queue","action":"pause"}`,
				`{"target":"` + tt.target + `","action":"delete"}`,
			} {
				if b == `{"target":"queue","action":"pause"}` && tt.target == "queue" {
					continue
				}
				wantStatus(t, e.act(t, actReq{card: tt.card, body: b, cookie: e.cookie}), 403, "action_not_allowed")
				e.clk.add(2 * time.Second)
			}
			if got := e.up.written(); len(got) != 1 {
				t.Fatalf("refused requests reached the upstream: %q", got)
			}
		})
	}
}

func TestDownloadActionsGates(t *testing.T) {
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
		for _, c := range downloadsCases {
			t.Run(tt.name+" "+c.card+" "+c.action, func(t *testing.T) {
				e := newDownloadsEnv(t, tt.login, tt.sw)
				var cookie *http.Cookie
				if tt.cookie {
					cookie = e.cookie
				}
				// Without a session the values themselves are refused (private integrations).
				if tt.status != 401 {
					if got := string(e.values(t, cookie, c.card)[c.card]); strings.Contains(got, `"actions"`) {
						t.Fatalf("actions listed: %s", got)
					}
				}
				body := fmt.Sprintf(`{"target":%q,"action":%q}`, c.target, c.action)
				wantStatus(t, e.act(t, actReq{card: c.card, body: body, cookie: cookie}), tt.status, tt.code)
				if got := e.up.written(); len(got) != 0 {
					t.Fatalf("upstream writes %q, want none", got)
				}
			})
		}
	}
}
