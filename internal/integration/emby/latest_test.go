package emby

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func listOf(t *testing.T, v integration.Value) []listItem {
	t.Helper()
	var d struct {
		Items []listItem `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func TestOptionValidation(t *testing.T) {
	e := New()
	spec := e.Manifest().Cards[0]
	tests := []struct {
		opts string
		ok   bool
	}{
		{`{"connection":"c1"}`, true},
		{`{"connection":"c1","kind":"movies","limit":20}`, true},
		{`{"connection":"c1","kind":"albums","limit":1}`, true},
		{`{"connection":"c1","kind":"books"}`, false},
		{`{"connection":"c1","limit":0}`, false},
		{`{"connection":"c1","limit":21}`, false},
		{`{"kind":"all"}`, false},
	}
	for _, tt := range tests {
		got := integration.CheckCardOptions(spec, e, json.RawMessage(tt.opts), "o")
		if (len(got) == 0) != tt.ok {
			t.Errorf("%s: problems = %v, want ok %v", tt.opts, got, tt.ok)
		}
	}
}

func TestLatestRequest(t *testing.T) {
	query := func(types, limit string) url.Values {
		return url.Values{
			"Recursive": {"true"}, "SortBy": {"DateCreated"}, "SortOrder": {"Descending"}, "IsMissing": {"false"},
			"Fields": {"DateCreated"}, "EnableTotalRecordCount": {"false"},
			"IncludeItemTypes": {types}, "Limit": {limit},
		}
	}
	all := "Movie,Episode,MusicAlbum"
	tests := []struct {
		name, path, options string
		wantPath            string
		wantQuery           url.Values
	}{
		{"defaults", "", `{"connection":"c1"}`, "/emby/Items", query(all, "10")},
		{"movies", "/", `{"connection":"c1","kind":"movies","limit":3}`, "/emby/Items", query("Movie", "3")},
		{"episodes", "", `{"connection":"c1","kind":"episodes","limit":20}`, "/emby/Items", query("Episode", "20")},
		{"albums", "", `{"connection":"c1","kind":"albums","limit":1}`, "/emby/Items", query("MusicAlbum", "1")},
		{"sub-path, slash, query and fragment", "/media/?x=1#home", `{"connection":"c1"}`, "/media/emby/Items", query(all, "10")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			raw := u.srv.URL + tt.path
			r := fetchThroughHost(t, cardOf(t, "emby.latest", raw, tt.options), keyFor(t, raw))
			if r.Error != nil || r.Value == nil {
				t.Fatalf("result = %+v", r)
			}
			reqs := u.requests()
			if len(reqs) != 1 {
				t.Fatalf("requests = %+v, want 1", reqs)
			}
			got := reqs[0]
			if got.method != http.MethodGet || got.path != tt.wantPath || got.token != testKey || got.accept != "application/json" {
				t.Errorf("request = %+v", got)
			}
			if !reflect.DeepEqual(got.query, tt.wantQuery) {
				t.Errorf("query = %v, want %v", got.query, tt.wantQuery)
			}
		})
	}
}

func TestLatestMapping(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "emby.latest", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	got := listOf(t, v)
	var links []string
	for i := range got {
		links = append(links, got[i].URL)
		got[i].URL = ""
	}
	want := []listItem{
		{Title: "The Lantern Keeper", Source: "2025", Time: "2026-12-06T21:15:42Z"},
		{Title: "Harbor Lights", Source: "S02E05 · The Fog Bell", Time: "2026-12-06T20:00:00Z"},
		{Title: "Harbor Lights", Source: "Behind the Lights", Time: "2026-12-05T10:30:00Z"},
		{Title: "The Paper Moons", Source: "Quiet Tides", Time: "2026-12-04T07:00:00Z"},
		{Title: "Lantern Collection"}, // a BoxSet with an unparseable date
		// the item without a Name is skipped
		{Title: "Paper Planets", Time: "2026-12-02T12:00:00Z"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("items =\n%+v\nwant\n%+v", got, want)
	}
	const tail = "&serverId=9f8e7d6c5b4a39281706f5e4d3c2b1a0"
	base := u.srv.URL + "/web/index.html#!/item?id="
	wantLinks := []string{base + "1201" + tail, base + "1202" + tail, base + "1203" + tail, base + "1204" + tail, base + "1205" + tail,
		"", // a malformed Id gets no link
	}
	if !reflect.DeepEqual(links, wantLinks) {
		t.Errorf("links =\n%q\nwant\n%q", links, wantLinks)
	}
	checked, err := integration.CheckValue("list", false, v)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(checked.Data) != string(v.Data) || checked.Stat != nil {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
	}

	v, err = New().Fetch(context.Background(), cardOf(t, "emby.latest", u.srv.URL, `{"connection":"c1","limit":2}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if got := listOf(t, v); len(got) != 2 || got[1].Source != "S02E05 · The Fog Bell" {
		t.Errorf("limit 2: items = %+v", got)
	}
}

func TestItemLink(t *testing.T) {
	base, _ := url.Parse("http://192.168.1.10:8096/media")
	const prefix = "http://192.168.1.10:8096/media/web/index.html#!/item?id="
	tests := []struct{ id, server, want string }{
		{"1201", "s1", prefix + "1201&serverId=s1"},
		{"1201", "", prefix + "1201"},
		{"1201", "a b&c=#d", prefix + "1201&serverId=a+b%26c%3D%23d"},
		{"", "s1", ""},
		{"12a", "s1", ""},
		{"-1", "s1", ""},
		{"1201/../x", "s1", ""},
		{strings.Repeat("1", 25), "s1", ""},
		{"javascript:alert(1)", "s1", ""},
	}
	for _, tt := range tests {
		got, _ := toListItem(item{Type: "Movie", Name: "A", ID: tt.id, ServerID: tt.server}, base)
		if got.URL != tt.want {
			t.Errorf("id %q server %q: url = %q, want %q", tt.id, tt.server, got.URL, tt.want)
		}
	}
}

func TestItemMapping(t *testing.T) {
	two, five, year := 2, 5, 2019
	tests := []struct {
		name string
		in   item
		want listItem
		ok   bool
	}{
		{"movie with year", item{Type: "Movie", Name: "Night Ferry", ProductionYear: &year}, listItem{Title: "Night Ferry", Source: "2019"}, true},
		{"movie without year", item{Type: "Movie", Name: "Night Ferry"}, listItem{Title: "Night Ferry"}, true},
		{"episode", item{Type: "Episode", Name: "Pilot", SeriesName: "Dune Patrol", ParentIndexNumber: &two, IndexNumber: &five},
			listItem{Title: "Dune Patrol", Source: "S02E05 · Pilot"}, true},
		{"episode, season only", item{Type: "Episode", Name: "Pilot", SeriesName: "Dune Patrol", ParentIndexNumber: &two},
			listItem{Title: "Dune Patrol", Source: "Pilot"}, true},
		{"episode without series", item{Type: "Episode", Name: "Pilot", ParentIndexNumber: &two, IndexNumber: &five},
			listItem{Title: "Pilot", Source: "S02E05 · Pilot"}, true},
		{"album", item{Type: "MusicAlbum", Name: "Low Tide", AlbumArtist: "Sand Choir"}, listItem{Title: "Low Tide", Source: "Sand Choir"}, true},
		{"other type", item{Type: "Audio", Name: "Track One", ProductionYear: &year}, listItem{Title: "Track One"}, true},
		{"no name", item{Type: "Movie", ProductionYear: &year}, listItem{}, false},
		{"blank name", item{Type: "Movie", Name: "  "}, listItem{}, false},
		{"7-digit fraction", item{Type: "Movie", Name: "A", DateCreated: "2026-01-02T03:04:05.1234567Z"}, listItem{Title: "A", Time: "2026-01-02T03:04:05Z"}, true},
		{"no zone", item{Type: "Movie", Name: "A", DateCreated: "2026-01-02T03:04:05.1234567"}, listItem{Title: "A", Time: "2026-01-02T03:04:05Z"}, true},
		{"bad date", item{Type: "Movie", Name: "A", DateCreated: "yesterday"}, listItem{Title: "A"}, true},
	}
	for _, tt := range tests {
		got, ok := toListItem(tt.in, nil)
		if ok != tt.ok || got != tt.want {
			t.Errorf("%s: got %+v %v, want %+v %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestLatestErrors(t *testing.T) {
	cases := append(errorCases, errCase{"no Items array", http.StatusOK, "items-no-array.json", nil, integration.CodeInvalidResponse, 0})
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.statuses["items"], u.files["items"], u.body = tt.status, tt.fixture, tt.body })
			_, err := New().Fetch(context.Background(), cardOf(t, "emby.latest", u.srv.URL, `{"connection":"c1"}`), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
	// Unusable options or address: not_configured, no request.
	u := newUpstream(t)
	for name, c := range map[string]integration.Card{
		"bad kind":      cardOf(t, "emby.latest", u.srv.URL, `{"connection":"c1","kind":"books"}`),
		"limit too big": cardOf(t, "emby.latest", u.srv.URL, `{"connection":"c1","limit":99}`),
		"no connection": {Type: "emby.latest", Options: json.RawMessage(`{}`)},
	} {
		_, err := New().Fetch(context.Background(), c, env())
		if c, _ := code(err); c != integration.CodeNotConfigured {
			t.Errorf("%s: err = %v, want not_configured", name, err)
		}
	}
	if reqs := u.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

func TestEmptyList(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.files["items"] = "items-empty.json" })
	v, err := New().Fetch(context.Background(), cardOf(t, "emby.latest", u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != `{"items":[]}` || v.Stat != nil {
		t.Errorf("value = %s %+v", v.Data, v.Stat)
	}
	if _, err := integration.CheckValue("list", false, v); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}
