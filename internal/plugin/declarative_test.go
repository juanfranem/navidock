package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// declarativeExpect is the Expect of the example fixtures.
func declarativeExpect(source, version string) Expect {
	return Expect{
		Source:      source,
		Version:     version,
		HostVersion: "dev",
		Runtimes:    map[string]Runtime{RuntimeDeclarative: Declarative{}},
	}
}

// examplePackage parses one of the example fixtures with the real runtime.
func examplePackage(t *testing.T, name string) Package {
	t.Helper()
	versions := map[string]string{"pihole.json": "1.0.0", "weather.json": "v2.1.0"}
	pkg, err := Parse(readPackage(t, name), declarativeExpect("acme/navidock-"+strings.TrimSuffix(name, ".json"), versions[name]))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return pkg
}

func TestExamplePackagesAreValid(t *testing.T) {
	for _, name := range []string{"pihole.json", "weather.json"} {
		pkg := examplePackage(t, name)
		impl, err := Declarative{}.New(pkg)
		if err != nil {
			t.Fatalf("%s: New = %v", name, err)
		}
		if !reflect.DeepEqual(impl.Manifest(), pkg.Manifest) {
			t.Fatalf("%s: manifest changed", name)
		}
	}
}

// checkBase is the pihole card with one field of every type, to point
// placeholders at.
func checkBase(t *testing.T) integration.Manifest {
	t.Helper()
	m := examplePackage(t, "pihole.json").Manifest
	one, ten := 1, 10
	m.Cards[0].Fields = []integration.Field{
		{Key: "server", Type: integration.FieldURL, LabelKey: "f.server"},
		{Key: "limit", Type: integration.FieldNumber, LabelKey: "f.limit", Min: &one, Max: &ten},
		{Key: "name", Type: integration.FieldText, LabelKey: "f.limit"},
		{Key: "kind", Type: integration.FieldSelect, LabelKey: "f.limit", Choices: []integration.Choice{{Value: "a", LabelKey: "f.limit"}}},
		{Key: "flag", Type: integration.FieldBoolean, LabelKey: "f.limit"},
		{Key: "tags", Type: integration.FieldList, LabelKey: "f.limit", Items: integration.FieldText, MaxItems: 3},
	}
	return m
}

func TestDeclarativeCheck(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "check-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name        string
		View        string
		Stat        *bool
		Permissions json.RawMessage
		Fetch       json.RawMessage
		Want        [][2]string
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			m := checkBase(t)
			if c.View != "" {
				m.Cards[0].View = c.View
			}
			if c.Stat != nil {
				m.Cards[0].Stat = *c.Stat
			}
			got := Declarative{}.Check(nilIfNull(c.Permissions), map[string]json.RawMessage{"pihole.summary": nilIfNull(c.Fetch)}, m)
			var want []Problem
			for _, w := range c.Want {
				want = append(want, Problem{Path: w[0], Code: w[1]})
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("problems\n %v\nwant\n %v", got, want)
			}
		})
	}
}

func TestDeclarativeCheckLimits(t *testing.T) {
	m := checkBase(t)
	pad := strings.Repeat("a", 16<<10)
	big := json.RawMessage(`{"url":"{{options.server}}/` + pad + `","data":{"items":{"each":"/a","title":"/t"}}}`)
	if got := (Declarative{}).Check(nil, map[string]json.RawMessage{"pihole.summary": big}, m); !reflect.DeepEqual(got, []Problem{{Path: "manifest.cards[0].fetch", Code: CodeTooLarge}}) {
		t.Fatalf("16 KiB fetch block: %v", got)
	}
	hosts := make([]string, 21)
	for i := range hosts {
		hosts[i] = "h" + strings.Repeat("x", i) + ".example.org"
	}
	perms, _ := json.Marshal(map[string]any{"hosts": hosts})
	fetch := json.RawMessage(`{"url":"{{options.server}}/","data":{"items":{"each":"/a","title":"/t"}}}`)
	if got := (Declarative{}).Check(perms, map[string]json.RawMessage{"pihole.summary": fetch}, m); !reflect.DeepEqual(got, []Problem{{Path: "permissions.hosts", Code: CodeTooMany}}) {
		t.Fatalf("21 hosts: %v", got)
	}
	perms, _ = json.Marshal(map[string]any{"hosts": hosts[:20]})
	if got := (Declarative{}).Check(perms, map[string]json.RawMessage{"pihole.summary": fetch}, m); got != nil {
		t.Fatalf("20 hosts: %v", got)
	}
}

