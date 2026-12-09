package tautulli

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

const testKey = "5e4d3c2b1a0f9e8d7c6b5a4f3e2d1c0b"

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
	method, path, rawQuery, key, accept string
	query                               url.Values
}

// upstream is a Tautulli made of fixtures. Every request must be a GET to
// /api/v2 (also under /tautulli) carrying the key in the header and nowhere
// in the URL.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu sync.Mutex
	// fixtures maps a command to its fixture file.
	fixtures map[string]string
	status   int
	// body, when set, replaces the fixture.
	body []byte
	seen []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, status: http.StatusOK, fixtures: map[string]string{
		"get_tautulli_info": "info.json", "get_activity": "activity.json",
		"get_history": "history.json", "get_recently_added": "recently-added.json",
	}}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("X-Api-Key"), r.Header.Get("Accept"), q})
	fixtures, status, body := u.fixtures, u.status, u.body
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("X-Api-Key"); got != testKey {
		u.t.Errorf("%s: X-Api-Key = %q, want the test key", r.URL.Path, got)
	}
	// The key is never in the URL, whatever the name of the parameter.
	if strings.Contains(r.URL.String(), testKey) || q.Has("apikey") || q.Has("api_key") {
		u.t.Errorf("the key is in the URL: %s", r.URL)
	}
	if r.URL.Path != "/api/v2" && r.URL.Path != "/tautulli/api/v2" {
		http.NotFound(w, r)
		return
	}
	if q.Get("cmd") == "pms_image_proxy" {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(fixture(u.t, "cover.jpg"))
		return
	}
	name, ok := fixtures[q.Get("cmd")]
	if !ok {
		u.t.Errorf("unexpected command %q", q.Get("cmd"))
		http.NotFound(w, r)
		return
	}
	if body == nil {
		body = fixture(u.t, name)
	}
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

func (u *upstream) set(f func(u *upstream)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(u)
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

func card(t *testing.T, cardType, rawURL, options string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: cardType, Options: json.RawMessage(options), Connection: &c}
}

// withKey stands in for the host's injector in tests that call Fetch
// directly.
type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Api-Key", testKey)
	return k.base.RoundTrip(r)
}

func env() integration.Env {
	return envAt(time.Now)
}

func envAt(now func() time.Time) integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	c.Transport = withKey{c.Transport}
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: now}
}

func code(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

// secrets is an in-memory integration.SecretSource.
type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "tautulli", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
}

func newFetcher(t *testing.T, src integration.SecretSource, now func() time.Time) (*integration.Registry, *integration.Fetcher) {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	return reg, integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src, Now: now})
}

