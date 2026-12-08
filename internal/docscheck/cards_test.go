package docscheck_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration/builtin"
)

// maxCardImageBytes is the largest card screenshot (60 KB, M10a AC7).
const maxCardImageBytes = 60 * 1024

// cardDoc is what docs/user/cards.md must cover for one card type: the type
// and the keys of its options.
type cardDoc struct {
	typ  string
	keys []string
	// page is the integration page (docs/user/integrations/<page>.md) the
	// card's section must link to; empty for host cards (ADR 0058).
	page string
}

// builtinCardDocs lists every host card type (config.HostCardTypes, ADR 0058)
// and every built-in integration card.
func builtinCardDocs() []cardDoc {
	var cards []cardDoc
	for _, h := range config.HostCardTypes() {
		cards = append(cards, cardDoc{typ: h.Type, keys: h.OptionKeys})
	}
	for _, in := range builtin.All() {
		for _, c := range in.Manifest().Cards {
			d := cardDoc{typ: c.Type, page: in.Manifest().ID}
			for _, f := range c.Fields {
				d.keys = append(d.keys, f.Key)
			}
			cards = append(cards, d)
		}
	}
	return cards
}

var cardHeading = regexp.MustCompile("(?m)^## `([^`]+)`\\s*$")

// cardSections splits the page into the text of each "## `type`" section.
func cardSections(page string) map[string]string {
	page = strings.ReplaceAll(page, "\r\n", "\n")
	idx := cardHeading.FindAllStringSubmatchIndex(page, -1)
	nextH2 := regexp.MustCompile(`(?m)^## `)
	sections := map[string]string{}
	for _, m := range idx {
		body := page[m[1]:]
		if n := nextH2.FindStringIndex(body); n != nil {
			body = body[:n[0]]
		}
		sections[page[m[2]:m[3]]] = body
	}
	return sections
}

// cardProblems lists what is wrong with the card gallery under root: a card
// type without an image, a section, the image reference or an option key, an
// image of a card that does not exist, an image over 60 kB.
func cardProblems(root, page string, cards []cardDoc) []string {
	var problems []string
	sections := cardSections(page)
	known := map[string]bool{}
	for _, c := range cards {
		known[c.typ] = true
		rel := "docs/images/cards/" + c.typ + ".png"
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		switch {
		case err != nil:
			problems = append(problems, rel+" is missing (run the screenshots)")
		case info.Size() > maxCardImageBytes:
			problems = append(problems, fmt.Sprintf("%s is larger than %d KB", rel, maxCardImageBytes/1024))
		}
		section, ok := sections[c.typ]
		if !ok {
			problems = append(problems, fmt.Sprintf("docs/user/cards.md has no \"## `%s`\" section", c.typ))
			continue
		}
		if !strings.Contains(section, "](../images/cards/"+c.typ+".png)") {
			problems = append(problems, fmt.Sprintf("the `%s` section does not show ../images/cards/%s.png", c.typ, c.typ))
		}
		if c.page != "" && !strings.Contains(section, "](integrations/"+c.page+".md") {
			problems = append(problems, fmt.Sprintf("the `%s` section does not link to integrations/%s.md", c.typ, c.page))
		}
		for _, k := range c.keys {
			if !strings.Contains(section, "`"+k+"`") {
				problems = append(problems, fmt.Sprintf("the `%s` section does not mention its option `%s`", c.typ, k))
			}
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, "docs", "images", "cards"))
	if err == nil {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || strings.HasPrefix(name, ".") {
				continue
			}
			if typ, ok := strings.CutSuffix(name, ".png"); !ok || !known[typ] {
				problems = append(problems, "docs/images/cards/"+name+" is not the image of a card type")
			}
		}
	}
	slices.Sort(problems)
	return problems
}

func TestCardProblems(t *testing.T) {
	root := t.TempDir()
	write := func(rel string, size int) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/images/cards/ok.x.png", 10)
	write("docs/images/cards/big.x.png", maxCardImageBytes+1)
	write("docs/images/cards/nokey.x.png", 10)
	write("docs/images/cards/noshow.x.png", 10)
	write("docs/images/cards/nolink.x.png", 10)
	write("docs/images/cards/old.x.png", 10)
	write("docs/images/cards/notes.txt", 10)
	write("docs/images/cards/.gitkeep", 0)
	page := "# Cards\n\n" +
		"## `ok.x`\n\n![A](../images/cards/ok.x.png)\n\n[Setup](integrations/x.md) `a` `b`\n\n" +
		"## `big.x`\n\n![A](../images/cards/big.x.png)\n\n[Setup](integrations/x.md) `a`\n\n" +
		"## `nokey.x`\n\n![A](../images/cards/nokey.x.png)\n\n[Setup](integrations/x.md) `a`\n\n" +
		"## `nolink.x`\n\n![A](../images/cards/nolink.x.png)\n\n[Setup](integrations.md#x)\n\n" +
		"## `noshow.x`\n\n[Setup](integrations/x.md) `a`\n\n"
	cards := []cardDoc{
		{"ok.x", []string{"a", "b"}, "x"},
		{"big.x", []string{"a"}, "x"},
		{"nokey.x", []string{"a", "b"}, "x"},
		{"nolink.x", nil, "x"},
		{"noshow.x", []string{"a"}, "x"},
		{"nopage.x", nil, "x"},
	}
	got := cardProblems(root, page, cards)
	want := []string{
		"docs/images/cards/big.x.png is larger than 60 KB",
		"docs/images/cards/nopage.x.png is missing (run the screenshots)",
		"docs/images/cards/notes.txt is not the image of a card type",
		"docs/images/cards/old.x.png is not the image of a card type",
		"docs/user/cards.md has no \"## `nopage.x`\" section",
		"the `nokey.x` section does not mention its option `b`",
		"the `nolink.x` section does not link to integrations/x.md",
		"the `noshow.x` section does not show ../images/cards/noshow.x.png",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("cardProblems =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestCardGallery: docs/user/cards.md and docs/images/cards/ cover the link
// card and every built-in card type, and every option of each (M10a AC4, AC5,
// AC7).
func TestCardGallery(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "docs", "user", "cards.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range cardProblems(root, string(b), builtinCardDocs()) {
		t.Error(p)
	}
}
