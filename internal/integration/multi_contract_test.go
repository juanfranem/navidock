package integration

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// mergeManifest is an integration without a connection of its own whose card
// has connection fields naming other integrations (ADR 0060).
func mergeManifest(fields ...Field) Manifest {
	texts := map[string]string{"card": "Merged", "f.label": "Label"}
	return Manifest{
		ID: "merge", Version: "1.0.0", Contract: ContractVersion,
		Cards: []CardSpec{{
			Type: "merge.card", LabelKey: "card", View: "list", TTL: 10 * 60e9, W: 2, H: 2, Fields: fields,
		}},
		I18n: map[string]map[string]string{"en": texts, "es": texts},
	}
}

func peerField(key, integ string, required bool) Field {
	return Field{Key: key, Type: FieldConnection, LabelKey: "f.label", Required: required, Integration: integ}
}

// peerManifest is a second integration with a connection, id "peer".
func peerManifest() Manifest {
	m := connManifest()
	m.ID = "peer"
	m.Cards[0].Type = "peer.card"
	return m
}

func TestMultiConnectionManifestRules(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	five := []Field{peerField("a", "demo", false), peerField("b", "peer", false), peerField("c", "demo", false), peerField("d", "demo", false), peerField("e", "demo", false)}
	six := append(slices.Clone(five), peerField("f", "demo", false))
	tests := []struct {
		name   string
		fields []Field
		other  []Integration // registered besides merge
		// want is the problem CheckManifest reports; "" means the registry
		// refuses it for a reason only it can see (wantReg).
		want    *Problem
		wantReg bool
	}{
		{"one optional field", []Field{peerField("a", "demo", false)}, []Integration{stub{connManifest()}}, nil, false},
		{"four fields, mixed required", []Field{peerField("a", "demo", true), peerField("b", "peer", false), peerField("c", "demo", false), peerField("d", "peer", false)},
			[]Integration{stub{connManifest()}, stub{peerManifest()}}, nil, false},
		{"five fields, four naming one integration", five, []Integration{stub{connManifest()}, stub{peerManifest()}}, nil, false},
		{"six fields", six, []Integration{stub{connManifest()}, stub{peerManifest()}}, &Problem{"cards[0].fields[5].type", "too_many"}, true},
		{"mixed with a classic field", []Field{peerField("a", "demo", false), {Key: "c", Type: FieldConnection, LabelKey: "f.label", Required: true}},
			[]Integration{stub{connManifest()}}, &Problem{"cards[0].fields[1].integration", "invalid_format"}, true},
		{"integration on a text field", []Field{{Key: "a", Type: FieldText, LabelKey: "f.label", Integration: "demo"}},
			[]Integration{stub{connManifest()}}, &Problem{"cards[0].fields[0].integration", "invalid_format"}, true},
		{"bad integration id", []Field{peerField("a", "Demo!", false)},
			[]Integration{stub{connManifest()}}, &Problem{"cards[0].fields[0].integration", "invalid_format"}, true},
		{"integration not registered", []Field{peerField("a", "nope", false)}, []Integration{stub{connManifest()}}, nil, true},
		{"integration without a connection", []Field{peerField("a", "demo", false)}, []Integration{stub{goodManifest()}}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := mergeManifest(tt.fields...)
			ps := CheckManifest(m, both)
			if tt.want != nil && !slices.Contains(ps, *tt.want) {
				t.Fatalf("problems %v, want %v", ps, *tt.want)
			}
			if tt.want == nil && len(ps) > 0 {
				t.Fatalf("manifest refused: %v", ps)
			}
			_, err := NewRegistry(append([]Integration{stub{m}}, tt.other...)...)
			if refused := tt.want != nil || tt.wantReg; refused == (err == nil) {
				t.Fatalf("NewRegistry error = %v, refused want %v", err, refused)
			}
		})
	}
}

// A plugin manifest may not use `integration`, and a built-in may not name a
// plugin (ADR 0060 Decision 7).
func TestMultiConnectionIsForBuiltinsOnly(t *testing.T) {
	merge := stub{mergeManifest(peerField("a", "demo", false))}
	if _, err := NewRegistryWithPlugins([]Integration{stub{connManifest()}}, []Integration{merge}); err == nil {
		t.Fatal("a plugin with an integration field was accepted")
	}
	plugin := connManifest()
	plugin.ID = "plug"
	plugin.Cards[0].Type = "plug.card"
	for _, in := range []Integration{stub{plugin}} {
		if _, err := NewRegistryWithPlugins([]Integration{merge}, []Integration{in}); err == nil {
			t.Fatal("a built-in naming a plugin's integration was accepted")
		}
	}
	if _, err := NewRegistryWithPlugins([]Integration{merge, stub{connManifest()}}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestFieldIntegrationIsServedOnlyWhenSet(t *testing.T) {
	with, _ := json.Marshal(peerField("a", "demo", false))
	without, _ := json.Marshal(Field{Key: "a", Type: FieldConnection, LabelKey: "f.label", Required: true})
	if !strings.Contains(string(with), `"integration":"demo"`) || strings.Contains(string(without), "integration") {
		t.Fatalf("with %s, without %s", with, without)
	}
}
