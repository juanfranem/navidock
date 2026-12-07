package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// stub is a minimal Integration whose manifest a test builds.
type stub struct{ m Manifest }

func (s stub) Manifest() Manifest { return s.m }
func (stub) Fetch(context.Context, Card, Env) (Value, error) {
	return Value{}, nil
}

func ptr(n int) *int { return &n }

// goodManifest is valid; each registry test breaks one thing.
func goodManifest() Manifest {
	texts := map[string]string{"card": "Card", "f.label": "Label", "f.help": "Help", "c.a": "A", "c.b": "B"}
	return Manifest{
		ID: "demo", Version: "1.0.0", Contract: 1,
		Cards: []CardSpec{{
			Type: "demo.card", LabelKey: "card", View: "list", Stat: true, TTL: time.Hour, W: 2, H: 1,
			Fields: []Field{
				{Key: "label", Type: "text", LabelKey: "f.label", HelpKey: "f.help", Required: true, Default: json.RawMessage(`"x"`)},
				{Key: "count", Type: "number", LabelKey: "f.label", Min: ptr(1), Max: ptr(10), Default: json.RawMessage(`3`)},
				{Key: "mode", Type: "select", LabelKey: "f.label", Choices: []Choice{{"a", "c.a"}, {"b", "c.b"}}},
				{Key: "urls", Type: "list", LabelKey: "f.label", Items: "url", MaxItems: 3},
			},
		}},
		I18n: map[string]map[string]string{"en": texts, "es": texts},
	}
}

func TestRegistryAcceptsValidManifest(t *testing.T) {
	r, err := NewRegistry(stub{goodManifest()})
	if err != nil {
		t.Fatal(err)
	}
	spec, impl, ok := r.Lookup("demo.card")
	if !ok || impl == nil || spec.View != "list" {
		t.Fatalf("Lookup = %+v %v %v", spec, impl, ok)
	}
	if _, _, ok := r.Lookup("link"); ok {
		t.Fatal("found an unregistered type")
	}
	var empty *Registry
	if _, _, ok := empty.Lookup("demo.card"); ok || len(empty.Manifests()) != 0 {
		t.Fatal("nil registry is not empty")
	}
}