func TestParseRefusesBadFetchBlocks(t *testing.T) {
	var d doc
	if err := json.Unmarshal(readPackage(t, "pihole.json"), &d); err != nil {
		t.Fatal(err)
	}
	d.card(0)["fetch"].(map[string]any)["headers"] = map[string]any{"Cookie": "a=b"}
	_, err := Parse(d.bytes(t), declarativeExpect("acme/pihole", "1.0.0"))
	if got := problemsOf(t, err); !reflect.DeepEqual(got, []Problem{{Path: "manifest.cards[0].fetch.headers.Cookie", Code: CodeDeniedHeader}}) {
		t.Fatalf("problems = %v", got)
	}
}

func TestCheckRefusesTheHostAuthHeader(t *testing.T) {
	m := checkBase(t)
	fetch := map[string]json.RawMessage{"pihole.summary": json.RawMessage(
		`{"url": "{{options.server}}/", "headers": {"X-Navidock-Who": "admin"}, "data": {"items": {"each": "/a", "title": "/t"}}}`)}
	if ps := (Declarative{}).Check(nil, fetch, m); len(ps) != 0 {
		t.Fatalf("without -auth-header: %v, want none", ps)
	}
	ps := Declarative{DeniedHeaders: []string{"x-navidock-who"}}.Check(nil, fetch, m)
	want := []Problem{{Path: "manifest.cards[0].fetch.headers.X-Navidock-Who", Code: CodeDeniedHeader}}
	if !reflect.DeepEqual(ps, want) {
		t.Fatalf("with -auth-header: %v, want %v", ps, want)
	}
}

func TestTargets(t *testing.T) {
	if got, want := Targets(examplePackage(t, "pihole.json")), map[string]CardTarget{
		"pihole.summary": {URLField: "server", Fields: []string{"limit"}, ConnectionFields: []string{}},
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("pihole: %+v, want %+v", got, want)
	}
	if got, want := Targets(examplePackage(t, "weather.json")), map[string]CardTarget{
		"skycast.week": {Host: "api.weather.example", Scheme: "https", Fields: []string{"lat", "lon", "units"}, ConnectionFields: []string{}},
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("weather: %+v, want %+v", got, want)
	}

	// Path and header placeholders count too, in the manifest's field order.
	var d doc
	if err := json.Unmarshal(readPackage(t, "weather.json"), &d); err != nil {
		t.Fatal(err)
	}
	fetch := d.card(0)["fetch"].(map[string]any)
	fetch["url"] = "https://API.weather.example/v1/{{options.units}}"
	fetch["query"] = map[string]any{"lat": "{{options.lat}}"}
	fetch["headers"] = map[string]any{"X-Key": "{{options.lon}}", "Accept": "application/json"}
	pkg, err := Parse(d.bytes(t), declarativeExpect("acme/navidock-weather", "2.1.0"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := Targets(pkg)["skycast.week"], (CardTarget{Host: "api.weather.example", Scheme: "https", Fields: []string{"lat", "lon", "units"}, ConnectionFields: []string{}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("placeholders: %+v, want %+v", got, want)
	}

	// Plain http is reported, so the UI can warn about it.
	fetch["url"] = "http://api.weather.example/v1/{{options.units}}"
	pkg, err = Parse(d.bytes(t), declarativeExpect("acme/navidock-weather", "2.1.0"))
	if err != nil {
		t.Fatal(err)
	}
	if got := Targets(pkg)["skycast.week"]; got.Scheme != "http" || got.Host != "api.weather.example" {
		t.Fatalf("http: %+v", got)
	}

	// A card that sends no field still lists none, not null.
	fetch["url"] = "https://api.weather.example/v1/forecast"
	delete(fetch, "query")
	delete(fetch, "headers")
	pkg, err = Parse(d.bytes(t), declarativeExpect("acme/navidock-weather", "2.1.0"))
	if err != nil {
		t.Fatal(err)
	}
	if got := Targets(pkg)["skycast.week"].Fields; got == nil || len(got) != 0 {
		t.Fatalf("no fields: %#v", got)
	}
}
