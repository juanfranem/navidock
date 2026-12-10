package deluge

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
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

const password = "correct-horse-battery"

// rec is one request the fake saw.
type rec struct {
	method, path, cookie, rpcMethod, body string
}

// fake is a Deluge Web UI serving the fixture behind its session cookie. Like
// the real one it answers 200 to everything: a wrong password is result:false
// and a missing session is error code 1.
type fake struct {
	mu     sync.Mutex
	prefix string
	reqs   []rec
	update string // raw JSON answer of web.update_ui
	sid    string
	logins int
	// httpStatus makes every data answer this status.
	httpStatus int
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
	var call struct {
		Method string
		Params []any
	}
	_ = json.Unmarshal(body, &call)
	f.reqs = append(f.reqs, rec{r.Method, r.URL.Path, r.Header.Get("Cookie"), call.Method, string(body)})
	if r.URL.Path != f.prefix+"/json" {
		http.NotFound(w, r)
		return
	}
	if call.Method == "auth.login" {
		if len(call.Params) == 1 && call.Params[0] == password {
			f.logins++
			f.sid = fmt.Sprintf("sid%d", f.logins)
			http.SetCookie(w, &http.Cookie{Name: "_session_id", Value: f.sid, Path: "/"})
			_, _ = io.WriteString(w, `{"id":1,"result":true,"error":null}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":1,"result":false,"error":null}`)
		return
	}
	if f.sid == "" || r.Header.Get("Cookie") != "_session_id="+f.sid {
		_, _ = io.WriteString(w, `{"id":1,"result":null,"error":{"message":"Not authenticated","code":1}}`)
		return
	}
	if f.httpStatus != 0 {
		http.Error(w, "x", f.httpStatus)
		return
	}
	if call.Method == "web.update_ui" {
		_, _ = io.WriteString(w, f.update)
		return
	}
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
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

func newRigAt(t *testing.T, prefix string) *rig {
	t.Helper()
	f := &fake{prefix: prefix, update: read(t, "update_ui.json")}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("deluge")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q}`, srv.URL+prefix)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, reg: reg, conn: conn, now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	r.src = secrets{"c1": {Integration: "deluge", Origin: conn.Origin, Value: password, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src, Now: func() time.Time { return r.now },
	})
	return r
}

func (r *rig) fetch(options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: "deluge.torrents", Options: json.RawMessage(options), Connection: &conn}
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

// AC9
func TestManifest(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, impl, _ := reg.Integration("deluge")
	if !m.Private || m.Category != integration.CategoryDownloads {
		t.Error("deluge must be a private downloads integration")
	}
	s := m.Connection.Secret
	if !m.Connection.Testable || s.In != integration.SecretInSession || s.UserField != "" || !m.Connection.InsecureTLS {
		t.Errorf("connection %+v", m.Connection)
	}
	if l := s.Session.Login; !l.Array || l.Nest != "params" || l.Path != "/json" || l.Success == nil || s.Session.ExpiredBody == nil {
		t.Errorf("session %+v", s.Session)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	spec, _, ok := reg.Lookup("deluge.torrents")
	if !ok || spec.View != "progress" || !spec.Stat || spec.TTL != 30*time.Second || spec.W != 2 || spec.H != 2 {
		t.Errorf("card spec %+v", spec)
	}
	for opts, valid := range map[string]bool{
		`{"connection":"c1","limit":51}`:       false,
		`{"connection":"c1","limit":50}`:       true,
		`{"connection":"c1","show":"all"}`:     true,
		`{"connection":"c1","show":"nothing"}`: false,
		`{"connection":"c1"}`:                  true,
	} {
		if got := len(integration.ValidateOptions(spec.Fields, json.RawMessage(opts), "options")) == 0; got != valid {
			t.Errorf("%s: valid %v, want %v", opts, got, valid)
		}
	}
	if len(m.I18n["en"]) < 10 || len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("texts: en %d, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
	for k := range m.I18n["en"] {
		if _, ok := m.I18n["es"][k]; !ok {
			t.Errorf("es misses %q", k)
		}
	}
}

func TestStates(t *testing.T) {
	for in, want := range map[string]string{
		"Downloading": "active", "Allocating": "active", "Checking": "active", "Moving": "active",
		"Queued": "queued", "Paused": "paused", "Error": "error", "Seeding": "done", "Teleporting": "",
	} {
		if got := State(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

// AC10
func TestFetch(t *testing.T) {
	r := newRig(t)
	res := r.fetch(`{"connection":"c1"}`)
	got := items(t, res)
	var titles []string
	by := map[string]item{}
	for _, it := range got {
		titles = append(titles, it.Title)
		by[it.Title] = it
	}
	want := []string{"Another.Distro", "Example.Linux.ISO", "Broken.Torrent", "Waiting.Torrent", "Paused.Torrent", "Future.State.Torrent"}
	if !slices.Equal(titles, want) {
		t.Fatalf("titles %v\nwant   %v", titles, want)
	}
	ex := by["Example.Linux.ISO"]
	if ex.State != "active" || ex.Progress == nil || *ex.Progress != 42 || ex.ETA != "2026-12-07T10:02:00Z" || ex.Subtitle != "2.0 MiB/s" {
		t.Errorf("example %+v", ex)
	}
	if a := by["Another.Distro"]; a.ETA != "" || *a.Progress != 80 {
		t.Errorf("another (eta 0) %+v", a)
	}
	if f := by["Future.State.Torrent"]; f.State != "" {
		t.Errorf("future %+v", f)
	}
	if _, shown := by["Seeding.Torrent"]; shown {
		t.Error("a seeding torrent is shown under the default filter")
	}
	if s := res.Value.Stat; s == nil || s.Value != "3.0" || s.Unit != "MiB/s" || s.Label != "" {
		t.Errorf("stat %+v", s)
	}
	checked, err := integration.CheckValue("progress", true, *res.Value)
	if err != nil || string(checked.Data) != string(res.Value.Data) || *checked.Stat != *res.Value.Stat {
		t.Errorf("CheckValue changed the value: %v", err)
	}
	if lim := items(t, r.fetch(`{"connection":"c1","limit":2}`)); len(lim) != 2 {
		t.Errorf("limit: %d items", len(lim))
	}
	if all := items(t, r.fetch(`{"connection":"c1","show":"all"}`)); len(all) != 7 {
		t.Errorf("show all: %d items", len(all))
	}
}

func TestETACap(t *testing.T) {
	r := newRig(t)
	r.f.update = `{"id":1,"error":null,"result":{"connected":true,"stats":{"download_rate":1},"torrents":{"a":{"name":"x","progress":1,"state":"Downloading","eta":99999999999,"download_payload_rate":1}}}}`
	if it := items(t, r.fetch(`{"connection":"c1"}`)); len(it) != 1 || it[0].ETA != "" {
		t.Errorf("items %+v", it)
	}
}

// AC11
func TestRequests(t *testing.T) {
	for _, prefix := range []string{"", "/deluge"} {
		r := newRigAt(t, prefix)
		items(t, r.fetch(`{"connection":"c1"}`))
		items(t, r.fetch(`{"connection":"c1","limit":3}`))
		var methods []string
		for _, q := range r.f.reqs {
			if q.method != http.MethodPost || q.path != prefix+"/json" {
				t.Errorf("request %+v", q)
			}
			methods = append(methods, q.rpcMethod)
		}
		if !slices.Equal(methods, []string{"auth.login", "web.update_ui", "web.update_ui"}) {
			t.Errorf("methods %v", methods)
		}
		if r.f.reqs[0].body != `{"id":"1","method":"auth.login","params":["`+password+`"]}` {
			t.Errorf("login body %s", r.f.reqs[0].body)
		}
		if b, _ := json.Marshal(r.fetch(`{"connection":"c1"}`)); strings.Contains(string(b), password) {
			t.Error("the password reached the value")
		}
	}
	t.Run("wrong password is refused once", func(t *testing.T) {
		r := newRig(t)
		r.src["c1"] = integration.Secret{Integration: "deluge", Origin: r.conn.Origin, Value: "not-the-password", Rev: "r1"}
		for range 4 {
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeUpstreamUnauthorized {
				t.Fatalf("code %q", c)
			}
		}
		if len(r.f.reqs) != 1 {
			t.Fatalf("%d requests after the refusal, want 1 (the login)", len(r.f.reqs))
		}
	})
	t.Run("no secret sends nothing", func(t *testing.T) {
		r := newRig(t)
		delete(r.src, "c1")
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeMissingSecret || len(r.f.reqs) != 0 {
			t.Fatalf("code %q, %d requests", c, len(r.f.reqs))
		}
	})
	t.Run("expired session signs in again once", func(t *testing.T) {
		r := newRig(t)
		items(t, r.fetch(`{"connection":"c1"}`))
		r.f.mu.Lock()
		r.f.sid = ""
		r.f.mu.Unlock()
		r.now = r.now.Add(5 * time.Minute)
		items(t, r.fetch(`{"connection":"c1","limit":4}`))
		if r.f.logins != 2 {
			t.Fatalf("%d logins, want 2", r.f.logins)
		}
	})
	t.Run("test connection", func(t *testing.T) {
		r := newRig(t)
		secret := r.src["c1"]
		secret.Rev = ""
		spec := New().Manifest().Connection.Secret
		run := func() *integration.ErrorInfo { return r.fr.TestConnection(t.Context(), New(), r.conn, spec, &secret) }
		if info := run(); info != nil {
			t.Fatalf("test: %+v", info)
		}
		if n := len(r.f.reqs); n != 2 || r.f.reqs[1].rpcMethod != "web.update_ui" {
			t.Fatalf("requests %+v", r.f.reqs)
		}
		secret.Value = "not-the-password"
		if info := run(); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
			t.Fatalf("wrong password: %+v", info)
		}
	})
}

// AC12
func TestFetchErrors(t *testing.T) {
	for name, body := range map[string]string{
		"rpc error":         `{"id":1,"result":null,"error":{"message":"boom","code":3}}`,
		"no result":         `{"id":1}`,
		"not JSON":          `<html>`,
		"result a string":   `{"id":1,"result":"x","error":null}`,
		"result null":       `{"id":1,"result":null,"error":null}`,
		"an array":          `[]`,
		"empty body":        ``,
		"not connected":     `{"id":1,"result":{"connected":false,"torrents":null,"stats":null},"error":null}`,
		"torrents missing":  `{"id":1,"result":{"connected":true,"stats":{"download_rate":1}},"error":null}`,
		"no download rate":  `{"id":1,"result":{"connected":true,"stats":{},"torrents":{}},"error":null}`,
		"rate not a number": `{"id":1,"result":{"connected":true,"stats":{"download_rate":"x"},"torrents":{}},"error":null}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.f.update = body
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
				t.Fatalf("code %q", c)
			}
		})
	}
	t.Run("body over the cap", func(t *testing.T) {
		r := newRig(t)
		r.f.update = `{"id":1,"error":null,"result":{"connected":true,"stats":{"download_rate":1},"torrents":{"a":{"name":"` + strings.Repeat("x", downloads.MaxBodyBytes) + `"}}}}`
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
			t.Fatalf("code %q", c)
		}
	})
	for status, want := range map[int]string{
		429: integration.CodeUpstreamRateLimited, 500: integration.CodeUpstreamStatus, 404: integration.CodeUpstreamStatus,
	} {
		t.Run(fmt.Sprintf("status %d", status), func(t *testing.T) {
			r := newRig(t)
			r.f.httpStatus = status
			if c := code(r.fetch(`{"connection":"c1"}`)); c != want {
				t.Fatalf("code %q, want %q", c, want)
			}
		})
	}
}
