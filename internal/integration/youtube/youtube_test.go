package youtube

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	chanA    = "UCnavidockTestChannelA01"
	chanB    = "UCnavidockTestChannelB02"
	playlist = "PLnavidockTestPlaylist01"
)

func TestManifestIsValid(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	spec, impl, ok := reg.Lookup("youtube.videos")
	if !ok || spec.View != "list" || !spec.Stat || spec.TTL != 30*time.Minute || spec.W != 2 || spec.H != 4 {
		t.Fatalf("spec = %+v", spec)
	}
	fields := map[string]integration.Field{}
	for _, f := range spec.Fields {
		fields[f.Key] = f
	}
	if f := fields["channels"]; f.Type != integration.FieldList || f.Items != integration.FieldText || !f.Required || f.MaxItems != 50 || f.Import != integration.ImportYouTubeTakeout {
		t.Errorf("channels = %+v", f)
	}
	if f := fields["limit"]; f.Type != integration.FieldNumber || *f.Min != 1 || *f.Max != 50 || string(f.Default) != "15" {
		t.Errorf("limit = %+v", f)
	}
	if f := fields["hideShorts"]; f.Type != integration.FieldBoolean || string(f.Default) != "true" {
		t.Errorf("hideShorts = %+v", f)
	}
	m := New().Manifest()
	if m.Version != "1.1.0" {
		t.Errorf("version = %s", m.Version)
	}
	for _, lang := range []string{"en", "es"} {
		help := m.I18n[lang]["channelsHelp"]
		if !strings.Contains(help, "ID") {
			t.Errorf("%s help does not say where to copy the channel id: %q", lang, help)
		}
		if !strings.Contains(help, "@") || strings.Contains(help, "not accepted") || strings.Contains(help, "No se admiten") {
			t.Errorf("%s help does not list handles as accepted: %q", lang, help)
		}
	}
	many := make([]string, 51)
	for i := range many {
		many[i] = fmt.Sprintf(`"UCnavidockTestChannel%03d"`, i)
	}
	cases := []struct {
		name, opts string
		problems   []integration.Problem
	}{
		{"one channel", `{"channels":["` + chanA + `"]}`, nil},
		{"every option", `{"channels":["` + chanA + `","` + playlist + `"],"limit":50,"hideShorts":false}`, nil},
		{"no channels", `{}`, []integration.Problem{{Path: "o.channels", Code: "required"}}},
		{"limit too high", `{"channels":["` + chanA + `"],"limit":51}`, []integration.Problem{{Path: "o.limit", Code: "out_of_range"}}},
		{"too many", `{"channels":[` + strings.Join(many, ",") + `]}`, []integration.Problem{{Path: "o.channels", Code: "too_many"}}},
		{"handles accepted, legacy names refused", `{"channels":["` + chanA + `","@someone","youtube.com/@x"," /c/x","https://www.youtube.com/@a b","` + chanB + `"]}`, []integration.Problem{
			{Path: "o.channels[2]", Code: "invalid_format"}, {Path: "o.channels[3]", Code: "invalid_format"}, {Path: "o.channels[4]", Code: "invalid_format"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := integration.CheckCardOptions(spec, impl, json.RawMessage(c.opts), "o")
			if fmt.Sprint(got) != fmt.Sprint(c.problems) {
				t.Fatalf("problems = %v, want %v", got, c.problems)
			}
		})
	}
}

func TestParseEntry(t *testing.T) {
	ch := entry{kindChannel, chanA}
	pl := entry{kindPlaylist, playlist}
	good := map[string]entry{
		chanA:                      ch,
		"  " + chanA + " ":         ch,
		"UC-_aZ09bcdefghijklmnopq": {kindChannel, "UC-_aZ09bcdefghijklmnopq"},
		"https://www.youtube.com/channel/" + chanA:                        ch,
		"https://youtube.com/channel/" + chanA:                            ch,
		"https://m.youtube.com/channel/" + chanA:                          ch,
		"http://www.youtube.com/channel/" + chanA:                         ch,
		"HTTPS://WWW.YouTube.com/channel/" + chanA:                        ch,
		"https://www.youtube.com/channel/" + chanA + "/":                  ch,
		"https://www.youtube.com/channel/" + chanA + "/videos?view=0#top": ch,
		"https://www.youtube.com/channel/" + chanA + "?si=abc":            ch,
		playlist:                       pl,
		"UUnavidockTestChann":          {kindPlaylist, "UUnavidockTestChann"},
		"OLAK5uy_navidock0123456789-x": {kindPlaylist, "OLAK5uy_navidock0123456789-x"},
		"PL" + strings.Repeat("a", 64): {kindPlaylist, "PL" + strings.Repeat("a", 64)},
		"https://www.youtube.com/playlist?list=" + playlist:                   pl,
		"https://m.youtube.com/playlist?list=" + playlist + "&si=x":           pl,
		"https://www.youtube.com/feeds/videos.xml?channel_id=" + chanA:        ch,
		"https://www.youtube.com/feeds/videos.xml?playlist_id=" + playlist:    pl,
		" https://youtube.com/feeds/videos.xml?channel_id=" + chanA + "&x=1 ": ch,
	}
	for in, want := range good {
		if got, ok := parseEntry(in); !ok || got != want {
			t.Errorf("%q = %+v, %v; want %+v", in, got, ok, want)
		}
	}
	bad := []string{
		"",
		"https://www.youtube.com/c/Someone",
		"https://www.youtube.com/user/someone",
		"https://youtu.be/vidA0000001",
		"https://www.youtube.com/watch?v=vidA0000001",
		"https://www.youtube.example/channel/" + chanA,
		"https://evil.example/feeds/videos.xml?channel_id=" + chanA,
		"https://www.youtube.com.evil.example/channel/" + chanA,
		"https://user@www.youtube.com/channel/" + chanA,
		"https://www.youtube.com:8443/channel/" + chanA,
		"ftp://www.youtube.com/channel/" + chanA,
		"//www.youtube.com/channel/" + chanA,
		"www.youtube.com/channel/" + chanA,
		"UCnavidockTestChannelA0",   // 21 after UC
		"UCnavidockTestChannelA012", // 23 after UC
		"UCnavidockTestChannel.01",
		"UCnavidockTestChännelA1",
		"XXnavidockTestChannelA01",
		"PLshort",
		"PL" + strings.Repeat("a", 65),
		"PLnavidock Playlist01",
		"https://www.youtube.com/channel/UCshort",
		"https://www.youtube.com/channel/",
		"https://www.youtube.com/playlist?list=PLshort",
		"https://www.youtube.com/playlist",
		"https://www.youtube.com/playlists?list=" + playlist,
		"https://www.youtube.com/feeds/videos.xml",
		"https://www.youtube.com/feeds/videos.xml?channel_id=" + playlist,
		"https://www.youtube.com/feeds/videos.xml?playlist_id=" + chanA + "x",
		"https://www.youtube.com/feeds/videos.xml?user=someone",
	}
	for _, in := range bad {
		if got, ok := parseEntry(in); ok {
			t.Errorf("%q accepted as %+v", in, got)
		}
	}
}

// AC1: @handle entries, bare or as a youtube.com address, case-insensitive.
func TestParseHandle(t *testing.T) {
	h := func(id string) entry { return entry{kindHandle, id} }
	good := map[string]entry{
		"@someone":                            h("someone"),
		"  @SomeOne ":                         h("someone"),
		"@a":                                  h("a"),
		"@1":                                  h("1"),
		"@a_b-c.d":                            h("a_b-c.d"),
		"@a·b":                                h("a·b"),
		"@" + strings.Repeat("a", 30):         h(strings.Repeat("a", 30)),
		"@日本語チャンネル":                           h("日本語チャンネル"),
		"@한":                                  h("한"),
		"@नमस्त":                              h("नमस्त"),
		"@नमस्ते":                             h("नमस्ते"), // ends with a vowel sign (a mark)
		"@á":                                 h("á"),
		"@ไทย๊":                               h("ไทย๊"),
		"@Éric":                               h("éric"),
		"https://www.youtube.com/@Foo":        h("foo"),
		"https://youtube.com/@foo":            h("foo"),
		"https://m.youtube.com/@foo":          h("foo"),
		"http://www.youtube.com/@foo":         h("foo"),
		"https://www.youtube.com/@foo/":       h("foo"),
		"https://www.youtube.com/@foo/videos": h("foo"),
		"https://www.youtube.com/@foo/videos?a=b#c":   h("foo"),
		"https://www.youtube.com/@foo?si=abc":         h("foo"),
		"https://www.youtube.com/@%E6%97%A5%E6%9C%AC": h("日本"),
	}
	for in, want := range good {
		if got, ok := parseEntry(in); !ok || got != want {
			t.Errorf("%q = %+v, %v; want %+v", in, got, ok, want)
		}
	}
	bad := []string{
		"@", "@a b", "@-x", "@x.", "@_x", "@x-", "@·x", "@a/b", "@a@b", "@a?b", "@a#b", "@a%41", "@ a",
		"@" + strings.Repeat("a", 31),
		"@" + strings.Repeat("日", 31),
		"@́a",
		"@a$",
		"@́", "@́a", "@a.́.", "@á.", "@a-", // marks may end a handle, not start it; separators may not end it
		"@́",   // a mark may not start a handle
		"@á.", // a separator may not end one
		"https://www.youtube.com/@",
		"https://www.youtube.com/@-x",
		"https://www.youtube.com/@a%20b",
		"https://www.youtube.com//@foo",
		"https://www.youtube.com/watch/@foo",
		"https://www.youtube.example/@foo",
		"https://user@www.youtube.com/@foo",
		"https://www.youtube.com:8443/@foo",
		"https://www.youtube.com/@" + strings.Repeat("a", 31),
	}
	for _, in := range bad {
		if got, ok := parseEntry(in); ok {
			t.Errorf("%q accepted as %+v", in, got)
		}
	}
	// Combining marks may sit inside a handle, not at its ends.
	if _, ok := parseEntry("@áb"); !ok {
		t.Error("mark inside a handle refused")
	}
}
