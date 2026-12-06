package config

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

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