func fetchThroughHost(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	_, f := newFetcher(t, src, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

func iso(unix int64) string { return time.Unix(unix, 0).UTC().Format(time.RFC3339) }

// AC1
func TestManifestIsValid(t *testing.T) {
	m := New().Manifest()
	if _, err := integration.NewRegistry(New()); err != nil {
		t.Fatal(err)
	}
	if m.ID != "tautulli" || m.Version != "1.0.0" || !m.Private {
		t.Errorf("manifest = %s %s private %v", m.ID, m.Version, m.Private)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Origin != "" ||
		len(c.Fields) != 1 || c.Fields[0].Key != "url" || c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "X-Api-Key"}
	if c.Secret == nil || *c.Secret != want {
		t.Errorf("secret = %+v, want a required header X-Api-Key", c.Secret)
	}
	type spec struct {
		view string
		stat bool
		ttl  time.Duration
		w, h int
	}
	wantCards := map[string]spec{
		"tautulli.activity":       {"progress", true, 30 * time.Second, 2, 2},
		"tautulli.history":        {"list", false, 5 * time.Minute, 2, 2},
		"tautulli.recently-added": {"posters", false, 10 * time.Minute, 4, 2},
	}
	if len(m.Cards) != len(wantCards) {
		t.Fatalf("cards = %+v", m.Cards)
	}
	for _, cs := range m.Cards {
		w, ok := wantCards[cs.Type]
		if !ok || cs.View != w.view || cs.Stat != w.stat || cs.TTL != w.ttl || cs.W != w.w || cs.H != w.h || cs.Private {
			t.Errorf("card %s = %+v, want %+v", cs.Type, cs, w)
		}
	}
	// Every text is in en and es, and there are no stray ones.
	for _, loc := range []string{"en", "es"} {
		texts := m.I18n[loc]
		keys := []string{c.LabelKey, c.Fields[0].LabelKey, c.Fields[0].HelpKey, c.Secret.LabelKey, c.Secret.HelpKey}
		for _, cs := range m.Cards {
			keys = append(keys, cs.LabelKey)
			for _, f := range cs.Fields {
				keys = append(keys, f.LabelKey, f.HelpKey)
				for _, ch := range f.Choices {
					keys = append(keys, ch.LabelKey)
				}
			}
		}
		for _, k := range keys {
			if k != "" && texts[k] == "" {
				t.Errorf("%s: no text for %q", loc, k)
			}
		}
	}
	if len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("en has %d texts, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
}

func TestOptionValidation(t *testing.T) {
	m := New().Manifest()
	byType := map[string]integration.CardSpec{}
	for _, cs := range m.Cards {
		byType[cs.Type] = cs
	}
	tests := []struct {
		cardType, opts string
		ok             bool
	}{
		{"tautulli.activity", `{"connection":"c1"}`, true},
		{"tautulli.activity", `{"connection":"c1","showUsers":true,"covers":false}`, true},
		{"tautulli.activity", `{"showUsers":true}`, false},
		{"tautulli.history", `{"connection":"c1","limit":25}`, true},
		{"tautulli.history", `{"connection":"c1","limit":26}`, false},
		{"tautulli.history", `{"connection":"c1","limit":0}`, false},
		{"tautulli.recently-added", `{"connection":"c1","kind":"artist","limit":24}`, true},
		{"tautulli.recently-added", `{"connection":"c1","kind":"books"}`, false},
		{"tautulli.recently-added", `{"connection":"c1","limit":25}`, false},
	}
	for _, tt := range tests {
		got := integration.CheckCardOptions(byType[tt.cardType], New(), json.RawMessage(tt.opts), "o")
		if (len(got) == 0) != tt.ok {
			t.Errorf("%s %s: problems = %v, want ok %v", tt.cardType, tt.opts, got, tt.ok)
		}
	}
}

// AC2
func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/tautulli/"} {
		u := newUpstream(t)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		reqs := u.requests()
		wantPath := strings.TrimSuffix(path, "/") + "/api/v2"
		if len(reqs) != 1 || reqs[0].path != wantPath || reqs[0].method != http.MethodGet ||
			!reflect.DeepEqual(reqs[0].query, url.Values{"cmd": {"get_tautulli_info"}}) {
			t.Errorf("%q: requests = %+v, want GET %s?cmd=get_tautulli_info", path, reqs, wantPath)
		}
	}
	tests := []struct {
		name   string
		status int
		fix    string
		body   string
		code   string
		upCode int
	}{
		{"result error with a key message", 200, "error-key.json", "", integration.CodeUpstreamUnauthorized, 0},
		{"missing key message", 200, "", `{"response":{"result":"error","message":"Missing API key","data":{}}}`, integration.CodeUpstreamUnauthorized, 0},
		{"401", 401, "error-key.json", "", integration.CodeUpstreamUnauthorized, 401},
		{"403", 403, "info.json", "", integration.CodeUpstreamUnauthorized, 403},
		{"result error, other message", 200, "", `{"response":{"result":"error","message":"Boom","data":{}}}`, integration.CodeInvalidResponse, 0},
		{"result error, no message", 200, "", `{"response":{"result":"error"}}`, integration.CodeInvalidResponse, 0},
		{"404", 404, "info.json", "", integration.CodeUpstreamStatus, 404},
		{"500", 500, "info.json", "", integration.CodeUpstreamStatus, 500},
		{"no data", 200, "", `{"response":{"result":"success","message":null}}`, integration.CodeInvalidResponse, 0},
		{"data is not an object", 200, "", `{"response":{"result":"success","data":[]}}`, integration.CodeInvalidResponse, 0},
		{"not JSON", 200, "", `<html>login</html>`, integration.CodeInvalidResponse, 0},
		{"no response", 200, "", `{}`, integration.CodeInvalidResponse, 0},
		{"body over 2 MiB", 200, "", `{"response":{"result":"success","data":{}}}` + strings.Repeat(" ", maxBodyBytes), integration.CodeInvalidResponse, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) {
				u.status = tt.status
				if tt.body != "" {
					u.body = []byte(tt.body)
				} else {
					u.fixtures["get_tautulli_info"] = tt.fix
				}
			})
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

func TestTestConnectionThroughHost(t *testing.T) {
	u := newUpstream(t)
	_, f := newFetcher(t, nil, nil)
	c := conn(t, u.srv.URL)
	s := keyFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), c, New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].key != testKey {
		t.Errorf("requests = %+v", reqs)
	}
	// A wrong key answered the Tautulli way is "the service rejected the key".
	u.set(func(u *upstream) { u.fixtures["get_tautulli_info"] = "error-key.json" })
	if info := f.TestConnection(context.Background(), New(), c, New().Manifest().Connection.Secret, &s); info == nil || info.Code != integration.CodeUpstreamUnauthorized {
		t.Errorf("wrong key: %+v", info)
	}
}

