package sonarr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
	"github.com/juanfranem/navidock/internal/outbound"
)

const testKey = "9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b"

// now is the fixtures' "now": the calendar window starts here.
var now = time.Date(2026, 12, 8, 10, 30, 0, 0, time.UTC)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct {
	method, path, key string
	query             url.Values
}

// upstream is a Sonarr made of the fixtures, also under the /sonarr URL
// Base. Every request must be a GET.
type upstream struct {
	t   *testing.T
	srv *httptest.Server
	// remote stands for TMDB, TVDB and fanart: the fixtures point their
	// image addresses at it and it must never be asked (ADR 0061 Q5 = A).
	remote      *httptest.Server
	remoteAsked atomic.Int64

	mu   sync.Mutex
	seen []request
}

var routes = map[string]string{
	"/api/v3/system/status":  "system-status.json",
	"/api/v3/health":         "health.json",
	"/api/v3/queue":          "queue.json",
	"/api/v3/calendar":       "calendar.json",
	"/api/v3/wanted/missing": "wanted-missing.json",
	"/api/v3/wanted/cutoff":  "wanted-cutoff.json",
	"/api/v3/rootfolder":     "rootfolder.json",
	"/api/v3/diskspace":      "diskspace.json",
}

// testJPEG has the first bytes of a JPEG: the host only checks magic bytes.
var testJPEG = []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00\xFF\xD9")

