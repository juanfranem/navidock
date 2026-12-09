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
	problems = append(problems, headerProblems(page, m)...)
	if !slices.Equal(names, integrationSections) {
		add("## sections are %q, want %q", names, integrationSections)
		return problems
	}
	cards, connect, options, refresh, guests := bodies["Cards"], bodies["Connect"], bodies["Options"], bodies["Refresh"], bodies["What guests see"]
	if !strings.Contains(cards, "](../cards.md") {
		add("Cards does not link to the gallery ../cards.md")
	}
	en := m.I18n["en"]
	if m.Connection != nil && !strings.Contains(connect, "](../integrations.md#before-you-connect)") {
		add("Connect does not link ../integrations.md#before-you-connect")
	}
	if m.Connection == nil && strings.Contains(connect, "#before-you-connect") {
		add("Connect links Before you connect, but needs no connection")
	}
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

// introSentence ends the intro of every integration page (M16b AC2).
const introSentence = "Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md)."

// headerProblems checks what opens an integration page: the category line
// right after the title, then an intro ending with the standard sentence
// (M16b AC1, AC2).
func headerProblems(page string, m integration.Manifest) []string {
	file := "docs/user/integrations/" + m.ID + ".md"
	page = strings.ReplaceAll(page, "\r\n", "\n")
	paras := strings.Split(page, "\n\n")
	if len(paras) < 3 || !strings.HasPrefix(paras[0], "# ") {
		return []string{file + ": no title, category line and intro"}
	}
	var ps []string
	title := categoryTitles[m.Category]
	want := "**Category:** [" + title + "](../integrations.md#" + newSlugger().slug(title) + ")"
	if paras[1] != want {
		ps = append(ps, fmt.Sprintf("%s: category line is %q, want %q", file, paras[1], want))
	}
	if !strings.HasSuffix(paras[2], introSentence) {
		ps = append(ps, file+": the intro does not end with the standard sentence about + Add card")
	}
	return ps
}

