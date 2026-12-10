package opnsense

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// AC1
func TestManifest(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatalf("manifest invalid: %v", err)
	}
	m, impl, _ := reg.Integration("opnsense")
	if m.Category != integration.CategoryNetwork || !m.Private {
		t.Errorf("category %q, private %v", m.Category, m.Private)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || !c.Testable {
		t.Fatalf("connection %+v", c)
	}
	s := c.Secret
	if s == nil || s.In != integration.SecretInBasic || s.UserField != "key" || s.Optional {
		t.Fatalf("secret %+v", s)
	}
	var key *integration.Field
	for i := range c.Fields {
		if c.Fields[i].Key == "key" {
			key = &c.Fields[i]
		}
	}
	if key == nil || key.Type != integration.FieldText || key.MaxLength != 128 || !key.Required {
		t.Errorf("key field %+v", key)
	}
	want := map[string]struct {
		view string
		ttl  time.Duration
	}{"opnsense.gateways": {"list", 30 * time.Second}, "opnsense.traffic": {"chart", 30 * time.Second}}
	if len(m.Cards) != len(want) {
		t.Fatalf("%d cards", len(m.Cards))
	}
	for _, cs := range m.Cards {
		w, ok := want[cs.Type]
		if !ok || cs.View != w.view || !cs.Stat || cs.TTL != w.ttl || cs.W != 2 || cs.H != 2 {
			t.Errorf("card %+v", cs)
		}
	}
	for opts, valid := range map[string]bool{
		`{"connection":"c1"}`:                                               true,
		`{"connection":"c1","interface":"opt1"}`:                            true,
		`{"connection":"c1","interface":"` + strings.Repeat("a", 33) + `"}`: false,
	} {
		spec, _, _ := reg.Lookup("opnsense.traffic")
		if got := len(integration.ValidateOptions(spec.Fields, json.RawMessage(opts), "options")) == 0; got != valid {
			t.Errorf("%s: valid %v, want %v", opts, got, valid)
		}
	}
	// Every text in both languages; the help names the privileges and the one-time secret.
	if len(m.I18n["en"]) < 10 || len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("texts: en %d, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
	for k := range m.I18n["en"] {
		if _, ok := m.I18n["es"][k]; !ok {
			t.Errorf("es misses %q", k)
		}
	}
	for _, lang := range []string{"en", "es"} {
		help := m.I18n[lang][s.HelpKey] + " " + m.I18n[lang]["keyHelp"]
		for _, w := range []string{"Gateways", "Traffic"} {
			if !strings.Contains(help, w) {
				t.Errorf("%s help lacks %q", lang, w)
			}
		}
	}
}
