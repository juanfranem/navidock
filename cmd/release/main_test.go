package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var fixedNow = func() time.Time { return time.Date(2026, 12, 20, 23, 0, 0, 0, time.UTC) }

// repo is a temporary git repository with a known history.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	// Keep the user's and the system's git config out of the test.
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	r := &repo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	return r
}

func (r *repo) git(args ...string) {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "git", args...)
	cmd.Dir = r.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (r *repo) commit(msg string) {
	r.t.Helper()
	r.git("commit", "-q", "--allow-empty", "-m", msg)
}

// run runs the tool and returns its exit code and output.
func (r *repo) run(args ...string) (int, string, string) {
	r.t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, r.dir, &stdout, &stderr, fixedNow)
	return code, stdout.String(), stderr.String()
}

func (r *repo) want(code int, wantOut string, args ...string) string {
	r.t.Helper()
	got, out, errOut := r.run(args...)
	if got != code || (wantOut != "" && out != wantOut) {
		r.t.Fatalf("release %v = %d, stdout %q, stderr %q; want %d, %q", args, got, out, errOut, code, wantOut)
	}
	return out
}

func TestCommandsOnRepository(t *testing.T) {
	r := newRepo(t)
	r.commit("chore: init")
	r.git("tag", "v1.0.0")
	r.commit("feat(ui): add a thing (#2)")
	r.commit("Merge branch 'x'")
	r.commit("fix: repair b (#3)\n\n* feat!: inner commit, not counted")
	r.commit("docs: c (#4)")
	r.git("tag", "v1.1.0-rc.1") // a pre-release is not a base for next

	r.want(0, "1.1.0\n", "next")
	r.want(0, "1.1.0 1.1 1 latest\n", "tags", "1.1.0")
	r.want(0, "1.1.0-rc.2\n", "tags", "1.1.0-rc.2")

	// Tags: format, then the changelog section for stable versions.
	r.want(1, "", "check-tag", "v1.1.0")
	r.want(0, "", "check-tag", "-format-only", "v1.1.0")
	r.want(0, "", "check-tag", "v1.1.0-rc.2")
	r.want(1, "", "check-tag", "1.1.0")
	r.want(1, "", "check-tag", "v1.1.0+meta")

	// Notes: generated for a pre-release (or -generate) without a section.
	wantNotes := "### Features\n\n- **ui:** add a thing ([#2](https://github.com/juanfranem/navidock/pull/2))\n\n" +
		"### Bug fixes\n\n- repair b ([#3](https://github.com/juanfranem/navidock/pull/3))\n"
	r.want(0, wantNotes, "notes", "1.1.0-rc.2")
	r.want(0, wantNotes, "notes", "-generate", "1.1.0")
	r.want(1, "", "notes", "1.1.0")

	r.want(0, "CHANGELOG.md: added 1.1.0\n", "changelog")
	b, err := os.ReadFile(filepath.Join(r.dir, "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); !strings.HasPrefix(got, "# Changelog\n") || !strings.Contains(got, "\n## [1.1.0] - 2026-12-20\n\n"+wantNotes) {
		t.Fatalf("CHANGELOG.md =\n%s", got)
	}
	r.want(1, "", "changelog") // already present
	r.want(0, "", "check-tag", "v1.1.0")
	r.want(0, wantNotes, "notes", "1.1.0")

	// After the release only docs: nothing to release, unless forced.
	r.git("add", "CHANGELOG.md")
	r.commit("chore(release): 1.1.0 (#5)")
	r.git("tag", "v1.1.0")
	r.commit("docs: more (#6)")
	r.want(1, "", "next")
	r.want(1, "", "changelog")
	r.want(0, "CHANGELOG.md: added 2.0.0\n", "changelog", "-version", "2.0.0", "-date", "2027-01-02")
	r.want(0, "1.0.1 1.0\n", "tags", "1.0.1")
}

func TestFirstReleaseWithoutTags(t *testing.T) {
	r := newRepo(t)
	r.commit("feat: first (#1)")
	r.want(0, "0.1.0\n", "next")
	r.want(0, "CHANGELOG.md: added 1.0.0\n", "changelog", "-version", "1.0.0")
}

func TestUsageErrors(t *testing.T) {
	r := newRepo(t)
	for _, args := range [][]string{
		nil,
		{"nope"},
		{"tags"},
		{"tags", "v1.0.0"},
		{"next", "extra"},
		{"changelog", "-version", "1.0"},
		{"changelog", "-version", "1.0.0", "-date", "20-12-2026"},
	} {
		if code, _, _ := r.run(args...); code == 0 {
			t.Errorf("release %v = 0, want an error", args)
		}
	}
}
