package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

// sourceCase is one row of testdata/source-cases.json, shared with the UI
// validator: either canonical or error is set.
type sourceCase struct {
	Input     string `json:"input"`
	Canonical string `json:"canonical"`
	Error     string `json:"error"`
}

func TestParseSource(t *testing.T) {
	data, err := os.ReadFile("testdata/source-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []sourceCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Input, func(t *testing.T) {
			got, err := ParseSource(tc.Input)
			if tc.Error == "" {
				if err != nil || got != tc.Canonical {
					t.Fatalf("ParseSource(%q) = %q, %v; want %q", tc.Input, got, err, tc.Canonical)
				}
				return
			}
			var perr *Error
			if !errors.As(err, &perr) || perr.Code() != tc.Error || got != "" {
				t.Fatalf("ParseSource(%q) = %q, %v; want error %s", tc.Input, got, err, tc.Error)
			}
		})
	}
}