// AC2: without a key no request leaves.
func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                  secrets{},
		"secret for another origin":  keyFor(t, other.srv.URL),
		"secret for another service": secrets{"c1": {Integration: "aemet", Origin: conn(t, u.srv.URL).Origin, Value: testKey, Rev: "1"}},
	} {
		for _, ct := range []string{"tautulli.activity", "tautulli.history", "tautulli.recently-added"} {
			r := fetchThroughHost(t, card(t, ct, u.srv.URL, `{"connection":"c1"}`), src)
			if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
				t.Errorf("%s %s: error = %+v, want missing_secret", name, ct, r.Error)
			}
		}
	}
	if reqs := append(u.requests(), other.requests()...); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

func TestActivity(t *testing.T) {
	u := newUpstream(t)
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	v, err := New().Fetch(context.Background(), card(t, "tautulli.activity", u.srv.URL, `{"connection":"c1"}`), envAt(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	if v.Stat == nil || v.Stat.Value != "3" || v.Stat.Label != "" {
		t.Errorf("stat = %+v", v.Stat)
	}
	var got progressData
	if err := json.Unmarshal(v.Data, &got); err != nil {
		t.Fatal(err)
	}
	p := func(n int64) *int64 { return &n }
	want := []progressItem{
		// Playing: 6000 s long, 2520 s in, so 3480 s left.
		{Title: "The Lantern Keeper", Subtitle: "Plex for Android (TV)", Progress: p(42), State: "active",
			ETA: now.Add(3480 * time.Second).Format(time.RFC3339), Image: "card-image:rk-1001", Shape: "poster"},
		// Paused: no eta; the show's poster, not the episode's.
		{Title: "Harbor Lights - The Fog Bell", Subtitle: "Plex Web", Progress: p(63), State: "paused",
			Image: "card-image:rk-2001", Shape: "poster"},
		// Buffering counts as active but has no eta; the album's square cover.
		{Title: "Sand Choir - Low Tide", Subtitle: "Plexamp", Progress: p(10), State: "active",
			Image: "card-image:rks-3002", Shape: "square"},
	}
	if !reflect.DeepEqual(got.Items, want) {
		gj, _ := json.Marshal(got.Items)
		wj, _ := json.Marshal(want)
		t.Errorf("items =\n%s\nwant\n%s", gj, wj)
	}
	// No user or player name anywhere without showUsers.
	for _, name := range []string{"ana", "ben", "cleo", "Living room TV", "Chrome", "Pixel 8", "login"} {
		if strings.Contains(string(v.Data), name) {
			t.Errorf("value holds %q without showUsers: %s", name, v.Data)
		}
	}
	checked, err := integration.CheckValueWith("progress", true, v, New().Manifest().I18n["en"])
	if err != nil {
		t.Fatalf("CheckValueWith: %v", err)
	}
	if string(checked.Data) != string(v.Data) || checked.Stat == nil || *checked.Stat != *v.Stat {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
	}

	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != "/api/v2" || reqs[0].accept != "application/json" ||
		!reflect.DeepEqual(reqs[0].query, url.Values{"cmd": {"get_activity"}}) {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestActivityShowUsersAndCovers(t *testing.T) {
	u := newUpstream(t)
	c := card(t, "tautulli.activity", u.srv.URL, `{"connection":"c1","showUsers":true,"covers":false}`)
	v, err := New().Fetch(context.Background(), c, env())
	if err != nil {
		t.Fatal(err)
	}
	var got progressData
	if err := json.Unmarshal(v.Data, &got); err != nil {
		t.Fatal(err)
	}
	subs := []string{got.Items[0].Subtitle, got.Items[1].Subtitle, got.Items[2].Subtitle}
	if !reflect.DeepEqual(subs, []string{"ana · Living room TV", "ben · Chrome", "cleo · Pixel 8"}) {
		t.Errorf("subtitles = %q", subs)
	}
	// With covers off there is no image key and no shape.
	if s := string(v.Data); strings.Contains(s, "image") || strings.Contains(s, "shape") || strings.Contains(s, "card-image") {
		t.Errorf("covers off, value = %s", s)
	}
	if _, err := integration.CheckValueWith("progress", true, v, nil); err != nil {
		t.Fatal(err)
	}
}

func TestActivityEmptyAndLimits(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.fixtures["get_activity"] = "activity-empty.json" })
	v, err := New().Fetch(context.Background(), card(t, "tautulli.activity", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != `{"items":[]}` || v.Stat == nil || v.Stat.Value != "0" {
		t.Errorf("value = %s %+v", v.Data, v.Stat)
	}
	if _, err := integration.CheckValueWith("progress", true, v, nil); err != nil {
		t.Fatal(err)
	}
	// No sessions array is an invalid answer.
	u.set(func(u *upstream) { u.body = []byte(`{"response":{"result":"success","data":{"stream_count":"1"}}}`) })
	_, err = New().Fetch(context.Background(), card(t, "tautulli.activity", u.srv.URL, `{"connection":"c1"}`), env())
	if c, _ := code(err); c != integration.CodeInvalidResponse {
		t.Errorf("err = %v", err)
	}
}

func TestToProgressItem(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		in   session
		want progressItem
		ok   bool
	}{
		{"title falls back to title", session{Title: "Solo", State: "playing"}, progressItem{Title: "Solo", State: "active"}, true},
		{"no title", session{State: "playing"}, progressItem{}, false},
		{"progress rounds and clamps", session{FullTitle: "A", ProgressPct: "99.6"}, progressItem{Title: "A", Progress: ptr(100)}, true},
		{"progress above 100", session{FullTitle: "A", ProgressPct: "250"}, progressItem{Title: "A", Progress: ptr(100)}, true},
		{"progress below 0", session{FullTitle: "A", ProgressPct: "-4"}, progressItem{Title: "A", Progress: ptr(0)}, true},
		{"progress not a number", session{FullTitle: "A", ProgressPct: "n/a"}, progressItem{Title: "A"}, true},
		{"an unknown state is left out", session{FullTitle: "A", State: "stopped"}, progressItem{Title: "A"}, true},
		{"eta over a week is left out", session{FullTitle: "A", State: "playing", Duration: "999999999999", ViewOffset: "0"},
			progressItem{Title: "A", State: "active"}, true},
		{"offset past the end has no eta", session{FullTitle: "A", State: "playing", Duration: "1000", ViewOffset: "5000"},
			progressItem{Title: "A", State: "active"}, true},
		{"movie with a bad key has no cover", session{FullTitle: "A", MediaType: "movie", RatingKey: "../x"}, progressItem{Title: "A"}, true},
		{"episode without the show key has no cover", session{FullTitle: "A", MediaType: "episode", RatingKey: "5"}, progressItem{Title: "A"}, true},
		{"track without the album key has no cover", session{FullTitle: "A", MediaType: "track", RatingKey: "5"}, progressItem{Title: "A"}, true},
		{"clip uses its own key", session{FullTitle: "A", MediaType: "clip", RatingKey: "5"},
			progressItem{Title: "A", Image: "card-image:rk-5", Shape: "poster"}, true},
	}
	for _, tt := range tests {
		got, ok := toProgressItem(tt.in, false, true, now)
		if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
			gj, _ := json.Marshal(got)
			wj, _ := json.Marshal(tt.want)
			t.Errorf("%s: got %s %v, want %s %v", tt.name, gj, ok, wj, tt.ok)
		}
	}
}

func ptr(n int64) *int64 { return &n }

// AC4
func TestHistory(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), card(t, "tautulli.history", u.srv.URL+"/", `{"connection":"c1","limit":3}`), env())
	if err != nil {
		t.Fatal(err)
	}
	reqs := u.requests()
	wantQuery := url.Values{"cmd": {"get_history"}, "length": {"3"}, "order_column": {"date"}, "order_dir": {"desc"}}
	if len(reqs) != 1 || reqs[0].method != http.MethodGet || !reflect.DeepEqual(reqs[0].query, wantQuery) {
		t.Fatalf("requests = %+v", reqs)
	}
	var got listData
	if err := json.Unmarshal(v.Data, &got); err != nil {
		t.Fatal(err)
	}
	base := u.srv.URL
	want := []listItem{
		{Title: "The Lantern Keeper", Time: iso(1796700123), Source: "97%", URL: base + "/info?rating_key=1001"},
		// stopped is 0: the time falls back to date; the percent rounds.
		{Title: "Harbor Lights - The Fog Bell", Time: iso(1796690000), Source: "46%", URL: base + "/info?rating_key=2005"},
		// no rating key: no link
		{Title: "Sand Choir - Low Tide", Time: iso(1796680500), Source: "100%"},
	}
	if !reflect.DeepEqual(got.Items, want) {
		gj, _ := json.Marshal(got.Items)
		wj, _ := json.Marshal(want)
		t.Errorf("items =\n%s\nwant\n%s", gj, wj)
	}
	for _, name := range []string{"ana", "ben", "cleo"} {
		if strings.Contains(string(v.Data), name) {
			t.Errorf("value holds %q without showUsers", name)
		}
	}
	checked, err := integration.CheckValueWith("list", false, v, New().Manifest().I18n["en"])
	if err != nil {
		t.Fatal(err)
	}
	if string(checked.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
	}
}

