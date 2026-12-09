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