// poster is a poster path of the app: /api/v3/mediacover/<id>/poster-500.jpg.
var poster = regexp.MustCompile(`^/api/v3/mediacover/[1-9][0-9]*/poster-500\.jpg$`)

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t}
	u.remote = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.remoteAsked.Add(1)
		t.Errorf("the remote image server was asked: %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	}))
	t.Cleanup(u.remote.Close)
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("X-Api-Key"), r.URL.Query()})
		u.mu.Unlock()
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Api-Key") != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/sonarr")
		if poster.MatchString(path) {
			if r.URL.RawQuery != "" {
				t.Errorf("poster request has a query: %s", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(testJPEG)
			return
		}
		name, ok := routes[path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(bytes.ReplaceAll(fixture(t, name), []byte("REMOTE_BASE"), []byte(u.remote.URL)))
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func card(t *testing.T, typ, rawURL, options string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: typ, Options: json.RawMessage(options), Connection: &c}
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "sonarr", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
}

// fetch runs a fetch the way the server does: through the Fetcher, which
// injects the key (ADR 0023) and checks the value.
func fetch(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: src, Now: func() time.Time { return now },
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

// direct calls Fetch with a client that adds the key itself.
func direct(t *testing.T, c integration.Card) (integration.Value, error) {
	t.Helper()
	hc := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	hc.Transport = withKey{hc.Transport}
	return New().Fetch(context.Background(), c, integration.Env{HTTP: hc, Now: func() time.Time { return now }})
}

// sameAsChecked asserts that what Fetch returns for c is exactly the value
// the host kept after CheckValue (AC7).
func sameAsChecked(t *testing.T, c integration.Card, checked *integration.Value) {
	t.Helper()
	v, err := direct(t, c)
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != string(checked.Data) || !reflect.DeepEqual(v.Stat, checked.Stat) {
		t.Fatalf("Fetch %s %+v\nchecked %s %+v", v.Data, v.Stat, checked.Data, checked.Stat)
	}
}

type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Api-Key", testKey)
	return k.base.RoundTrip(r)
}

func TestManifestIsValid(t *testing.T) {
	m := New().Manifest()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		view string
		stat bool
		ttl  time.Duration
	}{
		"sonarr.queue":    {"progress", true, 30 * time.Second},
		"sonarr.calendar": {"list", false, 30 * time.Minute},
		"sonarr.health":   {"list", true, 5 * time.Minute},
		"sonarr.wanted":   {"counts", true, 10 * time.Minute},
		"sonarr.disk":     {"status", false, 10 * time.Minute},
	}
	if len(m.Cards) != len(want) {
		t.Fatalf("cards = %d", len(m.Cards))
	}
	for _, c := range m.Cards {
		w, ok := want[c.Type]
		if !ok || c.View != w.view || c.Stat != w.stat || c.TTL != w.ttl {
			t.Errorf("%s: view %s stat %v ttl %v; want %+v", c.Type, c.View, c.Stat, c.TTL, w)
		}
		if _, _, ok := reg.Lookup(c.Type); !ok {
			t.Errorf("%s not registered", c.Type)
		}
	}
	if m.Connection.Secret.Name != "X-Api-Key" {
		t.Fatalf("secret = %+v", m.Connection.Secret)
	}

	// Option rules: limit 1–50, days 1–30, connection required.
	for _, tt := range []struct {
		typ, opts string
		ok        bool
	}{
		{"sonarr.calendar", `{"connection":"c1","days":30,"limit":50}`, true},
		{"sonarr.calendar", `{"connection":"c1","days":31}`, false},
		{"sonarr.calendar", `{"connection":"c1","days":0}`, false},
		{"sonarr.queue", `{"connection":"c1","limit":51}`, false},
		{"sonarr.queue", `{"limit":5}`, false},
		{"sonarr.health", `{"connection":"c1"}`, true},
	} {
		spec, _, _ := reg.Lookup(tt.typ)
		problems := integration.ValidateOptions(spec.Fields, json.RawMessage(tt.opts), "options")
		if (len(problems) == 0) != tt.ok {
			t.Errorf("%s %s: problems = %v", tt.typ, tt.opts, problems)
		}
	}
}

func TestTexts(t *testing.T) {
	m := New().Manifest()
	keys := []string{m.Connection.LabelKey, m.Connection.Secret.LabelKey, m.Connection.Secret.HelpKey}
	for _, f := range m.Connection.Fields {
		keys = append(keys, f.LabelKey, f.HelpKey)
	}
	for _, c := range m.Cards {
		keys = append(keys, c.LabelKey)
		for _, f := range c.Fields {
			keys = append(keys, f.LabelKey, f.HelpKey)
		}
	}
	for _, lang := range []string{"en", "es"} {
		for _, k := range keys {
			if k != "" && strings.TrimSpace(m.I18n[lang][k]) == "" {
				t.Errorf("%s: no text for %q", lang, k)
			}
		}
	}
	if m.I18n["en"]["queue"] != "Sonarr: queue" || m.I18n["es"]["health"] != "Sonarr: estado" {
		t.Fatalf("names = %q, %q", m.I18n["en"]["queue"], m.I18n["es"]["health"])
	}
}

func TestQueue(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "sonarr.queue", u.srv.URL+"/sonarr/", `{"connection":"c1","limit":10}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].path != "/sonarr/api/v3/queue" || reqs[0].key != testKey || reqs[0].method != http.MethodGet {
		t.Fatalf("requests = %+v", reqs)
	}
	q := reqs[0].query
	if q.Get("page") != "1" || q.Get("pageSize") != "10" || q.Get("includeSeries") != "true" || q.Get("includeEpisode") != "true" {
		t.Fatalf("query = %v", q)
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "12" {
		t.Fatalf("stat = %+v; want totalRecords", r.Value.Stat)
	}
	var d arr.ProgressData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	pct := func(p int64) *int64 { return &p }
	base := u.srv.URL + "/sonarr"
	want := []arr.ProgressItem{
		{Title: "Harbor Lights · S02E05", Subtitle: "The Fog Bell", URL: base + "/series/harbor-lights", Progress: pct(42), State: "active", ETA: "2026-12-08T10:42:30Z", Image: "card-image:series-1", Shape: "poster"},
		{Title: "Quiet Tides · S01E01", Subtitle: "Pilot", URL: base + "/series/quiet-tides", Progress: pct(25), State: "paused", Image: "card-image:series-2", Shape: "poster"},
		{Title: "Mystery.Release.720p", Progress: pct(0), State: "queued"},
		{Title: "Night Ferry · S01E08", Subtitle: "Crossing", URL: base + "/series/night-ferry", Progress: pct(100), State: "warning", Summary: "Episode file already imported", Image: "card-image:series-3", Shape: "poster"},
		// A slug that is not one gives no link.
		{Title: "Glass Orchard · S10E12", Subtitle: "Harvest", Progress: pct(50), State: "error", Summary: "Download failed", Image: "card-image:series-4", Shape: "poster"},
	}
	if !reflect.DeepEqual(d.Items, want) {
		got, _ := json.Marshal(d.Items)
		w, _ := json.Marshal(want)
		t.Fatalf("items =\n%s\nwant\n%s", got, w)
	}

	// What Fetch returns passes CheckValue unchanged.
	v, err := direct(t, card(t, "sonarr.queue", u.srv.URL+"/sonarr", `{"connection":"c1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != string(r.Value.Data) {
		t.Fatalf("direct %s\nchecked %s", v.Data, r.Value.Data)
	}
}

func TestCalendar(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "sonarr.calendar", u.srv.URL, `{"connection":"c1","days":5,"limit":3}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	q := u.requests()[0].query
	if u.requests()[0].path != "/api/v3/calendar" || q.Get("start") != "2026-12-08T10:30:00Z" || q.Get("end") != "2026-12-13T10:30:00Z" ||
		q.Get("unmonitored") != "false" || q.Get("includeSeries") != "true" {
		t.Fatalf("request = %+v", u.requests()[0])
	}
	if r.Value.Stat != nil {
		t.Fatalf("stat = %+v; the calendar has none", r.Value.Stat)
	}
	var d arr.ListData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	want := []arr.ListItem{
		{Title: "Harbor Lights", Source: "S02E06 · Low Tide", Time: "2026-12-09T01:00:00Z", URL: u.srv.URL + "/series/harbor-lights", Image: "card-image:series-1", Shape: "poster"},
		{Title: "Paper Planets", Source: "S03E04 · Orbit", Time: "2026-12-10T02:00:00Z", URL: u.srv.URL + "/series/paper-planets", Image: "card-image:series-5", Shape: "poster"},
		// No series embedded: the episode title, no link; the poster comes from the episode's seriesId.
		{Title: "Behind the Waves", Source: "S00E03", Time: "2026-12-11T18:00:00Z", Image: "card-image:series-7", Shape: "poster"},
	}
	if !reflect.DeepEqual(d.Items, want) {
		t.Fatalf("items =\n%+v\nwant\n%+v", d.Items, want)
	}
	sameAsChecked(t, card(t, "sonarr.calendar", u.srv.URL, `{"connection":"c1","days":5,"limit":3}`), r.Value)

	// Defaults: 7 days, 10 items; the TBA episode has no air time.
	v, err := direct(t, card(t, "sonarr.calendar", u.srv.URL, `{"connection":"c1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(v.Data), `"title"`); n != 4 {
		t.Fatalf("items = %s; want 4", v.Data)
	}
	if last := u.requests()[2].query.Get("end"); last != "2026-12-15T10:30:00Z" {
		t.Fatalf("default end = %s", last)
	}
}

func TestHealth(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "sonarr.health", u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "2" {
		t.Fatalf("stat = %+v", r.Value.Stat)
	}
	var d arr.ListData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	levels := []string{}
	for _, it := range d.Items {
		levels = append(levels, it.Level)
	}
	if !reflect.DeepEqual(levels, []string{"warning", "info", "error", ""}) {
		t.Fatalf("levels = %v (items %+v)", levels, d.Items)
	}
	sameAsChecked(t, card(t, "sonarr.health", u.srv.URL, `{"connection":"c1"}`), r.Value)
	if u.requests()[0].path != "/api/v3/health" {
		t.Fatalf("requests = %+v", u.requests())
	}
}

func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	c := conn(t, u.srv.URL+"/sonarr")
	s := keyFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), c, New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/sonarr/api/v3/system/status" || reqs[0].key != testKey {
		t.Fatalf("requests = %+v", reqs)
	}
	wrong := integration.Secret{Integration: "sonarr", Origin: c.Origin, Value: "wrong", Rev: "1"}
	if info := f.TestConnection(context.Background(), New(), c, New().Manifest().Connection.Secret, &wrong); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong key = %+v", info)
	}
}

