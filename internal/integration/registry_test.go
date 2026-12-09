package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"slices"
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

func TestCheckManifestProblems(t *testing.T) {
	both := CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()}
	tests := []struct {
		name   string
		change func(m *Manifest)
		want   Problem
	}{
		{"bad id", func(m *Manifest) { m.ID = "Demo" }, Problem{"id", "invalid_format"}},
		{"contract", func(m *Manifest) { m.Contract = 2 }, Problem{"contract", "unsupported_contract"}},
		{"type prefix", func(m *Manifest) { m.Cards[0].Type = "other.card" }, Problem{"cards[0].type", "invalid_format"}},
		{"duplicate type", func(m *Manifest) { m.Cards = append(m.Cards, m.Cards[0]) }, Problem{"cards[1].type", "duplicate"}},
		{"view", func(m *Manifest) { m.Cards[0].View = "table" }, Problem{"cards[0].view", "unsupported_view"}},
		{"width", func(m *Manifest) { m.Cards[0].W = 5 }, Problem{"cards[0].w", "out_of_range"}},
		{"height", func(m *Manifest) { m.Cards[0].H = 0 }, Problem{"cards[0].h", "out_of_range"}},
		{"card label", func(m *Manifest) { m.Cards[0].LabelKey = "nope" }, Problem{"cards[0].labelKey", "missing_label"}},
		{"field key", func(m *Manifest) { m.Cards[0].Fields[0].Key = "Label" }, Problem{"cards[0].fields[0].key", "invalid_format"}},
		{"duplicate key", func(m *Manifest) { m.Cards[0].Fields[1].Key = "label" }, Problem{"cards[0].fields[1].key", "duplicate"}},
		{"field type", func(m *Manifest) { m.Cards[0].Fields[0].Type = "secret" }, Problem{"cards[0].fields[0].type", "unknown_type"}},
		{"number range", func(m *Manifest) { m.Cards[0].Fields[1].Min = ptr(20) }, Problem{"cards[0].fields[1].min", "out_of_range"}},
		{"choices", func(m *Manifest) { m.Cards[0].Fields[2].Choices = nil }, Problem{"cards[0].fields[2].choices", "out_of_range"}},
		{"choice value", func(m *Manifest) {
			m.Cards[0].Fields[2].Choices = []Choice{{"a", "c.a"}, {"a", "c.b"}}
		}, Problem{"cards[0].fields[2].choices[1].value", "duplicate"}},
		{"choice label", func(m *Manifest) { m.Cards[0].Fields[2].Choices[1].LabelKey = "nope" }, Problem{"cards[0].fields[2].choices[1].labelKey", "missing_label"}},
		{"list items", func(m *Manifest) { m.Cards[0].Fields[3].Items = "number" }, Problem{"cards[0].fields[3].items", "unknown_type"}},
		{"list maxItems", func(m *Manifest) { m.Cards[0].Fields[3].MaxItems = 51 }, Problem{"cards[0].fields[3].maxItems", "out_of_range"}},
		{"maxLength", func(m *Manifest) { m.Cards[0].Fields[0].MaxLength = 2049 }, Problem{"cards[0].fields[0].maxLength", "out_of_range"}},
		{"field label", func(m *Manifest) { m.Cards[0].Fields[1].LabelKey = "nope" }, Problem{"cards[0].fields[1].labelKey", "missing_label"}},
		{"help label", func(m *Manifest) { delete(m.I18n["es"], "f.help") }, Problem{"cards[0].fields[0].helpKey", "missing_label"}},
		{"default", func(m *Manifest) { m.Cards[0].Fields[1].Default = json.RawMessage(`30`) }, Problem{"cards[0].fields[1].default", "invalid_default"}},
		{"import value", func(m *Manifest) { m.Cards[0].Fields[3].Items, m.Cards[0].Fields[3].Import = "text", "foo" }, Problem{"cards[0].fields[3].import", "unknown_type"}},
		{"import on url list", func(m *Manifest) {
			m.Cards[0].Fields[3].Items, m.Cards[0].Fields[3].Import = "url", ImportYouTubeTakeout
		}, Problem{"cards[0].fields[3].import", "unknown_type"}},
		{"import on text field", func(m *Manifest) { m.Cards[0].Fields[0].Import = ImportYouTubeTakeout }, Problem{"cards[0].fields[0].import", "unknown_type"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := goodManifest()
			m.I18n["es"] = maps.Clone(m.I18n["en"])
			tt.change(&m)
			if ps := CheckManifest(m, both); !slices.Contains(ps, tt.want) {
				t.Fatalf("problems %v, want %v", ps, tt.want)
			}
		})
	}
	for name, change := range map[string]func(f *Field){
		"search value":     func(f *Field) { f.Search = "foo" },
		"search on a list": func(f *Field) { f.Type, f.Items, f.MaxItems, f.Search = FieldList, "text", 3, SearchAEMETMunicipality },
		"search on a url":  func(f *Field) { f.Type, f.Search = FieldURL, SearchAEMETMunicipality },
	} {
		m := goodManifest()
		m.I18n["es"] = maps.Clone(m.I18n["en"])
		change(&m.Cards[0].Fields[0])
		if ps := CheckManifest(m, both); !slices.Contains(ps, Problem{"cards[0].fields[0].search", "unknown_type"}) {
			t.Errorf("%s: problems %v", name, ps)
		}
	}
	search := goodManifest()
	search.Cards[0].Fields[0].Search = SearchAEMETMunicipality
	if ps := CheckManifest(search, both); len(ps) != 0 {
		t.Fatalf("search on a text field: %v", ps)
	}
	takeout := goodManifest()
	takeout.Cards[0].Fields[3].Items, takeout.Cards[0].Fields[3].Import = "text", ImportYouTubeTakeout
	if ps := CheckManifest(takeout, both); len(ps) != 0 {
		t.Fatalf("import on a list of text: %v", ps)
	}
	if ps := CheckManifest(goodManifest(), both); len(ps) != 0 {
		t.Fatalf("valid manifest: %v", ps)
	}
}

