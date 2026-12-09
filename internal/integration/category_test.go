package integration

import "testing"

// ADR 0070: a manifest category is empty or one of Categories.
func TestCheckManifestCategory(t *testing.T) {
	want := []string{"media", "arr", "downloads", "network", "server", "monitoring", "home", "apps", "info"}
	if len(Categories) != len(want) {
		t.Fatalf("Categories = %v, want %v", Categories, want)
	}
	for i, c := range want {
		if string(Categories[i]) != c {
			t.Fatalf("Categories[%d] = %q, want %q", i, Categories[i], c)
		}
	}
	tests := []struct {
		name     string
		category Category
		ok       bool
	}{
		{"empty", "", true},
		{"media", "media", true},
		{"info", "info", true},
		{"unknown", "other", false},
		{"wrong case", "Media", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := Manifest{ID: "fake", Version: "1.0.0", Contract: ContractVersion, Category: tt.category}
			var got *Problem
			for _, p := range CheckManifest(m, CheckOptions{}) {
				if p.Path == "category" {
					got = &p
				}
			}
			if tt.ok && got != nil {
				t.Fatalf("unexpected problem %v", *got)
			}
			if !tt.ok && (got == nil || got.Code != codeInvalidFormat) {
				t.Fatalf("problem = %v, want category invalid_format", got)
			}
		})
	}
}