func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                  secrets{},
		"secret for another service": secrets{"c1": {Integration: "radarr", Origin: conn(t, u.srv.URL).Origin, Value: testKey, Rev: "1"}},
	} {
		for _, typ := range []string{"sonarr.queue", "sonarr.calendar", "sonarr.health", "sonarr.wanted", "sonarr.disk"} {
			r := fetch(t, card(t, typ, u.srv.URL, `{"connection":"c1"}`), src)
			if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
				t.Errorf("%s %s: error = %+v, want missing_secret", name, typ, r.Error)
			}
		}
	}
	if reqs := u.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

func TestNotConfigured(t *testing.T) {
	u := newUpstream(t)
	for _, c := range []integration.Card{
		card(t, "sonarr.queue", u.srv.URL, `{"connection":"c1","limit":99}`),
		card(t, "sonarr.calendar", u.srv.URL, `{"connection":"c1","days":-1}`),
		card(t, "sonarr.queue", u.srv.URL, `[`),
		{Type: "sonarr.health", Options: json.RawMessage(`{}`)},
		card(t, "sonarr.other", u.srv.URL, `{}`),
	} {
		_, err := direct(t, c)
		var e *integration.Error
		if !errors.As(err, &e) || e.Code != integration.CodeNotConfigured {
			t.Errorf("%s %s: err = %v", c.Type, c.Options, err)
		}
	}
	if len(u.requests()) != 0 {
		t.Fatalf("requests = %+v", u.requests())
	}
}
