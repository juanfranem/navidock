package config

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestSharedThemeCases runs the theme table that the web UI also runs
// (web/src/lib/theme/validate.spec.ts), so both sides report the same codes.
func TestSharedThemeCases(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/lib/theme/testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name     string                     `json:"name"`
		Theme    map[string]json.RawMessage `json:"theme"`
		Problems map[string]string          `json:"problems"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			body, _ := json.Marshal(c.Theme)
			got := map[string]string{}
			var th Theme
			var de *DecodeError
			switch err := decodeStrict(body, &th); {
			case errors.As(err, &de) && de.Code == CodeUnknownField:
				// encoding/json names the field but not where it is.
				got[unknownPath(c.Theme, de.Field)] = CodeUnknownField
			case err != nil:
				t.Fatal(err)
			default:
				v := validator{}
				v.theme("t", th)
				for _, p := range v.problems {
					got[strings.TrimPrefix(p.Path, "t.")] = p.Code
				}
			}
			if !reflect.DeepEqual(got, c.Problems) {
				t.Errorf("got %v, want %v", got, c.Problems)
			}
		})
	}
}

func unknownPath(theme map[string]json.RawMessage, field string) string {
	if _, ok := theme[field]; ok {
		return field
	}
	for _, scheme := range []string{"light", "dark"} {
		var p map[string]any
		_ = json.Unmarshal(theme[scheme], &p)
		if _, ok := p[field]; ok {
			return scheme + "." + field
		}
	}
	return field
}

func TestThemeInDocument(t *testing.T) {
	in := `{"version":3,"settings":{"theme":{"mode":"dark","light":{"accent":"#ff0000"}}},"boards":[]}`
	doc, err := Decode(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if p := Validate(doc); len(p) != 0 {
		t.Fatalf("problems %v", p)
	}
	want := Theme{Mode: "dark", Light: Palette{Accent: "#ff0000"}}
	if doc.Settings.Theme != want {
		t.Fatalf("theme = %+v", doc.Settings.Theme)
	}
	body, err := marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"theme": {
      "mode": "dark",
      "light": {
        "accent": "#ff0000"
      }
    }`) {
		t.Errorf("canonical form = %s", body)
	}

	doc.Settings.Theme.Dark.Bg = "red"
	got := Validate(doc)
	if len(got) != 1 || got[0] != (Problem{"settings.theme.dark.bg", CodeInvalidFormat}) {
		t.Errorf("problems = %v", got)
	}

	// An empty theme and empty palettes are left out.
	for _, in := range []string{
		`{"version":4,"settings":{"theme":{}},"boards":[]}`,
		`{"version":4,"settings":{"theme":{"light":{},"dark":{}}},"boards":[]}`,
	} {
		doc, err := Decode(strings.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := marshal(doc)
		if strings.Contains(string(body), "settings") {
			t.Errorf("%s: canonical form has settings: %s", in, body)
		}
	}
}
