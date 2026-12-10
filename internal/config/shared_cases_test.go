package config

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestSharedHostCases runs the clock and note option table that the web UI
// also runs (web/src/lib/config/testdata/host-cases.json). "LONG<n>" stands
// for n letters "a" and "RUNE<n>" for n letters "é", as in the TS spec.
func TestSharedHostCases(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/lib/config/testdata/host-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name     string            `json:"name"`
		Type     string            `json:"type"`
		Options  map[string]any    `json:"options"`
		Problems map[string]string `json:"problems"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	token := regexp.MustCompile(`(LONG|RUNE)(\d+)`)
	searchEngines := map[string]bool{}
	for _, c := range cases {
		if id, ok := strings.CutPrefix(c.Name, "search engine "); ok && c.Type == "search" && len(c.Problems) == 0 {
			searchEngines[id] = true
		}
		t.Run(c.Name, func(t *testing.T) {
			// Strings expand at any depth; {"REPEAT": n, "of": x} is n copies of x.
			var expand func(v any) any
			expand = func(v any) any {
				switch x := v.(type) {
				case string:
					return token.ReplaceAllStringFunc(x, func(s string) string {
						m := token.FindStringSubmatch(s)
						n, _ := strconv.Atoi(m[2])
						return strings.Repeat(map[string]string{"LONG": "a", "RUNE": "é"}[m[1]], n)
					})
				case []any:
					for i := range x {
						x[i] = expand(x[i])
					}
				case map[string]any:
					if n, ok := x["REPEAT"].(float64); ok {
						out := make([]any, int(n))
						for i := range out {
							b, _ := json.Marshal(x["of"])
							var copyOf any
							_ = json.Unmarshal(b, &copyOf)
							out[i] = expand(copyOf)
						}
						return out
					}
					for k := range x {
						x[k] = expand(x[k])
					}
				}
				return v
			}
			for k, v := range c.Options {
				c.Options[k] = expand(v)
			}
			opts, err := json.Marshal(c.Options)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, p := range cardTypes[c.Type].validate(opts, "o") {
				got[strings.TrimPrefix(strings.TrimPrefix(p.Path, "o."), "o")] = p.Code
			}
			if !reflect.DeepEqual(got, c.Problems) {
				t.Errorf("got %v, want %v", got, c.Problems)
			}
		})
	}
	// The table has one valid case per engine, so the web's engine table and
	// this list cannot drift apart unnoticed (the TS spec checks its side).
	var ids []string
	for id := range searchEngines {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if want := slices.Sorted(slices.Values(SearchEngines)); !slices.Equal(ids, want) {
		t.Errorf("shared cases cover engines %v, Go knows %v", ids, want)
	}
}

// TestSharedLinkCases runs the link-option table that the web UI's
// client-side validation also runs (web/src/lib/config/validate.spec.ts), so
// both sides agree on what the form accepts.
func TestSharedLinkCases(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/lib/config/testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name     string            `json:"name"`
		Options  map[string]any    `json:"options"`
		Problems map[string]string `json:"problems"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	long := regexp.MustCompile(`LONG(\d+)`)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if u, ok := c.Options["url"].(string); ok {
				c.Options["url"] = long.ReplaceAllStringFunc(u, func(m string) string {
					n, _ := strconv.Atoi(m[4:])
					return strings.Repeat("a", n)
				})
			}
			opts, err := json.Marshal(c.Options)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, p := range validateLink(opts, "o") {
				got[strings.TrimPrefix(p.Path, "o.")] = p.Code
			}
			if !reflect.DeepEqual(got, c.Problems) {
				t.Errorf("got %v, want %v", got, c.Problems)
			}
		})
	}
}

// TestSharedSectionIconCases runs the section icon table that the web
// validator also runs (web/src/lib/config/testdata/section-icons.json), and
// checks the id list is the one the web glyph set draws (M22c, ADR 0089).
func TestSharedSectionIconCases(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/lib/config/testdata/section-icons.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		IDs   []string `json:"ids"`
		Cases []struct {
			Name    string `json:"name"`
			Icon    string `json:"icon"`
			Problem string `json:"problem"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.IDs, sectionIcons) {
		t.Errorf("shared ids %v, Go list %v", f.IDs, sectionIcons)
	}
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			doc := Document{Version: CurrentVersion, Boards: []Board{{
				ID: "b1", Slug: "home", Title: "Home",
				Sections: []Section{{ID: "s1", Span: 1, Icon: c.Icon, Cards: []Card{}}},
			}}}
			var got string
			for _, p := range Validate(doc) {
				if p.Path == "boards[0].sections[0].icon" {
					got = p.Code
				}
			}
			if got != c.Problem {
				t.Errorf("got %q, want %q", got, c.Problem)
			}
		})
	}
}

// A section without an icon is stored without the key.
func TestSectionIconOmittedWhenEmpty(t *testing.T) {
	b, err := json.Marshal(Section{ID: "s1", Span: 1})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "icon") {
		t.Errorf("got %s", b)
	}
}

// v18 only adds section.icon (M22c, ADR 0089): a v17 document comes out
// unchanged except for its version.
func TestMigrationV17ToV18LeavesDocumentUnchanged(t *testing.T) {
	const in = `{"version":17,"boards":[]}`
	doc, err := Decode(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Version != CurrentVersion {
		t.Fatalf("version %d, want %d", doc.Version, CurrentVersion)
	}
	doc.Version = 17
	got, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != in {
		t.Fatalf("got %s, want %s", got, in)
	}
}
