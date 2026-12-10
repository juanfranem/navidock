package traefik

import (
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// AC1
func TestManifest(t *testing.T) {
	if _, err := integration.NewRegistry(New()); err != nil {
		t.Fatalf("manifest invalid: %v", err)
	}
	m := New().Manifest()
	if m.ID != "traefik" || m.Category != integration.CategoryNetwork || !m.Private {
		t.Errorf("id/category/private = %q %q %v", m.ID, m.Category, m.Private)
	}
	var _ integration.ConnectionTester = New()

	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS {
		t.Fatalf("connection = %+v", c)
	}
	names := map[string]bool{}
	for _, f := range c.Fields {
		names[f.Key] = true
	}
	if !names["url"] || !names["username"] {
		t.Errorf("connection fields = %v", names)
	}
	s := c.Secret
	if s == nil || s.In != integration.SecretInBasic || s.UserField != "username" || !s.Optional {
		t.Errorf("secret = %+v", s)
	}
	for _, lang := range []string{"en", "es"} {
		help := m.I18n[lang]["urlHelp"] + " " + m.I18n[lang]["passwordHelp"]
		for _, want := range []string{"8080", "forwardAuth", "basicAuth", "api@internal"} {
			if !strings.Contains(help, want) {
				t.Errorf("%s help lacks %q", lang, want)
			}
		}
	}

	want := map[string]struct {
		view  string
		stat  bool
		ttl   time.Duration
		w, h  int
		limit bool
	}{
		"traefik.overview": {"counts", true, time.Minute, 2, 1, false},
		"traefik.problems": {"list", true, time.Minute, 2, 2, true},
	}
	if len(m.Cards) != len(want) {
		t.Fatalf("%d cards, want %d", len(m.Cards), len(want))
	}
	for _, cs := range m.Cards {
		w, ok := want[cs.Type]
		if !ok {
			t.Errorf("unexpected card %s", cs.Type)
			continue
		}
		if cs.View != w.view || cs.Stat != w.stat || cs.TTL != w.ttl || cs.W != w.w || cs.H != w.h {
			t.Errorf("%s = %s stat=%v ttl=%v %dx%d", cs.Type, cs.View, cs.Stat, cs.TTL, cs.W, cs.H)
		}
		keys := map[string]bool{}
		for _, f := range cs.Fields {
			keys[f.Key] = true
			if f.Key == "limit" && (f.Min == nil || *f.Min != 1 || f.Max == nil || *f.Max != 50 || string(f.Default) != "10") {
				t.Errorf("%s limit = %+v", cs.Type, f)
			}
		}
		if !keys["connection"] || keys["limit"] != w.limit {
			t.Errorf("%s fields = %v", cs.Type, keys)
		}
		for _, lang := range []string{"en", "es"} {
			for _, k := range []string{cs.LabelKey} {
				if m.I18n[lang][k] == "" {
					t.Errorf("%s: no %s text %q", cs.Type, lang, k)
				}
			}
		}
	}
	for k := range m.I18n["en"] {
		if m.I18n["es"][k] == "" {
			t.Errorf("no es text for %q", k)
		}
	}
	for k := range m.I18n["es"] {
		if m.I18n["en"][k] == "" {
			t.Errorf("no en text for %q", k)
		}
	}
}
