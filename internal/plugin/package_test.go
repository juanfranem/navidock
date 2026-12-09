package plugin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// fakeRuntime records what Parse hands it and returns fixed problems.
type fakeRuntime struct {
	problems []Problem
	calls    int
	perms    json.RawMessage
	cards    map[string]json.RawMessage
	manifest integration.Manifest
	newErr   error // returned by New
}

func (*fakeRuntime) Name() string { return "fake" }

func (f *fakeRuntime) New(pkg Package) (integration.Integration, error) {
	if f.newErr != nil {
		return nil, f.newErr
	}
	return installed{pkg}, nil
}

func (f *fakeRuntime) Check(perms json.RawMessage, cards map[string]json.RawMessage, m integration.Manifest) []Problem {
	f.calls++
	f.perms, f.cards, f.manifest = perms, cards, m
	return f.problems
}

func readPackage(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "packages", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func expectFor(rt Runtime) Expect {
	return Expect{
		Source:      "https://github.com/acme/navidock-weather",
		Version:     "v1.2.0",
		HostVersion: "1.5.0",
		BuiltinIDs:  []string{"news"},
		Runtimes:    map[string]Runtime{"fake": rt},
	}
}

// problemsOf returns the problems of a Parse error, failing on other errors.
func problemsOf(t *testing.T, err error) []Problem {
	t.Helper()
	if err == nil {
		return nil
	}
	var perr *Error
	if !errors.As(err, &perr) {
		t.Fatalf("error %v is not a *plugin.Error", err)
	}
	return perr.Problems
}

// doc is valid.json decoded, for tests that change one thing in it.
type doc map[string]any

func validDoc(t *testing.T) doc {
	t.Helper()
	var d doc
	if err := json.Unmarshal(readPackage(t, "valid.json"), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func (d doc) manifest() map[string]any { return d["manifest"].(map[string]any) }
func (d doc) card(i int) map[string]any {
	return d.manifest()["cards"].([]any)[i].(map[string]any)
}
func (d doc) i18n() map[string]any { return d.manifest()["i18n"].(map[string]any) }
func (d doc) en() map[string]any   { return d.i18n()["en"].(map[string]any) }

func (d doc) bytes(t *testing.T) []byte {
	t.Helper()
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseManifest(t *testing.T) {
	long := func(n int) string { return string(bytes.Repeat([]byte("ñ"), n)) }
	tests := []struct {
		name   string
		change func(d doc)
		want   []Problem // nil = valid
	}{
		{"en only", func(doc) {}, nil},
		{"partial es", func(d doc) { d.i18n()["es"] = map[string]any{"card.now": "Tiempo ahora"} }, nil},
		{"missing en card label", func(d doc) { delete(d.en(), "card.week") },
			[]Problem{{Path: "manifest.cards[1].labelKey", Code: "missing_label"}}},
		{"label only in es", func(d doc) {
			d.i18n()["es"] = map[string]any{"f.city": "Ciudad"}
			delete(d.en(), "f.city")
		}, []Problem{{Path: "manifest.cards[0].fields[0].labelKey", Code: "missing_label"}}},
		{"name missing", func(d doc) { delete(d.en(), "plugin.name") },
			[]Problem{{Path: "nameKey", Code: "missing_label"}}},
		{"name key empty", func(d doc) { d["nameKey"] = "" },
			[]Problem{{Path: "nameKey", Code: "missing_label"}}},
		{"description missing", func(d doc) { delete(d.en(), "plugin.description") },
			[]Problem{{Path: "descriptionKey", Code: "missing_label"}}},
		{"name 60", func(d doc) { d.en()["plugin.name"] = long(60) }, nil},
		{"name 61", func(d doc) { d.en()["plugin.name"] = long(61) },
			[]Problem{{Path: "manifest.i18n.en.plugin.name", Code: "too_long"}}},
		{"es name 61", func(d doc) { d.i18n()["es"] = map[string]any{"plugin.name": long(61)} },
			[]Problem{{Path: "manifest.i18n.es.plugin.name", Code: "too_long"}}},
		{"description 500", func(d doc) { d.en()["plugin.description"] = long(500) }, nil},
		{"description 501", func(d doc) { d.en()["plugin.description"] = long(501) },
			[]Problem{{Path: "manifest.i18n.en.plugin.description", Code: "too_long"}}},
		{"text 501", func(d doc) { d.en()["card.now"] = long(501) },
			[]Problem{{Path: "manifest.i18n.en.card.now", Code: "too_long"}}},
		{"bidi override in name", func(d doc) { d.en()["plugin.name"] = "Weather" + string(rune(0x202e)) },
			[]Problem{{Path: "manifest.i18n.en.plugin.name", Code: "invalid_text"}}},
		{"zero-width in description", func(d doc) { d.en()["plugin.description"] = "Rain" + string(rune(0x200b)) + "fall" },
			[]Problem{{Path: "manifest.i18n.en.plugin.description", Code: "invalid_text"}}},
		{"emoji with a zero-width joiner", func(d doc) { d.en()["plugin.name"] = "Pride " + string([]rune{0x1f3f3, 0xfe0f, 0x200d, 0x1f308}) }, nil},
		{"Persian with a zero-width non-joiner", func(d doc) { d.en()["card.now"] = "می" + string(rune(0x200c)) + "خواهم" }, nil},
		{"control in label", func(d doc) { d.en()["card.now"] = "Now\x07" },
			[]Problem{{Path: "manifest.i18n.en.card.now", Code: "invalid_text"}}},
		{"newline in es label", func(d doc) { d.i18n()["es"] = map[string]any{"card.now": "Ahora\n"} },
			[]Problem{{Path: "manifest.i18n.es.card.now", Code: "invalid_text"}}},
		{"regional locale", func(d doc) { d.i18n()["pt-BR"] = map[string]any{"card.now": "Agora"} }, nil},
		{"bad locale", func(d doc) { d.i18n()["ES_es"] = map[string]any{"card.now": "Ahora"} },
			[]Problem{{Path: "manifest.i18n", Code: "invalid_key"}}},
		{"long locale", func(d doc) { d.i18n()[strings.Repeat("e", 200)] = map[string]any{} },
			[]Problem{{Path: "manifest.i18n", Code: "invalid_key"}}},
		{"bad key", func(d doc) { d.en()["card now"] = "x" },
			[]Problem{{Path: "manifest.i18n.en", Code: "invalid_key"}}},
		{"long key", func(d doc) { d.en()[strings.Repeat("k", 101)] = "x" },
			[]Problem{{Path: "manifest.i18n.en", Code: "invalid_key"}}},
		{"unsupported view", func(d doc) { d.card(1)["view"] = "calendar" },
			[]Problem{{Path: "manifest.cards[1].view", Code: "unsupported_view"}}},
		// A host view without a declarative mapping is not offered (ADR 0042).
		{"status view", func(d doc) { d.card(1)["view"] = "status" },
			[]Problem{{Path: "manifest.cards[1].view", Code: "unsupported_view"}}},
		// posters shows images NaviDock fetches: built-ins only (ADR 0064).
		{"posters view", func(d doc) { d.card(1)["view"] = "posters" },
			[]Problem{{Path: "manifest.cards[1].view", Code: "unsupported_view"}}},
		// counts has a mapping shape (ADR 0024, M5c).
		{"counts view", func(d doc) { d.card(1)["view"] = "counts" }, nil},
		// gauge and chart have mapping shapes (ADR 0059, M12d).
		{"gauge view", func(d doc) { d.card(1)["view"] = "gauge" }, nil},
		{"chart view", func(d doc) { d.card(1)["view"] = "chart" }, nil},
		{"built-in id", func(d doc) {
			d.manifest()["id"] = "news"
			d.card(0)["type"] = "news.now"
			d.card(1)["type"] = "news.week"
		}, []Problem{{Path: "manifest.id", Code: "id_taken"}}},
		{"bad field", func(d doc) {
			d.card(0)["fields"].([]any)[1].(map[string]any)["default"] = "k"
		}, []Problem{{Path: "manifest.cards[0].fields[1].default", Code: "invalid_default"}}},
		{"bad id also breaks card types", func(d doc) {
			d.manifest()["id"] = "W"
		}, []Problem{
			{Path: "manifest.id", Code: "invalid_format"},
			{Path: "manifest.cards[0].type", Code: "invalid_format"},
			{Path: "manifest.cards[1].type", Code: "invalid_format"},
		}},
		{"size", func(d doc) { d.card(1)["h"] = 5 },
			[]Problem{{Path: "manifest.cards[1].h", Code: "out_of_range"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := validDoc(t)
			tt.change(d)
			_, err := Parse(d.bytes(t), expectFor(&fakeRuntime{}))
			if got := problemsOf(t, err); !slices.Equal(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseRuntimeSeam(t *testing.T) {
	compact := func(raw json.RawMessage) string {
		var b bytes.Buffer
		if err := json.Compact(&b, raw); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}

	t.Run("accepts", func(t *testing.T) {
		rt := &fakeRuntime{}
		if _, err := Parse(readPackage(t, "valid.json"), expectFor(rt)); err != nil {
			t.Fatal(err)
		}
		if rt.calls != 1 {
			t.Fatalf("Check called %d times", rt.calls)
		}
		if got := compact(rt.perms); got != `{"hosts":["api.example.org"]}` {
			t.Errorf("perms = %s", got)
		}
		want := map[string]string{
			"weather.now":  `{"url":"https://api.example.org/now?city={city}"}`,
			"weather.week": `{"url":"https://api.example.org/week"}`,
		}
		if len(rt.cards) != len(want) {
			t.Fatalf("cards = %v", rt.cards)
		}
		for typ, w := range want {
			if got := compact(rt.cards[typ]); got != w {
				t.Errorf("fetch of %s = %s, want %s", typ, got, w)
			}
		}
		if rt.manifest.ID != "weather" || len(rt.manifest.Cards) != 2 {
			t.Errorf("manifest = %+v", rt.manifest)
		}
	})

	t.Run("absent parts", func(t *testing.T) {
		rt := &fakeRuntime{}
		if _, err := Parse(readPackage(t, "minimal.json"), expectFor(rt)); err != nil {
			t.Fatal(err)
		}
		if rt.perms != nil || len(rt.cards) != 1 || rt.cards["mini.card"] != nil {
			t.Fatalf("perms %s, cards %v", rt.perms, rt.cards)
		}
	})

	t.Run("null parts are absent", func(t *testing.T) {
		d := validDoc(t)
		d["permissions"] = nil
		d.card(0)["fetch"] = nil
		rt := &fakeRuntime{}
		pkg, err := Parse(d.bytes(t), expectFor(rt))
		if err != nil {
			t.Fatal(err)
		}
		if rt.perms != nil || rt.cards["weather.now"] != nil || rt.cards["weather.week"] == nil {
			t.Fatalf("perms %q, cards %q", rt.perms, rt.cards)
		}
		if pkg.Permissions != nil || pkg.Fetch["weather.now"] != nil {
			t.Fatalf("package perms %q, fetch %q", pkg.Permissions, pkg.Fetch)
		}
	})

	t.Run("refuses with a path", func(t *testing.T) {
		refusal := []Problem{
			{Path: "permissions.hosts[0]", Code: "invalid_host"},
			{Path: "manifest.cards[1].fetch.url", Code: "invalid_format"},
		}
		rt := &fakeRuntime{problems: refusal}
		_, err := Parse(readPackage(t, "valid.json"), expectFor(rt))
		if got := problemsOf(t, err); !slices.Equal(got, refusal) {
			t.Fatalf("problems %v, want %v", got, refusal)
		}
	})

	t.Run("not called on an invalid manifest", func(t *testing.T) {
		rt := &fakeRuntime{}
		if _, err := Parse(readPackage(t, "version-mismatch.json"), expectFor(rt)); err == nil || rt.calls != 0 {
			t.Fatalf("err %v, calls %d", err, rt.calls)
		}
	})
}

func TestParsePackage(t *testing.T) {
	data := readPackage(t, "valid.json")
	pkg, err := Parse(data, expectFor(&fakeRuntime{}))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if pkg.Source != "github.com/acme/navidock-weather" || pkg.Version != "1.2.0" ||
		pkg.SHA256 != hex.EncodeToString(sum[:]) || pkg.NameKey != "plugin.name" ||
		pkg.DescriptionKey != "plugin.description" || pkg.Runtime != "fake" {
		t.Fatalf("package = %+v", pkg)
	}
	if string(pkg.Permissions) != `{"hosts": ["api.example.org"]}` {
		t.Errorf("permissions = %s", pkg.Permissions)
	}
	if pkg.Manifest.ID != "weather" || pkg.Manifest.Cards[0].TTL != 10*time.Minute || pkg.Manifest.Cards[1].W != 4 {
		t.Errorf("manifest = %+v", pkg.Manifest)
	}
	if len(pkg.Fetch) != 2 || pkg.Fetch["weather.week"] == nil {
		t.Errorf("fetch = %v", pkg.Fetch)
	}

	again, err := Parse(slices.Clone(data), expectFor(&fakeRuntime{}))
	if err != nil || !reflect.DeepEqual(pkg, again) {
		t.Fatalf("second parse differs: %v\n%+v\n%+v", err, pkg, again)
	}
	edited := slices.Clone(data)
	edited[len(edited)-1] = ' '
	if other, err := Parse(edited, expectFor(&fakeRuntime{})); err != nil || other.SHA256 == pkg.SHA256 {
		t.Fatalf("digest ignores a byte change: %v", err)
	}

	d := validDoc(t)
	d.card(0)["ttlSec"] = 1
	d.card(1)["ttlSec"] = 999999999
	pkg, err = Parse(d.bytes(t), expectFor(&fakeRuntime{}))
	if err != nil || pkg.Manifest.Cards[0].TTL != MinTTL || pkg.Manifest.Cards[1].TTL != integration.MaxTTL {
		t.Fatalf("TTL not clamped: %v %+v", err, pkg.Manifest.Cards)
	}

	e := expectFor(&fakeRuntime{})
	e.Source = "https://gitlab.com/acme/weather"
	_, err = Parse(data, e)
	if got := problemsOf(t, err); !slices.Equal(got, []Problem{{Path: "source", Code: "invalid_source"}}) {
		t.Fatalf("bad source: %v", got)
	}
}

// stub serves a manifest as a built-in would.
type stub struct{ m integration.Manifest }

func (s stub) Manifest() integration.Manifest { return s.m }
func (stub) Fetch(context.Context, integration.Card, integration.Env) (integration.Value, error) {
	return integration.Value{}, nil
}

// Built-ins still need en and es; plugins need only en.
func TestEnglishOnlyIsPluginOnly(t *testing.T) {
	pkg, err := Parse(readPackage(t, "valid.json"), expectFor(&fakeRuntime{}))
	if err != nil {
		t.Fatalf("plugin.Parse refused an en-only package: %v", err)
	}
	if _, ok := pkg.Manifest.I18n["es"]; ok {
		t.Fatal("fixture is not en-only")
	}
	_, err = integration.NewRegistry(stub{pkg.Manifest})
	if err == nil || !strings.Contains(err.Error(), `missing in "es"`) {
		t.Fatalf("NewRegistry accepted an en-only manifest: %v", err)
	}
}

func TestParseEnvelope(t *testing.T) {
	tests := []struct {
		file   string
		data   []byte // instead of file
		expect func(e *Expect)
		want   []Problem // nil = valid
	}{
		{file: "valid.json"},
		{file: "minimal.json"},
		{data: append(append([]byte(`{"format":1,"x":"`), bytes.Repeat([]byte("a"), MaxSize)...), `"}`...),
			want: []Problem{{Code: "too_large"}}},
		{file: "truncated.json", want: []Problem{{Code: "invalid_json"}}},
		{data: []byte(`null`), want: []Problem{{Code: "invalid_json"}}},
		{data: []byte(`[1]`), want: []Problem{{Code: "invalid_json"}}},
		{file: "runtime-number.json", want: []Problem{{Path: "runtime", Code: "invalid_json"}}},
		{file: "card-ttl-string.json", want: []Problem{{Path: "manifest.cards[1].ttlSec", Code: "invalid_json"}}},
		{data: []byte(`{"format":1,"manifest":{"contract":1,"cards":[{"type":"x.y"},{"fields":[{"key":"a"},{"min":"1"}]}]}}`),
			want: []Problem{{Path: "manifest.cards[1].fields[1].min", Code: "invalid_json"}}},
		{data: []byte(`{"format":1,"manifest":{"contract":1,"cards":{"a":1}}}`),
			want: []Problem{{Path: "manifest.cards", Code: "invalid_json"}}},
		{file: "format-2.json", want: []Problem{{Path: "format", Code: "unsupported_format"}}},
		{file: "format-missing.json", want: []Problem{{Path: "format", Code: "unsupported_format"}}},
		{file: "unknown-key.json", want: []Problem{{Path: "homepage", Code: "unknown_field"}}},
		{file: "version-mismatch.json", want: []Problem{{Path: "manifest.version", Code: "version_mismatch"}}},
		{file: "minimal.json", expect: func(e *Expect) { e.Version = "1.3.0" },
			want: []Problem{{Path: "manifest.version", Code: "version_mismatch"}}},
		{file: "contract-2.json", want: []Problem{{Path: "manifest.contract", Code: "unsupported_contract"}}},
		{file: "min-host-2.json", want: []Problem{{Path: "minHost", Code: "host_too_old"}}},
		{file: "min-host-2.json", expect: func(e *Expect) { e.HostVersion = "2.0.0" }},
		{file: "min-host-2.json", expect: func(e *Expect) { e.HostVersion = "v2.1.0" }},
		{file: "min-host-2.json", expect: func(e *Expect) { e.HostVersion = "2.0.0-rc.1" },
			want: []Problem{{Path: "minHost", Code: "host_too_old"}}},
		{file: "min-host-2.json", expect: func(e *Expect) { e.HostVersion = "dev" }},
		{file: "min-host-2.json", expect: func(e *Expect) { e.HostVersion = "" }},
		{file: "min-host-invalid.json", want: []Problem{{Path: "minHost", Code: "invalid_format"}}},
		{file: "runtime-wasm.json", want: []Problem{{Path: "runtime", Code: "unsupported_runtime"}}},
		{file: "minimal.json", expect: func(e *Expect) { e.Runtimes = nil },
			want: []Problem{{Path: "runtime", Code: "unsupported_runtime"}}},
	}
	for _, tt := range tests {
		name := tt.file
		if name == "" {
			name = string(tt.data[:min(len(tt.data), 12)])
		}
		t.Run(name, func(t *testing.T) {
			data := tt.data
			if data == nil {
				data = readPackage(t, tt.file)
			}
			e := expectFor(&fakeRuntime{})
			if tt.expect != nil {
				tt.expect(&e)
			}
			_, err := Parse(data, e)
			if got := problemsOf(t, err); !slices.Equal(got, tt.want) {
				t.Fatalf("problems %v, want %v", got, tt.want)
			}
		})
	}
}

// M8f AC1: plugins may declare a connection taking its origin from a
// user-typed url field (ADR 0021 Q6 = B); a fixed origin is Q6 option C.
func TestParseConnections(t *testing.T) {
	conn := func(d doc) {
		d.manifest()["connection"] = map[string]any{"labelKey": "card.now", "urlField": "url",
			"fields": []any{map[string]any{"key": "url", "type": "url", "labelKey": "card.now", "required": true}},
			"secret": map[string]any{"labelKey": "card.now", "in": "header", "name": "X-Api-Key"}}
	}
	field := func(d doc) {
		d.card(1)["fields"] = append(d.card(1)["fields"].([]any), map[string]any{"key": "server", "type": "connection", "labelKey": "card.now", "required": true})
	}
	n := func(t *testing.T) int { return len(validDoc(t).card(1)["fields"].([]any)) }
	tests := []struct {
		name   string
		change func(d doc)
		want   func(t *testing.T) []Problem
	}{
		{"manifest connection", conn, func(*testing.T) []Problem { return nil }},
		{"connection field", func(d doc) { conn(d); field(d) }, func(*testing.T) []Problem { return nil }},
		{"connection field without a connection", field, func(t *testing.T) []Problem {
			return []Problem{{Path: fmt.Sprintf("manifest.cards[1].fields[%d].type", n(t)), Code: "unknown_type"}}
		}},
		{"fixed origin", func(d doc) {
			conn(d)
			c := d.manifest()["connection"].(map[string]any)
			delete(c, "urlField")
			c["origin"] = "https://api.example.org"
		}, func(*testing.T) []Problem {
			return []Problem{{Path: "manifest.connection.origin", Code: "unsupported_feature"}}
		}},
		{"url field not required", func(d doc) {
			conn(d)
			d.manifest()["connection"].(map[string]any)["fields"].([]any)[0].(map[string]any)["required"] = false
		}, func(*testing.T) []Problem {
			return []Problem{{Path: "manifest.connection.urlField", Code: "invalid_format"}}
		}},
		{"optional connection field", func(d doc) {
			conn(d)
			field(d)
			fs := d.card(1)["fields"].([]any)
			fs[len(fs)-1].(map[string]any)["required"] = false
		}, func(t *testing.T) []Problem {
			return []Problem{{Path: fmt.Sprintf("manifest.cards[1].fields[%d].required", n(t)), Code: "invalid_format"}}
		}},
		{"null connection", func(d doc) { d.manifest()["connection"] = nil }, func(*testing.T) []Problem { return nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := validDoc(t)
			tt.change(d)
			_, err := Parse(d.bytes(t), expectFor(&fakeRuntime{}))
			if got, want := problemsOf(t, err), tt.want(t); !slices.Equal(got, want) {
				t.Fatalf("problems %v, want %v", got, want)
			}
		})
	}
}
