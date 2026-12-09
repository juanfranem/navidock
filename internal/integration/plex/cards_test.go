package plex

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func ts(sec int64) string { return time.Unix(sec, 0).UTC().Format(time.RFC3339) }

func progressOf(t *testing.T, v integration.Value) []progressItem {
	t.Helper()
	var d progressData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func postersOf(t *testing.T, v integration.Value) []posterItem {
	t.Helper()
	var d posterData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

// AC4
func TestNowPlayingMapping(t *testing.T) {
	u := newUpstream(t)
	p := func(n int64) *int64 { return &n }
	want := func(subs ...string) []progressItem {
		return []progressItem{
			{Title: "The Lantern Keeper", Subtitle: subs[0], Progress: p(25), State: "active", ETA: "2026-12-08T11:30:00Z",
				Image: "card-image:p-101-1760000101", Shape: "poster"},
			{Title: "Harbor Lights", Subtitle: subs[1], Progress: p(40), State: "paused",
				Image: "card-image:p-200-1760000200", Shape: "poster"}, // the show's poster
			{Title: "Low Tide", Subtitle: subs[2], Progress: p(25), State: "active",
				Image: "card-image:s-301-1760000301", Shape: "square"}, // the album's cover
		}
	}
	tests := []struct {
		name, options string
		want          []progressItem
	}{
		{"names hidden by default", `{"connection":"c1"}`,
			want("Plex for Android", "S02E05 · The Fog Bell · Plex Web", "The Paper Moons · Plexamp")},
		{"names hidden when off", `{"connection":"c1","showUsers":false}`,
			want("Plex for Android", "S02E05 · The Fog Bell · Plex Web", "The Paper Moons · Plexamp")},
		{"names shown when on", `{"connection":"c1","showUsers":true}`,
			want("alice · Living Room TV", "S02E05 · The Fog Bell · bob · Chrome", "The Paper Moons · alice · Phone")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := New().Fetch(context.Background(), cardOf(t, "plex.now-playing", u.srv.URL, tt.options), env())
			if err != nil {
				t.Fatal(err)
			}
			if got := progressOf(t, v); !reflect.DeepEqual(got, tt.want) {
				gj, _ := json.Marshal(got)
				wj, _ := json.Marshal(tt.want)
				t.Errorf("items =\n%s\nwant\n%s", gj, wj)
			}
			if v.Stat == nil || *v.Stat != (integration.Stat{Value: "3"}) {
				t.Errorf("stat = %+v", v.Stat)
			}
			checked(t, "plex.now-playing", v)
			if _, err := integration.CheckValue("progress", true, v); err != nil {
				t.Error(err)
			}
			if !strings.Contains(tt.options, "true") {
				for _, private := range []string{"alice", "bob", "Living Room", "Chrome", "Phone", "192.168", "avatar", "plex.tv"} {
					if strings.Contains(string(v.Data), private) {
						t.Errorf("value contains %q with showUsers off: %s", private, v.Data)
					}
				}
			}
			if strings.Contains(string(v.Data), testToken) {
				t.Error("the token is in the value")
			}
		})
	}
	reqs := u.requests()
	if len(reqs) != 3 {
		t.Fatalf("requests = %d, want 3", len(reqs))
	}
	if reqs[0].path != "/status/sessions" || reqs[0].method != http.MethodGet {
		t.Errorf("request = %+v", reqs[0])
	}
}

// AC4: with covers off the value has no image key at all.
func TestNowPlayingCovers(t *testing.T) {
	u := newUpstream(t)
	for _, tt := range []struct {
		options string
		images  int
	}{{`{"connection":"c1"}`, 3}, {`{"connection":"c1","covers":true}`, 3}, {`{"connection":"c1","covers":false}`, 0}} {
		v, err := New().Fetch(context.Background(), cardOf(t, "plex.now-playing", u.srv.URL, tt.options), env())
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(v.Data), `"image"`); n != tt.images {
			t.Errorf("%s: %d images in %s, want %d", tt.options, n, v.Data, tt.images)
		}
		if tt.images == 0 && (strings.Contains(string(v.Data), "shape") || strings.Contains(string(v.Data), "card-image")) {
			t.Errorf("covers off left a trace: %s", v.Data)
		}
	}
}

