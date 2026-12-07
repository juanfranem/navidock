package integration

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// fieldCase is one entry of testdata/fields-cases.json, shared with the
// TypeScript validator (M4c).
type fieldCase struct {
	Name      string          `json:"name"`
	Fields    []Field         `json:"fields"`
	Options   json.RawMessage `json:"options"`
	Problems  []Problem       `json:"problems"`
	Canonical json.RawMessage `json:"canonical"`
}

func TestFieldCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/fields-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []fieldCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 30 {
		t.Fatalf("only %d cases", len(cases))
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			got := ValidateOptions(tc.Fields, tc.Options, "options")
			want := tc.Problems
			if len(want) == 0 {
				want = nil
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("problems %v, want %v", got, want)
			}
			if tc.Canonical == nil {
				return
			}
			out, err := CanonicalOptions(tc.Fields, tc.Options)
			if err != nil {
				t.Fatal(err)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, tc.Canonical); err != nil {
				t.Fatal(err)
			}
			if string(out) != compact.String() {
				t.Fatalf("canonical %s, want %s", out, compact.String())
			}
		})
	}
}
