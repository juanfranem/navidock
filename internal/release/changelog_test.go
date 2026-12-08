package release

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/")

// readFile reads a testdata file with LF line endings, whatever git's
// checkout did to it.
func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	if *update {
		if err := os.WriteFile(filepath.Join("testdata", name), []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if want := readFile(t, name); got != want {
		t.Errorf("%s mismatch (run go test -update to rewrite)\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

func TestRender(t *testing.T) {
	cs := ParseLog(readFile(t, "log.txt"))
	golden(t, "render_1.1.0.golden", Render("1.1.0", "2026-12-20", cs))
}

func TestRenderOnlyOmittedTypes(t *testing.T) {
	got := Render("1.0.1", "2026-12-21", commits("chore: a", "docs: b", "Update README"))
	if want := "## [1.0.1] - 2026-12-21\n"; got != want {
		t.Fatalf("Render = %q, want %q", got, want)
	}
}

func TestInsert(t *testing.T) {
	section := Render("1.1.0", "2026-12-20", ParseLog(readFile(t, "log.txt")))
	got, err := Insert(readFile(t, "changelog_before.md"), section)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "changelog_after.golden", got)

	if _, err := Insert(got, Render("1.1.0", "2026-12-22", nil)); err == nil {
		t.Error("Insert accepted a version already present")
	}
	if _, err := Insert(got, "no heading\n"); err == nil {
		t.Error("Insert accepted a section without a heading")
	}
}

func TestInsertEmptyAndHeaderOnly(t *testing.T) {
	section := "## [1.0.0] - 2026-12-01\n\n### Features\n\n- x\n"
	got, err := Insert("", section)
	if err != nil {
		t.Fatal(err)
	}
	if want := Header + "\n" + section; got != want {
		t.Errorf("Insert into empty file = %q, want %q", got, want)
	}
	got, err = Insert(Header, section)
	if err != nil {
		t.Fatal(err)
	}
	if want := Header + "\n" + section; got != want {
		t.Errorf("Insert after header only = %q, want %q", got, want)
	}
}

func TestSection(t *testing.T) {
	file := readFile(t, "changelog_edited.md")
	got, ok := Section(file, "1.1.0")
	if !ok {
		t.Fatal("Section(1.1.0) not found")
	}
	golden(t, "section_1.1.0.golden", got)

	got, ok = Section(file, "1.0.0")
	if want := "### Features\n\n- First release ([#80](https://github.com/juanfranem/navidock/pull/80))\n"; !ok || got != want {
		t.Errorf("Section(1.0.0) = %q, %v; want %q", got, ok, want)
	}
	if _, ok := Section(file, "1.0"); ok {
		t.Error("Section(1.0) matched a prefix of another version")
	}
	if _, ok := Section(strings.ReplaceAll(file, "\n", "\r\n"), "1.1.0"); !ok {
		t.Error("Section did not read a CRLF file")
	}
}
