package nzbget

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
	"github.com/juanfranem/navidock/internal/integration/downloads"
)

const password = "correct-horse-battery"

// rec is one request the fake saw.
type rec struct {
	method, path, auth, rpcMethod, body string
}

// fake is an NZBGet server serving the fixtures behind HTTP Basic.
type fake struct {
	mu       sync.Mutex
	prefix   string
	needAuth bool
	reqs     []rec
	status   string // raw JSON answers
	groups   string
	// httpStatus makes every answer this status.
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
	var call struct{ Method string }
	_ = json.Unmarshal(body, &call)
	f.reqs = append(f.reqs, rec{r.Method, r.URL.Path, r.Header.Get("Authorization"), call.Method, string(body)})
	if r.URL.Path != f.prefix+"/jsonrpc" {
		http.NotFound(w, r)
		return
	}
	if f.needAuth && r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("ana:"+password)) {
		w.Header().Set("WWW-Authenticate", `Basic realm="NZBGet"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if f.httpStatus != 0 {
		http.Error(w, "x", f.httpStatus)
		return
	}
	switch call.Method {
	case "status":
		_, _ = w.Write([]byte(f.status))
	case "listgroups":
		_, _ = w.Write([]byte(f.groups))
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

func newRigAt(t *testing.T, prefix string) *rig {
	t.Helper()
	f := &fake{needAuth: true, prefix: prefix, status: read(t, "status.json"), groups: read(t, "listgroups.json")}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("nzbget")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"ana"}`, srv.URL+prefix)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, reg: reg, conn: conn, now: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	r.src = secrets{"c1": {Integration: "nzbget", Origin: conn.Origin, Value: password, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src, Now: func() time.Time { return r.now },
	})
	return r
}

func (r *rig) fetch(options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: "nzbget.queue", Options: json.RawMessage(options), Connection: &conn}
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

