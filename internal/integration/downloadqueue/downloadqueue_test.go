package downloadqueue

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/deluge"
	"github.com/juanfranem/navidock/internal/integration/nzbget"
	"github.com/juanfranem/navidock/internal/integration/qbittorrent"
	"github.com/juanfranem/navidock/internal/integration/sabnzbd"
	"github.com/juanfranem/navidock/internal/integration/transmission"
)

var now = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

const (
	qbPassword     = "qb-password-1"
	trPassword     = "tr-password-2"
	sabKey         = "0123456789abcdef0123456789abcdef"
	qbSession      = "qb-session-value"
	trToken        = "tr-session-token-ABCDEF"
	nzbPassword    = "nzb-password-3"
	delugePassword = "deluge-password-4"
)

// seen is one request a fake saw.
type seen struct {
	method, path, query, auth, cookie, token string
}

// server is a fake download client: it answers from fixtures once the request has
// been recorded, unless status or body override it.
type server struct {
	id string

	mu     sync.Mutex
	reqs   []seen
	logins int
	status int    // when not 0, every answer
	body   string // when set, replaces the fixture
	*httptest.Server
}

func fixture(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (s *server) set(status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.body = status, body
}

func (s *server) requests() []seen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seen(nil), s.reqs...)
}

func (s *server) loginCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins
}

func (s *server) answer(w http.ResponseWriter, fallback string) {
	s.mu.Lock()
	status, body := s.status, s.body
	s.mu.Unlock()
	if status != 0 {
		http.Error(w, "x", status)
		return
	}
	if body == "" {
		body = fallback
	}
	_, _ = w.Write([]byte(body))
}

func newQB(t *testing.T) *server {
	t.Helper()
	torrents, transfer := fixture(t, "../qbittorrent/testdata/torrents-info.json"), fixture(t, "../qbittorrent/testdata/transfer-info.json")
	s := &server{id: "qbittorrent"}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		c, _ := r.Cookie("SID")
		sr := seen{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), "", ""}
		if c != nil {
			sr.cookie = c.Value
		}
		s.mu.Lock()
		if r.URL.Path == "/api/v2/auth/login" {
			s.logins++
			ok := r.PostForm.Get("password") == qbPassword && r.PostForm.Get("username") == "admin"
			s.mu.Unlock()
			if !ok {
				_, _ = w.Write([]byte("Fails."))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "SID", Value: qbSession})
			_, _ = w.Write([]byte("Ok."))
			return
		}
		s.reqs = append(s.reqs, sr)
		s.mu.Unlock()
		if sr.cookie != qbSession {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/api/v2/torrents/info":
			s.answer(w, torrents)
		case "/api/v2/transfer/info":
			s.answer(w, transfer)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func newTR(t *testing.T) *server {
	t.Helper()
	torrents := fixture(t, "../transmission/testdata/torrent-get.json")
	s := &server{id: "transmission"}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sr := seen{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), "", r.Header.Get("X-Transmission-Session-Id")}
		s.mu.Lock()
		s.reqs = append(s.reqs, sr)
		s.mu.Unlock()
		if sr.auth != "Basic "+base64.StdEncoding.EncodeToString([]byte("ana:"+trPassword)) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if sr.token != trToken {
			w.Header().Set("X-Transmission-Session-Id", trToken)
			http.Error(w, "409: Conflict", http.StatusConflict)
			return
		}
		s.answer(w, torrents)
	}))
	t.Cleanup(s.Close)
	return s
}

func newSAB(t *testing.T) *server {
	t.Helper()
	queue := fixture(t, "../sabnzbd/testdata/queue.json")
	s := &server{id: "sabnzbd"}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Cookie("SID")
		sr := seen{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), "", ""}
		if c != nil {
			sr.cookie = c.Value
		}
		s.mu.Lock()
		s.reqs = append(s.reqs, sr)
		s.mu.Unlock()
		if r.URL.Query().Get("apikey") != sabKey {
			_, _ = w.Write([]byte(`{"status": false, "error": "API Key Incorrect"}`))
			return
		}
		s.answer(w, queue)
	}))
	t.Cleanup(s.Close)
	return s
}

