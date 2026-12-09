package radarr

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

const testKey = "7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d"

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

// upstream is a Radarr made of the fixtures, also under the /radarr URL
// Base. Every request must be a GET.
type upstream struct {
	srv *httptest.Server
	// remote stands for TMDB and fanart: the fixtures point their image
	// addresses at it and it must never be asked (ADR 0061 Q5 = A).
	remote      *httptest.Server
	remoteAsked atomic.Int64

	mu   sync.Mutex
	seen []request
	body map[string][]byte // overrides of the fixtures, by path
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
	u := &upstream{body: map[string][]byte{}}
	u.remote = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.remoteAsked.Add(1)
		t.Errorf("the remote image server was asked: %s %s", r.Method, r.URL)
		http.NotFound(w, r)
	}))
	t.Cleanup(u.remote.Close)
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("X-Api-Key"), r.URL.Query()})
		override, overridden := u.body[r.URL.Path]
		u.mu.Unlock()
		if r.Method != http.MethodGet {
			t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Api-Key") != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if poster.MatchString(strings.TrimPrefix(r.URL.Path, "/radarr")) {
			if r.URL.RawQuery != "" {
				t.Errorf("poster request has a query: %s", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(testJPEG)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if overridden {
			_, _ = w.Write(override)
			return
		}
		name, ok := routes[strings.TrimPrefix(r.URL.Path, "/radarr")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(bytes.ReplaceAll(fixture(t, name), []byte("REMOTE_BASE"), []byte(u.remote.URL)))
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) set(path, body string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.body[path] = []byte(body)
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
	return secrets{"c1": {Integration: "radarr", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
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
// the host kept after CheckValue (AC8).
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
		"radarr.queue":    {"progress", true, 30 * time.Second},
		"radarr.calendar": {"list", false, 30 * time.Minute},
		"radarr.health":   {"list", true, 5 * time.Minute},
		"radarr.wanted":   {"counts", true, 10 * time.Minute},
		"radarr.disk":     {"status", false, 10 * time.Minute},
	}
	if len(m.Cards) != len(want) {
		t.Fatalf("cards = %d", len(m.Cards))
	}
	for _, c := range m.Cards {
		w, ok := want[c.Type]
		if !ok || c.View != w.view || c.Stat != w.stat || c.TTL != w.ttl {
			t.Errorf("%s: view %s stat %v ttl %v; want %+v", c.Type, c.View, c.Stat, c.TTL, w)
		}
	}
	if m.ID != "radarr" || m.Connection.Secret.Name != "X-Api-Key" {
		t.Fatalf("manifest = %s %+v", m.ID, m.Connection.Secret)
	}

	for _, tt := range []struct {
		typ, opts string
		ok        bool
	}{
		{"radarr.calendar", `{"connection":"c1","days":30,"limit":50,"release":"physical"}`, true},
		{"radarr.calendar", `{"connection":"c1","release":"bluray"}`, false},
		{"radarr.calendar", `{"connection":"c1","days":31}`, false},
		{"radarr.queue", `{"connection":"c1","limit":51}`, false},
		{"radarr.queue", `{"limit":5}`, false},
		{"radarr.health", `{"connection":"c1"}`, true},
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
			for _, ch := range f.Choices {
				keys = append(keys, ch.LabelKey)
			}
		}
	}
	for _, lang := range []string{"en", "es"} {
		for _, k := range keys {
			if k != "" && strings.TrimSpace(m.I18n[lang][k]) == "" {
				t.Errorf("%s: no text for %q", lang, k)
			}
		}
	}
	if m.I18n["en"]["queue"] != "Radarr: queue" || m.I18n["es"]["health"] != "Radarr: estado" || m.I18n["en"]["connection"] != "Radarr server" {
		t.Fatalf("names = %q, %q, %q", m.I18n["en"]["queue"], m.I18n["es"]["health"], m.I18n["en"]["connection"])
	}
}

func TestQueue(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "radarr.queue", u.srv.URL+"/radarr/", `{"connection":"c1","limit":10}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].path != "/radarr/api/v3/queue" || reqs[0].key != testKey || reqs[0].method != http.MethodGet {
		t.Fatalf("requests = %+v", reqs)
	}
	q := reqs[0].query
	if q.Get("page") != "1" || q.Get("pageSize") != "10" || q.Get("includeMovie") != "true" || len(q) != 3 {
		t.Fatalf("query = %v", q)
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "7" {
		t.Fatalf("stat = %+v; want totalRecords", r.Value.Stat)
	}
	var d arr.ProgressData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	pct := func(p int64) *int64 { return &p }
	base := u.srv.URL + "/radarr"
	want := []arr.ProgressItem{
		{Title: "Lantern Bay (2026)", Subtitle: "Bluray-1080p", URL: base + "/movie/915001", Progress: pct(75), State: "active", ETA: "2026-12-08T10:52:00Z", Image: "card-image:movie-1", Shape: "poster"},
		// A pre-v4 slug (title-tmdbid) is a slug too.
		{Title: "Copper Moon (2025)", Subtitle: "WEBDL-2160p", URL: base + "/movie/copper-moon-915002", Progress: pct(25), State: "paused", Image: "card-image:movie-2", Shape: "poster"},
		// Radarr does not know the movie: the release title stays.
		{Title: "Unknown.Movie.2024.1080p.WEB", Progress: pct(0), State: "queued"},
		{Title: "The Last Orchard (2025)", Subtitle: "WEBDL-1080p", URL: base + "/movie/915003", Progress: pct(100), State: "warning", Summary: "Not an upgrade for existing movie file", Image: "card-image:movie-3", Shape: "poster"},
		// A slug that is not one gives no link.
		{Title: "Quiet Signal (2024)", Subtitle: "Bluray-720p", Progress: pct(50), State: "error", Summary: "Download failed", Image: "card-image:movie-4", Shape: "poster"},
	}
	if !reflect.DeepEqual(d.Items, want) {
		got, _ := json.Marshal(d.Items)
		w, _ := json.Marshal(want)
		t.Fatalf("items =\n%s\nwant\n%s", got, w)
	}
	sameAsChecked(t, card(t, "radarr.queue", u.srv.URL+"/radarr", `{"connection":"c1"}`), r.Value)
}

func TestCalendar(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "radarr.calendar", u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	req := u.requests()[0]
	if req.path != "/api/v3/calendar" || req.query.Get("start") != "2026-12-08T10:30:00Z" || req.query.Get("end") != "2026-12-15T10:30:00Z" ||
		req.query.Get("unmonitored") != "false" || len(req.query) != 3 {
		t.Fatalf("request = %+v", req)
	}
	if r.Value.Stat != nil {
		t.Fatalf("stat = %+v; the calendar has none", r.Value.Stat)
	}
	sameAsChecked(t, card(t, "radarr.calendar", u.srv.URL, `{"connection":"c1"}`), r.Value)

	lantern := arr.ListItem{Title: "Lantern Bay (2026)", Time: "2026-12-10T00:00:00Z", URL: u.srv.URL + "/movie/915001", Image: "card-image:movie-1", Shape: "poster"}
	paper := arr.ListItem{Title: "Paper Harbor (2026)", Time: "2026-12-09T00:00:00Z", URL: u.srv.URL + "/movie/915005", Image: "card-image:movie-5", Shape: "poster"}
	orchard := arr.ListItem{Title: "The Last Orchard (2025)", Time: "2026-12-11T00:00:00Z", URL: u.srv.URL + "/movie/the-last-orchard-915003", Image: "card-image:movie-3", Shape: "poster"}
	// No year, and a slug that is not one: no "(year)", no link.
	quiet := arr.ListItem{Title: "Quiet Signal", Time: "2026-12-14T00:00:00Z", Image: "card-image:movie-4", Shape: "poster"}
	physical := orchard
	physical.Time = "2026-12-12T00:00:00Z"

	for _, tt := range []struct {
		opts string
		want []arr.ListItem
	}{
		// Each movie once, at its earliest date in the window; a movie with
		// no date in the window and one without a title are left out.
		{`{"connection":"c1"}`, []arr.ListItem{paper, lantern, orchard, quiet}},
		{`{"connection":"c1","release":"any","limit":2}`, []arr.ListItem{paper, lantern}},
		{`{"connection":"c1","release":"cinemas"}`, []arr.ListItem{paper}},
		{`{"connection":"c1","release":"digital"}`, []arr.ListItem{lantern, orchard, quiet}},
		// Lantern Bay's physical release (12-22) is outside the 7 days.
		{`{"connection":"c1","release":"physical"}`, []arr.ListItem{physical}},
		{`{"connection":"c1","release":"physical","days":30}`, []arr.ListItem{physical, {Title: "Lantern Bay (2026)", Time: "2026-12-22T00:00:00Z", URL: u.srv.URL + "/movie/915001", Image: "card-image:movie-1", Shape: "poster"}}},
		// One day: only Paper Harbor (12-09T00:00) is before 12-09T10:30.
		{`{"connection":"c1","days":1}`, []arr.ListItem{paper}},
	} {
		v, err := direct(t, card(t, "radarr.calendar", u.srv.URL, tt.opts))
		if err != nil {
			t.Fatal(err)
		}
		var d arr.ListData
		if err := json.Unmarshal(v.Data, &d); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(d.Items, tt.want) {
			t.Errorf("%s: items =\n%+v\nwant\n%+v", tt.opts, d.Items, tt.want)
		}
	}
}

func TestInWindow(t *testing.T) {
	start, end := arr.Window(now, 1)
	for in, want := range map[string]bool{
		"2026-12-08T10:30:00Z":      true,
		"2026-12-08T10:29:59Z":      false,
		"2026-12-09T10:29:59.5Z":    true,
		"2026-12-09T10:30:00Z":      false,
		"2026-12-09T11:30:00+01:00": false,
		"":                          false,
		"tomorrow":                  false,
	} {
		if _, got := inWindow(in, start, end); got != want {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

func TestHealth(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "radarr.health", u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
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
	if !reflect.DeepEqual(levels, []string{"warning", "info", "error"}) {
		t.Fatalf("levels = %v (items %+v)", levels, d.Items)
	}
	if d.Items[0].URL != "https://wiki.servarr.com/radarr/system#indexers-are-unavailable-due-to-failures" {
		t.Fatalf("link = %q", d.Items[0].URL)
	}
	sameAsChecked(t, card(t, "radarr.health", u.srv.URL, `{"connection":"c1"}`), r.Value)
	if u.requests()[0].path != "/api/v3/health" {
		t.Fatalf("requests = %+v", u.requests())
	}
}

func TestBadResponses(t *testing.T) {
	for _, tt := range []struct {
		typ, path, body string
	}{
		{"radarr.queue", "/api/v3/queue", `{"totalRecords": 1}`},
		{"radarr.queue", "/api/v3/queue", `{"records": [1]}`},
		{"radarr.calendar", "/api/v3/calendar", `{"id": 1}`},
		{"radarr.calendar", "/api/v3/calendar", `[1]`},
		{"radarr.calendar", "/api/v3/calendar", `[{"title": 5}]`},
		{"radarr.health", "/api/v3/health", `[`},
	} {
		u := newUpstream(t)
		u.set(tt.path, tt.body)
		r := fetch(t, card(t, tt.typ, u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
		if r.Error == nil || r.Error.Code != integration.CodeInvalidResponse {
			t.Errorf("%s %s: error = %+v", tt.typ, tt.body, r.Error)
		}
	}
}

func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	c := conn(t, u.srv.URL+"/radarr")
	s := keyFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), c, New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/radarr/api/v3/system/status" || reqs[0].key != testKey {
		t.Fatalf("requests = %+v", reqs)
	}
	wrong := integration.Secret{Integration: "radarr", Origin: c.Origin, Value: "wrong", Rev: "1"}
	if info := f.TestConnection(context.Background(), New(), c, New().Manifest().Connection.Secret, &wrong); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("wrong key = %+v", info)
	}
}

func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                  secrets{},
		"secret for another service": secrets{"c1": {Integration: "sonarr", Origin: conn(t, u.srv.URL).Origin, Value: testKey, Rev: "1"}},
	} {
		for _, typ := range []string{"radarr.queue", "radarr.calendar", "radarr.health", "radarr.wanted", "radarr.disk"} {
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
		card(t, "radarr.queue", u.srv.URL, `{"connection":"c1","limit":99}`),
		card(t, "radarr.calendar", u.srv.URL, `{"connection":"c1","days":-1}`),
		card(t, "radarr.calendar", u.srv.URL, `{"connection":"c1","release":"bluray"}`),
		card(t, "radarr.queue", u.srv.URL, `[`),
		{Type: "radarr.health", Options: json.RawMessage(`{}`)},
		card(t, "radarr.other", u.srv.URL, `{}`),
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
