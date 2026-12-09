package emby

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

var fixedNow = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

func nowEnv() integration.Env {
	e := env()
	e.Now = func() time.Time { return fixedNow }
	return e
}

func int64p(n int64) *int64 { return &n }

func sessionsOf(t *testing.T, v integration.Value) []progressItem {
	t.Helper()
	var d progressData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func TestNowPlayingRequest(t *testing.T) {
	u := newUpstream(t)
	raw := u.srv.URL + "/media"
	r := fetchThroughHost(t, cardOf(t, "emby.now-playing", raw, `{"connection":"c1"}`), keyFor(t, raw))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %+v, want 1", reqs)
	}
	got := reqs[0]
	if got.method != http.MethodGet || got.path != "/media/emby/Sessions" || got.token != testKey || got.accept != "application/json" ||
		!reflect.DeepEqual(got.query, url.Values{"ActiveWithinSeconds": {"960"}}) {
		t.Errorf("request = %+v", got)
	}
}

func TestNowPlayingMapping(t *testing.T) {
	u := newUpstream(t)
	base := u.srv.URL + "/web/index.html#!/item?id="
	const tail = "&serverId=9f8e7d6c5b4a39281706f5e4d3c2b1a0"
	tests := []struct {
		name    string
		options string
		want    []progressItem
	}{
		{"names off", `{"connection":"c1"}`, []progressItem{
			{Title: "The Lantern Keeper", Subtitle: "Emby Web", Summary: "2025", URL: base + "1201" + tail,
				Progress: int64p(50), State: "active", ETA: "2026-12-07T13:00:00Z"},
			{Title: "Harbor Lights · S02E05", Subtitle: "Emby for Android TV", Summary: "The Fog Bell", URL: base + "1202" + tail,
				Progress: int64p(33), State: "paused"},
			{Title: "Slow Harbor", Subtitle: "Emby for iOS", Summary: "Quiet Tides", URL: base + "1210" + tail,
				Progress: int64p(25), State: "active", ETA: "2026-12-07T12:03:00Z"},
		}},
		{"names on", `{"connection":"c1","showUsers":true}`, []progressItem{
			{Title: "The Lantern Keeper", Subtitle: "alice · Living room browser", Summary: "2025", URL: base + "1201" + tail,
				Progress: int64p(50), State: "active", ETA: "2026-12-07T13:00:00Z"},
			{Title: "Harbor Lights · S02E05", Subtitle: "bob · Bedroom TV", Summary: "The Fog Bell", URL: base + "1202" + tail,
				Progress: int64p(33), State: "paused"},
			{Title: "Slow Harbor", Subtitle: "alice · Phone", Summary: "Quiet Tides", URL: base + "1210" + tail,
				Progress: int64p(25), State: "active", ETA: "2026-12-07T12:03:00Z"},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := New().Fetch(context.Background(), cardOf(t, "emby.now-playing", u.srv.URL, tt.options), nowEnv())
			if err != nil {
				t.Fatal(err)
			}
			if got := sessionsOf(t, v); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("items =\n%+v\nwant\n%+v", got, tt.want)
			}
			if v.Stat == nil || v.Stat.Value != "3" || v.Stat.Label != "" {
				t.Errorf("stat = %+v, want 3 with no label", v.Stat)
			}
			if tt.name == "names off" {
				for _, name := range []string{"alice", "bob", "carol", "Living room", "Bedroom", "Phone", "Laptop"} {
					if strings.Contains(string(v.Data), name) {
						t.Errorf("value holds %q with names off: %s", name, v.Data)
					}
				}
			}
			checked, err := integration.CheckValue("progress", true, v)
			if err != nil {
				t.Fatalf("CheckValue: %v", err)
			}
			if string(checked.Data) != string(v.Data) {
				t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
			}
		})
	}
}

func TestNowPlayingEmpty(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.files["sessions"] = "sessions-empty.json" })
	v, err := New().Fetch(context.Background(), cardOf(t, "emby.now-playing", u.srv.URL, `{"connection":"c1"}`), nowEnv())
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != `{"items":[]}` || v.Stat == nil || v.Stat.Value != "0" {
		t.Errorf("value = %s %+v", v.Data, v.Stat)
	}
	if _, err := integration.CheckValue("progress", true, v); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

func TestSessionEdgeCases(t *testing.T) {
	run := int64(600_000_000) // one minute
	tests := []struct {
		name string
		in   session
		want progressItem
	}{
		{"position past the end", session{PlayState: playState{PositionTicks: int64p(run * 2)}, NowPlayingItem: &item{Name: "A", RunTimeTicks: &run}},
			progressItem{Title: "A", Progress: int64p(100), State: "active"}},
		{"negative position", session{PlayState: playState{PositionTicks: int64p(-5)}, NowPlayingItem: &item{Name: "A", RunTimeTicks: &run}},
			progressItem{Title: "A", Progress: int64p(0), State: "active", ETA: "2026-12-07T12:01:00Z"}},
		{"no runtime", session{NowPlayingItem: &item{Name: "Live"}}, progressItem{Title: "Live", State: "active"}},
		{"zero runtime", session{NowPlayingItem: &item{Name: "Live", RunTimeTicks: int64p(0)}}, progressItem{Title: "Live", State: "active"}},
		{"absurd runtime has no eta", session{NowPlayingItem: &item{Name: "A", RunTimeTicks: int64p(1 << 62)}},
			progressItem{Title: "A", Progress: int64p(0), State: "active"}},
		{"episode without series", session{NowPlayingItem: &item{Type: "Episode", Name: "Pilot"}},
			progressItem{Title: "Pilot", Summary: "Pilot", State: "active"}},
		{"track falls back to the album artist", session{NowPlayingItem: &item{Type: "Audio", Name: "T", AlbumArtist: "Sand Choir"}},
			progressItem{Title: "T", Summary: "Sand Choir", State: "active"}},
	}
	for _, tt := range tests {
		got, ok := toProgressItem(tt.in, nil, false, fixedNow)
		if !ok || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v %v, want %+v", tt.name, got, ok, tt.want)
		}
	}
	for name, s := range map[string]session{
		"no item":    {},
		"blank name": {NowPlayingItem: &item{Name: " "}},
	} {
		if _, ok := toProgressItem(s, nil, false, fixedNow); ok {
			t.Errorf("%s: want skipped", name)
		}
	}
}

func TestNowPlayingErrors(t *testing.T) {
	cases := append(errorCases,
		errCase{"object instead of array", http.StatusOK, "", []byte(`{}`), integration.CodeInvalidResponse, 0},
		errCase{"null", http.StatusOK, "", []byte(`null`), integration.CodeInvalidResponse, 0})
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) {
				u.statuses["sessions"], u.files["sessions"], u.body = tt.status, tt.fixture, tt.body
			})
			_, err := New().Fetch(context.Background(), cardOf(t, "emby.now-playing", u.srv.URL, `{"connection":"c1"}`), nowEnv())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
	u := newUpstream(t)
	_, err := New().Fetch(context.Background(), integration.Card{Type: "emby.now-playing", Options: json.RawMessage(`{}`)}, nowEnv())
	if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("no connection: err = %v", err)
	}
	if reqs := u.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v", reqs)
	}
}
