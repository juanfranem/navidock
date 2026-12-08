package docscheck_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration/builtin"
)

// englishName is the name every card of an integration starts with: the
// words its card labels share, before any ":" ("Jellyfin: recently added",
// "Jellyfin: libraries" → "Jellyfin"; a single card keeps its whole label).
func englishName(labels []string) string {
	var common []string
	for i, label := range labels {
		name, _, _ := strings.Cut(label, ":")
		words := strings.Fields(name)
		if i == 0 {
			common = words
			continue
		}
		n := 0
		for n < len(common) && n < len(words) && common[n] == words[n] {
			n++
		}
		common = common[:n]
	}
	return strings.Join(common, " ")
}

func TestEnglishName(t *testing.T) {
	cases := []struct {
		labels []string
		want   string
	}{
		{[]string{"News"}, "News"},
		{[]string{"AEMET forecast"}, "AEMET forecast"},
		{[]string{"Jellyfin: recently added", "Jellyfin: now playing"}, "Jellyfin"},
		{[]string{"Frigate events", "Frigate camera"}, "Frigate"},
		{[]string{"Unraid: array", "Unraid: Docker containers"}, "Unraid"},
	}
	for _, c := range cases {
		if got := englishName(c.labels); got != c.want {
			t.Errorf("englishName(%q) = %q, want %q", c.labels, got, c.want)
		}
	}
}

var level2Heading = regexp.MustCompile(`(?m)^## (.+)$`)

// TestBuiltinCardsDocumented: every built-in card type appears as inline
// code in docs/user/integrations.md, and every built-in integration has a
// "## " heading naming it in English.
func TestBuiltinCardsDocumented(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "user", "integrations.md"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	var headings []string
	for _, m := range level2Heading.FindAllStringSubmatch(page, -1) {
		headings = append(headings, m[1])
	}
	for _, in := range builtin.All() {
		m := in.Manifest()
		var labels []string
		for _, c := range m.Cards {
			labels = append(labels, m.I18n["en"][c.LabelKey])
			if !strings.Contains(page, "`"+c.Type+"`") {
				t.Errorf("docs/user/integrations.md does not mention the card type `%s`", c.Type)
			}
		}
		name := englishName(labels)
		if name == "" {
			t.Errorf("%s: its cards' English labels share no name: %q", m.ID, labels)
			continue
		}
		found := false
		for _, h := range headings {
			if strings.Contains(h, name) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("docs/user/integrations.md has no \"## \" heading containing %q (integration %s)", name, m.ID)
		}
	}
}