func TestHistoryDefaultsShowUsersAndSkips(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), card(t, "tautulli.history", u.srv.URL+"/tautulli", `{"connection":"c1","showUsers":true}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if got := u.requests()[0].query.Get("length"); got != "10" {
		t.Errorf("default length = %q, want 10", got)
	}
	var got listData
	if err := json.Unmarshal(v.Data, &got); err != nil {
		t.Fatal(err)
	}
	// Four rows, the one without a title is skipped.
	if len(got.Items) != 3 || got.Items[0].Summary != "ana" || got.Items[1].Summary != "ben" || got.Items[2].Summary != "cleo" {
		t.Errorf("items = %+v", got.Items)
	}
	if want := u.srv.URL + "/tautulli/info?rating_key=1001"; got.Items[0].URL != want {
		t.Errorf("link = %q, want %q", got.Items[0].URL, want)
	}
	// At most limit items even if Tautulli sends more.
	v, err = New().Fetch(context.Background(), card(t, "tautulli.history", u.srv.URL+"/tautulli", `{"connection":"c1","limit":1}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(v.Data, &got); err != nil || len(got.Items) != 1 {
		t.Errorf("limit 1: %s", v.Data)
	}
}

// AC5
func TestRecentlyAdded(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), card(t, "tautulli.recently-added", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	reqs := u.requests()
	if len(reqs) != 1 || !reflect.DeepEqual(reqs[0].query, url.Values{"cmd": {"get_recently_added"}, "count": {"12"}}) {
		t.Fatalf("requests = %+v (no media_type for all)", reqs)
	}
	var got posterData
	if err := json.Unmarshal(v.Data, &got); err != nil {
		t.Fatal(err)
	}
	base := u.srv.URL
	want := []posterItem{
		{Title: "The Lantern Keeper", Subtitle: "2025", Time: iso(1796700000), URL: base + "/info?rating_key=1001",
			Image: "card-image:rk-1001", Shape: "poster"},
		{Title: "Harbor Lights", Subtitle: "The Fog Bell", Time: iso(1796690000), URL: base + "/info?rating_key=2005",
			Image: "card-image:rk-2001", Shape: "poster"},
		{Title: "Harbor Lights", Subtitle: "Season 2", Time: iso(1796680000), URL: base + "/info?rating_key=2002",
			Image: "card-image:rk-2002", Shape: "poster"},
		{Title: "Quiet Tides", Subtitle: "Sand Choir", Time: iso(1796670000), URL: base + "/info?rating_key=3002",
			Image: "card-image:rks-3002", Shape: "square"},
	}
	if !reflect.DeepEqual(got.Items, want) {
		gj, _ := json.Marshal(got.Items)
		wj, _ := json.Marshal(want)
		t.Errorf("items =\n%s\nwant\n%s", gj, wj)
	}
	checked, err := integration.CheckValueWith("posters", false, v, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(checked.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
	}
}

func TestRecentlyAddedRequest(t *testing.T) {
	for _, tt := range []struct{ opts, count, kind string }{
		{`{"connection":"c1","kind":"movie","limit":3}`, "3", "movie"},
		{`{"connection":"c1","kind":"show","limit":24}`, "24", "show"},
		{`{"connection":"c1","kind":"artist"}`, "12", "artist"},
		{`{"connection":"c1","kind":"all","limit":5}`, "5", ""},
	} {
		u := newUpstream(t)
		if _, err := New().Fetch(context.Background(), card(t, "tautulli.recently-added", u.srv.URL, tt.opts), env()); err != nil {
			t.Fatal(err)
		}
		q := u.requests()[0].query
		if q.Get("count") != tt.count || q.Get("media_type") != tt.kind || q.Has("media_type") != (tt.kind != "") {
			t.Errorf("%s: query = %v", tt.opts, q)
		}
	}
}

func TestToPosterItem(t *testing.T) {
	tests := []struct {
		name string
		in   addedRow
		want posterItem
		ok   bool
	}{
		{"movie without a year", addedRow{MediaType: "movie", Title: "A", RatingKey: "7"},
			posterItem{Title: "A", Shape: "poster", Image: "card-image:rk-7"}, true},
		{"show", addedRow{MediaType: "show", Title: "S", RatingKey: "8", Year: "2020"},
			posterItem{Title: "S", Subtitle: "2020", Shape: "poster", Image: "card-image:rk-8"}, true},
		{"artist", addedRow{MediaType: "artist", Title: "Sand Choir", RatingKey: "9"},
			posterItem{Title: "Sand Choir", Shape: "square", Image: "card-image:rks-9"}, true},
		{"track", addedRow{MediaType: "track", Title: "Low Tide", ParentTitle: "Quiet Tides", GrandTitle: "Sand Choir", RatingKey: "10", ParentRating: "11"},
			posterItem{Title: "Low Tide", Subtitle: "Sand Choir", Shape: "square", Image: "card-image:rks-11"}, true},
		{"episode without the show key", addedRow{MediaType: "episode", Title: "Pilot", GrandTitle: "Show", RatingKey: "12"},
			posterItem{Title: "Show", Subtitle: "Pilot", Shape: "poster"}, true},
		{"unknown type", addedRow{MediaType: "photo", Title: "P", RatingKey: "12"}, posterItem{Title: "P"}, true},
		{"bad key", addedRow{MediaType: "movie", Title: "A", RatingKey: "0123"}, posterItem{Title: "A", Shape: "poster"}, true},
		{"huge key", addedRow{MediaType: "movie", Title: "A", RatingKey: "12345678901"}, posterItem{Title: "A", Shape: "poster"}, true},
		{"no title", addedRow{MediaType: "movie", RatingKey: "7"}, posterItem{}, false},
		{"bad time", addedRow{MediaType: "movie", Title: "A", AddedAt: "soon"}, posterItem{Title: "A", Shape: "poster"}, true},
	}
	for _, tt := range tests {
		got, ok := toPosterItem(tt.in, nil)
		if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
			gj, _ := json.Marshal(got)
			wj, _ := json.Marshal(tt.want)
			t.Errorf("%s: got %s %v, want %s %v", tt.name, gj, ok, wj, tt.ok)
		}
	}
}

