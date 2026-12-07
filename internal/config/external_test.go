package config

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/integrationtest"
)

func TestExternalCards(t *testing.T) {
	// "fake" is the only built-in; "plain" is an installed plugin.
	builtin := integrationtest.Registry()
	installed, err := integration.NewRegistry(integrationtest.Counter{}, plain{})
	if err != nil {
		t.Fatal(err)
	}
	big := `{"text":"` + strings.Repeat("x", 8<<10) + `"}`
	// nest is options n levels deep (objects and arrays count).
	nest := func(n int) string {
		return `{"a":` + strings.Repeat(`[`, n-2) + `{}` + strings.Repeat(`]`, n-2) + `}`
	}
	card := func(typ, rest string) string {
		return `{"id":"c","type":"` + typ + `","w":1,"h":1` + rest + `}`
	}
	tests := []struct {
		name, card string
		want       []Problem
	}{
		{"not installed", card("news.feed", `,"options":{"any":{"thing":[1,"x"]}}`), nil},
		{"installed plugin: no option checks", card("plain.card", `,"options":{"bogus":1}`), nil},
		{"empty options", card("news.feed", `,"options":{}`), nil},
		{"compact", card("news.feed", `,"variant":"compact","options":{}`), nil},
		{"stat", card("news.feed", `,"variant":"stat","options":{}`), nil},
		{"tile", card("news.feed", `,"variant":"tile","options":{}`), []Problem{{cp + ".variant", CodeInvalidFormat}}},
		{"options not an object", card("news.feed", `,"options":[1]`), []Problem{{cp + ".options", CodeInvalidFormat}}},
		{"options a string", card("news.feed", `,"options":"x"`), []Problem{{cp + ".options", CodeInvalidFormat}}},
		{"options null", card("news.feed", `,"options":null`), []Problem{{cp + ".options", CodeInvalidFormat}}},
		{"options absent", card("news.feed", ``), []Problem{{cp + ".options", CodeInvalidFormat}}},
		{"options over 8 KiB", card("news.feed", `,"options":`+big), []Problem{{cp + ".options", CodeTooLong}}},
		{"16 levels deep", card("news.feed", `,"options":`+nest(16)), nil},
		{"17 levels deep", card("news.feed", `,"options":`+nest(17)), []Problem{{cp + ".options", CodeInvalidFormat}}},
		{"4000 levels deep", card("news.feed", `,"options":`+nest(4000)), []Problem{{cp + ".options", CodeInvalidFormat}}},
		{"brackets in strings do not nest", card("news.feed", `,"options":{"s":"[[[[[[[[[[[[[[[[[[[[{{{{\\\"{{{{"}`), nil},
		{"unknown card of a built-in", card("fake.nope", `,"options":{}`), []Problem{{cp + ".type", CodeUnknownType}}},
		{"no dot", card("feed", `,"options":{}`), []Problem{{cp + ".type", CodeUnknownType}}},
		{"upper case id", card("News.feed", `,"options":{}`), []Problem{{cp + ".type", CodeUnknownType}}},
		{"one-letter id", card("n.feed", `,"options":{}`), []Problem{{cp + ".type", CodeUnknownType}}},
		{"two dots", card("news.feed.x", `,"options":{}`), []Problem{{cp + ".type", CodeUnknownType}}},
		{"empty name", card("news.", `,"options":{}`), []Problem{{cp + ".type", CodeUnknownType}}},
	}
	types := integrationTypes{reg: installed, builtin: builtinIDs(builtin)}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validate(cardDoc(t, tt.card), types); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExternalOptionsAreCanonical(t *testing.T) {
	doc := cardDoc(t, `{"id":"c","type":"news.feed","w":1,"h":1,"options":{ "b" : 1.50, "a":{"z":true,"Y":[2, 1]}, "B":"x", "b":2 }}`)
	types := integrationTypes{reg: integrationtest.Registry(), builtin: map[string]bool{"fake": true}}
	if ps := validate(doc, types); ps != nil {
		t.Fatal(ps)
	}
	body, err := marshal(doc, types)
	if err != nil {
		t.Fatal(err)
	}
	want := `"options": {
                "B": "x",
                "a": {
                  "Y": [
                    2,
                    1
                  ],
                  "z": true
                },
                "b": 2
              }`
	if !strings.Contains(string(body), want) {
		t.Fatalf("options not canonical:\n%s", body)
	}
}

// wideDoc has n external cards whose options are a wide array: under the
// 8 KiB cap compact, but one indented line per item once stored.
func wideDoc(t *testing.T, n int) Document {
	t.Helper()
	items := strings.TrimSuffix(strings.Repeat("0,", 4000), ",")
	cards := make([]string, n)
	for i := range cards {
		cards[i] = fmt.Sprintf(`{"id":"c%d","type":"news.feed","w":1,"h":1,"options":{"a":[%s]}}`, i, items)
	}
	doc, err := Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"boards":[{"id":"b","slug":"home","title":"Home","sections":[`, CurrentVersion) +
		`{"id":"s","title":"","span":1,"cards":[` + strings.Join(cards, ",") + `]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestReplaceRefusesOversizedStoredDocument(t *testing.T) {
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, etag := s.Get()
	if _, _, err := s.Replace(etag, wideDoc(t, 2)); err != nil {
		t.Fatalf("a normal document: %v", err)
	}
	before, etag := s.Get()
	if _, _, err := s.Replace(etag, wideDoc(t, 20)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Replace = %v, want ErrTooLarge", err)
	}
	if after, _ := s.Get(); string(after) != string(before) {
		t.Fatal("the stored document changed")
	}
}
