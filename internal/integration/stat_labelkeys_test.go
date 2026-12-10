package integration

import (
	"strings"
	"testing"
)

func TestStatLabelKeys(t *testing.T) {
	texts := map[string]string{"a": "A", "b": "B"}
	tests := []struct {
		name  string
		in    Stat
		keys  string
		label string
	}{
		{"known keys kept, label dropped", Stat{Value: "1", Label: "x", LabelKeys: "a b"}, "a b", ""},
		{"unknown and repeated dropped", Stat{Value: "1", LabelKeys: "zz a a"}, "a", ""},
		{"no known key keeps the label", Stat{Value: "1", Label: "x", LabelKeys: "zz"}, "", "x"},
		{"cut to the maximum", Stat{Value: "1", LabelKeys: strings.Repeat("a b ", 5)}, "a b", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := checkStat(tc.in, texts)
			if got == nil || got.LabelKeys != tc.keys || got.Label != tc.label {
				t.Errorf("got %+v, want keys %q label %q", got, tc.keys, tc.label)
			}
		})
	}
}