func TestIntegrationPageProblems(t *testing.T) {
	m := integration.Manifest{
		ID:       "x",
		Category: integration.CategoryNetwork,
		Cards:    []integration.CardSpec{{Type: "x.card", LabelKey: "l", TTL: 30 * time.Second, Fields: []integration.Field{{Key: "limit"}}}},
		I18n:     map[string]map[string]string{"en": {"l": "X"}},
	}
	good := "# X\n\n**Category:** [Network](../integrations.md#network)\n\nIt does X. " + introSentence + "\n\n## Cards\n\n![a](../../images/cards/x.card.png)\n\n`x.card`, [gallery](../cards.md#xcard)\n\n## Connect\n\nNo connection needed.\n\n" +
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
	badHead := strings.Replace(strings.Replace(good, "[Network](../integrations.md#network)", "[Media](../integrations.md#media)", 1), " Add its cards", " Add cards", 1)
	got = strings.Join(integrationPageProblems(badHead, m), "\n")
	for _, want := range []string{"category line is", "intro does not end"} {
		if !strings.Contains(got, want) {
			t.Errorf("bad header: no %q in\n%s", want, got)
		}
	}
	withConn := m
	withConn.Connection = &integration.ConnectionSpec{LabelKey: "l"}
	got = strings.Join(integrationPageProblems(strings.Replace(good, "No connection needed.", "Connect \"X\".", 1), withConn), "\n")
	if !strings.Contains(got, "does not link ../integrations.md#before-you-connect") {
		t.Errorf("missing Before you connect link not caught:\n%s", got)
	}
	if got := integrationPageProblems(strings.SplitN(good, "## Cards", 2)[0]+"## Cards\n", m); len(got) != 1 || !strings.Contains(got[0], "## sections are") {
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
	if !slices.Contains(names, "Before you connect") {
		t.Error("docs/user/integrations.md has no ## Before you connect")
	} else if slices.Index(names, "Before you connect") > slices.Index(names, "Connections and secrets") {
		t.Error("## Before you connect must come before ## Connections and secrets")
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

// categoryTitles are the English titles of the integration categories, in the
// order of integration.Categories (M16a AC4, ADR 0070).
var categoryTitles = map[integration.Category]string{
	integration.CategoryMedia:      "Media",
	integration.CategoryArr:        `Media management (\*arr)`,
	integration.CategoryDownloads:  "Downloads",
	integration.CategoryNetwork:    "Network",
	integration.CategoryServer:     "Servers and containers",
	integration.CategoryMonitoring: "Monitoring",
	integration.CategoryHome:       "Smart home and cameras",
	integration.CategoryApps:       "Apps",
	integration.CategoryInfo:       "News, weather and calendars",
}

// tiles splits a category section into its grid-card tiles (list items that
// start at column 0 with "-   ").
func tiles(body string) []string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if i := strings.Index(body, "\n</div>"); i >= 0 {
		body = body[:i]
	}
	return strings.Split(body, "\n-   ")[1:]
}

// tileProblems lists what is wrong with the tile of one integration.
func tileProblems(tile string, m integration.Manifest, imageExists func(string) bool) []string {
	var ps []string
	add := func(format string, a ...any) { ps = append(ps, m.ID+": "+fmt.Sprintf(format, a...)) }
	lines := strings.Split(tile, "\n")
	if !strings.HasPrefix(lines[0], "**[") || !strings.Contains(lines[0], "](integrations/"+m.ID+".md)") {
		add("tile does not start with a link to integrations/%s.md: %q", m.ID, lines[0])
	}
	desc, guests := false, false
	for _, l := range lines[1:] {
		l = strings.TrimSpace(l)
		switch {
		case l == "" || l == "---" || strings.HasPrefix(l, "!["):
		case strings.HasPrefix(l, "`"):
		case strings.HasPrefix(l, "Guests:"):
			guests = strings.TrimSpace(strings.TrimPrefix(l, "Guests:")) != ""
		default:
			desc = true
		}
	}
	if !desc {
		add("tile has no description line")
	}
	if !guests {
		add("tile has no \"Guests:\" line")
	}
	if len(m.Cards) > 0 {
		img := "](../images/cards/" + m.Cards[0].Type + ".png)"
		if !strings.Contains(tile, img) {
			add("tile does not show ../images/cards/%s.png", m.Cards[0].Type)
		} else if !imageExists(m.Cards[0].Type) {
			add("docs/images/cards/%s.png does not exist", m.Cards[0].Type)
		}
	}
	for _, c := range m.Cards {
		if !strings.Contains(tile, "`"+c.Type+"`") {
			add("tile does not list `%s`", c.Type)
		}
	}
	return ps
}

// TestIntegrationsCatalog: the overview has one section per category, in the
// order of integration.Categories, each holding a grid of one tile per
// built-in of that category (M16a AC4).
func TestIntegrationsCatalog(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "docs", "user", "integrations.md"))
	if err != nil {
		t.Fatal(err)
	}
	names, bodies := splitSections(string(b))
	var want []string
	for _, c := range integration.Categories {
		title, ok := categoryTitles[c]
		if !ok {
			t.Fatalf("category %q has no title in the test", c)
		}
		want = append(want, title)
	}
	want = append(want, "Before you connect", "Connections and secrets")
	if len(names) < len(want) || !slices.Equal(names[:len(want)], want) {
		t.Fatalf("## sections start %q, want %q", names, want)
	}
	imageExists := func(typ string) bool {
		_, err := os.Stat(filepath.Join(root, "docs", "images", "cards", typ+".png"))
		return err == nil
	}
	seen := map[string]bool{}
	for _, c := range integration.Categories {
		body := bodies[categoryTitles[c]]
		if !strings.Contains(body, `<div class="grid cards" markdown>`) {
			t.Errorf("%s: no <div class=\"grid cards\" markdown>", categoryTitles[c])
		}
		byID := map[string]string{}
		for _, tile := range tiles(body) {
			first, _, _ := strings.Cut(tile, "\n")
			m := regexp.MustCompile(`\]\(integrations/([a-z0-9-]+)\.md\)`).FindStringSubmatch(first)
			if m == nil {
				t.Errorf("%s: a tile has no integration link: %q", categoryTitles[c], first)
				continue
			}
			if _, dup := byID[m[1]]; dup || seen[m[1]] {
				t.Errorf("%s: more than one tile", m[1])
			}
			byID[m[1]], seen[m[1]] = tile, true
		}
		for _, in := range builtin.All() {
			m := in.Manifest()
			if m.Category != c {
				if _, wrong := byID[m.ID]; wrong {
					t.Errorf("%s: tile is in %q, its category is %q", m.ID, categoryTitles[c], m.Category)
				}
				continue
			}
			tile, ok := byID[m.ID]
			if !ok {
				t.Errorf("%s: no tile in %q", m.ID, categoryTitles[c])
				continue
			}
			for _, p := range tileProblems(tile, m, imageExists) {
				t.Error(p)
			}
		}
	}
	for _, in := range builtin.All() {
		if id := in.Manifest().ID; !seen[id] {
			t.Errorf("%s: no tile", id)
		}
	}
}

