package arr

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const testKey = "4b9c1d7e2f8a4c6b9d0e1f2a3b4c5d6e"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// request is what the test server saw.
type request struct {
	method, path, key, accept string
	query                     url.Values
}

// upstream is a Servarr app made of fixtures: path (without the sub-path)
// → body, answered with status.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	bodies map[string][]byte
	status int
	seen   []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, status: http.StatusOK, bodies: map[string][]byte{
		"/api/v3/system/status": fixture(t, "system-status.json"),
		"/api/v3/health":        fixture(t, "health.json"),
		"/api/v3/queue":         fixture(t, "queue.json"),
		"/api/v3/calendar":      []byte(`[]`),
	}}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("X-Api-Key"), r.Header.Get("Accept"), r.URL.Query()})
	status := u.status
	body, ok := u.bodies[strings.TrimPrefix(r.URL.Path, "/sonarr")]
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (u *upstream) set(path string, body []byte, status int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if body != nil {
		u.bodies[path] = body
	}
	u.status = status
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

// withKey stands in for the host's injector: it adds the key to every request.
type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Api-Key", testKey)
	return k.base.RoundTrip(r)
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	c.Transport = withKey{c.Transport}
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

// conn resolves a connection to rawURL as the server does.
func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(Connection(), "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func client(t *testing.T, rawURL string) Client {
	t.Helper()
	c := conn(t, rawURL)
	cl, err := NewClient(&c, env(), APIv3)
	if err != nil {
		t.Fatal(err)
	}
	return cl
}

func code(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

func TestConnectionSpec(t *testing.T) {
	c := Connection()
	if c.URLField != "url" || !c.InsecureTLS || c.Secret == nil {
		t.Fatalf("spec = %+v", c)
	}
	if c.Secret.In != integration.SecretInHeader || c.Secret.Name != "X-Api-Key" || c.Secret.Prefix != "" || c.Secret.Suffix != "" {
		t.Fatalf("secret = %+v", c.Secret)
	}
	if len(c.Fields) != 1 || c.Fields[0].Key != "url" || !c.Fields[0].Required {
		t.Fatalf("fields = %+v", c.Fields)
	}
	texts := ConnectionI18n("Sonarr", "http://192.168.1.10:8989")
	for _, lang := range []string{"en", "es"} {
		for _, k := range []string{c.LabelKey, c.Fields[0].LabelKey, c.Fields[0].HelpKey, c.Secret.LabelKey, c.Secret.HelpKey, "server"} {
			if strings.TrimSpace(texts[lang][k]) == "" {
				t.Errorf("%s: no text for %q", lang, k)
			}
		}
		if !strings.Contains(texts[lang]["keyHelp"], "Sonarr") || !strings.Contains(texts[lang]["urlHelp"], "8989") {
			t.Errorf("%s: texts do not name the app: %v", lang, texts[lang])
		}
	}
}

func TestBaseURL(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"http://192.168.1.10:8989", "http://192.168.1.10:8989"},
		{"https://media.example.com/sonarr/?x=1#f", "https://media.example.com/sonarr"},
		{"http://nas.lan:8989//", "http://nas.lan:8989"},
	} {
		c := conn(t, tt.in)
		got, err := BaseURL(&c)
		if err != nil || got.String() != tt.want {
			t.Errorf("BaseURL(%q) = %v, %v; want %q", tt.in, got, err, tt.want)
		}
	}
	if _, err := NewClient(nil, env(), APIv3); err == nil {
		t.Fatal("no connection: want an error")
	} else if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Fatalf("code = %q", c)
	}
}

