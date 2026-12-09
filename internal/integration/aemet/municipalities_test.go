package aemet

import (
	"bytes"
	"strings"
	"testing"
)

// AC1: the embedded INE list is complete and well formed.
func TestMunicipalitiesList(t *testing.T) {
	data := MunicipalitiesTSV()
	if !bytes.HasSuffix(data, []byte("\n")) {
		t.Error("list does not end with a newline")
	}
	provinces, seen := map[string]string{}, map[string]bool{}
	towns := 0
	for i, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		code, name, ok := strings.Cut(line, "\t")
		if !ok || name == "" || strings.ContainsAny(name, "\t\r") || name != strings.TrimSpace(name) {
			t.Fatalf("line %d: %q", i+1, line)
		}
		if seen[code] {
			t.Fatalf("line %d: duplicate code %s", i+1, code)
		}
		seen[code] = true
		switch len(code) {
		case 2:
			if towns > 0 {
				t.Fatalf("line %d: province after municipalities", i+1)
			}
			provinces[code] = name
		case 5:
			if !municipalityPattern.MatchString(code) || provinces[code[:2]] == "" {
				t.Fatalf("line %d: code %s has no province", i+1, code)
			}
			towns++
		default:
			t.Fatalf("line %d: bad code %q", i+1, code)
		}
	}
	if len(provinces) != 52 {
		t.Errorf("provinces = %d, want 52", len(provinces))
	}
	if towns <= 8000 {
		t.Errorf("municipalities = %d, want > 8000", towns)
	}
	if !seen["28079"] || !seen["11012"] {
		t.Error("Madrid (28079) or Cádiz (11012) missing")
	}
	if len(data) > 200<<10 {
		t.Errorf("list is %d bytes, budget 200 kB", len(data))
	}
}