type secretMap map[string]integration.Secret

func (s secretMap) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	qb, tr, sab *server
	fetcher     *integration.Fetcher
	secrets     secretMap
	reg         *integration.Registry
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{qb: newQB(t), tr: newTR(t), sab: newSAB(t)}
	reg, err := integration.NewRegistry(qbittorrent.New(), transmission.New(), sabnzbd.New(), nzbget.New(), deluge.New(), New())
	if err != nil {
		t.Fatal(err)
	}
	r.reg = reg
	r.secrets = secretMap{}
	for _, c := range []struct {
		s   *server
		pw  string
		rev string
	}{{r.qb, qbPassword, "r1"}, {r.tr, trPassword, "r1"}, {r.sab, sabKey, "r1"}} {
		r.secrets["c-"+c.s.id] = integration.Secret{Integration: c.s.id, Origin: origin(t, c.s.URL), Value: c.pw, Rev: c.rev}
	}
	r.fetcher = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.secrets, Now: func() time.Time { return now }})
	return r
}

func origin(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := integration.Origin(u)
	if !ok {
		t.Fatal(raw)
	}
	return o
}

func (r *rig) conn(t *testing.T, s *server) integration.Connection {
	t.Helper()
	opts := fmt.Sprintf(`{"url":%q}`, s.URL)
	switch s.id {
	case "qbittorrent":
		opts = fmt.Sprintf(`{"url":%q,"username":"admin"}`, s.URL)
	case "transmission", "nzbget":
		opts = fmt.Sprintf(`{"url":%q,"username":"ana"}`, s.URL)
	}
	m, _, _ := r.reg.Integration(s.id)
	c, err := integration.ResolveConnection(m.Connection, "c-"+s.id, json.RawMessage(opts), false)
	if err != nil {
		t.Fatal(err)
	}
	c.Integration, c.SecretRev = s.id, "r1"
	return c
}

// card is what the host builds for a downloads card with the clients in chosen.
func (r *rig) card(t *testing.T, options string, chosen ...*server) integration.Card {
	t.Helper()
	conns := map[string]integration.Connection{}
	for _, s := range chosen {
		conns[s.id] = r.conn(t, s)
	}
	return integration.Card{Type: "downloads.queue", Options: json.RawMessage(options), Connections: conns}
}

func (r *rig) fetch(t *testing.T, card integration.Card) integration.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	res, ok := r.fetcher.Refresh(r.reg, card).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return res
}

type row struct {
	Title, TitleKey, Subtitle, State string
	Progress                         *int64
}

