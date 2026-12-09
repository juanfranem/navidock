package docscheck_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/builtin"
)

// integrationSections are the "## " sections every integration page has, in
// this order (M10c AC1).
var integrationSections = []string{"Cards", "Connect", "Key permissions", "Options", "Refresh", "What guests see"}

// oldIntegrationAnchors are the anchors docs/user/integrations.md had before
// it became an overview (M10c AC4); links from elsewhere keep working.
var oldIntegrationAnchors = []string{
	"connections-and-secrets", "news", "aemet-forecast", "open-meteo-forecast", "home-assistant-entities",
	"frigate", "jellyfin", "sonarr", "radarr-and-lidarr", "prowlarr", "bazarr", "unraid", "youtube",
}

// guestPhrases are the fixed phrases of "What guests see": a private
// integration says guests must sign in, any other says what guests see
// (M10c AC3).
const (
	guestPhrasePrivate = "Guests must sign in"
	guestPhrasePublic  = "Guests see"
)

var h2Line = regexp.MustCompile(`(?m)^## (.+?)\s*$`)

// splitSections returns the "## " headings of a page in order and the text
// under each. Fenced code is not special-cased: the pages have none with a
// line starting "## ".
func splitSections(page string) (names []string, bodies map[string]string) {
	page = strings.ReplaceAll(page, "\r\n", "\n")
	bodies = map[string]string{}
	idx := h2Line.FindAllStringSubmatchIndex(page, -1)
	for i, m := range idx {
		name := page[m[2]:m[3]]
		end := len(page)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		names = append(names, name)
		bodies[name] = page[m[1]:end]
	}
	return names, bodies
}

// ttlPhrase is how a page words a refresh time: "15 seconds", "minute",
// "5 minutes", "2 hours", so "every " + ttlPhrase reads naturally.
func ttlPhrase(d time.Duration) string {
	switch {
	case d == time.Minute:
		return "minute"
	case d == time.Hour:
		return "hour"
	case d%time.Hour == 0:
		return fmt.Sprintf("%d hours", d/time.Hour)
	case d%time.Minute == 0:
		return fmt.Sprintf("%d minutes", d/time.Minute)
	default:
		return fmt.Sprintf("%d seconds", d/time.Second)
	}
}

func TestTTLPhrase(t *testing.T) {
	cases := map[time.Duration]string{
		15 * time.Second: "15 seconds", 30 * time.Second: "30 seconds", time.Minute: "minute",
		5 * time.Minute: "5 minutes", 30 * time.Minute: "30 minutes", time.Hour: "hour", 2 * time.Hour: "2 hours",
	}
	for d, want := range cases {
		if got := ttlPhrase(d); got != want {
			t.Errorf("ttlPhrase(%v) = %q, want %q", d, got, want)
		}
	}
}

