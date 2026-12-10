package unifi

import (
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestManifest(t *testing.T) {
	if _, err := integration.NewRegistry(New()); err != nil {
		t.Fatalf("manifest invalid: %v", err)
	}
	m := New().Manifest()
	if m.ID != "unifi" || m.Category != integration.CategoryNetwork || !m.Private {
		t.Errorf("id/category/private = %q %q %v", m.ID, m.Category, m.Private)
	}
	var _ integration.ConnectionTester = New()

	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS {
		t.Fatalf("connection = %+v", c)
	}
	s := c.Secret
	if s == nil || s.In != integration.SecretInHeader || s.Name != "X-API-KEY" || s.Prefix != "" || s.Optional {
		t.Errorf("secret = %+v", s)
	}
	for _, lang := range []string{"en", "es"} {
		help := m.I18n[lang][s.HelpKey]
		for _, want := range []string{"9.0"} {
			if !strings.Contains(help, want) {
				t.Errorf("%s key help lacks %q: %q", lang, want, help)
			}
		}
	}

	want := map[string]struct {
		view  string
		stat  bool
		ttl   time.Duration
		w, h  int
		extra string
	}{
		"unifi.devices": {"status", true, time.Minute, 2, 2, "limit"},
		"unifi.clients": {"counts", true, time.Minute, 2, 1, ""},
		"unifi.gateway": {"gauge", false, 30 * time.Second, 2, 1, ""},
		"unifi.wan":     {"chart", true, 30 * time.Second, 2, 2, ""},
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
		}
		if !keys["connection"] || !keys["site"] || keys["limit"] != (w.extra == "limit") {
			t.Errorf("%s fields = %v", cs.Type, keys)
		}
	}
}
