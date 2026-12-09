package lidarr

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

const testKey = "5c4d3e2f1a0b9c8d7e6f5a4b3c2d1e0f"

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

// upstream is a Lidarr made of the fixtures, also under the /lidarr URL
// Base. Every request must be a GET.
type upstream struct {
	srv *httptest.Server
	// remote stands for MusicBrainz, fanart and the like: the fixtures point
	// their image addresses at it and it must never be asked (ADR 0061 Q5 = A).
	remote      *httptest.Server
	remoteAsked atomic.Int64

	mu   sync.Mutex
	seen []request
	body map[string][]byte // overrides of the fixtures, by path
}

var routes = map[string]string{
	"/api/v1/system/status":  "system-status.json",
	"/api/v1/health":         "health.json",
	"/api/v1/queue":          "queue.json",
	"/api/v1/calendar":       "calendar.json",
	"/api/v1/wanted/missing": "wanted-missing.json",
	"/api/v1/wanted/cutoff":  "wanted-cutoff.json",
	"/api/v1/rootfolder":     "rootfolder.json",
	"/api/v1/diskspace":      "diskspace.json",
}

// testJPEG has the first bytes of a JPEG: the host only checks magic bytes.
var testJPEG = []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00\xFF\xD9")

// coverPath is a cover path of the app: /api/v1/mediacover/album/<id>/cover-500.jpg.
var coverPath = regexp.MustCompile(`^/api/v1/mediacover/album/[1-9][0-9]*/cover-500\.jpg$`)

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
		if coverPath.MatchString(strings.TrimPrefix(r.URL.Path, "/lidarr")) {
			if r.URL.RawQuery != "" {
				t.Errorf("cover request has a query: %s", r.URL.RawQuery)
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
		name, ok := routes[strings.TrimPrefix(r.URL.Path, "/lidarr")]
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
	return secrets{"c1": {Integration: "lidarr", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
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
		"lidarr.queue":    {"progress", true, 30 * time.Second},
		"lidarr.calendar": {"list", false, 30 * time.Minute},
		"lidarr.health":   {"list", true, 5 * time.Minute},
		"lidarr.wanted":   {"counts", true, 10 * time.Minute},
		"lidarr.disk":     {"status", false, 10 * time.Minute},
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
	if m.ID != "lidarr" || m.Connection.Secret.Name != "X-Api-Key" {
		t.Fatalf("manifest = %s %+v", m.ID, m.Connection.Secret)
	}

	for _, tt := range []struct {
		typ, opts string
		ok        bool
	}{
		{"lidarr.calendar", `{"connection":"c1","days":30,"limit":50}`, true},
		{"lidarr.calendar", `{"connection":"c1","days":31}`, false},
		{"lidarr.queue", `{"connection":"c1","limit":0}`, false},
		{"lidarr.queue", `{"limit":5}`, false},
		{"lidarr.health", `{"connection":"c1"}`, true},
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
	if m.I18n["en"]["queue"] != "Lidarr: queue" || m.I18n["es"]["calendar"] != "Lidarr: calendario" || m.I18n["es"]["connection"] != "Servidor Lidarr" {
		t.Fatalf("names = %q, %q, %q", m.I18n["en"]["queue"], m.I18n["es"]["calendar"], m.I18n["es"]["connection"])
	}
}

const (
	lanterns = "0f1e2d3c-4b5a-4968-8776-a5b4c3d2e1f0"
	copper   = "3c4d5e6f-7081-4293-a4b5-c6d7e8f90a1b"
)

func TestQueue(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "lidarr.queue", u.srv.URL+"/lidarr/", `{"connection":"c1","limit":10}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].path != "/lidarr/api/v1/queue" || reqs[0].key != testKey || reqs[0].method != http.MethodGet {
		t.Fatalf("requests = %+v", reqs)
	}
	q := reqs[0].query
	if q.Get("page") != "1" || q.Get("pageSize") != "10" || q.Get("includeArtist") != "true" || q.Get("includeAlbum") != "true" || len(q) != 4 {
		t.Fatalf("query = %v", q)
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "6" {
		t.Fatalf("stat = %+v; want totalRecords", r.Value.Stat)
	}
	var d arr.ProgressData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	pct := func(p int64) *int64 { return &p }
	base := u.srv.URL + "/lidarr"
	want := []arr.ProgressItem{
		{Title: "Harbor Songs", Subtitle: "The Lanterns", URL: base + "/artist/" + lanterns, Progress: pct(75), State: "active", ETA: "2026-12-08T10:34:10Z", Image: "card-image:album-11", Shape: "square"},
		// No artist on the record: the album's own.
		{Title: "Low Tide EP", Subtitle: "Copper Choir", URL: base + "/artist/" + copper, Progress: pct(25), State: "paused", Image: "card-image:album-21", Shape: "square"},
		// Lidarr does not know the album: the release title stays.
		{Title: "Various.Artists-Unknown.Mix-2026-FLAC", Progress: pct(0), State: "queued"},
		{Title: "Night Ferry Sessions", Subtitle: "The Lanterns", URL: base + "/artist/" + lanterns, Progress: pct(100), State: "error", Summary: "Album match is not close enough: 62%", Image: "card-image:album-12", Shape: "square"},
		// downloadFailed is an error; an id that is not a MusicBrainz id gives no link.
		{Title: "Harvest", Subtitle: "Glass Orchard", Progress: pct(50), State: "error", Summary: "Download failed", Image: "card-image:album-31", Shape: "square"},
	}
	if !reflect.DeepEqual(d.Items, want) {
		got, _ := json.Marshal(d.Items)
		w, _ := json.Marshal(want)
		t.Fatalf("items =\n%s\nwant\n%s", got, w)
	}
	sameAsChecked(t, card(t, "lidarr.queue", u.srv.URL+"/lidarr", `{"connection":"c1"}`), r.Value)
}

func TestCalendar(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "lidarr.calendar", u.srv.URL, `{"connection":"c1","days":5}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	req := u.requests()[0]
	if req.path != "/api/v1/calendar" || req.query.Get("start") != "2026-12-08T10:30:00Z" || req.query.Get("end") != "2026-12-13T10:30:00Z" ||
		req.query.Get("unmonitored") != "false" || req.query.Get("includeArtist") != "true" || len(req.query) != 4 {
		t.Fatalf("request = %+v", req)
	}
	if r.Value.Stat != nil {
		t.Fatalf("stat = %+v; the calendar has none", r.Value.Stat)
	}
	var d arr.ListData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	want := []arr.ListItem{
		// An upper-case id is not the one Lidarr's web route uses: no link.
		{Title: "Low Tide Live", Source: "Copper Choir", Time: "2026-12-09T00:00:00Z", Image: "card-image:album-22", Shape: "square"},
		{Title: "Harbor Songs II", Source: "The Lanterns", Time: "2026-12-11T00:00:00Z", URL: u.srv.URL + "/artist/" + lanterns, Image: "card-image:album-13", Shape: "square"},
		// No artist embedded: the album title alone.
		{Title: "Untitled Sessions", Time: "2026-12-12T00:00:00Z", Image: "card-image:album-41", Shape: "square"},
	}
	if !reflect.DeepEqual(d.Items, want) {
		t.Fatalf("items =\n%+v\nwant\n%+v", d.Items, want)
	}
	sameAsChecked(t, card(t, "lidarr.calendar", u.srv.URL, `{"connection":"c1","days":5}`), r.Value)

	v, err := direct(t, card(t, "lidarr.calendar", u.srv.URL, `{"connection":"c1","limit":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(v.Data), `"title"`); n != 1 || !strings.Contains(string(v.Data), "Low Tide Live") {
		t.Fatalf("limit 1 = %s", v.Data)
	}
	if end := u.requests()[2].query.Get("end"); end != "2026-12-15T10:30:00Z" {
		t.Fatalf("default end = %s", end)
	}
}

func TestArtistLink(t *testing.T) {
	base, _ := url.Parse("http://lidarr.lan:8686/music")
	for id, want := range map[string]string{
		lanterns:                                "http://lidarr.lan:8686/music/artist/" + lanterns,
		"0F1E2D3C-4B5A-4968-8776-A5B4C3D2E1F0":  "",
		"0f1e2d3c4b5a49688776a5b4c3d2e1f0":      "",
		"0f1e2d3c-4b5a-4968-8776-a5b4c3d2e1f0/": "",
		"../system/backup":                      "",
		"":                                      "",
	} {
		if got := artistLink(base, &artist{ForeignArtistID: id}); got != want {
			t.Errorf("%q → %q, want %q", id, got, want)
		}
	}
	if artistLink(nil, &artist{ForeignArtistID: lanterns}) != "" || artistLink(base, nil) != "" {
		t.Fatal("nil base or artist must give no link")
	}
}

func TestHealth(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "lidarr.health", u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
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
	sameAsChecked(t, card(t, "lidarr.health", u.srv.URL, `{"connection":"c1"}`), r.Value)
	if u.requests()[0].path != "/api/v1/health" {
		t.Fatalf("requests = %+v", u.requests())
	}
}

func TestBadResponses(t *testing.T) {
	for _, tt := range []struct {
		typ, path, body string
	}{
		{"lidarr.queue", "/api/v1/queue", `{"totalRecords": 1}`},
		{"lidarr.queue", "/api/v1/queue", `{"records": ["x"]}`},
		{"lidarr.calendar", "/api/v1/calendar", `null`},
		{"lidarr.calendar", "/api/v1/calendar", `[{"artist": []}]`},
		{"lidarr.health", "/api/v1/health", `{}`},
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
	c := conn(t, u.srv.URL+"/lidarr")
	s := keyFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), c, New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/lidarr/api/v1/system/status" || reqs[0].key != testKey {
		t.Fatalf("requests = %+v", reqs)
	}
	wrong := integration.Secret{Integration: "lidarr", Origin: c.Origin, Value: "wrong", Rev: "1"}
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
		for _, typ := range []string{"lidarr.queue", "lidarr.calendar", "lidarr.health", "lidarr.wanted", "lidarr.disk"} {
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
		card(t, "lidarr.queue", u.srv.URL, `{"connection":"c1","limit":99}`),
		card(t, "lidarr.calendar", u.srv.URL, `{"connection":"c1","days":31}`),
		card(t, "lidarr.queue", u.srv.URL, `[`),
		{Type: "lidarr.health", Options: json.RawMessage(`{}`)},
		card(t, "lidarr.other", u.srv.URL, `{}`),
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