func TestTestStatus(t *testing.T) {
	u := newUpstream(t)
	if err := TestStatus(context.Background(), conn(t, u.srv.URL+"/sonarr/"), env(), APIv3); err != nil {
		t.Fatal(err)
	}
	reqs := u.requests()
	want := request{http.MethodGet, "/sonarr/api/v3/system/status", testKey, "application/json", url.Values{}}
	if len(reqs) != 1 || !reflect.DeepEqual(reqs[0], want) {
		t.Fatalf("requests = %+v, want [%+v]", reqs, want)
	}

	tests := []struct {
		name, body string
		status     int
		code       string
		upstream   int
	}{
		{"unauthorized", "", http.StatusUnauthorized, integration.CodeUpstreamUnauthorized, 401},
		{"server error", "", http.StatusInternalServerError, integration.CodeUpstreamStatus, 500},
		{"rate limited", "", http.StatusTooManyRequests, integration.CodeUpstreamRateLimited, 429},
		{"login page", "<html>login</html>", http.StatusOK, integration.CodeInvalidResponse, 0},
		{"array", "[]", http.StatusOK, integration.CodeInvalidResponse, 0},
		{"null", "null", http.StatusOK, integration.CodeInvalidResponse, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set("/api/v3/system/status", []byte(tt.body), tt.status)
			err := TestStatus(context.Background(), conn(t, u.srv.URL), env(), APIv3)
			if c, s := code(err); c != tt.code || s != tt.upstream {
				t.Fatalf("err = %v; want %s (%d)", err, tt.code, tt.upstream)
			}
		})
	}
}