func TestTileProblems(t *testing.T) {
	m := integration.Manifest{ID: "x", Cards: []integration.CardSpec{{Type: "x.a"}, {Type: "x.b"}}}
	yes := func(string) bool { return true }
	good := "**[X](integrations/x.md)**\n\n    ---\n\n    Does things.\n\n    ![a](../images/cards/x.a.png)\n\n    `x.a` · `x.b`\n\n    Guests: see them\n"
	if got := tileProblems(good, m, yes); len(got) != 0 {
		t.Errorf("good tile: %q", got)
	}
	bad := "**[X](integrations/y.md)**\n\n    ---\n\n    `x.a`\n"
	got := strings.Join(tileProblems(bad, m, yes), "\n")
	for _, w := range []string{"does not start with a link", "no description", "no \"Guests:\"", "does not show", "does not list `x.b`"} {
		if !strings.Contains(got, w) {
			t.Errorf("bad tile: no %q in\n%s", w, got)
		}
	}
}

var (
	navGroupLine = regexp.MustCompile(`^\s*\{ "([^"]+)" = \[\s*$`)
	navPageLine  = regexp.MustCompile(`^\s*\{ "([^"]+)" = "user/integrations(?:/([a-z0-9-]+))?\.md" \},?\s*$`)
)

// navIntegrationGroups reads the "Integrations" menu of zensical.toml: the
// pages listed directly under it, and the page ids under each group.
func navIntegrationGroups(toml string) (direct []string, groupOrder []string, groups map[string][]string, err error) {
	groups = map[string][]string{}
	lines := strings.Split(strings.ReplaceAll(toml, "\r\n", "\n"), "\n")
	start := slices.IndexFunc(lines, func(l string) bool {
		m := navGroupLine.FindStringSubmatch(l)
		return m != nil && m[1] == "Integrations"
	})
	if start < 0 {
		return nil, nil, nil, fmt.Errorf("no Integrations menu in zensical.toml")
	}
	cur := ""
	for _, l := range lines[start+1:] {
		trimmed := strings.TrimSpace(l)
		if m := navGroupLine.FindStringSubmatch(l); m != nil {
			cur = m[1]
			groupOrder = append(groupOrder, cur)
			continue
		}
		if strings.HasPrefix(trimmed, "] }") {
			if cur == "" {
				return direct, groupOrder, groups, nil
			}
			cur = ""
			continue
		}
		m := navPageLine.FindStringSubmatch(l)
		if m == nil {
			return nil, nil, nil, fmt.Errorf("unexpected line in the Integrations menu: %q", l)
		}
		id := m[2]
		if id == "" {
			id = "overview"
		}
		if cur == "" {
			direct = append(direct, id)
		} else {
			groups[cur] = append(groups[cur], id)
		}
	}
	return nil, nil, nil, fmt.Errorf("the Integrations menu is not closed")
}

// TestIntegrationsMenu: the docs menu lists Overview, then one group per
// category with the catalog's titles and order, each holding exactly the pages
// of its integrations (M16a AC6).
func TestIntegrationsMenu(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "zensical.toml"))
	if err != nil {
		t.Fatal(err)
	}
	direct, order, groups, err := navIntegrationGroups(string(b))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(direct, []string{"overview"}) {
		t.Errorf("pages directly under Integrations = %q, want only the overview", direct)
	}
	var want []string
	for _, c := range integration.Categories {
		want = append(want, categoryTitles[c])
	}
	for i, g := range order {
		order[i] = strings.ReplaceAll(g, `\*`, "*")
	}
	for i, w := range want {
		want[i] = strings.ReplaceAll(w, `\*`, "*")
	}
	if !slices.Equal(order, want) {
		t.Fatalf("menu groups = %q, want %q", order, want)
	}
	for i, c := range integration.Categories {
		var ids []string
		for _, in := range builtin.All() {
			if m := in.Manifest(); m.Category == c {
				ids = append(ids, m.ID)
			}
		}
		got := slices.Clone(groups[order[i]])
		// The group titles in groups are the raw ones; look them up unescaped.
		slices.Sort(got)
		slices.Sort(ids)
		if !slices.Equal(got, ids) {
			t.Errorf("menu group %q lists %q, want %q", want[i], got, ids)
		}
	}
}
