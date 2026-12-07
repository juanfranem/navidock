package jellyfin

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestManifestIsValid(t *testing.T) {
	j := New()
	if _, err := integration.NewRegistry(j); err != nil {
		t.Fatal(err)
	}
	m := j.Manifest()
	if m.ID != "jellyfin" || m.Version != "1.0.0" {
		t.Errorf("manifest = %s %s", m.ID, m.Version)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Origin != "" ||
		len(c.Fields) != 1 || c.Fields[0].Key != "url" || c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	wantSecret := integration.SecretSpec{
		LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "Authorization",
		Prefix: `MediaBrowser Token="`, Suffix: `"`,
	}
	if c.Secret == nil || *c.Secret != wantSecret {
		t.Errorf("secret = %+v", c.Secret)
	}
	if len(m.Cards) != 1 {
		t.Fatalf("cards = %+v", m.Cards)
	}
	spec := m.Cards[0]
	if spec.Type != "jellyfin.latest" || spec.View != "list" || spec.Stat || spec.TTL != 10*time.Minute || spec.W != 2 || spec.H != 2 {
		t.Errorf("card = %+v", spec)
	}
	keys := map[string]integration.Field{}
	for _, f := range spec.Fields {
		keys[f.Key] = f
	}
	if f := keys["connection"]; f.Type != integration.FieldConnection || !f.Required {
		t.Errorf("connection field = %+v", f)
	}
	kind := keys["kind"]
	var choices []string
	for _, ch := range kind.Choices {
		choices = append(choices, ch.Value)
	}
	if kind.Type != integration.FieldSelect || string(kind.Default) != `"all"` ||
		!reflect.DeepEqual(choices, []string{"all", "movies", "episodes", "albums"}) {
		t.Errorf("kind field = %+v", kind)
	}
	limit := keys["limit"]
	if limit.Type != integration.FieldNumber || limit.Min == nil || *limit.Min != 1 || limit.Max == nil || *limit.Max != 20 ||
		string(limit.Default) != "10" {
		t.Errorf("limit field = %+v", limit)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"keyHelp", "urlHelp", "cardHelp"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
}

func TestOptionValidation(t *testing.T) {
	j := New()
	spec := j.Manifest().Cards[0]
	tests := []struct {
		opts string
		ok   bool
	}{
		{`{"connection":"c1"}`, true},
		{`{"connection":"c1","kind":"movies","limit":20}`, true},
		{`{"connection":"c1","kind":"albums","limit":1}`, true},
		{`{"connection":"c1","kind":"books"}`, false},
		{`{"connection":"c1","limit":0}`, false},
		{`{"connection":"c1","limit":21}`, false},
		{`{"kind":"all"}`, false},
	}
	for _, tt := range tests {
		got := integration.CheckCardOptions(spec, j, json.RawMessage(tt.opts), "o")
		if (len(got) == 0) != tt.ok {
			t.Errorf("%s: problems = %v, want ok %v", tt.opts, got, tt.ok)
		}
	}
}