func dataOf[T any](t *testing.T, v integration.Value) T {
	t.Helper()
	var d T
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// roundTrip checks that CheckValue keeps v exactly as it is (AC7).
func roundTrip(t *testing.T, view string, v integration.Value) integration.Value {
	t.Helper()
	got, err := integration.CheckValue(view, true, v)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(got.Data) != string(v.Data) || !reflect.DeepEqual(got.Stat, v.Stat) {
		t.Fatalf("CheckValue changed the value:\nbefore %s %+v\nafter  %s %+v", v.Data, v.Stat, got.Data, got.Stat)
	}
	return got
}

func TestHealth(t *testing.T) {
	u := newUpstream(t)
	v, err := client(t, u.srv.URL).Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.Stat == nil || v.Stat.Value != "2" || v.Stat.Label != "" {
		t.Fatalf("stat = %+v; want 2 (one warning, one error)", v.Stat)
	}
	got := dataOf[ListData](t, roundTrip(t, "list", v)).Items
	want := []ListItem{
		{Title: "Indexers unavailable due to failures: Harbor Index", URL: "https://wiki.servarr.com/sonarr/system#indexers-are-unavailable-due-to-failures", Level: "warning"},
		{Title: "New update is available", URL: "https://wiki.servarr.com/sonarr/system#new-update-is-available", Level: "info"},
		{Title: "Unable to communicate with Night Ferry Downloads", URL: "https://wiki.servarr.com/sonarr/system#unable-to-communicate-with-download-client", Level: "error"},
		// An unknown type is kept without a level; javascript: is never a link.
		{Title: "A check type this version does not know"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("items =\n%+v\nwant\n%+v", got, want)
	}
	if r := u.requests(); len(r) != 1 || r[0].path != "/api/v3/health" || r[0].key != testKey {
		t.Fatalf("requests = %+v", r)
	}

	u.set("/api/v3/health", []byte(`[]`), http.StatusOK)
	v, err = client(t, u.srv.URL).Health(context.Background())
	if err != nil || string(v.Data) != `{"items":[]}` || v.Stat.Value != "0" {
		t.Fatalf("healthy = %s %+v, %v", v.Data, v.Stat, err)
	}
}

func TestQueue(t *testing.T) {
	u := newUpstream(t)
	v, err := client(t, u.srv.URL).Queue(context.Background(), 20, url.Values{"includeSeries": {"true"}},
		func(json.RawMessage, *url.URL) Description { return Description{} })
	if err != nil {
		t.Fatal(err)
	}
	r := u.requests()
	if len(r) != 1 || r[0].path != "/api/v3/queue" {
		t.Fatalf("requests = %+v", r)
	}
	if q := r[0].query; q.Get("page") != "1" || q.Get("pageSize") != "20" || q.Get("includeSeries") != "true" || len(q) != 3 {
		t.Fatalf("query = %v", q)
	}
	if v.Stat == nil || v.Stat.Value != "14" {
		t.Fatalf("stat = %+v; want totalRecords 14", v.Stat)
	}
	pct := func(p int64) *int64 { return &p }
	got := dataOf[ProgressData](t, roundTrip(t, "progress", v)).Items
	want := []ProgressItem{
		{Title: "Harbor.Lights.S02E05.1080p", Progress: pct(42), State: "active", ETA: "2026-12-08T10:15:00Z"},
		{Title: "Quiet.Tides.S01E01", Progress: pct(0), State: "paused"},
		{Title: "Paper.Planets.S03E02", State: "queued"},
		{Title: "Paper.Planets.S03E03", State: "queued"},
		{Title: "Night.Ferry.S01E07", Progress: pct(100), State: "done"},
		{Title: "Night.Ferry.S01E08", Progress: pct(100), State: "warning", Summary: "No files found are eligible for import · Sample"},
		{Title: "Glass.Orchard.S02E01", Progress: pct(50), State: "error", Summary: "Download failed: not enough space"},
		{Title: "Glass.Orchard.S02E02", Progress: pct(0), State: "warning"},
		{Title: "Glass.Orchard.S02E03", Progress: pct(89), State: "error"},
		// sizeleft > size is clamped; an unknown status has no state.
		{Title: "Glass.Orchard.S02E04", Progress: pct(0)},
	}
	if !reflect.DeepEqual(got, want) {
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(want)
		t.Fatalf("items =\n%s\nwant\n%s", gj, wj)
	}

	// The app's description wins; the limit cuts the page.
	v, err = client(t, u.srv.URL).Queue(context.Background(), 2, nil, func(raw json.RawMessage, base *url.URL) Description {
		var r struct{ ID int }
		_ = json.Unmarshal(raw, &r)
		return Description{Title: "Item " + strings.Repeat("I", r.ID), Subtitle: "sub", URL: base.String() + "/x"}
	})
	if err != nil {
		t.Fatal(err)
	}
	items := dataOf[ProgressData](t, v).Items
	if len(items) != 2 || items[1].Title != "Item II" || items[1].Subtitle != "sub" || items[1].URL != u.srv.URL+"/x" {
		t.Fatalf("items = %+v", items)
	}
}

func TestCalendar(t *testing.T) {
	u := newUpstream(t)
	u.set("/api/v3/calendar", []byte(`[{"id": 1}, {"id": 2}]`), http.StatusOK)
	now := time.Date(2026, 12, 8, 10, 30, 15, 500, time.FixedZone("CET", 3600))
	entries, err := client(t, u.srv.URL).Calendar(context.Background(), now, 7, url.Values{"includeSeries": {"true"}})
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries = %s, %v", entries, err)
	}
	q := u.requests()[0].query
	if q.Get("start") != "2026-12-08T09:30:15Z" || q.Get("end") != "2026-12-15T09:30:15Z" ||
		q.Get("unmonitored") != "false" || q.Get("includeSeries") != "true" || len(q) != 4 {
		t.Fatalf("query = %v", q)
	}

	for _, body := range []string{`{}`, `null`, `[1`} {
		u.set("/api/v3/calendar", []byte(body), http.StatusOK)
		if _, err := client(t, u.srv.URL).Calendar(context.Background(), now, 7, nil); err == nil {
			t.Errorf("%s: want an error", body)
		} else if c, _ := code(err); c != integration.CodeInvalidResponse {
			t.Errorf("%s: code = %q", body, c)
		}
	}
}

func TestListValue(t *testing.T) {
	items := []ListItem{
		{Title: "C", Time: "2026-12-10T00:00:00Z"},
		{Title: "A", Time: "2026-12-08T00:00:00Z"},
		{Title: "B", Time: "2026-12-09T00:00:00Z"},
		{Title: "A2", Time: "2026-12-08T00:00:00Z"},
	}
	v, err := ListValue(items, 3)
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != `{"items":[{"title":"A","time":"2026-12-08T00:00:00Z"},{"title":"A2","time":"2026-12-08T00:00:00Z"},{"title":"B","time":"2026-12-09T00:00:00Z"}]}` || v.Stat != nil {
		t.Fatalf("value = %s %+v", v.Data, v.Stat)
	}
	if v, _ := ListValue(nil, 5); string(v.Data) != `{"items":[]}` {
		t.Fatalf("empty = %s", v.Data)
	}
}

func TestTime(t *testing.T) {
	for in, want := range map[string]string{
		"2026-12-08T10:15:00.1234567Z":  "2026-12-08T10:15:00Z",
		"2026-12-08T10:15:00+01:00":     "2026-12-08T09:15:00Z",
		"2026-12-08":                    "",
		"":                              "",
		"0001-01-01T00:00:00Z":          "0001-01-01T00:00:00Z",
		"2026-12-08T10:15:00.123+00:00": "2026-12-08T10:15:00Z",
	} {
		if got := Time(in); got != want {
			t.Errorf("Time(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBadResponses(t *testing.T) {
	describe := func(json.RawMessage, *url.URL) Description { return Description{} }
	tests := []struct {
		name, path string
		body       []byte
		status     int
		code       string
	}{
		{"health not an array", "/api/v3/health", []byte(`{}`), 200, integration.CodeInvalidResponse},
		{"health null", "/api/v3/health", []byte(`null`), 200, integration.CodeInvalidResponse},
		{"queue without records", "/api/v3/queue", []byte(`{"totalRecords": 1}`), 200, integration.CodeInvalidResponse},
		{"queue record of the wrong shape", "/api/v3/queue", []byte(`{"records": [{"title": 5}]}`), 200, integration.CodeInvalidResponse},
		{"broken JSON", "/api/v3/queue", []byte(`{"records": [`), 200, integration.CodeInvalidResponse},
		{"too large", "/api/v3/health", []byte(`[` + strings.Repeat(" ", MaxBodyBytes) + `]`), 200, integration.CodeInvalidResponse},
		{"unauthorized", "/api/v3/queue", nil, 401, integration.CodeUpstreamUnauthorized},
		{"rate limited", "/api/v3/health", nil, 429, integration.CodeUpstreamRateLimited},
		{"server error", "/api/v3/health", nil, 503, integration.CodeUpstreamStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(tt.path, tt.body, tt.status)
			c := client(t, u.srv.URL)
			var err error
			if strings.HasSuffix(tt.path, "queue") {
				_, err = c.Queue(context.Background(), 10, nil, describe)
			} else {
				_, err = c.Health(context.Background())
			}
			if got, _ := code(err); got != tt.code {
				t.Fatalf("err = %v; want %s", err, tt.code)
			}
		})
	}
}

func TestQueueState(t *testing.T) {
	for _, tt := range []struct {
		status, tracked, state, want string
	}{
		{"Downloading", "Ok", "Downloading", "active"},
		{"downloading", "warning", "downloading", "warning"},
		{"paused", "warning", "", "warning"},
		{"paused", "", "", "paused"},
		{"queued", "error", "", "error"},
		{"completed", "ok", "imported", "done"},
		{"completed", "ok", "importing", "done"},
		{"completed", "ok", "failedPending", "error"},
		{"warning", "ok", "downloading", "warning"},
		{"fallback", "", "", ""},
		{"", "", "", ""},
	} {
		if got := QueueState(QueueRecord{Status: tt.status, TrackedDownloadStatus: tt.tracked, TrackedDownloadState: tt.state}); got != tt.want {
			t.Errorf("%s/%s/%s → %q, want %q", tt.status, tt.tracked, tt.state, got, tt.want)
		}
	}
}
