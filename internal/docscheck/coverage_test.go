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
		{[]string{"AEMET forecast", "AEMET hourly forecast", "AEMET weather warnings"}, "AEMET"},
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

var level1Heading = regexp.MustCompile(`(?m)^# (.+)$`)

// TestBuiltinCardsDocumented: every built-in card type appears as inline
// code in the page of its integration (docs/user/integrations/<id>.md), whose
// "# " title names the integration in English, and the overview
// docs/user/integrations.md names every integration.
func TestBuiltinCardsDocumented(t *testing.T) {
	root := repoRoot(t)
	ov, err := os.ReadFile(filepath.Join(root, "docs", "user", "integrations.md"))
	if err != nil {
		t.Fatal(err)
	}
	overview := string(ov)
	for _, in := range builtin.All() {
		m := in.Manifest()
		rel := "docs/user/integrations/" + m.ID + ".md"
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		page := string(b)
		var labels []string
		for _, c := range m.Cards {
			labels = append(labels, m.I18n["en"][c.LabelKey])
			if !strings.Contains(page, "`"+c.Type+"`") {
				t.Errorf("%s does not mention the card type `%s`", rel, c.Type)
			}
		}
		name := englishName(labels)
		if name == "" {
			t.Errorf("%s: its cards' English labels share no name: %q", m.ID, labels)
			continue
		}
		title := ""
		if h := level1Heading.FindStringSubmatch(page); h != nil {
			title = h[1]
		}
		if !strings.Contains(title, name) {
			t.Errorf("%s: the \"# \" title %q does not contain %q", rel, title, name)
		}
		if !strings.Contains(overview, "](integrations/"+m.ID+".md") || !strings.Contains(overview, name) {
			t.Errorf("docs/user/integrations.md does not link integrations/%s.md with the name %q", m.ID, name)
		}
	}
}
