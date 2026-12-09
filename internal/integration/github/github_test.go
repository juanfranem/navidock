package github

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func TestManifestIsValid(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, ok := reg.Integration("github")
	if !ok || len(m.Cards) != 1 || m.Cards[0].Type != "github.releases" {
		t.Fatalf("manifest = %+v", m)
	}
	if m.Cards[0].TTL.Hours() != 1 || m.Connection == nil || !m.Connection.Secret.Optional {
		t.Errorf("TTL %v / connection %+v", m.Cards[0].TTL, m.Connection)
	}
	// A token with private-repo access must not show those releases to guests.
	if !m.Private {
		t.Error("the integration must be private")
	}
	if m.Connection.Origin != "https://api.github.com" || m.Connection.Secret.In != integration.SecretInHeader ||
		m.Connection.Secret.Name != "Authorization" || m.Connection.Secret.Prefix != "Bearer " {
		t.Errorf("connection = %+v", m.Connection)
	}
}

func TestValidateOptions(t *testing.T) {
	long := strings.Repeat("a", 40)
	tests := []struct {
		name  string
		repos []string
		bad   []string // paths with a problem
	}{
		{"ok", []string{"jellyfin/jellyfin", "a-b/c.d_e-f", "x/.github"}, nil},
		{"no slash", []string{"jellyfin"}, []string{"repos[0]"}},
		{"two slashes", []string{"a/b/c"}, []string{"repos[0]"}},
		{"owner too long", []string{long + "/r"}, []string{"repos[0]"}},
		{"owner underscore", []string{"a_b/r"}, []string{"repos[0]"}},
		{"repo dot", []string{"a/."}, []string{"repos[0]"}},
		{"repo dotdot", []string{"a/.."}, []string{"repos[0]"}},
		{"repo query", []string{"a/b?x=1"}, []string{"repos[0]"}},
		{"repo too long", []string{"a/" + strings.Repeat("r", 101)}, []string{"repos[0]"}},
		{"traversal", []string{"a/b%2f..%2f"}, []string{"repos[0]"}},
		{"url", []string{"https://github.com/a/b"}, []string{"repos[0]"}},
		{"second bad", []string{"a/b", "c d/e"}, []string{"repos[1]"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, _ := json.Marshal(map[string]any{"repos": tt.repos})
			var got []string
			for _, p := range New().ValidateOptions("github.releases", raw, "options") {
				got = append(got, strings.TrimPrefix(p.Path, "options."))
			}
			if strings.Join(got, ",") != strings.Join(tt.bad, ",") {
				t.Errorf("problems = %v, want %v", got, tt.bad)
			}
		})
	}
}

func TestRepoCounts(t *testing.T) {
	m := New().Manifest()
	if f := m.Cards[0].Fields[1]; f.Key != "repos" || !f.Required || f.MaxItems != 10 {
		t.Errorf("repos field = %+v", f)
	}
}

func TestTextsInEnglishAndSpanish(t *testing.T) {
	m := New().Manifest()
	if len(m.I18n["en"]) == 0 || len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Fatalf("en has %d keys, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
	keys := []string{m.Connection.LabelKey, m.Connection.Secret.LabelKey, m.Connection.Secret.HelpKey}
	for _, c := range m.Cards {
		keys = append(keys, c.LabelKey)
		for _, f := range c.Fields {
			keys = append(keys, f.LabelKey, f.HelpKey)
		}
	}
	for _, lang := range []string{"en", "es"} {
		for _, k := range keys {
			if k != "" && m.I18n[lang][k] == "" {
				t.Errorf("%s: missing text %q", lang, k)
			}
		}
	}
}