func rows(t *testing.T, v *integration.Value) []row {
	t.Helper()
	if v == nil {
		t.Fatal("no value")
	}
	var d struct{ Items []row }
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

const allOptions = `{"qbittorrent":"c-qbittorrent","transmission":"c-transmission","sabnzbd":"c-sabnzbd"}`

func (r *rig) all(t *testing.T) integration.Card {
	return r.card(t, allOptions, r.qb, r.tr, r.sab)
}

// AC2
func TestManifest(t *testing.T) {
	m := New().Manifest()
	if err := integration.CheckManifest(m, integration.CheckOptions{RequireLocales: []string{"en", "es"}, Views: integration.Views()}); err != nil {
		t.Fatal(err)
	}
	if m.ID != "downloads" || m.Connection != nil || !m.Private || len(m.Cards) != 1 {
		t.Fatalf("manifest %+v", m)
	}
	c := m.Cards[0]
	if c.Type != "downloads.queue" || c.View != "progress" || !c.Stat || c.TTL != 30*time.Second || c.W != 2 || c.H != 2 {
		t.Fatalf("card %+v", c)
	}
	var keys []string
	for _, f := range c.Fields {
		keys = append(keys, f.Key)
		switch f.Key {
		case "qbittorrent", "transmission", "sabnzbd", "nzbget", "deluge":
			if f.Type != integration.FieldConnection || f.Integration != f.Key || f.Required {
				t.Errorf("field %+v", f)
			}
		case "show":
			if f.Type != integration.FieldSelect || string(f.Default) != `"downloading"` || len(f.Choices) != 2 {
				t.Errorf("show %+v", f)
			}
		case "limit":
			if *f.Min != 1 || *f.Max != 50 || string(f.Default) != "10" {
				t.Errorf("limit %+v", f)
			}
		}
	}
	if strings.Join(keys, ",") != "qbittorrent,transmission,sabnzbd,nzbget,deluge,show,limit" {
		t.Fatalf("fields %v", keys)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"queue", "clientHelp", "qbittorrent", "transmission", "sabnzbd", "nzbget", "deluge", "show", "showDownloading", "showAll", "limit",
			"qbittorrentDown", "qbittorrentAuth", "transmissionDown", "transmissionAuth", "sabnzbdDown", "sabnzbdAuth", "nzbgetDown", "nzbgetAuth", "delugeDown", "delugeAuth"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s text %q missing", loc, k)
			}
		}
	}
	if m.I18n["en"]["queue"] != "Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)" || m.I18n["es"]["queue"] != "Descargas (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)" {
		t.Errorf("names %q / %q", m.I18n["en"]["queue"], m.I18n["es"]["queue"])
	}
}

