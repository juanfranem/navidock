package qbittorrent

import (
	"context"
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

const password = "correct-horse-battery"

// fake is a qBittorrent Web UI serving the fixtures behind a login.
type fake struct {
	mu       sync.Mutex
	logins   int
	reqs     []*http.Request
	torrents string // file of testdata, or raw JSON when it starts with [ or {
	transfer string
	version  string
	wrongPW  bool
	webapi   string // answer of app/webapiVersion
	posts    []post // every authenticated POST, for the actions
}

// post is one POST the fake saw.
type post struct{ path, contentType, body string }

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
	if r.URL.Path == "/api/v2/auth/login" {
		_ = r.ParseForm()
		f.logins++
		if f.wrongPW || r.PostForm.Get("password") != password || r.PostForm.Get("username") != "admin" {
			_, _ = w.Write([]byte("Fails."))
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "QBT_SID_8080", Value: "session-value-1234"})
		_, _ = w.Write([]byte("Ok."))
		return
	}
	f.reqs = append(f.reqs, r.Clone(context.Background()))
	if c, err := r.Cookie("QBT_SID_8080"); err != nil || c.Value != "session-value-1234" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodPost {
		b, _ := io.ReadAll(r.Body)
		f.posts = append(f.posts, post{r.URL.Path, r.Header.Get("Content-Type"), string(b)})
	}
	switch r.URL.Path {
	case "/api/v2/app/webapiVersion":
		_, _ = w.Write([]byte(f.webapi))
	case "/api/v2/torrents/stop", "/api/v2/torrents/start", "/api/v2/torrents/pause", "/api/v2/torrents/resume":
		_, _ = w.Write([]byte("Ok."))
	case "/api/v2/torrents/info":
		_, _ = w.Write([]byte(f.torrents))
	case "/api/v2/transfer/info":
		_, _ = w.Write([]byte(f.transfer))
	case "/api/v2/app/version":
		_, _ = w.Write([]byte(f.version))
	default:
		http.NotFound(w, r)
	}
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	t    *testing.T
	f    *fake
	srv  *httptest.Server
	fr   *integration.Fetcher
	conn integration.Connection
	src  secrets
	now  time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	f := &fake{torrents: read(t, "torrents-info.json"), transfer: read(t, "transfer-info.json"), version: "v5.0.2", webapi: "2.11.2"}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("qbittorrent")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"admin"}`, srv.URL)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, conn: conn, now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	r.src = secrets{"c1": {Integration: "qbittorrent", Origin: conn.Origin, Value: password, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src, Now: func() time.Time { return r.now },
	})
	return r
}

func (r *rig) fetch(options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: "qbittorrent.torrents", Options: json.RawMessage(options), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	res, ok := r.fr.Start(card).Wait(ctx)
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	return res
}

type item struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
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

func TestManifest(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, impl, _ := reg.Integration("qbittorrent")
	if !m.Private {
		t.Error("qbittorrent must be private")
	}
	if !m.Connection.Testable || m.Connection.Secret.In != integration.SecretInSession || !m.Connection.Secret.Optional || !m.Connection.InsecureTLS {
		t.Errorf("connection %+v", m.Connection)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	spec, _, ok := reg.Lookup("qbittorrent.torrents")
	if !ok || spec.View != "progress" || !spec.Stat || spec.TTL != 30*time.Second || spec.W != 2 || spec.H != 2 {
		t.Errorf("card spec %+v", spec)
	}
	if problems := integration.ValidateOptions(spec.Fields, json.RawMessage(`{"connection":"c1","limit":51}`), "options"); len(problems) == 0 {
		t.Error("limit 51 accepted")
	}
	if problems := integration.ValidateOptions(spec.Fields, json.RawMessage(`{"connection":"c1","show":"seeding"}`), "options"); len(problems) == 0 {
		t.Error("show seeding accepted")
	}
	if problems := integration.ValidateOptions(spec.Fields, json.RawMessage(`{"connection":"c1","show":"all","limit":50}`), "options"); len(problems) != 0 {
		t.Errorf("valid options refused: %v", problems)
	}
	for _, loc := range []string{"en", "es"} {
		if len(m.I18n[loc]) < 10 {
			t.Errorf("%s has %d texts", loc, len(m.I18n[loc]))
		}
	}
}

func TestStates(t *testing.T) {
	want := map[string]string{
		"error": "error", "missingFiles": "error",
		"pausedDL": "paused", "stoppedDL": "paused",
		"queuedDL": "queued", "stalledDL": "queued",
		"downloading": "active", "forcedDL": "active", "metaDL": "active", "forcedMetaDL": "active", "allocating": "active",
		"checkingDL": "active", "checkingResumeData": "active", "moving": "active",
		"uploading": "done", "forcedUP": "done", "stalledUP": "done", "queuedUP": "done", "checkingUP": "done",
		"pausedUP": "done", "stoppedUP": "done",
		"unknown": "", "": "", "whatever": "",
	}
	for in, state := range want {
		if got := State(in); got != state {
			t.Errorf("State(%q) = %q, want %q", in, got, state)
		}
	}
}

// M14a1 AC7: the two requests, the items, ranking, eta, limit and stat.
func TestFetch(t *testing.T) {
	r := newRig(t)
	res := r.fetch(`{"connection":"c1"}`)
	got := items(t, res)

	var titles []string
	for _, it := range got {
		titles = append(titles, it.Title)
	}
	// Active by percent (slackware 90, ubuntu 42), errors, queued (gentoo 2,
	// debian 15 sort by percent: debian first), paused (fedora 77, mint 30),
	// then the state-less one. Finished torrents are hidden for "downloading".
	want := []string{"slackware-install.iso", "ubuntu-24.04-desktop-amd64.iso", "broken-download.iso",
		"debian-12-netinst.iso", "gentoo-stage3.tar.xz", "fedora-workstation.iso", "linux-mint.iso", "future-state.iso"}
	if !slices.Equal(titles, want) {
		t.Fatalf("titles %v\nwant   %v", titles, want)
	}
	byTitle := map[string]item{}
	for _, it := range got {
		byTitle[it.Title] = it
	}
	ub := byTitle["ubuntu-24.04-desktop-amd64.iso"]
	if ub.State != "active" || ub.Progress == nil || *ub.Progress != 42 || ub.Subtitle != "5.0 MiB/s" ||
		ub.ETA != "2026-12-07T10:20:30Z" {
		t.Errorf("ubuntu %+v", ub)
	}
	if sl := byTitle["slackware-install.iso"]; sl.Subtitle != "100 KiB/s" || sl.ETA != "2026-12-07T10:01:00Z" {
		t.Errorf("slackware %+v", sl)
	}
	if d := byTitle["debian-12-netinst.iso"]; d.State != "queued" || d.ETA != "" || d.Subtitle != "" {
		t.Errorf("a stalled torrent has no eta or speed: %+v", d)
	}
	for _, name := range []string{"fedora-workstation.iso", "linux-mint.iso"} { // pausedDL and stoppedDL
		if byTitle[name].State != "paused" {
			t.Errorf("%s state %q", name, byTitle[name].State)
		}
	}
	if byTitle["broken-download.iso"].State != "error" || byTitle["future-state.iso"].State != "" {
		t.Errorf("error / unknown states: %+v %+v", byTitle["broken-download.iso"], byTitle["future-state.iso"])
	}
	if _, hidden := byTitle["archlinux-2024.iso"]; hidden {
		t.Error("a finished torrent is shown for show=downloading")
	}
	if s := res.Value.Stat; s == nil || s.Value != "5.1" || s.Unit != "MiB/s" || s.Label != "" {
		t.Errorf("stat %+v", s)
	}
	// The value passes CheckValue unchanged.
	checked, err := integration.CheckValue("progress", true, *res.Value)
	if err != nil || string(checked.Data) != string(res.Value.Data) || *checked.Stat != *res.Value.Stat {
		t.Errorf("CheckValue changed the value: %v", err)
	}

	// One login, then the two GETs with the query of the spec.
	if r.f.logins != 1 || len(r.f.reqs) != 2 {
		t.Fatalf("logins %d, requests %d", r.f.logins, len(r.f.reqs))
	}
	q := r.f.reqs[0].URL.Query()
	if r.f.reqs[0].URL.Path != "/api/v2/torrents/info" || q.Get("filter") != "downloading" || q.Get("sort") != "dlspeed" ||
		q.Get("reverse") != "true" || q.Get("limit") != "50" {
		t.Errorf("torrents request %s", r.f.reqs[0].URL)
	}
	if r.f.reqs[1].URL.Path != "/api/v2/transfer/info" {
		t.Errorf("second request %s", r.f.reqs[1].URL)
	}
	for _, req := range r.f.reqs {
		if req.Method != http.MethodGet || req.Header.Get("Cookie") != "QBT_SID_8080=session-value-1234" {
			t.Errorf("%s %s cookie %q", req.Method, req.URL, req.Header.Get("Cookie"))
		}
	}
}

func TestFetchShowAllAndLimit(t *testing.T) {
	r := newRig(t)
	got := items(t, r.fetch(`{"connection":"c1","show":"all","limit":3}`))
	if len(got) != 3 || got[0].Title != "slackware-install.iso" {
		t.Fatalf("items %+v", got)
	}
	if f := r.f.reqs[0].URL.Query().Get("filter"); f != "all" {
		t.Fatalf("filter %q", f)
	}
	// "all" ranks finished torrents last, but keeps them.
	all := items(t, r.fetch(`{"connection":"c1","show":"all","limit":50}`))
	if len(all) != 9 || all[7].Title != "archlinux-2024.iso" && all[8].Title != "archlinux-2024.iso" {
		t.Fatalf("all items %+v", all)
	}
}

func TestFetchErrors(t *testing.T) {
	code := func(res integration.Result) string {
		if res.Error == nil {
			return ""
		}
		return res.Error.Code
	}
	t.Run("wrong password", func(t *testing.T) {
		r := newRig(t)
		r.f.wrongPW = true
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeUpstreamUnauthorized {
			t.Fatalf("code %q", c)
		}
		if len(r.f.reqs) != 0 {
			t.Fatal("requests after a refused login")
		}
	})
	t.Run("no password saved and the service asks for one", func(t *testing.T) {
		r := newRig(t)
		delete(r.src, "c1")
		res := r.fetch(`{"connection":"c1"}`)
		if code(res) != integration.CodeUpstreamUnauthorized || res.Error.Status != 403 || r.f.logins != 0 {
			t.Fatalf("result %+v, logins %d", res.Error, r.f.logins)
		}
	})
	for name, tt := range map[string]struct{ torrents, transfer string }{
		"torrents not JSON":       {"<html>", ""},
		"torrents an object":      {`{"a":1}`, ""},
		"torrents null":           {`null`, ""},
		"transfer not JSON":       {"", "oops"},
		"transfer without speed":  {"", `{"up_info_speed":1}`},
		"transfer speed a string": {"", `{"dl_info_speed":"fast"}`},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			if tt.torrents != "" {
				r.f.torrents = tt.torrents
			}
			if tt.transfer != "" {
				r.f.transfer = tt.transfer
			}
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
				t.Fatalf("code %q", c)
			}
		})
	}
	t.Run("server error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "x", 500) }))
		defer srv.Close()
		r := newRig(t)
		r.conn.Origin = origin(t, srv.URL)
		r.conn.Options = json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"admin"}`, srv.URL))
		r.conn.URL = srv.URL
		r.src["c1"] = integration.Secret{Integration: "qbittorrent", Origin: r.conn.Origin, Value: password, Rev: "r1"}
		res := r.fetch(`{"connection":"c1"}`)
		if code(res) != integration.CodeUpstreamStatus || res.Error.Status != 500 {
			t.Fatalf("result %+v", res.Error)
		}
	})
}

func origin(t *testing.T, raw string) string {
	t.Helper()
	conn, err := integration.ResolveConnection(New().Manifest().Connection, "x", json.RawMessage(fmt.Sprintf(`{"url":%q}`, raw)), false)
	if err != nil {
		t.Fatal(err)
	}
	return conn.Origin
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
	if len(r.f.reqs) != 1 || r.f.reqs[0].URL.Path != "/api/v2/app/version" {
		t.Fatalf("requests %v", r.f.reqs)
	}
	for _, bad := range []string{"", strings.Repeat("v", 65), "<html>\n</html>"} {
		r.f.version = bad
		if info := run(); info == nil || info.Code != integration.CodeInvalidResponse {
			t.Errorf("version %q: %+v", bad, info)
		}
	}
	r.f.version = "v5.0.2"
	secret.Value = "not-the-password"
	if info := run(); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong password: %+v", info)
	}
}
