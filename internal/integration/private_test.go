package integration

import (
	"encoding/json"
	"strings"
	"testing"
)

// ADR 0065: a card is private when its integration or its card spec says so.
func TestPrivateCard(t *testing.T) {
	tests := []struct {
		name string
		m    Manifest
		spec CardSpec
		want bool
	}{
		{"public both", Manifest{}, CardSpec{}, false},
		{"private integration", Manifest{Private: true}, CardSpec{}, true},
		{"private card", Manifest{}, CardSpec{Private: true}, true},
		{"private both", Manifest{Private: true}, CardSpec{Private: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PrivateCard(tt.m, tt.spec); got != tt.want {
				t.Errorf("PrivateCard = %v, want %v", got, tt.want)
			}
		})
	}
}

// The flag is served as "private" only when set.
func TestCardSpecPrivateJSON(t *testing.T) {
	on, err := json.Marshal(CardSpec{Type: "x.y", Private: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(on), `"private":true`) {
		t.Errorf("private card = %s", on)
	}
	off, err := json.Marshal(CardSpec{Type: "x.y"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(off), "private") {
		t.Errorf("public card = %s", off)
	}
	var back CardSpec
	if err := json.Unmarshal(on, &back); err != nil || !back.Private {
		t.Errorf("round trip = %+v, %v", back, err)
	}
}
