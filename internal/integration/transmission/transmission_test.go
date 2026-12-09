package transmission

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	password = "correct-horse-battery"
	token    = "tok3n-AbCdEfGhIjKlMnOpQrStUvWxYz0123456789"
)

// rec is one request the fake saw.
type rec struct {
	method, path, auth, session string
	rpcMethod                   string
	body                        string
}

// fake is a Transmission daemon serving the fixtures behind HTTP Basic and the
// session id handshake.
type fake struct {
	mu       sync.Mutex
	prefix   string // sub-path of a reverse proxy
	rpcPath  string // default /transmission/rpc
	needAuth bool
	reqs     []rec
	torrents string // file of testdata, or raw JSON
	session  string
	// conflicts makes every request answer 409, even with the token.
	conflicts bool
	// badToken makes the 409 carry a token that is not valid.
	badToken bool
	// status makes every answer this status (after the handshake).
	status int
	// actionAnswer is the body torrent-stop and torrent-start answer.
	actionAnswer string
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	var call struct{ Method string }
	_ = json.Unmarshal(body, &call)
	f.reqs = append(f.reqs, rec{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get(sessionHeader), call.Method, string(body)})
	want := f.prefix + "/transmission/rpc"
	if f.rpcPath != "" {
		want = f.rpcPath
	}
	if r.URL.Path != want {
		http.NotFound(w, r)
		return
	}
	if f.needAuth && r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("ana:"+password)) {
		w.Header().Set("WWW-Authenticate", `Basic realm="Transmission"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if f.conflicts || r.Header.Get(sessionHeader) != token {
		if f.badToken {
			w.Header().Set(sessionHeader, "bad token")
		} else {
			w.Header().Set(sessionHeader, token)
		}
		http.Error(w, "409: Conflict", http.StatusConflict)
		return
	}
	if f.status != 0 {
		http.Error(w, "x", f.status)
		return
	}
	switch call.Method {
	case "torrent-get":
		_, _ = w.Write([]byte(f.torrents))
	case "torrent-stop", "torrent-start":
		_, _ = w.Write([]byte(f.actionAnswer))
	case "session-get":
		_, _ = w.Write([]byte(f.session))
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	t    *testing.T
	f    *fake
	srv  *httptest.Server
	fr   *integration.Fetcher
	reg  *integration.Registry
	conn integration.Connection
	src  secrets
	now  time.Time
}

func newRig(t *testing.T) *rig { return newRigAt(t, "") }

// newRigAt serves the daemon behind the sub-path prefix.
func newRigAt(t *testing.T, prefix string) *rig {
	t.Helper()
	f := &fake{needAuth: true, prefix: prefix, torrents: read(t, "torrent-get.json"), session: read(t, "session-get.json"),
		actionAnswer: `{"result":"success","arguments":{}}`}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("transmission")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"ana"}`, srv.URL+prefix)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, reg: reg, conn: conn, now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	r.src = secrets{"c1": {Integration: "transmission", Origin: conn.Origin, Value: password, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src, Now: func() time.Time { return r.now },
	})
	return r
}

// fetch asks for the card now, skipping the cache.
func (r *rig) fetch(options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: "transmission.torrents", Options: json.RawMessage(options), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	res, ok := r.fr.Refresh(r.reg, card).Wait(ctx)
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	return res
}

type item struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Summary  string `json:"summary"`
	Progress *int64 `json:"progress"`
	State    string `json:"state"`
	ETA      string `json:"eta"`
}