// AC1
func TestManifest(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, impl, _ := reg.Integration("nzbget")
	if !m.Private || m.Category != integration.CategoryDownloads {
		t.Error("nzbget must be a private downloads integration")
	}
	if s := m.Connection.Secret; !m.Connection.Testable || s.In != integration.SecretInBasic || s.UserField != "username" || !s.Optional || !m.Connection.InsecureTLS {
		t.Errorf("connection %+v", m.Connection)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	spec, _, ok := reg.Lookup("nzbget.queue")
	if !ok || spec.View != "progress" || !spec.Stat || spec.TTL != 30*time.Second || spec.W != 2 || spec.H != 2 {
		t.Errorf("card spec %+v", spec)
	}
	for opts, valid := range map[string]bool{
		`{"connection":"c1","limit":51}`: false,
		`{"connection":"c1","limit":0}`:  false,
		`{"connection":"c1","limit":50}`: true,
		`{"connection":"c1"}`:            true,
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
	tests := []struct {
		status string
		paused bool
		want   string
	}{
		{"DOWNLOADING", false, "active"}, {"FETCHING", false, "active"}, {"UNPACKING", false, "active"},
		{"REPAIRING", false, "active"}, {"VERIFYING_SOURCES", false, "active"}, {"MOVING", false, "active"},
		{"QUEUED", false, "queued"}, {"PP_QUEUED", false, "queued"},
		{"PAUSED", false, "paused"}, {"DOWNLOADING", true, "paused"}, {"QUEUED", true, "paused"},
		{"UNPACKING", true, "active"},
		{"PP_FINISHED", false, "done"}, {"PP_FINISHED", true, "done"},
		{"SOMETHING_NEW", false, ""},
	}
	for _, tt := range tests {
		if got := stateOf(tt.paused, tt.status); got != tt.want {
			t.Errorf("%s paused=%v: %q, want %q", tt.status, tt.paused, got, tt.want)
		}
	}
}

// AC2
func TestFetch(t *testing.T) {
	r := newRig(t)
	res := r.fetch(`{"connection":"c1"}`)
	got := items(t, res)
	var titles []string
	for _, it := range got {
		titles = append(titles, it.Title)
	}
	want := []string{"Another.Release.2160p", "Example.Show.S01E01.1080p", "Post.Queue.Release", "Waiting.Release", "Paused.Release", "Future.State.Release"}
	if !slices.Equal(titles, want) {
		t.Fatalf("titles %v\nwant   %v", titles, want)
	}
	by := map[string]item{}
	for _, it := range got {
		by[it.Title] = it
	}
	ex := by["Example.Show.S01E01.1080p"]
	if ex.State != "active" || ex.Progress == nil || *ex.Progress != 42 || ex.ETA != "2026-12-07T10:01:56Z" {
		t.Errorf("example %+v", ex)
	}
	// Nothing left to download (post-processing): no eta.
	if a := by["Another.Release.2160p"]; a.State != "active" || a.ETA != "" || *a.Progress != 100 {
		t.Errorf("another %+v", a)
	}
	if q := by["Waiting.Release"]; q.State != "queued" || q.ETA != "" || *q.Progress != 0 {
		t.Errorf("queued %+v", q)
	}
	if p := by["Paused.Release"]; p.State != "paused" || *p.Progress != 25 {
		t.Errorf("paused %+v", p)
	}
	if f := by["Future.State.Release"]; f.State != "" || f.Progress != nil {
		t.Errorf("future %+v", f)
	}
	if _, shown := by["Finished.Release"]; shown {
		t.Error("a finished item is shown")
	}
	if s := res.Value.Stat; s == nil || s.Value != "5.0" || s.Unit != "MiB/s" || s.Label != "" {
		t.Errorf("stat %+v", s)
	}
	checked, err := integration.CheckValue("progress", true, *res.Value)
	if err != nil || string(checked.Data) != string(res.Value.Data) || *checked.Stat != *res.Value.Stat {
		t.Errorf("CheckValue changed the value: %v", err)
	}
	if lim := items(t, r.fetch(`{"connection":"c1","limit":2}`)); len(lim) != 2 {
		t.Errorf("limit: %d items", len(lim))
	}
}

func TestPausedServer(t *testing.T) {
	r := newRig(t)
	r.f.status = strings.Replace(r.f.status, `"DownloadPaused": false`, `"DownloadPaused": true`, 1)
	by := map[string]item{}
	for _, it := range items(t, r.fetch(`{"connection":"c1"}`)) {
		by[it.Title] = it
	}
	if by["Example.Show.S01E01.1080p"].State != "paused" || by["Example.Show.S01E01.1080p"].ETA != "" {
		t.Errorf("example %+v", by["Example.Show.S01E01.1080p"])
	}
	if by["Another.Release.2160p"].State != "active" {
		t.Errorf("another %+v", by["Another.Release.2160p"])
	}
}

// AC3
func TestRequests(t *testing.T) {
	for _, prefix := range []string{"", "/nzb"} {
		r := newRigAt(t, prefix)
		items(t, r.fetch(`{"connection":"c1"}`))
		basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("ana:"+password))
		var methods []string
		for _, q := range r.f.reqs {
			if q.method != http.MethodPost || q.path != prefix+"/jsonrpc" || q.auth != basic {
				t.Errorf("request %+v", q)
			}
			methods = append(methods, q.rpcMethod)
		}
		slices.Sort(methods)
		if !slices.Equal(methods, []string{"listgroups", "status"}) {
			t.Errorf("methods %v", methods)
		}
		for _, q := range r.f.reqs {
			if q.rpcMethod == "listgroups" && !strings.Contains(q.body, `"params":[0]`) {
				t.Errorf("listgroups body %s", q.body)
			}
		}
		if b, _ := json.Marshal(r.fetch(`{"connection":"c1","limit":3}`)); strings.Contains(string(b), password) {
			t.Error("the password reached the value")
		}
	}
	t.Run("wrong password is refused once", func(t *testing.T) {
		r := newRig(t)
		r.src["c1"] = integration.Secret{Integration: "nzbget", Origin: r.conn.Origin, Value: "not-the-password", Rev: "r1"}
		for range 4 {
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeUpstreamUnauthorized {
				t.Fatalf("code %q", c)
			}
		}
		if len(r.f.reqs) > 2 {
			t.Fatalf("%d requests after the refusal", len(r.f.reqs))
		}
	})
	t.Run("no secret sends no header", func(t *testing.T) {
		r := newRig(t)
		r.f.needAuth = false
		delete(r.src, "c1")
		items(t, r.fetch(`{"connection":"c1"}`))
		for _, q := range r.f.reqs {
			if q.auth != "" {
				t.Fatalf("a header went out without a secret: %q", q.auth)
			}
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
		if len(r.f.reqs) != 1 || r.f.reqs[0].rpcMethod != "status" {
			t.Fatalf("requests %+v", r.f.reqs)
		}
		r.f.status = `{"version":"1.1","error":{"name":"JSONRPCError","code":1,"message":"x"}}`
		if info := run(); info == nil || info.Code != integration.CodeInvalidResponse {
			t.Errorf("rpc error: %+v", info)
		}
		r.f.status = read(t, "status.json")
		secret.Value = "not-the-password"
		if info := run(); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
			t.Fatalf("wrong password: %+v", info)
		}
	})
}

// AC4
func TestFetchErrors(t *testing.T) {
	for name, body := range map[string]string{
		"rpc error":         `{"version":"1.1","error":{"name":"JSONRPCError","code":1,"message":"Invalid procedure"}}`,
		"no result":         `{"version":"1.1"}`,
		"not JSON":          `<html>`,
		"result a string":   `{"version":"1.1","result":"x"}`,
		"result null":       `{"version":"1.1","result":null}`,
		"an array":          `[]`,
		"empty body":        ``,
		"no download rate":  `{"version":"1.1","result":{"DownloadPaused":false}}`,
		"rate not a number": `{"version":"1.1","result":{"DownloadRate":"fast"}}`,
	} {
		t.Run("status: "+name, func(t *testing.T) {
			r := newRig(t)
			r.f.status = body
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
				t.Fatalf("code %q", c)
			}
		})
	}
	for name, body := range map[string]string{
		"rpc error":        `{"version":"1.1","error":{"name":"JSONRPCError","code":1,"message":"x"}}`,
		"result an object": `{"version":"1.1","result":{}}`,
		"result null":      `{"version":"1.1","result":null}`,
		"not JSON":         `nope`,
	} {
		t.Run("listgroups: "+name, func(t *testing.T) {
			r := newRig(t)
			r.f.groups = body
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
				t.Fatalf("code %q", c)
			}
		})
	}
	t.Run("body over the cap", func(t *testing.T) {
		r := newRig(t)
		r.f.groups = `{"version":"1.1","result":[{"NZBName":"` + strings.Repeat("x", downloads.MaxBodyBytes) + `"}]}`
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

func TestRead(t *testing.T) {
	r := newRig(t)
	conn := r.conn
	env := integration.Env{HTTP: r.srv.Client()}
	r.f.needAuth = false
	snap, err := Read(t.Context(), &conn, env, downloads.Query{Show: "all", Limit: 50, Now: r.now})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Down != 5242880 || snap.Up != 0 || len(snap.Items) != 7 {
		t.Errorf("snapshot down %v up %v, %d items", snap.Down, snap.Up, len(snap.Items))
	}
}

// Held-back par2 files (PausedSizeMB) are in RemainingSizeMB but are not
// downloaded unless needed, so progress and ETA leave them out, as NZBGet's
// web UI does. A huge size over a tiny rate must not overflow the ETA.
func TestProgressAndETA(t *testing.T) {
	tests := []struct {
		name         string
		file, remain float64
		paused       float64
		rate         string
		progress     int64
		eta          time.Duration // 0: none
	}{
		{"par2 held back", 1000, 600, 200, "5242880", 50, 80 * time.Second},
		{"no paused size", 1000, 580, 0, "5242880", 42, 116 * time.Second},
		{"all of it held back", 100, 100, 100, "5242880", -1, 0},
		{"paused above remaining", 1000, 100, 300, "5242880", 100, 0},
		{"huge size, tiny rate", 1e15, 1e15, 0, "1", 0, 10 * 365 * 24 * time.Hour},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.f.needAuth = false
			r.f.status = `{"version":"1.1","result":{"DownloadRate":` + tc.rate + `,"DownloadPaused":false}}`
			r.f.groups = fmt.Sprintf(`{"version":"1.1","result":[{"NZBName":"x","Status":"DOWNLOADING","FileSizeMB":%g,"RemainingSizeMB":%g,"PausedSizeMB":%g}]}`, tc.file, tc.remain, tc.paused)
			conn := r.conn
			snap, err := Read(t.Context(), &conn, integration.Env{HTTP: r.srv.Client()}, downloads.Query{Show: "all", Limit: 50, Now: r.now})
			if err != nil || len(snap.Items) != 1 {
				t.Fatalf("err %v, %d items", err, len(snap.Items))
			}
			it := snap.Items[0]
			if (it.Progress == nil) != (tc.progress < 0) || it.Progress != nil && *it.Progress != tc.progress {
				t.Errorf("progress %v, want %d (-1: none)", it.Progress, tc.progress)
			}
			want := ""
			if tc.eta > 0 {
				want = r.now.Add(tc.eta).Format(time.RFC3339)
			}
			if it.ETA != want {
				t.Errorf("eta %q, want %q", it.ETA, want)
			}
		})
	}
}