func TestCheckManifestLocales(t *testing.T) {
	m := goodManifest()
	delete(m.I18n, "es")
	if ps := CheckManifest(m, CheckOptions{RequireLocales: []string{"en"}, Views: Views()}); len(ps) != 0 {
		t.Fatalf("en only: %v", ps)
	}
	ps := CheckManifest(m, CheckOptions{RequireLocales: []string{"en", "es"}, Views: Views()})
	if len(ps) == 0 || ps[0] != (Problem{"cards[0].labelKey", "missing_label"}) {
		t.Fatalf("en+es: %v", ps)
	}
	if ps := CheckManifest(goodManifest(), CheckOptions{RequireLocales: []string{"en"}, Views: []string{"forecast"}}); len(ps) != 1 || ps[0].Code != "unsupported_view" {
		t.Fatalf("views: %v", ps)
	}
	m = goodManifest()
	m.Cards[0].View = "progress"
	if _, err := NewRegistry(stub{m}); err != nil {
		t.Fatalf("progress view: %v", err)
	}
}

func TestBuiltinViews(t *testing.T) {
	if got := Views(); !slices.Equal(got, []string{"list", "forecast", "progress", "status", "counts", "entities", "image", "gauge", "chart", "posters"}) {
		t.Fatalf("Views() = %v", got)
	}
	for _, v := range []string{"status", "posters"} {
		m := goodManifest()
		m.Cards[0].View = v
		if _, err := NewRegistry(stub{m}); err != nil {
			t.Fatalf("%s view: %v", v, err)
		}
	}
}