func TestRegistryRejects(t *testing.T) {
	tests := []struct {
		name   string
		change func(m *Manifest)
		want   string
	}{
		{"bad id", func(m *Manifest) { m.ID = "Demo" }, `"Demo"`},
		{"short id", func(m *Manifest) { m.ID = "d" }, `"d"`},
		{"contract", func(m *Manifest) { m.Contract = 2 }, "contract"},
		{"type prefix", func(m *Manifest) { m.Cards[0].Type = "other.card" }, `"other.card"`},
		{"type name", func(m *Manifest) { m.Cards[0].Type = "demo.Card" }, `"demo.Card"`},
		{"duplicate type", func(m *Manifest) { m.Cards = append(m.Cards, m.Cards[0]) }, "duplicate"},
		{"view", func(m *Manifest) { m.Cards[0].View = "table" }, "view"},
		{"width", func(m *Manifest) { m.Cards[0].W = 5 }, "size"},
		{"height", func(m *Manifest) { m.Cards[0].H = 0 }, "size"},
		{"field key", func(m *Manifest) { m.Cards[0].Fields[0].Key = "Label" }, `"Label"`},
		{"duplicate key", func(m *Manifest) { m.Cards[0].Fields[1].Key = "label" }, "duplicate"},
		{"field type", func(m *Manifest) { m.Cards[0].Fields[0].Type = "secret" }, "type"},
		{"number without max", func(m *Manifest) { m.Cards[0].Fields[1].Max = nil }, "min"},
		{"number min > max", func(m *Manifest) { m.Cards[0].Fields[1].Min = ptr(20) }, "min"},
		{"select without choices", func(m *Manifest) { m.Cards[0].Fields[2].Choices = nil }, "choices"},
		{"select duplicate choice", func(m *Manifest) {
			m.Cards[0].Fields[2].Choices = []Choice{{"a", "c.a"}, {"a", "c.b"}}
		}, "choices"},
		{"list items", func(m *Manifest) { m.Cards[0].Fields[3].Items = "number" }, "items"},
		{"list maxItems", func(m *Manifest) { m.Cards[0].Fields[3].MaxItems = 51 }, "maxItems"},
		{"list without maxItems", func(m *Manifest) { m.Cards[0].Fields[3].MaxItems = 0 }, "maxItems"},
		{"maxLength", func(m *Manifest) { m.Cards[0].Fields[0].MaxLength = 2049 }, "maxLength"},
		{"default type", func(m *Manifest) { m.Cards[0].Fields[1].Default = json.RawMessage(`"3"`) }, "default"},
		{"default out of range", func(m *Manifest) { m.Cards[0].Fields[1].Default = json.RawMessage(`30`) }, "default"},
		{"missing es label", func(m *Manifest) {
			es := map[string]string{}
			for k, v := range m.I18n["en"] {
				es[k] = v
			}
			delete(es, "f.help")
			m.I18n["es"] = es
		}, `"f.help"`},
		{"missing card label", func(m *Manifest) { m.Cards[0].LabelKey = "nope" }, `"nope"`},
		{"missing choice label", func(m *Manifest) { m.Cards[0].Fields[2].Choices[0].LabelKey = "nope" }, `"nope"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := goodManifest()
			tt.change(&m)
			_, err := NewRegistry(stub{m})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want one mentioning %s", err, tt.want)
			}
		})
	}
	if _, err := NewRegistry(stub{goodManifest()}, stub{goodManifest()}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate manifest: %v", err)
	}
}

func TestRegistryClampsTTL(t *testing.T) {
	for _, tt := range []struct{ in, want time.Duration }{
		{0, 5 * time.Minute},
		{time.Minute, 5 * time.Minute},
		{time.Hour, time.Hour},
		{48 * time.Hour, 24 * time.Hour},
	} {
		m := goodManifest()
		m.Cards[0].TTL = tt.in
		r, err := NewRegistry(stub{m})
		if err != nil {
			t.Fatal(err)
		}
		if spec, _, _ := r.Lookup("demo.card"); spec.TTL != tt.want {
			t.Errorf("TTL %v → %v, want %v", tt.in, spec.TTL, tt.want)
		}
	}
}

func TestManifestJSON(t *testing.T) {
	r, err := NewRegistry(stub{goodManifest()})
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(r.Manifests())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"id":"demo"`, `"contract":1`, `"type":"demo.card"`, `"view":"list"`, `"stat":true`,
		`"ttlSec":3600`, `"w":2`, `"h":1`, `"helpKey":"f.help"`, `"min":1`, `"max":10`,
		`"choices":[{"value":"a","labelKey":"c.a"}`, `"items":"url"`, `"maxItems":3`, `"default":3`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("manifest JSON lacks %s: %s", want, body)
		}
	}
	if strings.Contains(string(body), `"TTL"`) || strings.Contains(string(body), `"maxLength":0`) {
		t.Errorf("manifest JSON leaks internals: %s", body)
	}
}

func TestCardSpecJSONRoundTrip(t *testing.T) {
	data, err := os.ReadFile("testdata/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	c := m.Cards[0]
	if c.TTL != time.Hour || c.W != 2 || c.H != 1 || c.View != "list" || !c.Stat || len(c.Fields) != 4 {
		t.Fatalf("card 0 = %+v", c)
	}
	if c := m.Cards[1]; c.TTL != 5*time.Minute || c.W != 4 || c.H != 2 {
		t.Fatalf("card 1 = %+v", c)
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var again Manifest
	if err := json.Unmarshal(out, &again); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m, again) {
		t.Fatalf("round trip changed the manifest:\n%+v\n%+v", m, again)
	}
	var compact, want bytes.Buffer
	if err := json.Compact(&want, data); err != nil {
		t.Fatal(err)
	}
	if err := json.Compact(&compact, out); err != nil {
		t.Fatal(err)
	}
	if compact.String() != want.String() {
		t.Fatalf("marshal output differs from the fixture:\n%s\n%s", compact.String(), want.String())
	}
}

func TestManifestsSortedByID(t *testing.T) {
	a, b := goodManifest(), goodManifest()
	a.ID, a.Cards[0].Type = "zeta", "zeta.card"
	b.ID, b.Cards[0].Type = "alpha", "alpha.card"
	r, err := NewRegistry(stub{a}, stub{b})
	if err != nil {
		t.Fatal(err)
	}
	if ms := r.Manifests(); ms[0].ID != "alpha" || ms[1].ID != "zeta" {
		t.Fatalf("order %s, %s", ms[0].ID, ms[1].ID)
	}
}
