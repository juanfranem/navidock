package sabnzbd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const apiKey = "0123456789abcdef0123456789abcdef"

type fake struct {
	mu     sync.Mutex
	reqs   []*http.Request
	body   string
	status int
	// actionBody answers the pause and resume calls.
	actionBody string
	// echo puts the request's query into the answer.
	echo bool
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, r.Clone(context.Background()))
	if f.status != 0 {
		http.Error(w, "x", f.status)
		return
	}
	if f.echo {
		_, _ = fmt.Fprintf(w, `{"queue":{"slots":[{"filename":%q,"status":"Downloading","percentage":"1"}]}}`, r.URL.RawQuery)
		return
	}
	if r.URL.Query().Get("apikey") != apiKey {
		_, _ = w.Write([]byte(`{"status": false, "error": "API Key Incorrect"}`))
		return
	}
	if q := r.URL.Query(); q.Get("mode") != "queue" || q.Get("name") != "" {
		_, _ = w.Write([]byte(f.actionBody))
		return
	}
	_, _ = w.Write([]byte(f.body))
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
}

func newRig(t *testing.T) *rig {
	t.Helper()
	b, err := os.ReadFile("testdata/queue.json")
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{body: string(b), actionBody: `{"status": true}`}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("sabnzbd")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q}`, srv.URL+"/sab/")), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, reg: reg, conn: conn}
	r.src = secrets{"c1": {Integration: "sabnzbd", Origin: conn.Origin, Value: apiKey, Rev: "r1"}}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src, Now: func() time.Time { return now },
	})
	return r
}

func (r *rig) fetch(options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: "sabnzbd.queue", Options: json.RawMessage(options), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	res, ok := r.fr.Refresh(r.reg, card).Wait(ctx)
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	return res
}

type item struct {
	Title, Subtitle, Summary, State, ETA string
	Progress                             *int64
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
	m, impl, _ := reg.Integration("sabnzbd")
	s := m.Connection.Secret
	if !m.Private || !m.Connection.Testable || s.In != integration.SecretInQuery || s.Name != "apikey" || s.Optional || !m.Connection.InsecureTLS {
		t.Errorf("manifest %+v", m.Connection)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	spec, _, ok := reg.Lookup("sabnzbd.queue")
	if !ok || spec.View != "progress" || !spec.Stat || spec.TTL != 30*time.Second || spec.W != 2 || spec.H != 2 {
		t.Errorf("card spec %+v", spec)
	}
	if len(integration.ValidateOptions(spec.Fields, json.RawMessage(`{"connection":"c1","limit":51}`), "o")) == 0 {
		t.Error("limit 51 accepted")
	}
	if len(m.I18n["en"]) != len(m.I18n["es"]) || len(m.I18n["en"]) < 8 {
		t.Errorf("texts en %d es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
}

func TestStates(t *testing.T) {
	for _, tt := range []struct {
		paused bool
		status string
		want   string
	}{
		{false, "Failed", "error"}, {true, "Failed", "error"}, {true, "Downloading", "paused"}, {true, "Queued", "paused"},
		{false, "Paused", "paused"}, {false, "Queued", "queued"}, {false, "Propagating", "queued"},
		{false, "Downloading", "active"}, {false, "Fetching", "active"}, {false, "Grabbing", "active"}, {false, "Checking", "active"},
		{false, "QuickCheck", "active"}, {false, "Verifying", "active"}, {false, "Repairing", "active"}, {false, "Extracting", "active"},
		{false, "Completed", "done"}, {false, "New", ""}, {false, "", ""},
	} {
		if got := stateOf(tt.paused, tt.status); got != tt.want {
			t.Errorf("stateOf(%v, %q) = %q, want %q", tt.paused, tt.status, got, tt.want)
		}
	}
}

func TestTimeLeft(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"0:00:00": 0, "0:12:34": 754 * time.Second, "1:02:03:04": (86400 + 2*3600 + 3*60 + 4) * time.Second, "12:00:01": 12*time.Hour + time.Second,
	} {
		if d, ok := parseTimeLeft(in); !ok || d != want {
			t.Errorf("%q: %v %v, want %v", in, d, ok, want)
		}
	}
	for _, bad := range []string{"", "1:2", "a:b:c", "1:2:3:4:5", "-1:00:00"} {
		if _, ok := parseTimeLeft(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestFetch(t *testing.T) {
	r := newRig(t)
	res := r.fetch(`{"connection":"c1"}`)
	got := items(t, res)
	// The queue's own order is kept.
	want := []string{"Example.Show.S01E01.1080p", "Another.Release.2160p", "Zero.Eta.Release", "Waiting.Release", "Failed.Release", "Paused.Release", "Future.State.Release"}
	if len(got) != len(want) {
		t.Fatalf("%d items", len(got))
	}
	for i, w := range want {
		if got[i].Title != w {
			t.Errorf("item %d %q, want %q", i, got[i].Title, w)
		}
	}
	if g := got[0]; g.State != "active" || *g.Progress != 42 || g.ETA != "2026-12-07T10:12:34Z" || g.Subtitle != "" {
		t.Errorf("first %+v", g)
	}
	if g := got[1]; g.ETA != "2026-12-08T12:03:04Z" {
		t.Errorf("D:H:MM:SS eta %q", g.ETA)
	}
	if got[2].State != "active" || got[2].ETA != "" || got[3].State != "queued" || got[3].ETA != "" ||
		got[4].State != "error" || got[5].State != "paused" || got[6].State != "" || got[6].ETA != "" {
		t.Errorf("states %+v", got)
	}
	if s := res.Value.Stat; s == nil || s.Value != "5.0" || s.Unit != "MiB/s" || s.Label != "" {
		t.Errorf("stat %+v", s)
	}
	checked, err := integration.CheckValue("progress", true, *res.Value)
	if err != nil || string(checked.Data) != string(res.Value.Data) || *checked.Stat != *res.Value.Stat {
		t.Errorf("CheckValue changed the value: %v", err)
	}
	if len(r.f.reqs) != 1 {
		t.Fatalf("%d requests", len(r.f.reqs))
	}
	q := r.f.reqs[0].URL.Query()
	if r.f.reqs[0].URL.Path != "/sab/api" || q.Get("mode") != "queue" || q.Get("output") != "json" || q.Get("limit") != "10" || q.Get("apikey") != apiKey {
		t.Errorf("request %s", r.f.reqs[0].URL)
	}
	// Limit cuts.
	if n := len(items(t, r.fetch(`{"connection":"c1","limit":2}`))); n != 2 {
		t.Errorf("%d items for limit 2", n)
	}
}

func TestQueuePaused(t *testing.T) {
	r := newRig(t)
	r.f.body = `{"queue":{"paused":true,"kbpersec":"0.00","slots":[{"filename":"A","status":"Downloading","percentage":"3","timeleft":"0:10:00"},{"filename":"B","status":"Failed","percentage":"3"}]}}`
	got := items(t, r.fetch(`{"connection":"c1"}`))
	if got[0].State != "paused" || got[0].ETA != "" || got[1].State != "error" {
		t.Errorf("%+v", got)
	}
}

func TestFetchErrors(t *testing.T) {
	t.Run("wrong key, status false", func(t *testing.T) {
		r := newRig(t)
		r.src["c1"] = integration.Secret{Integration: "sabnzbd", Origin: r.conn.Origin, Value: "wrongwrongwrong", Rev: "r1"}
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeUpstreamUnauthorized {
			t.Fatalf("code %q", c)
		}
	})
	t.Run("key required, status false", func(t *testing.T) {
		r := newRig(t)
		r.f.body = `{"status": false, "error": "API Key Required"}`
		r.src["c1"] = integration.Secret{Integration: "sabnzbd", Origin: r.conn.Origin, Value: apiKey, Rev: "r1"}
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeUpstreamUnauthorized {
			t.Fatalf("code %q", c)
		}
	})
	t.Run("another error, status false", func(t *testing.T) {
		r := newRig(t)
		r.f.body = `{"status": false, "error": "not implemented"}`
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
			t.Fatalf("code %q", c)
		}
	})
	t.Run("no secret saved: missing_secret, no request", func(t *testing.T) {
		r := newRig(t)
		delete(r.src, "c1")
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeMissingSecret || len(r.f.reqs) != 0 {
			t.Fatalf("code %q, %d requests", c, len(r.f.reqs))
		}
	})
	for name, body := range map[string]string{
		"not JSON": "<html>", "no queue": `{"version":"4"}`, "queue null": `{"queue":null}`, "queue a string": `{"queue":"x"}`,
		"over the cap": `{"queue":{"slots":[{"filename":"` + strings.Repeat("x", 4<<20) + `"}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.f.body = body
			if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidResponse {
				t.Fatalf("code %q", c)
			}
		})
	}
	for status, want := range map[int]string{401: integration.CodeUpstreamUnauthorized, 403: integration.CodeUpstreamUnauthorized,
		429: integration.CodeUpstreamRateLimited, 500: integration.CodeUpstreamStatus} {
		t.Run(fmt.Sprintf("status %d", status), func(t *testing.T) {
			r := newRig(t)
			r.f.status = status
			if c := code(r.fetch(`{"connection":"c1"}`)); c != want {
				t.Fatalf("code %q, want %q", c, want)
			}
		})
	}
	t.Run("an echoed key is invalid_value", func(t *testing.T) {
		r := newRig(t)
		r.f.echo = true
		if c := code(r.fetch(`{"connection":"c1"}`)); c != integration.CodeInvalidValue {
			t.Fatalf("code %q", c)
		}
	})
	t.Run("the integration never adds the key", func(t *testing.T) {
		r := newRig(t)
		delete(r.src, "c1")
		r.fetch(`{"connection":"c1"}`)
		for _, q := range r.f.reqs {
			if q.URL.Query().Has("apikey") {
				t.Fatal("apikey sent without a secret")
			}
		}
	})
}

func TestTestConnection(t *testing.T) {
	r := newRig(t)
	secret := r.src["c1"]
	secret.Rev = ""
	spec := New().Manifest().Connection.Secret
	run := func() *integration.ErrorInfo { return r.fr.TestConnection(t.Context(), New(), r.conn, spec, &secret) }
	if info := run(); info != nil {
		t.Fatalf("test: %+v", info)
	}
	if q := r.f.reqs[0].URL.Query(); q.Get("limit") != "1" || q.Get("mode") != "queue" {
		t.Errorf("request %s", r.f.reqs[0].URL)
	}
	secret.Value = "wrongwrongwrong"
	if info := run(); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong key: %+v", info)
	}
	secret.Value = apiKey
	r.f.body = `{"nothing":1}`
	if info := run(); info == nil || info.Code != integration.CodeInvalidResponse {
		t.Fatalf("no queue: %+v", info)
	}
}
