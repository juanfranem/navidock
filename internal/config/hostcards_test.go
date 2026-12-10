package config

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func hostDoc(typ, variant, options string) Document {
	v := ""
	if variant != "" {
		v = `"variant":"` + variant + `",`
	}
	doc, err := Decode(strings.NewReader(fmt.Sprintf(
		`{"version":%d,"boards":[{"id":"b","slug":"home","title":"Home","sections":[{"id":"s","title":"","span":1,"cards":[`+
			`{"id":"c","type":%q,"w":1,"h":1,%s"options":%s}]}]}]}`, CurrentVersion, typ, v, options)))
	if err != nil {
		panic(err)
	}
	return doc
}

// bookmarksJSON is a bookmarks options object with n valid links.
func bookmarksJSON(n int) string {
	links := make([]string, n)
	for i := range links {
		links[i] = fmt.Sprintf(`{"label":"L%d","url":"http://l%d.lan"}`, i, i)
	}
	return `{"links":[` + strings.Join(links, ",") + `]}`
}

func TestHostCardOptions(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	tests := []struct {
		name, typ, variant, options string
		want                        map[string]string // path suffix -> code
	}{
		{"clock empty", "clock", "", `{}`, nil},
		{"clock full", "clock", "", `{"timeZone":"Europe/Madrid","hour":"24","showDate":false,"showSeconds":true,"label":"Madrid"}`, nil},
		{"clock zone with signs", "clock", "", `{"timeZone":"Etc/GMT+5"}`, nil},
		{"clock zone shape", "clock", "", `{"timeZone":"Europe Madrid"}`, map[string]string{"timeZone": CodeInvalidFormat}},
		{"clock zone accents", "clock", "", `{"timeZone":"Europé/Madrid"}`, map[string]string{"timeZone": CodeInvalidFormat}},
		{"clock zone 64", "clock", "", `{"timeZone":"` + long(64) + `"}`, nil},
		{"clock zone 65", "clock", "", `{"timeZone":"` + long(65) + `"}`, map[string]string{"timeZone": CodeTooLong}},
		{"clock hour auto", "clock", "", `{"hour":"auto"}`, nil},
		{"clock hour 12", "clock", "", `{"hour":"12"}`, nil},
		{"clock hour bad", "clock", "", `{"hour":"13"}`, map[string]string{"hour": CodeInvalidFormat}},
		{"clock label 60 runes", "clock", "", `{"label":"` + strings.Repeat("é", 60) + `"}`, nil},
		{"clock label 61 runes", "clock", "", `{"label":"` + strings.Repeat("é", 61) + `"}`, map[string]string{"label": CodeTooLong}},
		{"clock unknown field", "clock", "", `{"bogus":1}`, map[string]string{"": CodeUnknownField}},
		{"clock wrong type", "clock", "", `{"showDate":"yes"}`, map[string]string{"": CodeInvalidFormat}},
		{"clock tile variant", "clock", "tile", `{}`, map[string]string{"variant": CodeInvalidFormat}},
		{"note ok", "note", "", `{"title":"Todo","text":"line 1\nline 2"}`, nil},
		{"note text only", "note", "", `{"text":"hi"}`, nil},
		{"note text required", "note", "", `{}`, map[string]string{"text": CodeRequired}},
		{"note text blank", "note", "", `{"text":"  \n "}`, map[string]string{"text": CodeRequired}},
		{"note text 2000 runes", "note", "", `{"text":"` + strings.Repeat("é", 2000) + `"}`, nil},
		{"note text 2001 runes", "note", "", `{"text":"` + strings.Repeat("é", 2001) + `"}`, map[string]string{"text": CodeTooLong}},
		{"note title 61 runes", "note", "", `{"title":"` + long(61) + `","text":"x"}`, map[string]string{"title": CodeTooLong}},
		{"note unknown field", "note", "", `{"text":"x","html":"<b>"}`, map[string]string{"": CodeUnknownField}},
		{"note stat variant", "note", "stat", `{"text":"x"}`, map[string]string{"variant": CodeInvalidFormat}},
		{"bookmarks ok", "bookmarks", "", `{"title":"Media","links":[{"label":"Jellyfin","url":"https://jf.lan","icon":"🎬"}]}`, nil},
		{"bookmarks no title", "bookmarks", "", `{"links":[{"label":"A","url":"http://a.lan"}]}`, nil},
		{"bookmarks no links", "bookmarks", "", `{}`, map[string]string{"links": CodeRequired}},
		{"bookmarks empty links", "bookmarks", "", `{"links":[]}`, map[string]string{"links": CodeRequired}},
		{"bookmarks 20 links", "bookmarks", "", bookmarksJSON(20), nil},
		{"bookmarks 21 links", "bookmarks", "", bookmarksJSON(21), map[string]string{"links": CodeTooMany}},
		{"bookmarks title 61", "bookmarks", "", `{"title":"` + long(61) + `","links":[{"label":"A","url":"http://a.lan"}]}`, map[string]string{"title": CodeTooLong}},
		{"bookmarks label required", "bookmarks", "", `{"links":[{"label":" ","url":"http://a.lan"}]}`, map[string]string{"links[0].label": CodeRequired}},
		{"bookmarks label 60 runes", "bookmarks", "", `{"links":[{"label":"` + strings.Repeat("é", 60) + `","url":"http://a.lan"}]}`, nil},
		{"bookmarks label 61 runes", "bookmarks", "", `{"links":[{"label":"` + strings.Repeat("é", 61) + `","url":"http://a.lan"}]}`, map[string]string{"links[0].label": CodeTooLong}},
		{"bookmarks url required", "bookmarks", "", `{"links":[{"label":"A","url":""}]}`, map[string]string{"links[0].url": CodeRequired}},
		{"bookmarks javascript url", "bookmarks", "", `{"links":[{"label":"A","url":"http://a"},{"label":"B","url":"http://b"},{"label":"C","url":"javascript:alert(1)"}]}`, map[string]string{"links[2].url": CodeInvalidURL}},
		{"bookmarks url too long", "bookmarks", "", `{"links":[{"label":"A","url":"http://a.lan/` + long(2048) + `"}]}`, map[string]string{"links[0].url": CodeTooLong}},
		{"bookmarks icon emoji", "bookmarks", "", `{"links":[{"label":"A","url":"http://a","icon":"x"}]}`, nil},
		{"bookmarks icon image", "bookmarks", "", `{"links":[{"label":"A","url":"http://a","icon":"https://a/i.png"}]}`, nil},
		{"bookmarks icon scheme", "bookmarks", "", `{"links":[{"label":"A","url":"http://a","icon":"data:image/png;base64,AA"}]}`, map[string]string{"links[0].icon": CodeInvalidURL}},
		{"bookmarks icon 33 bytes", "bookmarks", "", `{"links":[{"label":"A","url":"http://a","icon":"` + long(33) + `"}]}`, map[string]string{"links[0].icon": CodeTooLong}},
		{"bookmarks two bad rows", "bookmarks", "", `{"links":[{"label":"","url":"http://a"},{"label":"B","url":"ftp://b"}]}`, map[string]string{"links[0].label": CodeRequired, "links[1].url": CodeInvalidURL}},
		{"bookmarks unknown field", "bookmarks", "", `{"links":[{"label":"A","url":"http://a"}],"x":1}`, map[string]string{"": CodeUnknownField}},
		{"bookmarks unknown link field", "bookmarks", "", `{"links":[{"label":"A","url":"http://a","newTab":true}]}`, map[string]string{"": CodeUnknownField}},
		{"bookmarks tile variant", "bookmarks", "tile", `{"links":[{"label":"A","url":"http://a"}]}`, map[string]string{"variant": CodeInvalidFormat}},
		{"countdown tile variant", "countdown", "tile", `{"target":"2027-01-01T00:00"}`, map[string]string{"variant": CodeInvalidFormat}},
		{"search ok", "search", "", `{"engine":"kagi","placeholder":"Find"}`, nil},
		{"search tile variant", "search", "tile", `{}`, map[string]string{"variant": CodeInvalidFormat}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := map[string]string{}
			for _, p := range Validate(hostDoc(tt.typ, tt.variant, tt.options)) {
				key := strings.TrimPrefix(p.Path, "boards[0].sections[0].cards[0].")
				key = strings.TrimPrefix(strings.TrimPrefix(key, "options"), ".")
				got[key] = p.Code
			}
			want := tt.want
			if want == nil {
				want = map[string]string{}
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestHostCardCanonical(t *testing.T) {
	tests := []struct{ typ, in, want string }{
		{"clock", `{"timeZONE":"Europe/Madrid","hour":"auto","showDate":true,"showSeconds":false}`, `{"timeZone":"Europe/Madrid"}`},
		{"clock", `{"hour":"12","showDate":false,"showSeconds":true,"label":"X"}`, `{"hour":"12","showDate":false,"showSeconds":true,"label":"X"}`},
		{"clock", `null`, `{}`},
		{"clock", `{"zones":[{"label":"Tokyo","timeZone":"Asia/Tokyo"}]}`, `{"zones":[{"timeZone":"Asia/Tokyo","label":"Tokyo"}]}`},
		{"countdown", `{"timeZone":"UTC","target":"2027-01-01T00:00","title":"NY"}`, `{"title":"NY","target":"2027-01-01T00:00","timeZone":"UTC"}`},
		{"embed", `{"public":true,"url":"https://a.lan/x","title":"G"}`, `{"title":"G","url":"https://a.lan/x","public":true}`},
		{"embed", `{"public":false,"url":"https://a.lan/x"}`, `{"url":"https://a.lan/x"}`},
		{"note", `{"text":"a\nb","title":"T"}`, `{"title":"T","text":"a\nb"}`},
		{"bookmarks", `{"links":[{"icon":"x","url":"http://a","label":"A"},{"label":"B","url":"http://b"}],"title":"T"}`, `{"title":"T","links":[{"label":"A","url":"http://a","icon":"x"},{"label":"B","url":"http://b"}]}`},
		{"search", `{"engine":"duckduckgo","newTab":true,"placeholder":"Find"}`, `{"placeholder":"Find"}`},
		{"search", `{"newTab":false,"url":"http://s/?q=%s","engine":"custom"}`, `{"engine":"custom","url":"http://s/?q=%s","newTab":false}`},
		{"search", `null`, `{}`},
	}
	for _, tt := range tests {
		got, err := cardTypes[tt.typ].canonical(json.RawMessage(tt.in))
		if err != nil || string(got) != tt.want {
			t.Errorf("%s %s: got %s, %v; want %s", tt.typ, tt.in, got, err, tt.want)
		}
	}
}

func TestHostCardTypes(t *testing.T) {
	got := map[string][]string{}
	var order []string
	for _, h := range HostCardTypes() {
		got[h.Type] = h.OptionKeys
		order = append(order, h.Type)
	}
	if !slices.Equal(order, []string{"bookmarks", "clock", "countdown", "embed", "link", "note", "search"}) {
		t.Errorf("types = %v", order)
	}
	want := map[string][]string{
		"link":      {"label", "url", "icon", "newTab", "status", "insecureTls"},
		"clock":     {"timeZone", "hour", "showDate", "showSeconds", "label", "zones"},
		"countdown": {"title", "target", "timeZone"},
		"embed":     {"title", "url", "public"},
		"note":      {"title", "text"},

		"bookmarks": {"title", "links"},
		"search":    {"engine", "url", "newTab", "placeholder"},
	}
	for typ, keys := range want {
		if !slices.Equal(got[typ], keys) {
			t.Errorf("%s keys = %v, want %v", typ, got[typ], keys)
		}
	}
}

// A document with the new cards is valid and keeps note text byte for byte.
func TestHostCardsStoreText(t *testing.T) {
	const text = "<img src=x onerror=alert(1)>\nline 2"
	opts, _ := json.Marshal(map[string]string{"text": text})
	doc := hostDoc("note", "", string(opts))
	if p := Validate(doc); len(p) != 0 {
		t.Fatal(p)
	}
	body, err := marshal(doc, integrationTypes{})
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	var o struct{ Text string }
	if err := json.Unmarshal(back.Boards[0].Sections[0].Cards[0].Options, &o); err != nil || o.Text != text {
		t.Fatalf("text = %q, %v", o.Text, err)
	}
}