func TestRegistryClampsTTL(t *testing.T) {
	// ADR 0032: built-in cards may refresh every 10 s.
	for _, tt := range []struct{ in, want time.Duration }{
		{0, 10 * time.Second},
		{time.Second, 10 * time.Second},
		{10 * time.Second, 10 * time.Second},
		{30 * time.Second, 30 * time.Second},
		{time.Minute, time.Minute},
		{5 * time.Minute, 5 * time.Minute},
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
	if m.Cards[0].Private || !m.Cards[1].Private {
		t.Fatalf("private flags = %v, %v, want false, true", m.Cards[0].Private, m.Cards[1].Private)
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

// enOnly is a plugin-like integration labelled only in English.
type enOnly struct{ id string }

func (e enOnly) Manifest() Manifest {
	return Manifest{
		ID: e.id, Version: "1.0.0", Contract: ContractVersion,
		Cards: []CardSpec{{Type: e.id + ".card", LabelKey: "card", View: "list", TTL: 10 * time.Second, W: 1, H: 1}},
		I18n:  map[string]map[string]string{"en": {"card": "Card"}},
	}
}

func (enOnly) Fetch(context.Context, Card, Env) (Value, error) { return Value{}, nil }

func TestNewRegistryWithPlugins(t *testing.T) {
	if _, err := NewRegistry(enOnly{"plug"}); err == nil {
		t.Fatal("a built-in without es labels was accepted")
	}
	if _, err := NewRegistryWithPlugins([]Integration{enOnly{"plug"}}, nil); err == nil {
		t.Fatal("a built-in without es labels was accepted")
	}
	r, err := NewRegistryWithPlugins(nil, []Integration{enOnly{"plug"}, enOnly{"other"}})
	if err != nil {
		t.Fatal(err)
	}
	spec, _, ok := r.Lookup("plug.card")
	if !ok || spec.TTL != MinTTL {
		t.Fatalf("lookup = %+v %v, want the TTL clamped", spec, ok)
	}
	if _, err := NewRegistryWithPlugins(nil, []Integration{enOnly{"plug"}, enOnly{"plug"}}); err == nil {
		t.Fatal("duplicate plugin ids accepted")
	}
}

// TestTTLFloors: built-ins may go down to 10 s (LAN services such as Home
// Assistant), plugins keep the 5 min floor (ADR 0032).
func TestTTLFloors(t *testing.T) {
	withTTL := func(id string, ttl time.Duration) Integration {
		m := goodManifest()
		m.ID, m.Cards[0].Type, m.Cards[0].TTL = id, id+".card", ttl
		return stub{m}
	}
	plugin := func(id string, ttl time.Duration) Integration {
		m := enOnly{id}.Manifest()
		m.Cards[0].TTL = ttl
		return stub{m}
	}
	r, err := NewRegistryWithPlugins(
		[]Integration{withTTL("fast", time.Second), withTTL("live", 15*time.Second), withTTL("slow", 48*time.Hour)},
		[]Integration{plugin("plug", 15*time.Second), plugin("long", 48*time.Hour)},
	)
	if err != nil {
		t.Fatal(err)
	}
	for typ, want := range map[string]time.Duration{
		"fast.card": 10 * time.Second, "live.card": 15 * time.Second, "slow.card": 24 * time.Hour,
		"plug.card": 5 * time.Minute, "long.card": 24 * time.Hour,
	} {
		if spec, _, _ := r.Lookup(typ); spec.TTL != want {
			t.Errorf("%s: TTL = %v, want %v", typ, spec.TTL, want)
		}
	}
	if MinBuiltinTTL != 10*time.Second || MinTTL != 5*time.Minute {
		t.Errorf("floors = %v / %v", MinBuiltinTTL, MinTTL)
	}
}

// sourcedPlugin is enOnly installed from a source.
type sourcedPlugin struct {
	enOnly
	source string
}

func (s sourcedPlugin) Source() string { return s.source }

// #75 = B: secrets of a plugin are bound to its source repository, those of
// a built-in to no source; a plugin reporting none binds no secret.
func TestSecretSource(t *testing.T) {
	r, err := NewRegistryWithPlugins([]Integration{stub{goodManifestWith("builtin")}}, []Integration{
		sourcedPlugin{enOnly{"plug"}, "github.com/Acme/Plug"},
		sourcedPlugin{enOnly{"blank"}, ""},
		enOnly{"bare"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		id, want string
		ok       bool
	}{
		{"builtin", "", true},
		{"plug", "plugin:github.com/acme/plug", true},
		{"blank", "", false},
		{"bare", "", false},
		{"missing", "", false},
	}
	for _, tt := range tests {
		if got, ok := r.SecretSource(tt.id); got != tt.want || ok != tt.ok {
			t.Errorf("SecretSource(%q) = %q %v, want %q %v", tt.id, got, ok, tt.want, tt.ok)
		}
	}
	var nilReg *Registry
	if _, ok := nilReg.SecretSource("builtin"); ok {
		t.Error("a nil registry binds secrets")
	}
}