// AC7
func TestFetchErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		fix    string
		code   string
		upCode int
	}{
		{"401", 401, "", "info.json", integration.CodeUpstreamUnauthorized, 401},
		{"403", 403, "", "info.json", integration.CodeUpstreamUnauthorized, 403},
		{"result error with a key message", 200, "", "error-key.json", integration.CodeUpstreamUnauthorized, 0},
		{"404", 404, "", "info.json", integration.CodeUpstreamStatus, 404},
		{"500", 500, "", "info.json", integration.CodeUpstreamStatus, 500},
		{"429", 429, "", "info.json", integration.CodeUpstreamRateLimited, 429},
		{"result error, other message", 200, `{"response":{"result":"error","message":"Boom"}}`, "", integration.CodeInvalidResponse, 0},
		{"body over 2 MiB", 200, `{"response":{"result":"success","data":{"sessions":[]}}}` + strings.Repeat(" ", maxBodyBytes), "", integration.CodeInvalidResponse, 0},
		{"not JSON", 200, `<html></html>`, "", integration.CodeInvalidResponse, 0},
		{"no response.data", 200, `{"response":{"result":"success"}}`, "", integration.CodeInvalidResponse, 0},
		{"null data", 200, `{"response":{"result":"success","data":null}}`, "", integration.CodeInvalidResponse, 0},
		{"data of the wrong shape", 200, `{"response":{"result":"success","data":"x"}}`, "", integration.CodeInvalidResponse, 0},
		{"a number that is an object", 200, `{"response":{"result":"success","data":{"sessions":[{"progress_percent":{}}]}}}`, "", integration.CodeInvalidResponse, 0},
	}
	for _, ct := range []string{"tautulli.activity", "tautulli.history", "tautulli.recently-added"} {
		for _, tt := range tests {
			t.Run(ct+" "+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				u.set(func(u *upstream) {
					u.status = tt.status
					if tt.body != "" {
						u.body = []byte(tt.body)
					} else {
						for cmd := range u.fixtures {
							u.fixtures[cmd] = tt.fix
						}
					}
				})
				_, err := New().Fetch(context.Background(), card(t, ct, u.srv.URL, `{"connection":"c1"}`), env())
				if c, s := code(err); c != tt.code || s != tt.upCode {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
				}
			})
		}
	}
}