func items(t *testing.T, res integration.Result) []item {
	t.Helper()
	if res.Error != nil || res.Value == nil {
		t.Fatalf("result %+v", res)
	}
	var d struct{ Items []item }
	if err := json.Unmarshal(res.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func code(res integration.Result) string {
	if res.Error == nil {
		return ""
	}
	return res.Error.Code
}

func TestManifest(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, impl, _ := reg.Integration("transmission")
	if !m.Private {
		t.Error("transmission must be private")
	}
	if s := m.Connection.Secret; !m.Connection.Testable || s.In != integration.SecretInBasic || s.UserField != "username" || !s.Optional || !m.Connection.InsecureTLS {
		t.Errorf("connection %+v", m.Connection)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	spec, _, ok := reg.Lookup("transmission.torrents")
	if !ok || spec.View != "progress" || !spec.Stat || spec.TTL != 30*time.Second || spec.W != 2 || spec.H != 2 {
		t.Errorf("card spec %+v", spec)
	}
	for opts, valid := range map[string]bool{
		`{"connection":"c1","limit":51}`:                     false,
		`{"connection":"c1","limit":0}`:                      false,
		`{"connection":"c1","show":"seeding"}`:               false,
		`{"connection":"c1","show":"all","limit":50}`:        true,
		`{"connection":"c1"}`:                                true,
		`{"connection":"c1","show":"downloading","limit":1}`: true,
	} {
		if got := len(integration.ValidateOptions(spec.Fields, json.RawMessage(opts), "options")) == 0; got != valid {
			t.Errorf("%s: valid %v, want %v", opts, got, valid)
		}
	}
	for _, loc := range []string{"en", "es"} {
		if len(m.I18n[loc]) < 10 {
			t.Errorf("%s has %d texts", loc, len(m.I18n[loc]))
		}
	}
	if len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Error("en and es have different texts")
	}
}

func TestStates(t *testing.T) {
	zero, some := int64(0), int64(5)
	tests := []struct {
		name string
		t    torrent
		want string
	}{
		{"local error", torrent{Error: 3, Status: 4, LeftUntilDone: &some}, "error"},
		{"local error beats done", torrent{Error: 3, Status: 6, LeftUntilDone: &zero}, "error"},
		{"tracker warning", torrent{Error: 1, Status: 4, LeftUntilDone: &some}, "warning"},
		{"tracker error", torrent{Error: 2, Status: 3, LeftUntilDone: &some}, "warning"},
		{"nothing left", torrent{Status: 0, LeftUntilDone: &zero}, "done"},
		{"seeding", torrent{Status: 6, LeftUntilDone: &some}, "done"},
		{"waiting to seed", torrent{Status: 5}, "done"},
		{"stopped", torrent{Status: 0, LeftUntilDone: &some}, "paused"},
		{"waiting to check", torrent{Status: 1, LeftUntilDone: &some}, "queued"},
		{"waiting to download", torrent{Status: 3, LeftUntilDone: &some}, "queued"},
		{"checking", torrent{Status: 2, LeftUntilDone: &some}, "active"},
		{"downloading", torrent{Status: 4, LeftUntilDone: &some}, "active"},
		{"unknown status", torrent{Status: 9, LeftUntilDone: &some}, ""},
		{"no leftUntilDone is not done", torrent{Status: 4}, "active"},
	}
	for _, tt := range tests {
		if got := stateOf(tt.t); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

// M14a2 AC10 and AC11: the handshake, and the items, states, eta, percent and
// speed stat.
func TestFetch(t *testing.T) {
	r := newRig(t)
	res := r.fetch(`{"connection":"c1"}`)
	got := items(t, res)

	var titles []string
	for _, it := range got {
		titles = append(titles, it.Title)
	}
	// Active by percent, the local error, warnings (a tracker warning and a
	// tracker error), queued, paused, then the state-less one. Finished ones
	// (seeding, stopped with nothing left) are hidden for "downloading".
	want := []string{"slackware-install.iso", "ubuntu-24.04-desktop-amd64.iso", "checking-files.iso", "broken-download.iso",
		"tracker-warning.iso", "tracker-error.iso", "debian-12-netinst.iso", "gentoo-stage3.tar.xz", "fedora-workstation.iso", "future-state.iso"}
	if !slices.Equal(titles, want) {
		t.Fatalf("titles %v\nwant   %v", titles, want)
	}
	byTitle := map[string]item{}
	for _, it := range got {
		byTitle[it.Title] = it
	}
	ub := byTitle["ubuntu-24.04-desktop-amd64.iso"]
	if ub.State != "active" || ub.Progress == nil || *ub.Progress != 42 || ub.Subtitle != "5.0 MiB/s" || ub.ETA != "2026-12-07T10:20:30Z" {
		t.Errorf("ubuntu %+v", ub)
	}
	if sl := byTitle["slackware-install.iso"]; sl.Subtitle != "100 KiB/s" || sl.ETA != "2026-12-07T10:01:00Z" {
		t.Errorf("slackware %+v", sl)
	}
	// eta -1 and -2 give none; a queued torrent has no speed or eta.
	if c := byTitle["checking-files.iso"]; c.State != "active" || c.ETA != "" || c.Subtitle != "" {
		t.Errorf("checking %+v", c)
	}
	if d := byTitle["debian-12-netinst.iso"]; d.State != "queued" || d.ETA != "" || d.Subtitle != "" {
		t.Errorf("queued %+v", d)
	}
	b := byTitle["broken-download.iso"]
	if b.State != "error" || !strings.HasPrefix(b.Summary, "No data found!") {
		t.Errorf("broken %+v", b)
	}
	if w := byTitle["tracker-warning.iso"]; w.State != "warning" || !strings.HasPrefix(w.Summary, "Tracker gave a warning") {
		t.Errorf("warning %+v", w)
	}
	if e := byTitle["tracker-error.iso"]; e.State != "warning" || e.Summary == "" {
		t.Errorf("tracker error %+v", e)
	}
	if byTitle["fedora-workstation.iso"].State != "paused" || byTitle["future-state.iso"].State != "" {
		t.Errorf("paused / unknown: %+v %+v", byTitle["fedora-workstation.iso"], byTitle["future-state.iso"])
	}
	for _, hidden := range []string{"archlinux-2024.iso", "finished-and-stopped.iso"} {
		if _, shown := byTitle[hidden]; shown {
			t.Errorf("a finished torrent %s is shown for show=downloading", hidden)
		}
	}
	// The stat is the sum of every torrent's rateDownload, shown or not.
	if s := res.Value.Stat; s == nil || s.Value != "5.1" || s.Unit != "MiB/s" || s.Label != "" {
		t.Errorf("stat %+v", s)
	}
	// The value passes CheckValue unchanged.
	checked, err := integration.CheckValue("progress", true, *res.Value)
	if err != nil || string(checked.Data) != string(res.Value.Data) || *checked.Stat != *res.Value.Stat {
		t.Errorf("CheckValue changed the value: %v", err)
	}
}

// AC10: the handshake. The first POST gets 409, the integration repeats it
// once with the token, both carry the Basic header the host adds, and only
// torrent-get and session-get are ever sent.
func TestHandshake(t *testing.T) {
	r := newRig(t)
	items(t, r.fetch(`{"connection":"c1"}`))
	if len(r.f.reqs) != 2 {
		t.Fatalf("%d requests: %+v", len(r.f.reqs), r.f.reqs)
	}
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("ana:"+password))
	first, second := r.f.reqs[0], r.f.reqs[1]
	if first.session != "" || second.session != token {
		t.Errorf("session ids %q then %q", first.session, second.session)
	}
	for _, q := range r.f.reqs {
		if q.method != http.MethodPost || q.path != "/transmission/rpc" || q.auth != basic || q.rpcMethod != "torrent-get" {
			t.Errorf("request %+v", q)
		}
	}
	var body struct {
		Method    string
		Arguments struct{ Fields []string }
	}
	if err := json.Unmarshal([]byte(second.body), &body); err != nil {
		t.Fatal(err)
	}
	wantFields := []string{"hashString", "name", "percentDone", "status", "eta", "rateDownload", "rateUpload", "error", "errorString", "leftUntilDone"}
	if body.Method != "torrent-get" || !slices.Equal(body.Arguments.Fields, wantFields) {
		t.Errorf("body %s", second.body)
	}
	// Neither the password nor the token is in anything the card shows.
	if b, _ := json.Marshal(r.fetch(`{"connection":"c1","show":"all"}`)); strings.Contains(string(b), password) || strings.Contains(string(b), token) {
		t.Error("a secret reached the value")
	}

	t.Run("a second 409 is invalid_response", func(t *testing.T) {
		r := newRig(t)
		r.f.conflicts = true
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
			t.Fatalf("code %q", c)
		}
		if len(r.f.reqs) != 2 {
			t.Fatalf("%d requests, want 2", len(r.f.reqs))
		}
	})
	t.Run("a 409 without a usable token is invalid_response", func(t *testing.T) {
		r := newRig(t)
		r.f.conflicts, r.f.badToken = true, true
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
			t.Fatalf("code %q", c)
		}
		if len(r.f.reqs) != 1 {
			t.Fatalf("%d requests, want 1", len(r.f.reqs))
		}
	})
}

// AC10: the RPC address rule.
func TestRPCAddress(t *testing.T) {
	for name, tt := range map[string]struct {
		prefix, rpcPath, url string // url is joined to the server's
	}{
		"plain":                    {"", "", ""},
		"sub-path kept":            {"/tr", "", "/tr"},
		"trailing slash":           {"", "", "/"},
		"the address ends in /rpc": {"", "/custom/rpc", "/custom/rpc"},
		"sub-path ending in /rpc":  {"", "/rpc", "/rpc"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRigAt(t, tt.prefix)
			r.f.rpcPath = tt.rpcPath
			r.conn.URL = r.srv.URL + tt.url
			r.conn.Options = json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"ana"}`, r.conn.URL))
			items(t, r.fetch(`{"connection":"c1"}`))
			want := tt.rpcPath
			if want == "" {
				want = tt.prefix + "/transmission/rpc"
			}
			for _, q := range r.f.reqs {
				if q.path != want {
					t.Errorf("path %q, want %q", q.path, want)
				}
			}
		})
	}
}

func TestFetchShowAllAndLimit(t *testing.T) {
	r := newRig(t)
	got := items(t, r.fetch(`{"connection":"c1","show":"all","limit":3}`))
	if len(got) != 3 || got[0].Title != "slackware-install.iso" {
		t.Fatalf("items %+v", got)
	}
	all := items(t, r.fetch(`{"connection":"c1","show":"all","limit":50}`))
	if len(all) != 12 {
		t.Fatalf("%d items for show=all", len(all))
	}
	if all[10].State != "done" || all[11].State != "done" && all[11].Title != "future-state.iso" {
		t.Errorf("finished torrents are not ranked after the others: %+v", all[9:])
	}
}

func TestFetchErrors(t *testing.T) {
	t.Run("wrong password: refused once, then nothing is sent", func(t *testing.T) {
		r := newRig(t)
		r.src["c1"] = integration.Secret{Integration: "transmission", Origin: r.conn.Origin, Value: "not-the-password", Rev: "r1"}
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeUpstreamUnauthorized {
			t.Fatalf("code %q", c)
		}
		n := len(r.f.reqs)
		for range 5 {
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeUpstreamUnauthorized {
				t.Fatalf("code %q", c)
			}
		}
		if len(r.f.reqs) != n || n != 1 {
			t.Fatalf("%d requests after the refusal, want 1 in all", len(r.f.reqs))
		}
	})
	t.Run("no password saved and the daemon asks for one", func(t *testing.T) {
		r := newRig(t)
		delete(r.src, "c1")
		res := r.fetch(`{"connection":"c1"}`)
		if code(res) != integration.CodeUpstreamUnauthorized || res.Error.Status != 401 {
			t.Fatalf("result %+v", res.Error)
		}
		if r.f.reqs[0].auth != "" {
			t.Fatalf("a header went out without a secret: %q", r.f.reqs[0].auth)
		}
	})
	t.Run("a daemon without a password needs none", func(t *testing.T) {
		r := newRig(t)
		r.f.needAuth = false
		delete(r.src, "c1")
		items(t, r.fetch(`{"connection":"c1"}`))
	})
	for name, body := range map[string]string{
		"result is not success": `{"result":"no method name","arguments":{}}`,
		"no result":             `{"arguments":{"torrents":[]}}`,
		"not JSON":              `<html>`,
		"no torrents":           `{"result":"success","arguments":{}}`,
		"torrents null":         `{"result":"success","arguments":{"torrents":null}}`,
		"torrents a string":     `{"result":"success","arguments":{"torrents":"x"}}`,
		"an array":              `[]`,
		"empty body":            ``,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.f.torrents = body
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
				t.Fatalf("code %q", c)
			}
		})
	}
	t.Run("body over the cap", func(t *testing.T) {
		r := newRig(t)
		r.f.torrents = `{"result":"success","arguments":{"torrents":[{"name":"` + strings.Repeat("x", 4<<20) + `"}]}}`
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
			t.Fatalf("code %q", c)
		}
	})
	for status, want := range map[int]string{
		429: integration.CodeUpstreamRateLimited, 500: integration.CodeUpstreamStatus, 404: integration.CodeUpstreamStatus,
	} {
		t.Run(fmt.Sprintf("status %d", status), func(t *testing.T) {
			r := newRig(t)
			r.f.status = status
			if c := code(r.fetch(`{"connection":"c1"}`)); c != want {
				t.Fatalf("code %q, want %q", c, want)
			}
		})
	}
}

func TestTestConnection(t *testing.T) {
	r := newRig(t)
	secret := r.src["c1"]
	secret.Rev = ""
	spec := New().Manifest().Connection.Secret
	run := func() *integration.ErrorInfo {
		return r.fr.TestConnection(t.Context(), New(), r.conn, spec, &secret)
	}
	if info := run(); info != nil {
		t.Fatalf("test: %+v", info)
	}
	for _, q := range r.f.reqs {
		if q.rpcMethod != "session-get" {
			t.Fatalf("method %q", q.rpcMethod)
		}
	}
	if len(r.f.reqs) != 2 {
		t.Fatalf("%d requests (the handshake and the call)", len(r.f.reqs))
	}
	r.f.session = `{"result":"error","arguments":{}}`
	if info := run(); info == nil || info.Code != integration.CodeInvalidResponse {
		t.Errorf("result error: %+v", info)
	}
	r.f.session = read(t, "session-get.json")
	secret.Value = "not-the-password"
	if info := run(); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong password: %+v", info)
	}
}
