package jellyfin

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// testNow is the clock of the mapping tests.
var testNow = time.Date(2026, 12, 7, 20, 45, 0, 0, time.UTC)

func playingCard(t *testing.T, rawURL, options string) integration.Card {
	t.Helper()
	c := card(t, rawURL, options)
	c.Type = "jellyfin.now-playing"
	return c
}

func fixedEnv() integration.Env {
	e := env()
	e.Now = func() time.Time { return testNow }
	return e
}

func progressOf(t *testing.T, v integration.Value) []progressItem {
	t.Helper()
	var d struct {
		Items []progressItem `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func ptr(n int64) *int64 { return &n }

func TestNowPlayingManifest(t *testing.T) {
	m := New().Manifest()
	if len(m.Cards) != 4 {
		t.Fatalf("cards = %+v", m.Cards)
	}
	spec := m.Cards[2]
	if spec.Type != "jellyfin.now-playing" || spec.LabelKey != "nowPlaying" || spec.View != "progress" || !spec.Stat ||
		spec.TTL != 30*time.Second || spec.W != 2 || spec.H != 2 {
		t.Errorf("card = %+v", spec)
	}
	if len(spec.Fields) != 3 {
		t.Fatalf("fields = %+v", spec.Fields)
	}
	if f := spec.Fields[2]; f.Key != "covers" || f.Type != integration.FieldBoolean || f.Required ||
		string(f.Default) != "true" || f.HelpKey == "" {
		t.Errorf("covers field = %+v", f)
	}
	if f := spec.Fields[0]; f.Key != "connection" || f.Type != integration.FieldConnection || !f.Required {
		t.Errorf("connection field = %+v", f)
	}
	if f := spec.Fields[1]; f.Key != "showUsers" || f.Type != integration.FieldBoolean || f.Required ||
		string(f.Default) != "false" || f.HelpKey == "" {
		t.Errorf("showUsers field = %+v", f)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"nowPlaying", "showUsers", "showUsersHelp"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	if got, _, _ := reg.Lookup("jellyfin.now-playing"); got.TTL != 30*time.Second {
		t.Errorf("served TTL = %v", got.TTL)
	}
	for _, tt := range []struct {
		opts string
		ok   bool
	}{
		{`{"connection":"c1"}`, true},
		{`{"connection":"c1","showUsers":true}`, true},
		{`{"connection":"c1","showUsers":"yes"}`, false},
		{`{"showUsers":true}`, false},
	} {
		if got := integration.CheckCardOptions(spec, New(), json.RawMessage(tt.opts), "o"); (len(got) == 0) != tt.ok {
			t.Errorf("%s: problems = %v, want ok %v", tt.opts, got, tt.ok)
		}
	}
}

func TestNowPlayingRequest(t *testing.T) {
	for _, path := range []string{"", "/jellyfin/?x=1#home"} {
		u := newUpstream(t)
		raw := u.srv.URL + path
		r := fetchThroughHost(t, playingCard(t, raw, `{"connection":"c1"}`), keyFor(t, raw))
		if r.Error != nil || r.Value == nil {
			t.Fatalf("%q: result = %+v", path, r)
		}
		reqs := u.requests()
		want := strings.TrimSuffix(strings.SplitN(path, "?", 2)[0], "/") + "/Sessions"
		if len(reqs) != 1 {
			t.Fatalf("%q: requests = %+v", path, reqs)
		}
		got := reqs[0]
		if got.method != http.MethodGet || got.path != want || got.auth != wantAuth || got.accept != "application/json" ||
			!reflect.DeepEqual(got.query, url.Values{"activeWithinSeconds": {"960"}}) {
			t.Errorf("%q: request = %+v", path, got)
		}
	}
}

func TestNowPlayingErrors(t *testing.T) {
	cases := append(append([]errCase(nil), errorCases...),
		errCase{"JSON object", http.StatusOK, "", []byte(`{"Items":[]}`), integration.CodeInvalidResponse, 0})
	for i, tt := range cases {
		if tt.name == "JSON array" {
			cases[i] = errCase{"JSON string", http.StatusOK, "", []byte(`"x"`), integration.CodeInvalidResponse, 0}
		}
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			fixture := tt.fixture
			if fixture == "items-empty.json" {
				fixture = "sessions-empty.json"
			}
			u.set(func(u *upstream) { u.sessionsStatus, u.sessions, u.body = tt.status, fixture, tt.body })
			_, err := New().Fetch(context.Background(), playingCard(t, u.srv.URL, `{"connection":"c1"}`), fixedEnv())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

func TestNowPlayingMapping(t *testing.T) {
	u := newUpstream(t)
	base := u.srv.URL
	const server = "&serverId=f0e1d2c3b4a5968778695a4b3c2d1e0f"
	p := func(n int64) *int64 { return &n }
	wantItems := func(subs ...string) []progressItem {
		return []progressItem{
			{Title: "Harbor Lights · S02E05", Subtitle: subs[0], Summary: "The Fog Bell", Progress: p(42), State: "active",
				ETA: "2026-12-07T21:11:06Z", URL: base + "/web/#/details?id=0123456789abcdef0123456789abcdef" + server,
				Image: "card-image:11111111111111111111111111111111", Shape: "poster"}, // the series' poster
			{Title: "The Lantern Keeper", Subtitle: subs[1], Summary: "2025", Progress: p(25), State: "paused",
				URL:   base + "/web/#/details?id=a1b2c3d4e5f60718293a4b5c6d7e8f90" + server,
				Image: "card-image:a1b2c3d4e5f60718293a4b5c6d7e8f90", Shape: "poster"},
			{Title: "Low Tide", Subtitle: subs[2], Summary: "The Paper Moons, Sand Choir", Progress: p(41), State: "active",
				ETA: "2026-12-07T20:47:20Z", URL: base + "/web/#/details?id=3f2504e0-4f89-11d3-9a0c-0305e82c3301" + server,
				Image: "card-image:9f1c2d3e4a5b6c7d8e9f0a1b2c3d4e5f", Shape: "square"}, // the album's cover, id normalised
			{Title: "Harbor News 24", Subtitle: subs[3], State: "active"},
		}
	}
	tests := []struct {
		name, options string
		want          []progressItem
	}{
		{"names hidden by default", `{"connection":"c1"}`,
			wantItems("Android TV", "Jellyfin Web", "Finamp", "Jellyfin Web")},
		{"names hidden when off", `{"connection":"c1","showUsers":false}`,
			wantItems("Android TV", "Jellyfin Web", "Finamp", "Jellyfin Web")},
		{"names shown when on", `{"connection":"c1","showUsers":true}`,
			wantItems("Robin · Robin's living room TV", "Sam · Firefox", "Robin · Pixel", "Robin · Chrome")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := New().Fetch(context.Background(), playingCard(t, base, tt.options), fixedEnv())
			if err != nil {
				t.Fatal(err)
			}
			if got := progressOf(t, v); !reflect.DeepEqual(got, tt.want) {
				gj, _ := json.Marshal(got)
				wj, _ := json.Marshal(tt.want)
				t.Errorf("items =\n%s\nwant\n%s", gj, wj)
			}
			if v.Stat == nil || *v.Stat != (integration.Stat{Value: "4"}) {
				t.Errorf("stat = %+v", v.Stat)
			}
			checked, err := integration.CheckValue("progress", true, v)
			if err != nil {
				t.Fatalf("CheckValue: %v", err)
			}
			if string(checked.Data) != string(v.Data) || *checked.Stat != *v.Stat {
				t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
			}
			if !strings.Contains(tt.options, "true") {
				for _, private := range []string{"Robin", "Sam", "Firefox", "Pixel", "Chrome"} {
					if strings.Contains(string(v.Data), private) {
						t.Errorf("value contains %q with showUsers off: %s", private, v.Data)
					}
				}
			}
		})
	}
}

// AC6: with covers off the value has no image key at all; on, or without the
// option, items carry their cover.
func TestNowPlayingCovers(t *testing.T) {
	u := newUpstream(t)
	for _, tt := range []struct {
		options string
		covers  bool
	}{
		{`{"connection":"c1"}`, true},
		{`{"connection":"c1","covers":true}`, true},
		{`{"connection":"c1","covers":false}`, false},
	} {
		v, err := New().Fetch(context.Background(), playingCard(t, u.srv.URL, tt.options), fixedEnv())
		if err != nil {
			t.Fatal(err)
		}
		raw := string(v.Data)
		if got := strings.Contains(raw, `"image"`); got != tt.covers {
			t.Errorf("%s: image present = %v: %s", tt.options, got, raw)
		}
		if strings.Contains(raw, `"shape"`) != tt.covers {
			t.Errorf("%s: shape present != %v: %s", tt.options, tt.covers, raw)
		}
		if strings.Count(raw, `"image"`) != map[bool]int{true: 3}[tt.covers] {
			t.Errorf("%s: %d covers, want 3 (the channel has no tag): %s", tt.options, strings.Count(raw, `"image"`), raw)
		}
		if _, err := integration.CheckValue("progress", true, v); err != nil {
			t.Errorf("%s: CheckValue: %v", tt.options, err)
		}
	}
}

func TestNowPlayingEmpty(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.sessions = "sessions-empty.json" })
	v, err := New().Fetch(context.Background(), playingCard(t, u.srv.URL, `{"connection":"c1"}`), fixedEnv())
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != `{"items":[]}` || v.Stat == nil || v.Stat.Value != "0" {
		t.Errorf("value = %s %+v", v.Data, v.Stat)
	}
}

func TestSessionMapping(t *testing.T) {
	two, five := 2, 5
	movie := func(pos, run *int64, paused bool) session {
		return session{Client: "TV", PlayState: playState{PositionTicks: pos, IsPaused: paused},
			NowPlayingItem: &item{Type: "Movie", Name: "M", RunTimeTicks: run}}
	}
	tests := []struct {
		name string
		in   session
		show bool
		want progressItem
		ok   bool
	}{
		{"no item", session{Client: "TV"}, false, progressItem{}, false},
		{"blank name", session{Client: "TV", NowPlayingItem: &item{Type: "Movie", Name: " "}}, false, progressItem{}, false},
		{"position past the end", movie(ptr(200), ptr(100), false), false, progressItem{Title: "M", Subtitle: "TV", Progress: ptr(100), State: "active"}, true},
		{"negative position", movie(ptr(-5), ptr(100), false), false, progressItem{Title: "M", Subtitle: "TV", Progress: ptr(0), State: "active", ETA: "2026-12-07T20:45:00Z"}, true},
		{"no position", movie(nil, ptr(600_000_000), false), false, progressItem{Title: "M", Subtitle: "TV", Progress: ptr(0), State: "active", ETA: "2026-12-07T20:46:00Z"}, true},
		{"absurd runtime", movie(ptr(math.MaxInt64/2), ptr(math.MaxInt64), false), false, progressItem{Title: "M", Subtitle: "TV", Progress: ptr(50), State: "active"}, true},
		{"zero runtime", movie(ptr(5), ptr(0), false), false, progressItem{Title: "M", Subtitle: "TV", State: "active"}, true},
		{"paused has no eta", movie(ptr(0), ptr(600_000_000), true), false, progressItem{Title: "M", Subtitle: "TV", Progress: ptr(0), State: "paused"}, true},
		{"episode without numbers", session{Client: "TV", NowPlayingItem: &item{Type: "Episode", Name: "Pilot", SeriesName: "Dune Patrol", IndexNumber: &five}},
			false, progressItem{Title: "Dune Patrol · Pilot", Subtitle: "TV", Summary: "Pilot", State: "active"}, true},
		{"episode without series", session{Client: "TV", NowPlayingItem: &item{Type: "Episode", Name: "Pilot", ParentIndexNumber: &two, IndexNumber: &five}},
			false, progressItem{Title: "Pilot", Subtitle: "TV", Summary: "Pilot", State: "active"}, true},
		{"audio with album artist only", session{Client: "TV", NowPlayingItem: &item{Type: "Audio", Name: "Track", AlbumArtist: "Sand Choir"}},
			false, progressItem{Title: "Track", Subtitle: "TV", Summary: "Sand Choir", State: "active"}, true},
		{"user without device", session{Client: "TV", UserName: "Robin", NowPlayingItem: &item{Type: "Movie", Name: "M"}},
			true, progressItem{Title: "M", Subtitle: "Robin", State: "active"}, true},
		{"device without user", session{Client: "TV", DeviceName: "Den", NowPlayingItem: &item{Type: "Movie", Name: "M"}},
			true, progressItem{Title: "M", Subtitle: "Den", State: "active"}, true},
		{"no user nor device falls back to the client", session{Client: "TV", NowPlayingItem: &item{Type: "Movie", Name: "M"}},
			true, progressItem{Title: "M", Subtitle: "TV", State: "active"}, true},
	}
	for _, tt := range tests {
		got, ok := toProgressItem(tt.in, nil, tt.show, true, testNow)
		if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
			gj, _ := json.Marshal(got)
			wj, _ := json.Marshal(tt.want)
			t.Errorf("%s: got %s %v, want %s %v", tt.name, gj, ok, wj, tt.ok)
		}
	}
}

func TestNowPlayingNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	r := fetchThroughHost(t, playingCard(t, u.srv.URL, `{"connection":"c1"}`), secrets{})
	if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
		t.Errorf("error = %+v, want missing_secret", r.Error)
	}
	if reqs := u.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}
