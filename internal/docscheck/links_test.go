package docscheck_test

import (
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// skipDirs are never walked: dependencies, build output and local data,
// relative to the repository root.
var skipDirs = []string{
	".git", "web/node_modules", "web/build", "web/.svelte-kit", "web/test-results",
	"web/playwright-report", "bin", "dist", "data", "site", ".venv-docs", ".claude/worktrees", ".playwright-cli",
}

// repoRoot walks up from the test's directory to the one holding go.mod.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test directory")
		}
		dir = parent
	}
}

// markdownFiles returns every *.md file of the repository as a slash path
// relative to root.
func markdownFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			// testdata holds fixtures (e.g. CHANGELOG samples), not docs.
			if slices.Contains(skipDirs, rel) || d.Name() == "node_modules" || d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

var urlScheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// TestMarkdownLinks checks every relative link and image of every Markdown
// file: the target exists, a #anchor matches a heading of the target, an
// image has alt text and a reference link has its definition. External
// links are never fetched.
func TestMarkdownLinks(t *testing.T) {
	root := repoRoot(t)
	files := markdownFiles(t, root)
	docs := map[string]mdDoc{}
	read := func(rel string) (mdDoc, bool) {
		if d, ok := docs[rel]; ok {
			return d, true
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return mdDoc{}, false
		}
		d := scanMarkdown(string(b))
		docs[rel] = d
		return d, true
	}
	if len(files) < 10 {
		t.Fatalf("found only %d Markdown files under %s", len(files), root)
	}
	for _, file := range files {
		doc, _ := read(file)
		for _, l := range doc.links {
			if l.image && l.alt == "" {
				t.Errorf("%s:%d: image %q has no alt text", file, l.line, l.target)
			}
			if msg := targetProblem(root, file, l.target, read); msg != "" {
				t.Errorf("%s:%d: %s", file, l.line, msg)
			}
		}
		for _, l := range doc.htmlImages {
			if l.alt == "" {
				t.Errorf("%s:%d: <img> %q has no alt text", file, l.line, l.target)
			}
			if msg := targetProblem(root, file, l.target, read); msg != "" {
				t.Errorf("%s:%d: %s", file, l.line, msg)
			}
		}
		for _, label := range doc.refUses {
			if !doc.refDefs[label] {
				t.Errorf("%s: reference link [%s] has no definition", file, label)
			}
		}
	}
}

// targetProblem describes what is wrong with a link from file (a slash path
// relative to root) to target, or returns "" when it resolves. Links with a
// scheme (http, mailto…) are not checked.
func targetProblem(root, file, target string, read func(string) (mdDoc, bool)) string {
	if target == "" || urlScheme.MatchString(target) || strings.HasPrefix(target, "//") {
		return ""
	}
	p, anchor, _ := strings.Cut(target, "#")
	if q := strings.IndexByte(p, '?'); q >= 0 {
		p = p[:q]
	}
	unescaped, err := url.PathUnescape(p)
	if err != nil {
		return fmt.Sprintf("bad link %q", target)
	}
	rel := file
	if unescaped != "" {
		if strings.HasPrefix(unescaped, "/") {
			rel = path.Clean(strings.TrimPrefix(unescaped, "/"))
		} else {
			rel = path.Join(path.Dir(file), unescaped)
		}
		if rel == ".." || strings.HasPrefix(rel, "../") {
			return fmt.Sprintf("link %q leaves the repository", target)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			return fmt.Sprintf("link target %q does not exist", target)
		}
	}
	if anchor == "" || !strings.HasSuffix(strings.ToLower(rel), ".md") {
		return ""
	}
	doc, ok := read(rel)
	if !ok {
		return fmt.Sprintf("cannot read %q", rel)
	}
	if a, err := url.PathUnescape(anchor); err == nil {
		anchor = a
	}
	if !slices.Contains(doc.anchors, anchor) {
		return fmt.Sprintf("link %q: no heading in %s has the anchor #%s", target, rel, anchor)
	}
	return ""
}

// TestUserDocsIndex: every page of docs/user is linked from its index.
func TestUserDocsIndex(t *testing.T) {
	root := repoRoot(t)
	dir := filepath.Join(root, "docs", "user")
	b, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	linked := map[string]bool{}
	for _, l := range scanMarkdown(string(b)).links {
		p, _, _ := strings.Cut(l.target, "#")
		linked[path.Clean(p)] = true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "README.md" {
			continue
		}
		if !linked[e.Name()] {
			t.Errorf("docs/user/README.md does not link %s", e.Name())
		}
	}
	for _, page := range []string{"install.md", "configuration.md", "dashboards.md", "integrations.md",
		"login.md", "plugins.md", "troubleshooting.md"} {
		if _, err := os.Stat(filepath.Join(dir, page)); err != nil {
			t.Errorf("docs/user/%s is missing", page)
		}
	}
}

func TestTargetProblem(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/user/login.md", "# Login\n## Single sign-on (OIDC)\n## Notes\n## Notes\n")
	write("docs/user/index.md", "# Index\n")
	write("docs/images/board.png", "png")
	write("LICENSE", "MIT")
	read := func(rel string) (mdDoc, bool) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return mdDoc{}, false
		}
		return scanMarkdown(string(b)), true
	}
	cases := []struct {
		target string
		ok     bool
	}{
		{"login.md", true},
		{"login.md#single-sign-on-oidc", true},
		{"login.md#notes-1", true},
		{"login.md#notes-2", false},
		{"login.md#Single-sign-on-OIDC", false},
		{"#index", true},
		{"#missing", false},
		{"../images/board.png", true},
		{"../images/missing.png", false},
		{"../../LICENSE", true},
		{"/LICENSE", true},
		{"../../../outside.md", false},
		{"missing.md#x", false},
		{"https://example.com/missing", true},
		{"mailto:someone@example.com", true},
		{"../images/board.png#anything", true},
		{"login.md?plain=1#login", true},
	}
	for _, c := range cases {
		msg := targetProblem(root, "docs/user/index.md", c.target, read)
		if (msg == "") != c.ok {
			t.Errorf("targetProblem(%q) = %q, want ok=%v", c.target, msg, c.ok)
		}
	}
}