// subsection returns the text of the "### heading" under body ("" if none).
func subsection(body, heading string) string {
	_, rest, ok := strings.Cut(body, "\n### "+heading+"\n")
	if !ok {
		return ""
	}
	if i := strings.Index(rest, "\n### "); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

// integrationPageProblems lists what is wrong with the page of one
// integration: headings, screenshots, connection, options, refresh and the
// guest phrase.
func integrationPageProblems(page string, m integration.Manifest) []string {
	file := "docs/user/integrations/" + m.ID + ".md"
	var problems []string
	add := func(format string, a ...any) { problems = append(problems, file+": "+fmt.Sprintf(format, a...)) }
	names, bodies := splitSections(page)
	if !slices.Equal(names, integrationSections) {
		add("## sections are %q, want %q", names, integrationSections)
		return problems
	}
	cards, connect, options, refresh, guests := bodies["Cards"], bodies["Connect"], bodies["Options"], bodies["Refresh"], bodies["What guests see"]
	if !strings.Contains(cards, "](../cards.md") {
		add("Cards does not link to the gallery ../cards.md")
	}
	en := m.I18n["en"]
	if m.Connection == nil {
		if !strings.Contains(connect, "No connection needed") {
			add("Connect does not say \"No connection needed\"")
		}
	} else if label := en[m.Connection.LabelKey]; !strings.Contains(connect, "\""+label+"\"") {
		add("Connect does not name the connection %q", label)
	}
	for _, c := range m.Cards {
		if !strings.Contains(cards, "](../../images/cards/"+c.Type+".png)") {
			add("Cards does not show ../../images/cards/%s.png", c.Type)
		}
		if !strings.Contains(cards, "`"+c.Type+"`") {
			add("Cards does not mention `%s`", c.Type)
		}
		sub := subsection(options, "`"+c.Type+"`")
		if sub == "" {
			add("Options has no \"### `%s`\" table", c.Type)
		}
		for _, f := range c.Fields {
			if !strings.Contains(sub, "`"+f.Key+"`") {
				add("Options of `%s` does not mention its option `%s`", c.Type, f.Key)
			}
		}
		want := "every " + ttlPhrase(c.TTL)
		found := false
		for _, line := range strings.Split(refresh, "\n") {
			if strings.Contains(line, "`"+c.Type+"`") && strings.Contains(line, want) {
				found = true
			}
		}
		if !found {
			add("Refresh has no line with `%s` and %q (the card's TTL is %v)", c.Type, want, c.TTL)
		}
	}
	// A private card type of a public integration (ADR 0065) says so.
	if !m.Private {
		for _, c := range m.Cards {
			if c.Private && !strings.Contains(guests, "Sign in to see this card") {
				add("What guests see lacks \"Sign in to see this card\": `%s` is a private card", c.Type)
			}
		}
	}
	if m.Private {
		if !strings.Contains(guests, guestPhrasePrivate) {
			add("What guests see lacks %q: the integration is private", guestPhrasePrivate)
		}
	} else {
		if !strings.Contains(guests, guestPhrasePublic) {
			add("What guests see lacks %q", guestPhrasePublic)
		}
		if strings.Contains(guests, guestPhrasePrivate) {
			add("What guests see says guests must sign in, but the integration is not private")
		}
	}
	return problems
}

func TestIntegrationPageProblems(t *testing.T) {
	m := integration.Manifest{
		ID:    "x",
		Cards: []integration.CardSpec{{Type: "x.card", LabelKey: "l", TTL: 30 * time.Second, Fields: []integration.Field{{Key: "limit"}}}},
		I18n:  map[string]map[string]string{"en": {"l": "X"}},
	}
	good := "# X\n\n## Cards\n\n![a](../../images/cards/x.card.png)\n\n`x.card`, [gallery](../cards.md#xcard)\n\n## Connect\n\nNo connection needed.\n\n" +
		"## Key permissions\n\nNone.\n\n## Options\n\n### `x.card`\n\n| `limit` | n |\n\n## Refresh\n\n| `x.card` | every 30 seconds |\n\n## What guests see\n\nGuests see it.\n"
	if got := integrationPageProblems(good, m); len(got) != 0 {
		t.Errorf("good page: %q", got)
	}
	bad := strings.NewReplacer("every 30 seconds", "every minute", "`limit`", "`other`", "Guests see it.", "Guests must sign in.").Replace(good)
	got := strings.Join(integrationPageProblems(bad, m), "\n")
	for _, want := range []string{"does not mention its option `limit`", "Refresh has no line", "lacks \"Guests see\"", "says guests must sign in"} {
		if !strings.Contains(got, want) {
			t.Errorf("bad page: no %q in\n%s", want, got)
		}
	}
	if got := integrationPageProblems("# X\n\n## Cards\n", m); len(got) != 1 || !strings.Contains(got[0], "## sections are") {
		t.Errorf("missing sections: %q", got)
	}
}

// TestIntegrationPages: every built-in integration has its page with the
// agreed sections (M10c AC1, AC2, AC3), and the folder has no other pages.
func TestIntegrationPages(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "docs", "user", "integrations")
	ids := map[string]bool{}
	for _, in := range builtin.All() {
		m := in.Manifest()
		ids[m.ID+".md"] = true
		b, err := os.ReadFile(filepath.Join(dir, m.ID+".md"))
		if err != nil {
			t.Errorf("docs/user/integrations/%s.md: %v", m.ID, err)
			continue
		}
		for _, p := range integrationPageProblems(string(b), m) {
			t.Error(p)
		}
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !ids[e.Name()] {
			t.Errorf("docs/user/integrations/%s is not the page of a built-in integration", e.Name())
		}
	}
}

// TestIntegrationsOverview: docs/user/integrations.md keeps every old anchor,
// each short section pointing at the new page (M10c AC4), and links every
// integration page.
func TestIntegrationsOverview(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "user", "integrations.md"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	names, bodies := splitSections(page)
	sl := newSlugger()
	bySlug := map[string]string{}
	for _, n := range names {
		bySlug[sl.slug(n)] = n
	}
	for _, a := range oldIntegrationAnchors {
		name, ok := bySlug[a]
		if !ok {
			t.Errorf("docs/user/integrations.md lost the anchor #%s", a)
			continue
		}
		if a != "connections-and-secrets" && !strings.Contains(bodies[name], "](integrations/") {
			t.Errorf("the section of #%s does not link to its page under integrations/", a)
		}
	}
	for _, in := range builtin.All() {
		if id := in.Manifest().ID; !strings.Contains(page, "](integrations/"+id+".md") {
			t.Errorf("docs/user/integrations.md does not link integrations/%s.md", id)
		}
	}
}