func TestNowPlayingEmpty(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.files["/status/sessions"] = fixture(t, "sessions-empty.json") })
	v, err := New().Fetch(context.Background(), cardOf(t, "plex.now-playing", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != `{"items":[]}` || v.Stat == nil || v.Stat.Value != "0" {
		t.Errorf("value = %s %+v", v.Data, v.Stat)
	}
	checked(t, "plex.now-playing", v)
}

func TestSessionEdgeCases(t *testing.T) {
	i := func(n int) *int { return &n }
	l := func(n int64) *int64 { return &n }
	m := func(typ, state string, off, dur *int64) metadata {
		x := metadata{Type: typ, Title: "T", ViewOffset: off, Duration: dur}
		x.Player.State, x.Player.Product = state, "App"
		return x
	}
	tests := []struct {
		name string
		in   metadata
		want progressItem
		ok   bool
	}{
		{"no duration: no bar", m("movie", "playing", l(5), nil), progressItem{Title: "T", Subtitle: "App", State: "active"}, true},
		{"zero duration", m("movie", "playing", l(5), l(0)), progressItem{Title: "T", Subtitle: "App", State: "active"}, true},
		{"offset past the end is clamped", m("movie", "paused", l(900), l(100)), progressItem{Title: "T", Subtitle: "App", State: "paused", Progress: l(100)}, true},
		{"negative offset", m("movie", "paused", l(-5), l(100)), progressItem{Title: "T", Subtitle: "App", State: "paused", Progress: l(0)}, true},
		{"no offset yet", m("movie", "buffering", nil, l(100)), progressItem{Title: "T", Subtitle: "App", State: "active", Progress: l(0)}, true},
		{"rounded", m("movie", "paused", l(2), l(3)), progressItem{Title: "T", Subtitle: "App", State: "paused", Progress: l(67)}, true},
		{"no title", metadata{Type: "movie"}, progressItem{}, false},
		{"episode without numbers", func() metadata { x := m("episode", "paused", nil, nil); x.GrandparentTitle = "Show"; return x }(),
			progressItem{Title: "Show", Subtitle: "T · App", State: "paused"}, true},
		{"episode with numbers", func() metadata {
			x := m("episode", "paused", nil, nil)
			x.GrandparentTitle, x.ParentIndex, x.Index = "Show", i(12), i(3)
			return x
		}(), progressItem{Title: "Show", Subtitle: "S12E03 · T · App", State: "paused"}, true},
		{"eta not for absurd runtimes", m("movie", "playing", l(0), l(1<<60)), progressItem{Title: "T", Subtitle: "App", State: "active", Progress: l(0)}, true},
	}
	for _, tt := range tests {
		got, ok := toProgressItem(tt.in, false, true, fixedNow)
		if ok != tt.ok || ok && !reflect.DeepEqual(got, tt.want) {
			gj, _ := json.Marshal(got)
			wj, _ := json.Marshal(tt.want)
			t.Errorf("%s: %s (%v), want %s", tt.name, gj, ok, wj)
		}
	}
}

// AC5: the request of each matching library.
func TestLatestRequests(t *testing.T) {
	for _, tt := range []struct {
		kind  string
		types map[string]string // section key → type number
	}{
		{"all", map[string]string{"1": "1", "2": "4", "3": "9"}},
		{"movies", map[string]string{"1": "1"}},
		{"shows", map[string]string{"2": "4"}},
		{"music", map[string]string{"3": "9"}},
	} {
		t.Run(tt.kind, func(t *testing.T) {
			u := newUpstream(t)
			opts := `{"connection":"c1","kind":"` + tt.kind + `","limit":7}`
			r := fetchThroughHost(t, cardOf(t, "plex.latest", u.srv.URL+"/", opts), tokenFor(t, u.srv.URL+"/"))
			if r.Error != nil || r.Value == nil {
				t.Fatalf("result = %+v", r)
			}
			got := map[string]string{}
			for _, q := range u.requests() {
				if q.path == "/library/sections/all" {
					continue
				}
				sec := strings.TrimSuffix(strings.TrimPrefix(q.path, "/library/sections/"), "/all")
				got[sec] = q.query.Get("type")
				if q.query.Get("sort") != "addedAt:desc" || len(q.query) != 2 ||
					q.header.Get("X-Plex-Container-Start") != "0" || q.header.Get("X-Plex-Container-Size") != "7" || q.method != http.MethodGet {
					t.Errorf("request = %+v", q)
				}
			}
			if !reflect.DeepEqual(got, tt.types) {
				t.Errorf("sections asked = %v, want %v (the hidden photo library never)", got, tt.types)
			}
		})
	}
}

// AC5
func TestLatestMapping(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "plex.latest", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	want := []posterItem{
		{Title: "Harbor Lights", Subtitle: "S02E05", Time: ts(1760000500), Image: "card-image:p-200-1760000200", Shape: "poster"},
		{Title: "Quiet Tides", Subtitle: "The Paper Moons", Time: ts(1760000400), Image: "card-image:s-301-1760000301", Shape: "square"},
		{Title: "The Lantern Keeper", Subtitle: "2025", Time: ts(1760000300), Image: "card-image:p-101-1760000101", Shape: "poster"},
		{Title: "Harbor Lights", Subtitle: "S02E04", Time: ts(1759500000), Image: "card-image:p-200-1760000200", Shape: "poster"},
		{Title: "Night Ferry", Subtitle: "2019", Time: ts(1759000000), Image: "card-image:p-102-1760000102", Shape: "poster"},
		{Title: "Lantern Collection", Time: ts(1758000000), Shape: "poster"}, // a thumb that is not a server path gives no image
	}
	if got := postersOf(t, v); !reflect.DeepEqual(got, want) {
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(want)
		t.Errorf("items =\n%s\nwant\n%s", gj, wj)
	}
	checked(t, "plex.latest", v)
	if v.Stat != nil {
		t.Errorf("stat = %+v", v.Stat)
	}
	// The limit cuts the merged list.
	v, err = New().Fetch(context.Background(), cardOf(t, "plex.latest", u.srv.URL, `{"connection":"c1","limit":2}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if got := postersOf(t, v); !reflect.DeepEqual(got, want[:2]) {
		t.Errorf("limit 2: %+v", got)
	}
}

// AC5: at most two libraries are asked at once.
func TestLatestAndLibrariesAskTwoAtATime(t *testing.T) {
	for _, typ := range []string{"plex.latest", "plex.libraries"} {
		u := newUpstream(t)
		u.set(func(u *upstream) { u.delay = 40 * time.Millisecond })
		if _, err := New().Fetch(context.Background(), cardOf(t, typ, u.srv.URL, `{"connection":"c1"}`), env()); err != nil {
			t.Fatal(err)
		}
		u.mu.Lock()
		peak := u.peak
		u.mu.Unlock()
		if peak != 2 {
			t.Errorf("%s: %d requests at once, want 2 (three libraries)", typ, peak)
		}
	}
}

func TestLatestFailures(t *testing.T) {
	u := newUpstream(t)
	// One library failing is left out.
	u.set(func(u *upstream) {
		u.status["/library/sections/2/all"] = 500
		u.files["/library/sections/2/all"] = []byte(`{}`)
	})
	v, err := New().Fetch(context.Background(), cardOf(t, "plex.latest", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if got := postersOf(t, v); len(got) != 4 {
		t.Errorf("items = %+v", got)
	}
	// All failing is the error.
	u.set(func(u *upstream) {
		for _, k := range []string{"1", "3"} {
			u.status["/library/sections/"+k+"/all"] = 401
		}
	})
	_, err = New().Fetch(context.Background(), cardOf(t, "plex.latest", u.srv.URL, `{"connection":"c1"}`), env())
	if c, _ := code(err); c != integration.CodeUpstreamStatus && c != integration.CodeUpstreamUnauthorized {
		t.Errorf("err = %v", err)
	}
}

// The server's listing without libraries is an empty list, not an error.
func TestLatestWithoutLibraries(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.files["/library/sections/all"] = []byte(`{"MediaContainer":{"size":0}}`) })
	v, err := New().Fetch(context.Background(), cardOf(t, "plex.latest", u.srv.URL, `{"connection":"c1","kind":"movies"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != `{"items":[]}` {
		t.Errorf("value = %s", v.Data)
	}
}

// AC6
func TestLibraries(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "plex.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	want := integration.CountsData{Items: []integration.CountItem{{Label: "Movies", Value: 1284}, {Label: "TV Shows", Value: 96}, {Label: "Music", Value: 412}}}
	var got integration.CountsData
	if err := json.Unmarshal(v.Data, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("items = %s (%v), want %+v", v.Data, err, want)
	}
	checked(t, "plex.libraries", v)
	counts := map[string]bool{}
	for _, q := range u.requests() {
		if q.path == "/library/sections/all" {
			if q.header.Get("X-Plex-Container-Size") != "" {
				t.Errorf("the listing was paged: %v", q.header)
			}
			continue
		}
		counts[q.path] = true
		if q.header.Get("X-Plex-Container-Start") != "0" || q.header.Get("X-Plex-Container-Size") != "0" || len(q.query) != 0 {
			t.Errorf("count request = %+v", q)
		}
	}
	if !reflect.DeepEqual(counts, map[string]bool{"/library/sections/1/all": true, "/library/sections/2/all": true, "/library/sections/3/all": true}) {
		t.Errorf("counted %v (the hidden library never)", counts)
	}

	// A library whose count fails is left out.
	u.set(func(u *upstream) { u.status["count:2"] = 500 })
	v, err = New().Fetch(context.Background(), cardOf(t, "plex.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	got = integration.CountsData{}
	_ = json.Unmarshal(v.Data, &got)
	if len(got.Items) != 2 || got.Items[0].Label != "Movies" || got.Items[1].Label != "Music" {
		t.Errorf("items = %s", v.Data)
	}
	// An answer without totalSize is a failure too.
	u.set(func(u *upstream) {
		u.status["count:2"] = 0
		u.files["count:3"] = []byte(`{"MediaContainer":{"size":0}}`)
	})
	v, err = New().Fetch(context.Background(), cardOf(t, "plex.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil || strings.Contains(string(v.Data), "Music") {
		t.Errorf("no totalSize: %s %v", v.Data, err)
	}
	// All failing fails the card.
	u.set(func(u *upstream) {
		for _, k := range []string{"count:1", "count:2", "count:3"} {
			u.status[k] = 503
		}
	})
	_, err = New().Fetch(context.Background(), cardOf(t, "plex.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if c, s := code(err); c != integration.CodeUpstreamStatus || s != 503 {
		t.Errorf("err = %v", err)
	}
}

func TestSectionKeysAreChecked(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) {
		u.files["/library/sections/all"] = []byte(`{"MediaContainer":{"Directory":[
			{"key":"../../etc","type":"movie","title":"Bad"},{"key":"1/x","type":"movie","title":"Bad2"},
			{"key":2,"type":"show","title":"Numeric key"},{"key":"3","type":"artist","title":" "},
			{"key":"1","type":"movie","title":"Movies","hidden":false}]}}`)
	})
	v, err := New().Fetch(context.Background(), cardOf(t, "plex.libraries", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	var got integration.CountsData
	_ = json.Unmarshal(v.Data, &got)
	if len(got.Items) != 2 || got.Items[0].Label != "Numeric key" || got.Items[1].Label != "Movies" {
		t.Errorf("items = %s", v.Data)
	}
	for _, q := range u.requests() {
		if strings.Contains(q.path, "..") || strings.Contains(q.path, "etc") {
			t.Errorf("request to %s", q.path)
		}
	}
}

// AC7
func TestCoverPaths(t *testing.T) {
	for _, tt := range []struct {
		typ, field, path, target string
	}{
		{"movie", "thumb", "/library/metadata/101/thumb/1760000101", "p-101-1760000101"},
		{"movie", "thumb", "/library/metadata/1/thumb/0", "p-1-0"},
		{"album", "thumb", "/library/metadata/301/thumb/5", "s-301-5"},
		{"episode", "grandparentThumb", "/library/metadata/200/thumb/9", "p-200-9"},
		{"track", "parentThumb", "/library/metadata/301/thumb/9", "s-301-9"},
		{"movie", "thumb", "https://example.invalid/library/metadata/101/thumb/1", ""},
		{"movie", "thumb", "//evil.example/library/metadata/101/thumb/1", ""},
		{"movie", "thumb", "/:/resources/movie-fallback.png", ""},
		{"movie", "thumb", "/library/metadata/0101/thumb/1", ""},
		{"movie", "thumb", "/library/metadata/101/thumb/", ""},
		{"movie", "thumb", "/library/metadata/101/thumb/12a", ""},
		{"movie", "thumb", "/library/metadata/101/thumb/1234567890123", ""},
		{"movie", "thumb", "/library/metadata/12345678901/thumb/1", ""},
		{"movie", "thumb", "/library/metadata/101/thumb/1?X-Plex-Token=abc", ""},
		{"movie", "thumb", "/library/metadata/101/thumb/1\n", ""},
		{"movie", "thumb", "/library/metadata/101/art/1", ""},
		{"movie", "thumb", "/library/metadata/101/thumb/1/../../x", ""},
		{"movie", "parentThumb", "/library/metadata/101/thumb/1", ""}, // the wrong field for a movie
		{"clip", "thumb", "/library/metadata/101/thumb/1", ""},
	} {
		raw, _ := json.Marshal(map[string]string{"type": tt.typ, tt.field: tt.path})
		var m metadata
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if got, _ := cover(m); got != tt.target {
			t.Errorf("%s %s %q: target %q, want %q", tt.typ, tt.field, tt.path, got, tt.target)
		}
	}
}

func lastValue(refs ...string) *integration.Value {
	items := make([]map[string]string, len(refs))
	for i, r := range refs {
		items[i] = map[string]string{"title": "x", "image": r}
	}
	data, _ := json.Marshal(map[string]any{"items": items})
	return &integration.Value{Data: data}
}

// AC7
func TestImageTargets(t *testing.T) {
	last := lastValue("card-image:p-101-1760000101", "card-image:p-101-1760000101", "card-image:s-301-1",
		"card-image:../../etc/passwd", "card-image:p-0-1", "card-image:x-101-1", "card-image:p-101", "https://example.invalid/a.jpg", "")
	want := []string{"p-101-1760000101", "s-301-1"}
	for _, typ := range []string{"plex.latest", "plex.now-playing"} {
		if got := New().ImageTargets(integration.Card{Type: typ}, last); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: targets = %v, want %v", typ, got, want)
		}
		if got := New().ImageTargets(integration.Card{Type: typ}, nil); got != nil {
			t.Errorf("%s without a value: %v", typ, got)
		}
		if got := New().ImageTargets(integration.Card{Type: typ}, &integration.Value{Data: json.RawMessage(`nope`)}); got != nil {
			t.Errorf("%s with a bad value: %v", typ, got)
		}
	}
	if got := New().ImageTargets(integration.Card{Type: "plex.libraries"}, last); got != nil {
		t.Errorf("libraries have no covers: %v", got)
	}
}

// AC7: the address is rebuilt from the two numbers alone.
func TestImageURL(t *testing.T) {
	tests := []struct{ base, target, want string }{
		{"http://192.168.1.10:32400", "p-101-1760000101",
			"http://192.168.1.10:32400/photo/:/transcode?height=360&minSize=1&upscale=1&url=%2Flibrary%2Fmetadata%2F101%2Fthumb%2F1760000101&width=240"},
		{"https://x.plex.direct:32400/plex/", "s-301-5",
			"https://x.plex.direct:32400/plex/photo/:/transcode?height=300&minSize=1&upscale=1&url=%2Flibrary%2Fmetadata%2F301%2Fthumb%2F5&width=300"},
	}
	for _, tt := range tests {
		c := cardOf(t, "plex.latest", tt.base, `{"connection":"c1"}`)
		u, err := New().ImageURL(c, tt.target)
		if err != nil {
			t.Fatal(err)
		}
		if u.String() != tt.want {
			t.Errorf("url = %s\nwant %s", u, tt.want)
		}
		if strings.Contains(u.String(), "Token") {
			t.Errorf("the token is in the address: %s", u)
		}
		if _, err := url.Parse(u.String()); err != nil {
			t.Error(err)
		}
	}
	c := cardOf(t, "plex.latest", "http://192.168.1.10:32400", `{"connection":"c1"}`)
	for _, bad := range []string{"", "p-101", "p-0-1", "p-101-", "q-101-1", "../x", "p-101-1/../../x", "p-101-1?x=1", "p-101-1\n", "p-11111111111-1", "p-1-1234567890123"} {
		if u, err := New().ImageURL(c, bad); err == nil {
			t.Errorf("target %q gave %s", bad, u)
		}
	}
	if _, err := New().ImageURL(integration.Card{}, "p-101-1"); err == nil {
		t.Error("a card without a connection got a URL")
	}
}

func TestEveryCoverIsArtwork(t *testing.T) {
	var _ integration.ArtworkImager = New()
	var _ integration.Imager = New()
	if !New().ArtworkTarget(integration.Card{Type: "plex.latest"}, "p-101-1") {
		t.Error("a cover is not artwork")
	}
}

// AC7, through the host: only targets of the last value are fetched, from the
// server's transcoder, with the token in a header, once an hour.
func TestImagesThroughTheHost(t *testing.T) {
	for _, path := range []string{"", "/plex"} {
		u := newUpstream(t)
		u.set(func(u *upstream) { u.prefix = path })
		raw := u.srv.URL + path
		c := cardOf(t, "plex.latest", raw, `{"connection":"c1"}`)
		reg, err := integration.NewRegistry(New())
		if err != nil {
			t.Fatal(err)
		}
		now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
		f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
			UserAgent: "NaviDock/test", Secrets: tokenFor(t, raw), Now: func() time.Time { return now },
		})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		image := func(target string) (integration.Image, *integration.ErrorInfo) { return f.Image(ctx, reg, c, target) }
		transcodes := func() []request {
			var out []request
			for _, r := range u.requests() {
				if strings.HasSuffix(r.path, "/photo/:/transcode") {
					out = append(out, r)
				}
			}
			return out
		}
		const movie = "p-101-1760000101"
		if _, info := image(movie); info == nil || info.Code != integration.CodeNotFound {
			t.Fatalf("before a value: %+v", info)
		}
		if res, ok := f.Start(c).Wait(ctx); !ok || res.Error != nil {
			t.Fatalf("fetch: %+v %v", res, ok)
		}
		before := len(u.requests())
		for _, target := range []string{"p-999-1", "../../etc/passwd", "p-101-176000010", "s-101-1760000101", "card-image:p-101-1760000101"} {
			if _, info := image(target); info == nil || info.Code != integration.CodeNotFound {
				t.Errorf("target %q: %+v", target, info)
			}
		}
		if len(u.requests()) != before {
			t.Fatalf("refused targets reached Plex: %+v", u.requests()[before:])
		}
		img, info := image(movie)
		if info != nil || img.Type != "image/jpeg" || string(img.Body) != string(testJPEG) {
			t.Fatalf("image = %s %q, %+v", img.Type, img.Body, info)
		}
		reqs := transcodes()
		if len(reqs) != 1 {
			t.Fatalf("transcode requests = %+v, want 1", reqs)
		}
		q := reqs[0]
		wantQuery := url.Values{"url": {"/library/metadata/101/thumb/1760000101"}, "width": {"240"}, "height": {"360"}, "minSize": {"1"}, "upscale": {"1"}}
		if q.method != http.MethodGet || q.path != path+"/photo/:/transcode" || q.token != testToken || !reflect.DeepEqual(q.query, wantQuery) {
			t.Errorf("request = %+v", q)
		}
		if _, info := image("s-301-1760000301"); info != nil {
			t.Fatalf("album cover: %+v", info)
		}
		if got := transcodes()[1].query.Get("width"); got != "300" {
			t.Errorf("square width = %s", got)
		}
		now = now.Add(59 * time.Minute)
		if _, info := image(movie); info != nil || len(transcodes()) != 2 {
			t.Fatalf("within the hour: %d requests, %+v", len(transcodes()), info)
		}
		now = now.Add(time.Minute)
		if _, info := image(movie); info != nil || len(transcodes()) != 3 {
			t.Fatalf("after the hour: %d requests, %+v", len(transcodes()), info)
		}
	}
}

// A plex.tv connection offers an image route nothing to fetch.
func TestImagesOfAPlexTVConnectionAreBlocked(t *testing.T) {
	c := cardOf(t, "plex.latest", "https://app.plex.tv", `{"connection":"c1"}`)
	if _, err := New().ImageURL(c, "p-101-1"); err == nil {
		t.Error("an image URL on plex.tv")
	} else if got, _ := code(err); got != integration.CodeBlockedAddress {
		t.Errorf("err = %v", err)
	}
}