func TestNotConfigured(t *testing.T) {
	for _, tt := range []struct{ cardType, opts string }{
		{"tautulli.history", `{"connection":"c1","limit":99}`},
		{"tautulli.recently-added", `{"connection":"c1","kind":"books"}`},
		{"tautulli.recently-added", `{"connection":"c1","limit":99}`},
		{"tautulli.other", `{}`},
		{"tautulli.activity", `[`},
	} {
		u := newUpstream(t)
		_, err := New().Fetch(context.Background(), card(t, tt.cardType, u.srv.URL, tt.opts), env())
		if c, _ := code(err); c != integration.CodeNotConfigured {
			t.Errorf("%s %s: err = %v", tt.cardType, tt.opts, err)
		}
		if len(u.requests()) != 0 {
			t.Errorf("%s %s: a request was sent", tt.cardType, tt.opts)
		}
	}
	if _, err := New().Fetch(context.Background(), integration.Card{Type: "tautulli.activity", Options: json.RawMessage(`{}`)}, env()); err == nil {
		t.Error("a card without a connection was fetched")
	}
}

// Every request is a GET (the fake server fails the test otherwise); a
// redirect to another host carries no key.
func TestRedirectToAnotherHostCarriesNoKey(t *testing.T) {
	var mu sync.Mutex
	var foreign []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, key: r.Header.Get("X-Api-Key")})
		mu.Unlock()
		_, _ = w.Write(fixture(t, "activity-empty.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/api/v2?"+r.URL.RawQuery, http.StatusFound)
	})
	r := fetchThroughHost(t, card(t, "tautulli.activity", u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0].method != http.MethodGet || foreign[0].key != "" {
		t.Fatalf("other host saw %+v, want one GET without the key", foreign)
	}
}

