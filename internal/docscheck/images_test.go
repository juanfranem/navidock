package docscheck_test

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestImageProblems(t *testing.T) {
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
	write("docs/images/used.png", 10)
	write("docs/images/unused.png", 10)
	write("docs/images/big.png", maxImageBytes+1)
	write("docs/images/limit.png", maxImageBytes)
	write("docs/images/drawing.svg", maxImageBytes+1)
	write("docs/images/.gitkeep", 0)
	referenced := map[string]bool{
		"docs/images/used.png":    true,
		"docs/images/big.png":     true,
		"docs/images/limit.png":   true,
		"docs/images/drawing.svg": true,
	}
	got := imageProblems(root, referenced)
	want := []string{
		"docs/images/big.png is larger than 400 KB",
		"docs/images/unused.png is not referenced by any Markdown file",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("imageProblems = %q, want %q", got, want)
	}

	// No docs/images directory: nothing to report.
	if got := imageProblems(t.TempDir(), nil); len(got) != 0 {
		t.Errorf("imageProblems without docs/images = %q, want none", got)
	}
}

func TestReferencedFiles(t *testing.T) {
	docs := map[string]mdDoc{
		"README.md": scanMarkdown("![Board](docs/images/a.png)\n[full size](docs/images/b.png#x)\n" +
			`<img src="docs/images/c.png" alt="C">` + "\n[site](https://example.com/d.png)\n"),
		"docs/user/login.md": scanMarkdown("![Login](../images/e%20f.png)\n"),
	}
	got := referencedFiles(docs)
	for _, p := range []string{"docs/images/a.png", "docs/images/b.png", "docs/images/c.png", "docs/images/e f.png"} {
		if !got[p] {
			t.Errorf("referencedFiles misses %s (got %v)", p, got)
		}
	}
	if len(got) != 4 {
		t.Errorf("referencedFiles = %v, want 4 entries", got)
	}
}

// maxImageBytes is the largest PNG docs/images may hold (400 KB), so the
// repository and the README stay light.
const maxImageBytes = 400 * 1024

// referencedFiles returns the repository files (slash paths relative to the
// root) that the Markdown docs link to or show, keyed by the files' paths
// relative to the root. External links are ignored.
func referencedFiles(docs map[string]mdDoc) map[string]bool {
	refs := map[string]bool{}
	for file, doc := range docs {
		for _, l := range append(append([]mdLink{}, doc.links...), doc.htmlImages...) {
			if l.target == "" || urlScheme.MatchString(l.target) || strings.HasPrefix(l.target, "//") {
				continue
			}
			p, _, _ := strings.Cut(l.target, "#")
			if q := strings.IndexByte(p, '?'); q >= 0 {
				p = p[:q]
			}
			if u, err := url.PathUnescape(p); err == nil {
				p = u
			}
			if p == "" {
				continue
			}
			if strings.HasPrefix(p, "/") {
				refs[path.Clean(strings.TrimPrefix(p, "/"))] = true
			} else {
				refs[path.Join(path.Dir(file), p)] = true
			}
		}
	}
	return refs
}

// imageProblems lists what is wrong with docs/images under root: a file no
// Markdown file references, or a PNG over maxImageBytes. Hidden files
// (.gitkeep) are ignored. A missing image is caught by TestMarkdownLinks.
func imageProblems(root string, referenced map[string]bool) []string {
	entries, err := os.ReadDir(filepath.Join(root, "docs", "images"))
	if err != nil {
		return nil
	}
	var problems []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		rel := "docs/images/" + e.Name()
		if !referenced[rel] {
			problems = append(problems, rel+" is not referenced by any Markdown file")
		}
		info, err := e.Info()
		if err != nil {
			problems = append(problems, rel+": "+err.Error())
			continue
		}
		if strings.EqualFold(filepath.Ext(e.Name()), ".png") && info.Size() > maxImageBytes {
			problems = append(problems, rel+" is larger than 400 KB")
		}
	}
	slices.Sort(problems)
	return problems
}

// TestDocsImages: every file of docs/images is referenced from Markdown and
// no PNG there is larger than 400 KB (M9b AC6).
func TestDocsImages(t *testing.T) {
	root := repoRoot(t)
	docs := map[string]mdDoc{}
	for _, file := range markdownFiles(t, root) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		docs[file] = scanMarkdown(string(b))
	}
	for _, p := range imageProblems(root, referencedFiles(docs)) {
		t.Error(p)
	}
}
