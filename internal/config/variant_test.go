package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestCardVariantAndSectionLayout(t *testing.T) {
	const tmpl = `{"version":5,"boards":[{"id":"b","slug":"home","title":"Home","sections":[` +
		`{"id":"s","title":"","span":1LAYOUT,"cards":[` +
		`{"id":"c","type":"link","w":1,"h":1VARIANT,"options":{"label":"A","url":"https://a.lan"}}]}]}]}`
	doc := func(layout, variant string) string {
		return strings.NewReplacer("LAYOUT", layout, "VARIANT", variant).Replace(tmpl)
	}
	tests := []struct {
		name, layout, variant string
		want                  []Problem
	}{
		{"defaults", "", "", nil},
		{"tile in a list", `,"layout":"list"`, `,"variant":"tile"`, nil},
		{"explicit defaults", `,"layout":"grid"`, `,"variant":"compact"`, nil},
		{"unknown variant", "", `,"variant":"stat"`,
			[]Problem{{"boards[0].sections[0].cards[0].variant", CodeInvalidFormat}}},
		{"unknown layout", `,"layout":"List"`, "",
			[]Problem{{"boards[0].sections[0].layout", CodeInvalidFormat}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := Decode(strings.NewReader(doc(tt.layout, tt.variant)))
			if err != nil {
				t.Fatal(err)
			}
			if got := Validate(d); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("problems %v, want %v", got, tt.want)
			}
		})
	}

	// Values round-trip; omitted ones stay omitted.
	d, _ := Decode(strings.NewReader(doc(`,"layout":"list"`, `,"variant":"tile"`)))
	body, _ := marshal(d, integrationTypes{})
	if !strings.Contains(string(body), `"layout": "list"`) || !strings.Contains(string(body), `"variant": "tile"`) {
		t.Errorf("canonical form lost them: %s", body)
	}
	d, _ = Decode(strings.NewReader(doc("", "")))
	body, _ = marshal(d, integrationTypes{})
	if strings.Contains(string(body), "layout") || strings.Contains(string(body), "variant") {
		t.Errorf("canonical form added defaults: %s", body)
	}
}
