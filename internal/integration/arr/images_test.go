package arr

import (
	"encoding/json"
	"net/url"
	"reflect"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestCardImage(t *testing.T) {
	tests := []struct {
		raw, want string
	}{
		{`1`, "card-image:series-1"},
		{`42`, "card-image:series-42"},
		{`9999999999`, "card-image:series-9999999999"},
		{`10000000000`, ""},
		{`0`, ""},
		{`-3`, ""},
		{`1.5`, ""},
		{`1e3`, ""},
		{`"7"`, ""},
		{`null`, ""},
		{`true`, ""},
		{`[]`, ""},
		{``, ""},
		{`007`, ""},
	}
	for _, tt := range tests {
		if got := CardImage("series", json.RawMessage(tt.raw)); got != tt.want {
			t.Errorf("CardImage(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestImageTargets(t *testing.T) {
	value := func(s string) *integration.Value { return &integration.Value{Data: json.RawMessage(s)} }
	last := value(`{"items":[{"title":"a","image":"card-image:series-1"},{"title":"b"},` +
		`{"title":"dup","image":"card-image:series-1"},{"title":"c","image":"card-image:series-20"},` +
		`{"title":"other app","image":"card-image:movie-3"},{"title":"zero","image":"card-image:series-0"},` +
		`{"title":"long","image":"card-image:series-12345678901"},{"title":"path","image":"card-image:series-../1"},` +
		`{"title":"remote","image":"https://x.example/a.jpg"},{"title":"lead","image":"card-image:series-01"}]}`)
	tests := []struct {
		name string
		last *integration.Value
		want []string
	}{
		{"referenced and well-formed", last, []string{"series-1", "series-20"}},
		{"no value yet", nil, nil},
		{"not JSON", value(`[`), nil},
		{"no items", value(`{}`), nil},
	}
	for _, tt := range tests {
		if got := ImageTargets(tt.last, "series"); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: targets = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestTargetID(t *testing.T) {
	for target, want := range map[string]string{
		"series-1": "1", "series-9999999999": "9999999999",
	} {
		if id, ok := TargetID(target, "series"); !ok || id != want {
			t.Errorf("TargetID(%q) = %q, %v", target, id, ok)
		}
	}
	for _, bad := range []string{"", "series-", "series-0", "series-01", "series-10000000000", "movie-1", "series-1/../x",
		"series-1?x", "Series-1", "card-image:series-1", "series-1 ", "album-1", "series--1"} {
		if id, ok := TargetID(bad, "series"); ok {
			t.Errorf("TargetID(%q) accepted: %q", bad, id)
		}
	}
}

func TestMediaCoverURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://sonarr.lan:8989":        "http://sonarr.lan:8989/api/v3/mediacover/7/poster-500.jpg",
		"https://x.example/sonarr":      "https://x.example/sonarr/api/v3/mediacover/7/poster-500.jpg",
		"https://x.example/sonarr/?a=1": "https://x.example/sonarr/api/v3/mediacover/7/poster-500.jpg",
	} {
		base, err := url.Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		base.RawQuery = ""
		base.Path = trimSlash(base.Path)
		if got := MediaCoverURL(base, APIv3, "mediacover", "7", "poster-500.jpg").String(); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func trimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func TestWithoutCovers(t *testing.T) {
	d := WithoutCovers(func(json.RawMessage, *url.URL) Description {
		return Description{Title: "t", Image: "card-image:series-1", Shape: "poster"}
	})(nil, nil)
	if d.Title != "t" || d.Image != "" || d.Shape != "" {
		t.Errorf("description = %+v", d)
	}
	items := StripListCovers([]ListItem{{Title: "a", Image: "card-image:series-1", Shape: "poster"}})
	if items[0].Image != "" || items[0].Shape != "" || items[0].Title != "a" {
		t.Errorf("items = %+v", items)
	}
}