func TestOptionsNeedAtLeastOneClient(t *testing.T) {
	tests := []struct {
		opts string
		want []integration.Problem
	}{
		{`{}`, []integration.Problem{{Path: "options.qbittorrent", Code: "required"}, {Path: "options.transmission", Code: "required"}, {Path: "options.sabnzbd", Code: "required"}, {Path: "options.nzbget", Code: "required"}, {Path: "options.deluge", Code: "required"}}},
		{`{"limit":3,"qbittorrent":""}`, []integration.Problem{{Path: "options.qbittorrent", Code: "required"}, {Path: "options.transmission", Code: "required"}, {Path: "options.sabnzbd", Code: "required"}, {Path: "options.nzbget", Code: "required"}, {Path: "options.deluge", Code: "required"}}},
		{`{"sabnzbd":"c1"}`, nil},
		{`{"transmission":"c1","show":"all"}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.opts, func(t *testing.T) {
			spec := New().Manifest().Cards[0]
			got := integration.CheckCardOptions(spec, New(), json.RawMessage(tt.opts), "options")
			if fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Errorf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

// AC3
func TestMergesTheThreeClients(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(t, `{"qbittorrent":"c-qbittorrent","transmission":"c-transmission","sabnzbd":"c-sabnzbd","limit":5}`, r.qb, r.tr, r.sab))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	got := rows(t, res.Value)
	want := []struct{ title, sub string }{
		{"Zero.Eta.Release", "SABnzbd"},
		{"Another.Release.2160p", "SABnzbd"},
		{"slackware-install.iso", "qBittorrent · 100 KiB/s"},
		{"slackware-install.iso", "Transmission · 100 KiB/s"},
		{"Example.Show.S01E01.1080p", "SABnzbd"},
	}
	if len(got) != len(want) {
		t.Fatalf("%d rows: %+v", len(got), got)
	}
	for i, w := range want {
		if got[i].Title != w.title || got[i].Subtitle != w.sub || got[i].State != "active" || got[i].TitleKey != "" {
			t.Errorf("row %d = %+v, want %v", i, got[i], w)
		}
	}
	// The merged card has no actions (M17b): its rows carry no client id.
	if strings.Contains(string(res.Value.Data), `"id"`) {
		t.Errorf("merged rows carry an id: %s", res.Value.Data)
	}
	// 5 MiB/s + 100 KiB/s from each torrent client and 5 MiB/s from SABnzbd.
	if s := res.Value.Stat; s == nil || s.Value != "15.2" || s.Unit != "MiB/s" || s.Label != "↑ 7.5 KiB/s" {
		t.Fatalf("stat %+v", s)
	}
}

func TestEachServerSeesOnlyItsOwnCredential(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.all(t))
	for _, it := range rows(t, res.Value) {
		if it.State == "warning" {
			t.Fatalf("warning row %+v: a server got the wrong credential", it)
		}
	}
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("ana:"+trPassword))
	if n := len(r.qb.requests()); n != 2 {
		t.Errorf("qBittorrent got %d requests", n)
	}
	for _, q := range r.qb.requests() {
		if q.cookie != qbSession || q.auth != "" || strings.Contains(q.query, "apikey") {
			t.Errorf("qBittorrent request %+v", q)
		}
	}
	for _, q := range r.tr.requests() {
		if q.auth != basic || q.cookie != "" || strings.Contains(q.query, "apikey") {
			t.Errorf("Transmission request %+v", q)
		}
	}
	if len(r.tr.requests()) != 2 || r.tr.requests()[0].token != "" || r.tr.requests()[1].token != trToken {
		t.Errorf("Transmission requests %+v", r.tr.requests())
	}
	sab := r.sab.requests()
	if len(sab) != 1 {
		t.Fatalf("SABnzbd got %d requests", len(sab))
	}
	if q := sab[0]; q.auth != "" || q.cookie != "" || !strings.Contains(q.query, "apikey="+sabKey) || !strings.Contains(q.query, "limit=50") {
		t.Errorf("SABnzbd request %+v", q)
	}
}

func TestNothingGoesToAClientThatIsNotChosen(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(t, `{"sabnzbd":"c-sabnzbd"}`, r.sab))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	if len(r.qb.requests())+len(r.tr.requests())+r.qb.loginCount() != 0 {
		t.Fatal("a request went to a client that was not chosen")
	}
	// SABnzbd alone reports no upload.
	if s := res.Value.Stat; s == nil || s.Value != "5.0" || s.Unit != "MiB/s" || s.Label != "" {
		t.Fatalf("stat %+v", s)
	}
	for _, it := range rows(t, res.Value) {
		if it.Subtitle != "SABnzbd" {
			t.Errorf("row %+v", it)
		}
	}
}

// M19b AC5: NZBGet is the fourth client of the card.
func TestNZBGetJoinsTheCard(t *testing.T) {
	r := newRig(t)
	statusBody, groupsBody := fixture(t, "../nzbget/testdata/status.json"), fixture(t, "../nzbget/testdata/listgroups.json")
	nzb := &server{id: "nzbget"}
	nzb.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		nzb.mu.Lock()
		nzb.reqs = append(nzb.reqs, seen{req.Method, req.URL.Path, req.URL.RawQuery, req.Header.Get("Authorization"), "", ""})
		nzb.mu.Unlock()
		if req.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("ana:"+nzbPassword)) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if strings.Contains(string(body), `"listgroups"`) {
			nzb.answer(w, groupsBody)
			return
		}
		nzb.answer(w, statusBody)
	}))
	t.Cleanup(nzb.Close)
	r.secrets["c-nzbget"] = integration.Secret{Integration: "nzbget", Origin: origin(t, nzb.URL), Value: nzbPassword, Rev: "r1"}

	res := r.fetch(t, r.card(t, `{"nzbget":"c-nzbget","sabnzbd":"c-sabnzbd","limit":50}`, nzb, r.sab))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	var fromNZB, fromSAB int
	for _, it := range rows(t, res.Value) {
		switch {
		case strings.HasPrefix(it.Subtitle, "NZBGet"):
			fromNZB++
		case strings.HasPrefix(it.Subtitle, "SABnzbd"):
			fromSAB++
		}
	}
	if fromNZB != 6 || fromSAB == 0 {
		t.Errorf("rows from NZBGet %d, SABnzbd %d", fromNZB, fromSAB)
	}
	for _, q := range nzb.requests() {
		if q.method != http.MethodPost || q.path != "/jsonrpc" {
			t.Errorf("NZBGet request %+v", q)
		}
	}
	// 5 MiB/s from each, and no upload from either.
	if s := res.Value.Stat; s == nil || s.Value != "10.0" || s.Unit != "MiB/s" || s.Label != "" {
		t.Errorf("stat %+v", s)
	}

	// A refused password is a translated warning row, not an error.
	r.secrets["c-nzbget"] = integration.Secret{Integration: "nzbget", Origin: origin(t, nzb.URL), Value: "wrong", Rev: "r1"}
	res = r.fetch(t, r.card(t, `{"nzbget":"c-nzbget","sabnzbd":"c-sabnzbd","limit":50}`, nzb, r.sab))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	if got := rows(t, res.Value); got[0].TitleKey != "nzbgetAuth" || got[0].State != "warning" {
		t.Errorf("first row %+v", got[0])
	}
}

// M19b2 AC13: Deluge is the fifth client of the card.
func TestDelugeJoinsTheCard(t *testing.T) {
	r := newRig(t)
	update := fixture(t, "../deluge/testdata/update_ui.json")
	var mu sync.Mutex
	var logins int
	var methods []string
	del := &server{id: "deluge"}
	del.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		mu.Lock()
		defer mu.Unlock()
		var call struct{ Method string }
		_ = json.Unmarshal(body, &call)
		methods = append(methods, call.Method)
		if call.Method == "auth.login" {
			if !strings.Contains(string(body), `["`+delugePassword+`"]`) {
				_, _ = io.WriteString(w, `{"id":1,"result":false,"error":null}`)
				return
			}
			logins++
			http.SetCookie(w, &http.Cookie{Name: "_session_id", Value: "sid", Path: "/"})
			_, _ = io.WriteString(w, `{"id":1,"result":true,"error":null}`)
			return
		}
		if req.Header.Get("Cookie") != "_session_id=sid" {
			_, _ = io.WriteString(w, `{"id":1,"result":null,"error":{"message":"Not authenticated","code":1}}`)
			return
		}
		_, _ = io.WriteString(w, update)
	}))
	t.Cleanup(del.Close)
	r.secrets["c-deluge"] = integration.Secret{Integration: "deluge", Origin: origin(t, del.URL), Value: delugePassword, Rev: "r1"}

	res := r.fetch(t, r.card(t, `{"deluge":"c-deluge","sabnzbd":"c-sabnzbd","limit":50}`, del, r.sab))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	var fromDel, fromSAB int
	for _, it := range rows(t, res.Value) {
		switch {
		case strings.HasPrefix(it.Subtitle, "Deluge"):
			fromDel++
		case strings.HasPrefix(it.Subtitle, "SABnzbd"):
			fromSAB++
		}
	}
	if fromDel != 6 || fromSAB == 0 {
		t.Errorf("rows from Deluge %d, SABnzbd %d", fromDel, fromSAB)
	}
	mu.Lock()
	if logins != 1 || len(methods) != 2 || methods[1] != "web.update_ui" {
		t.Errorf("logins %d, methods %v", logins, methods)
	}
	mu.Unlock()
	// Deluge reports an upload (0.5 MiB/s): the stat carries it.
	if s := res.Value.Stat; s == nil || s.Unit != "MiB/s" || !strings.HasPrefix(s.Label, "↑ 512") {
		t.Errorf("stat %+v", s)
	}

	// A refused password is a translated warning row, not an error.
	r.secrets["c-deluge"] = integration.Secret{Integration: "deluge", Origin: origin(t, del.URL), Value: "wrong", Rev: "r2"}
	card := r.card(t, `{"deluge":"c-deluge","sabnzbd":"c-sabnzbd","limit":50}`, del, r.sab)
	c := card.Connections["deluge"]
	c.SecretRev = "r2"
	card.Connections["deluge"] = c
	res = r.fetch(t, card)
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	if got := rows(t, res.Value); got[0].TitleKey != "delugeAuth" || got[0].State != "warning" {
		t.Errorf("first row %+v", got[0])
	}
}

func TestShowIsPassedToTheTorrentClients(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(t, `{"qbittorrent":"c-qbittorrent","show":"all","limit":50}`, r.qb))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	if q := r.qb.requests()[0].query; !strings.Contains(q, "filter=all") {
		t.Errorf("query %q", q)
	}
	found := false
	for _, it := range rows(t, res.Value) {
		found = found || it.Title == "archlinux-2024.iso" && it.State == "done"
	}
	if !found {
		t.Error("a finished torrent is missing from show=all")
	}
}

// AC4
func TestOneClientDown(t *testing.T) {
	tests := []struct {
		name    string
		breakIt func(r *rig)
		key     string
	}{
		{"401", func(r *rig) { r.tr.set(http.StatusUnauthorized, "") }, "transmissionAuth"},
		{"403", func(r *rig) { r.tr.set(http.StatusForbidden, "") }, "transmissionAuth"},
		{"500", func(r *rig) { r.tr.set(http.StatusInternalServerError, "") }, "transmissionDown"},
		{"broken JSON", func(r *rig) { r.tr.set(0, "{not json") }, "transmissionDown"},
		{"no secret at all", func(r *rig) { delete(r.secrets, "c-transmission") }, "transmissionAuth"},
		{"no usable secret", func(r *rig) {
			s := r.secrets["c-transmission"]
			s.Origin = "http://moved.example"
			r.secrets["c-transmission"] = s
		}, "transmissionAuth"},
		{"SABnzbd key refused", func(r *rig) {
			r.secrets["c-sabnzbd"] = integration.Secret{Integration: "sabnzbd", Origin: r.secrets["c-sabnzbd"].Origin, Value: "wrong", Rev: "r1"}
		}, "sabnzbdAuth"},
		{"qBittorrent refuses the sign-in", func(r *rig) {
			r.secrets["c-qbittorrent"] = integration.Secret{Integration: "qbittorrent", Origin: r.secrets["c-qbittorrent"].Origin, Value: "wrong", Rev: "r1"}
		}, "qbittorrentAuth"},
		{"qBittorrent 500", func(r *rig) { r.qb.set(http.StatusInternalServerError, "") }, "qbittorrentDown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.breakIt(r)
			res := r.fetch(t, r.all(t))
			if res.Error != nil {
				t.Fatalf("error %+v", res.Error)
			}
			got := rows(t, res.Value)
			warn := got[0]
			if warn.TitleKey != tt.key || warn.State != "warning" || warn.Progress != nil || warn.Subtitle != "" || warn.Title == "" {
				t.Fatalf("first row %+v", warn)
			}
			for _, it := range got[1:] {
				if it.State == "warning" && it.TitleKey != "" {
					t.Errorf("a second warning row %+v", it)
				}
			}
			if len(got) < 2 {
				t.Fatalf("the other clients are missing: %+v", got)
			}
			if tt.name == "no usable secret" && len(r.tr.requests()) != 0 {
				t.Fatalf("%d requests sent to a client without a usable secret", len(r.tr.requests()))
			}
		})
	}
}

func TestADownClientsSpeedIsLeftOut(t *testing.T) {
	r := newRig(t)
	r.tr.set(http.StatusInternalServerError, "")
	res := r.fetch(t, r.all(t))
	// qBittorrent 5.1 MiB/s (5345280) plus SABnzbd 5 MiB/s; upload from qBittorrent alone.
	if s := res.Value.Stat; s == nil || s.Value != "10.1" || s.Unit != "MiB/s" || s.Label != "↑ 1.0 KiB/s" {
		t.Fatalf("stat %+v", s)
	}
}

func TestWarningRowsDoNotCountAgainstTheLimit(t *testing.T) {
	r := newRig(t)
	r.tr.set(http.StatusInternalServerError, "")
	r.sab.set(http.StatusUnauthorized, "")
	res := r.fetch(t, r.card(t, `{"qbittorrent":"c-qbittorrent","transmission":"c-transmission","sabnzbd":"c-sabnzbd","limit":2}`, r.qb, r.tr, r.sab))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	got := rows(t, res.Value)
	// Two warnings in field order (transmission, sabnzbd), then two torrents.
	if len(got) != 4 || got[0].TitleKey != "transmissionDown" || got[1].TitleKey != "sabnzbdAuth" ||
		got[2].State != "active" || got[3].State != "active" || got[2].TitleKey != "" {
		t.Fatalf("rows %+v", got)
	}
}

func TestEveryChosenClientFailing(t *testing.T) {
	r := newRig(t)
	r.tr.set(http.StatusInternalServerError, "")
	r.sab.set(http.StatusUnauthorized, "")
	res := r.fetch(t, r.card(t, `{"transmission":"c-transmission","sabnzbd":"c-sabnzbd"}`, r.tr, r.sab))
	// The first client's error in field order: Transmission's 500.
	if res.Error == nil || res.Error.Code != integration.CodeUpstreamStatus || res.Error.Status != 500 || res.Value != nil {
		t.Fatalf("result %+v", res)
	}
}

func TestTheFailedClientsTextIsNeverTheUpstreams(t *testing.T) {
	r := newRig(t)
	r.sab.set(0, `{"status": false, "error": "secret internal path /srv/x"}`)
	res := r.fetch(t, r.all(t))
	raw, _ := json.Marshal(res.Value)
	if strings.Contains(string(raw), "secret internal") || strings.Contains(string(raw), "/srv/x") {
		t.Fatalf("value %s", raw)
	}
	if rows(t, res.Value)[0].TitleKey != "sabnzbdDown" {
		t.Fatalf("rows %+v", rows(t, res.Value))
	}
}

func TestTimeoutIsAWarningRow(t *testing.T) {
	r := newRig(t)
	block := make(chan struct{})
	hung := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) { <-block }))
	t.Cleanup(hung.Close)
	t.Cleanup(func() { close(block) })
	card := r.card(t, `{"qbittorrent":"c-qbittorrent","sabnzbd":"c-sabnzbd"}`, r.qb, r.sab)
	conn := card.Connections["qbittorrent"]
	conn.Options = json.RawMessage(`{"url":"` + hung.URL + `"}`)
	card.Connections["qbittorrent"] = conn
	env := integration.Env{Now: func() time.Time { return now }, ClientFor: func(key string) (*http.Client, error) {
		if key == "qbittorrent" {
			return &http.Client{Timeout: 50 * time.Millisecond}, nil
		}
		return &http.Client{Transport: keyed{}}, nil
	}}
	v, err := New().Fetch(t.Context(), card, env)
	if err != nil {
		t.Fatal(err)
	}
	got := rows(t, &v)
	if len(got) < 2 || got[0].TitleKey != "qbittorrentDown" || got[0].State != "warning" || got[1].Subtitle != "SABnzbd" {
		t.Fatalf("rows %+v", got)
	}
}

// keyed adds SABnzbd's key to every request, as the host does for its connection.
type keyed struct{}

func (keyed) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	q := r.URL.Query()
	q.Set("apikey", sabKey)
	r.URL.RawQuery = q.Encode()
	return http.DefaultTransport.RoundTrip(r)
}

func TestBadOptionsAreNotConfigured(t *testing.T) {
	r := newRig(t)
	tests := []struct {
		name string
		card integration.Card
		env  integration.Env
	}{
		{"no connection from the host", r.card(t, `{"sabnzbd":"c-sabnzbd"}`), integration.Env{ClientFor: func(string) (*http.Client, error) { return http.DefaultClient, nil }}},
		{"no client chosen", r.card(t, `{}`), integration.Env{ClientFor: func(string) (*http.Client, error) { return http.DefaultClient, nil }}},
		{"limit out of range", r.card(t, `{"sabnzbd":"c-sabnzbd","limit":99}`, r.sab), integration.Env{ClientFor: func(string) (*http.Client, error) { return http.DefaultClient, nil }}},
		{"unknown show", r.card(t, `{"sabnzbd":"c-sabnzbd","show":"x"}`, r.sab), integration.Env{ClientFor: func(string) (*http.Client, error) { return http.DefaultClient, nil }}},
		{"no per-connection clients", r.card(t, `{"sabnzbd":"c-sabnzbd"}`, r.sab), integration.Env{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New().Fetch(t.Context(), tt.card, tt.env)
			var e *integration.Error
			if !errors.As(err, &e) || e.Code != integration.CodeNotConfigured {
				t.Fatalf("error %v", err)
			}
		})
	}
}

// AC7
func TestTheCacheKeyFollowsTheConnectionsOptionsAndSecret(t *testing.T) {
	r := newRig(t)
	base := r.all(t)
	key := func(c integration.Card) string { return integration.Key(c, "1.0.0") }
	if key(base) != key(r.all(t)) {
		t.Fatal("identical cards have different keys")
	}
	changed := map[string]func(c *integration.Card){
		"options": func(c *integration.Card) { c.Options = json.RawMessage(`{"qbittorrent":"c-qbittorrent","limit":3}`) },
		"connection": func(c *integration.Card) {
			x := c.Connections["sabnzbd"]
			x.ID = "other"
			c.Connections["sabnzbd"] = x
		},
		"secret revision": func(c *integration.Card) {
			x := c.Connections["transmission"]
			x.SecretRev = "r2"
			c.Connections["transmission"] = x
		},
	}
	for name, f := range changed {
		c := r.all(t)
		f(&c)
		if key(c) == key(base) {
			t.Errorf("%s does not change the key", name)
		}
	}
}

func TestOneSignInIsSharedWithTheSingleCard(t *testing.T) {
	r := newRig(t)
	conn := r.conn(t, r.qb)
	merged := r.card(t, `{"qbittorrent":"c-qbittorrent"}`, r.qb)
	single := integration.Card{Type: "qbittorrent.torrents", Options: json.RawMessage(`{"connection":"c-qbittorrent"}`), Connection: &conn}
	if res := r.fetch(t, merged); res.Error != nil {
		t.Fatalf("merged %+v", res.Error)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if res, ok := r.fetcher.Refresh(r.reg, single).Wait(ctx); !ok || res.Error != nil {
		t.Fatalf("single %+v", res)
	}
	if n := r.qb.loginCount(); n != 1 {
		t.Fatalf("%d sign-ins, want 1", n)
	}
}

func TestARefusedPasswordCountsOnceForTwoCards(t *testing.T) {
	r := newRig(t)
	r.secrets["c-qbittorrent"] = integration.Secret{Integration: "qbittorrent", Origin: r.secrets["c-qbittorrent"].Origin, Value: "wrong", Rev: "r1"}
	conn := r.conn(t, r.qb)
	merged := r.card(t, `{"qbittorrent":"c-qbittorrent"}`, r.qb)
	single := integration.Card{Type: "qbittorrent.torrents", Options: json.RawMessage(`{"connection":"c-qbittorrent"}`), Connection: &conn}
	r.fetch(t, merged)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if res, ok := r.fetcher.Refresh(r.reg, single).Wait(ctx); !ok || res.Error == nil {
		t.Fatalf("single %+v", res)
	}
	if n := r.qb.loginCount(); n != 1 {
		t.Fatalf("%d sign-in attempts with a refused password, want 1", n)
	}
}