// The key never reaches a value, an error, a link or a log line the user can
// see, even when Tautulli echoes it back in a message.
func TestKeyNeverLeaks(t *testing.T) {
	u := newUpstream(t)
	src := keyFor(t, u.srv.URL)
	for _, ct := range []string{"tautulli.activity", "tautulli.history", "tautulli.recently-added"} {
		r := fetchThroughHost(t, card(t, ct, u.srv.URL, `{"connection":"c1","showUsers":true}`), src)
		if r.Error != nil || r.Value == nil {
			t.Fatalf("%s: result = %+v", ct, r)
		}
		b, _ := json.Marshal(r)
		if strings.Contains(string(b), testKey) {
			t.Errorf("%s: the result holds the key: %s", ct, b)
		}
	}
	// Tautulli echoes the key in its message and in the body of a failure.
	for _, body := range []string{
		`{"response":{"result":"error","message":"Invalid apikey ` + testKey + `","data":{}}}`,
		`{"response":{"result":"error","message":"Boom ` + testKey + `","data":{}}}`,
		`{"response":{"result":"success","data":"` + testKey + `"}}`,
	} {
		u.set(func(u *upstream) { u.body = []byte(body) })
		r := fetchThroughHost(t, card(t, "tautulli.activity", u.srv.URL, `{"connection":"c1"}`), src)
		if r.Error == nil {
			t.Fatalf("%s: no error", body)
		}
		b, _ := json.Marshal(r)
		if strings.Contains(string(b), testKey) {
			t.Errorf("an error holds the key: %s", b)
		}
		_, err := New().Fetch(context.Background(), card(t, "tautulli.activity", u.srv.URL, `{"connection":"c1"}`), env())
		if err == nil || strings.Contains(err.Error(), testKey) {
			t.Errorf("Fetch error = %v", err)
		}
	}
	// A refused request: the transport error names the URL, which has no key.
	u.srv.Close()
	_, err := New().Fetch(context.Background(), card(t, "tautulli.activity", u.srv.URL, `{"connection":"c1"}`), env())
	if err == nil || strings.Contains(err.Error(), testKey) {
		t.Errorf("transport error = %v", err)
	}
}
