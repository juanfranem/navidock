package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// M10b: docs/plugins/views.md shows every view a plugin may use with a
// picture and the JSON value that produced it. The value is the fixture the
// screenshot script renders (web/screenshots/fixtures/views/<view>.json), so
// picture and text cannot drift apart, and the host checker accepts it.

// maxViewImageBytes is the largest view screenshot (60 KB, M10b AC7).
const maxViewImageBytes = 60 * 1024

var (
	viewHeading = regexp.MustCompile("(?m)^## `([^`]+)`\\s*$")
	jsonBlock   = regexp.MustCompile("(?s)```json\n(.*?)```")
	nextH2      = regexp.MustCompile(`(?m)^## `)
)

// viewSections splits the page into the text of each "## `view`" section.
func viewSections(page string) map[string]string {
	page = strings.ReplaceAll(page, "\r\n", "\n")
	sections := map[string]string{}
	for _, m := range viewHeading.FindAllStringSubmatchIndex(page, -1) {
		body := page[m[1]:]
		if n := nextH2.FindStringIndex(body); n != nil {
			body = body[:n[0]]
		}
		sections[page[m[2]:m[3]]] = body
	}
	return sections
}

// sameJSON reports whether a and b are the same JSON value.
func sameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ax, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	return bytes.Equal(ax, by)
}

// viewProblems lists what is wrong with the view gallery under root: a view
// without a fixture, an image, a section, the image reference or a JSON block
// equal to its fixture; an image over 60 kB; an image or fixture of a view a
// plugin cannot use.
func viewProblems(root, page string, views []string) []string {
	var problems []string
	sections := viewSections(page)
	for _, v := range views {
		fixRel := "web/screenshots/fixtures/views/" + v + ".json"
		imgRel := "docs/images/views/" + v + ".png"
		fixture, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(fixRel)))
		if err != nil {
			problems = append(problems, fixRel+" is missing")
		}
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(imgRel)))
		switch {
		case err != nil:
			problems = append(problems, imgRel+" is missing (run the screenshots)")
		case info.Size() > maxViewImageBytes:
			problems = append(problems, fmt.Sprintf("%s is larger than %d KB", imgRel, maxViewImageBytes/1024))
		}
		section, ok := sections[v]
		if !ok {
			problems = append(problems, fmt.Sprintf("docs/plugins/views.md has no \"## `%s`\" section", v))
			continue
		}
		if !strings.Contains(section, "](../images/views/"+v+".png)") {
			problems = append(problems, fmt.Sprintf("the `%s` section does not show ../images/views/%s.png", v, v))
		}
		block := jsonBlock.FindStringSubmatch(section)
		switch {
		case block == nil:
			problems = append(problems, fmt.Sprintf("the `%s` section has no json block", v))
		case fixture != nil && !sameJSON([]byte(block[1]), fixture):
			problems = append(problems, fmt.Sprintf("the json block of `%s` differs from %s", v, fixRel))
		}
	}
	for _, dir := range []struct{ rel, ext string }{
		{"docs/images/views", ".png"},
		{"web/screenshots/fixtures/views", ".json"},
	} {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir.rel)))
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || strings.HasPrefix(name, ".") {
				continue
			}
			if v, ok := strings.CutSuffix(name, dir.ext); !ok || !slices.Contains(views, v) {
				problems = append(problems, dir.rel+"/"+name+" is not the file of a plugin view")
			}
		}
	}
	slices.Sort(problems)
	return problems
}

func TestViewProblems(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []string{"ok", "big", "drift", "noshow", "noblock"} {
		write("web/screenshots/fixtures/views/"+v+".json", `{"a": 1}`)
		write("docs/images/views/"+v+".png", "x")
	}
	write("docs/images/views/big.png", strings.Repeat("x", maxViewImageBytes+1))
	write("docs/images/views/old.png", "x")
	write("web/screenshots/fixtures/views/old.json", "{}")
	write("docs/images/views/.gitkeep", "")
	block := "```json\n{\n  \"a\": 1\n}\n```\n"
	page := "# Views\n\n" +
		"## `ok`\n\n![A](../images/views/ok.png)\n\n" + block +
		"## `big`\n\n![A](../images/views/big.png)\n\n" + block +
		"## `drift`\n\n![A](../images/views/drift.png)\n\n```json\n{\"a\": 2}\n```\n" +
		"## `noshow`\n\n" + block +
		"## `noblock`\n\n![A](../images/views/noblock.png)\n"
	views := []string{"ok", "big", "drift", "noshow", "noblock", "nopage"}
	got := viewProblems(root, page, views)
	want := []string{
		"docs/images/views/big.png is larger than 60 KB",
		"docs/images/views/nopage.png is missing (run the screenshots)",
		"docs/images/views/old.png is not the file of a plugin view",
		"docs/plugins/views.md has no \"## `nopage`\" section",
		"the `noblock` section has no json block",
		"the `noshow` section does not show ../images/views/noshow.png",
		"the json block of `drift` differs from web/screenshots/fixtures/views/drift.json",
		"web/screenshots/fixtures/views/nopage.json is missing",
		"web/screenshots/fixtures/views/old.json is not the file of a plugin view",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("viewProblems =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestViewGallery: every view a plugin may use has a section, a picture and a
// fixture, and the page's JSON is the fixture (M10b AC3, AC5, AC7).
func TestViewGallery(t *testing.T) {
	root := filepath.Join("..", "..")
	page, err := os.ReadFile(filepath.Join(root, "docs", "plugins", "views.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range viewProblems(root, string(page), pluginViews()) {
		t.Error(p)
	}
}

// TestViewFixturesAreValid: the host keeps every documented example as it is,
// so each one is a valid value of its view (M10b AC4).
func TestViewFixturesAreValid(t *testing.T) {
	for _, v := range pluginViews() {
		t.Run(v, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("..", "..", "web", "screenshots", "fixtures", "views", v+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var in integration.Value
			if err := json.Unmarshal(raw, &in); err != nil {
				t.Fatal(err)
			}
			got, err := integration.CheckValue(v, false, in)
			if err != nil {
				t.Fatalf("CheckValue: %v", err)
			}
			out, _ := json.Marshal(got)
			if !sameJSON(raw, out) {
				t.Errorf("CheckValue changed the example:\nbefore %s\nafter  %s", raw, out)
			}
		})
	}
}
