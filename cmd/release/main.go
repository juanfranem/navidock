// Command release computes NaviDock's next version, writes CHANGELOG.md
// and prints release notes and image tags from the Conventional Commits
// and v* tags of the repository in the current directory (ADR 0052).
//
//	go run ./cmd/release next
//	go run ./cmd/release changelog [-version X.Y.Z] [-date YYYY-MM-DD]
//	go run ./cmd/release notes [-generate] <version>
//	go run ./cmd/release tags <version>
//	go run ./cmd/release check-tag [-format-only] <tag>
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/release"
	"github.com/juanfranem/navidock/internal/semver"
)

const usage = `usage: release <command> [flags]

  next                                      print the next version; exit 1 if nothing to release
  changelog [-version X.Y.Z] [-date DATE]   add that version's section to CHANGELOG.md
  notes [-generate] <version>               print that version's CHANGELOG.md section
  tags <version>                            print the image tags to push for it
  check-tag [-format-only] <tag>            validate a release tag (and its changelog section)
`

// errNothing is "no releasable changes": exit 1 without a usage hint.
var errNothing = errors.New("no releasable changes since the last stable tag")

func main() {
	os.Exit(run(os.Args[1:], ".", os.Stdout, os.Stderr, time.Now))
}

// tool runs one command against the repository in dir.
type tool struct {
	dir    string
	stdout io.Writer
	now    func() time.Time
}

// run is main without process globals; dir is the repository root.
func run(args []string, dir string, stdout, stderr io.Writer, now func() time.Time) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	t := tool{dir: dir, stdout: stdout, now: now}
	cmds := map[string]func([]string, *flag.FlagSet) error{
		"next":      t.next,
		"changelog": t.changelog,
		"notes":     t.notes,
		"tags":      t.tags,
		"check-tag": t.checkTag,
	}
	cmd, ok := cmds[args[0]]
	if !ok {
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n%s", args[0], usage)
		return 2
	}
	flags := flag.NewFlagSet("release "+args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	if err := cmd(args[1:], flags); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 2
		}
		_, _ = fmt.Fprintln(stderr, "release:", err)
		return 1
	}
	return 0
}

// parse parses flags and wants exactly n positional arguments.
func parse(flags *flag.FlagSet, args []string, n int, what string) ([]string, error) {
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	if flags.NArg() != n {
		return nil, fmt.Errorf("%s: want %d argument(s)%s", flags.Name(), n, what)
	}
	return flags.Args(), nil
}

func (t tool) next(args []string, flags *flag.FlagSet) error {
	if _, err := parse(flags, args, 0, ""); err != nil {
		return err
	}
	v, err := t.nextVersion()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(t.stdout, v)
	return err
}

func (t tool) changelog(args []string, flags *flag.FlagSet) error {
	version := flags.String("version", "", "version of the new section (default: next)")
	date := flags.String("date", "", "release date YYYY-MM-DD (default: today, UTC)")
	file := flags.String("file", "CHANGELOG.md", "changelog path")
	if _, err := parse(flags, args, 0, ""); err != nil {
		return err
	}
	v := *version
	if v == "" {
		next, err := t.nextVersion()
		if err != nil {
			return err
		}
		v = next.String()
	} else if _, err := semver.Parse(v); err != nil {
		return fmt.Errorf("-version %q: %w", v, err)
	}
	d := *date
	if d == "" {
		d = t.now().UTC().Format(time.DateOnly)
	} else if _, err := time.Parse(time.DateOnly, d); err != nil {
		return fmt.Errorf("-date %q: want YYYY-MM-DD", d)
	}
	commits, err := t.sinceLastStable()
	if err != nil {
		return err
	}
	path := t.path(*file)
	old, err := os.ReadFile(path) //nolint:gosec // the maintainer's own changelog path
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	updated, err := release.Insert(string(old), release.Render(v, d, commits))
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil { //nolint:gosec // a tracked text file
		return err
	}
	_, err = fmt.Fprintf(t.stdout, "%s: added %s\n", *file, v)
	return err
}

func (t tool) notes(args []string, flags *flag.FlagSet) error {
	generate := flags.Bool("generate", false, "generate the notes from the commits when the version has no section")
	file := flags.String("file", "CHANGELOG.md", "changelog path")
	rest, err := parse(flags, args, 1, " (version)")
	if err != nil {
		return err
	}
	v, err := semver.Parse(rest[0])
	if err != nil {
		return fmt.Errorf("version %q: %w", rest[0], err)
	}
	old, err := os.ReadFile(t.path(*file)) //nolint:gosec // the maintainer's own changelog path
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	body, ok := release.Section(string(old), v.String())
	if !ok {
		if len(v.Pre) == 0 && !*generate {
			return fmt.Errorf("%s has no section for %s", *file, v)
		}
		commits, err := t.sinceLastStable()
		if err != nil {
			return err
		}
		body, _ = release.Section(release.Render(v.String(), t.now().UTC().Format(time.DateOnly), commits), v.String())
	}
	_, err = io.WriteString(t.stdout, body)
	return err
}

func (t tool) tags(args []string, flags *flag.FlagSet) error {
	rest, err := parse(flags, args, 1, " (version)")
	if err != nil {
		return err
	}
	v, err := semver.Parse(rest[0])
	if err != nil {
		return fmt.Errorf("version %q: %w", rest[0], err)
	}
	all, err := t.gitLines("tag", "--list", "v*")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(t.stdout, strings.Join(release.ImageTags(v, release.Versions(all)), " "))
	return err
}

func (t tool) checkTag(args []string, flags *flag.FlagSet) error {
	formatOnly := flags.Bool("format-only", false, "only validate the tag's format (dry runs)")
	file := flags.String("file", "CHANGELOG.md", "changelog path")
	rest, err := parse(flags, args, 1, " (tag)")
	if err != nil {
		return err
	}
	v, err := release.ParseTag(rest[0])
	if err != nil {
		return fmt.Errorf("%q: %w", rest[0], err)
	}
	if *formatOnly || len(v.Pre) > 0 {
		return nil
	}
	old, err := os.ReadFile(t.path(*file)) //nolint:gosec // the maintainer's own changelog path
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if _, ok := release.Section(string(old), v.String()); !ok {
		return fmt.Errorf("%s has no section for %s: run make release-prepare first", *file, v)
	}
	return nil
}

// nextVersion is the version after the last stable tag reachable from HEAD.
func (t tool) nextVersion() (semver.Version, error) {
	last, _, err := t.lastStable()
	if err != nil {
		return semver.Version{}, err
	}
	commits, err := t.sinceLastStable()
	if err != nil {
		return semver.Version{}, err
	}
	v, ok := release.Next(last, commits)
	if !ok {
		return semver.Version{}, errNothing
	}
	return v, nil
}

// lastStable is the newest stable v* tag reachable from HEAD; tag is "" and
// the version 0.0.0 when there is none.
func (t tool) lastStable() (semver.Version, string, error) {
	tags, err := t.gitLines("tag", "--list", "v*", "--merged", "HEAD")
	if err != nil {
		return semver.Version{}, "", err
	}
	v, tag, _ := release.LastStable(tags)
	return v, tag, nil
}

// sinceLastStable lists the commits after the last stable tag, newest
// first.
func (t tool) sinceLastStable() ([]release.Commit, error) {
	_, tag, err := t.lastStable()
	if err != nil {
		return nil, err
	}
	rev := "HEAD"
	if tag != "" {
		rev = "refs/tags/" + tag + "..HEAD"
	}
	out, err := t.git("log", "--format="+release.LogFormat, rev, "--")
	if err != nil {
		return nil, err
	}
	return release.ParseLog(out), nil
}

func (t tool) gitLines(args ...string) ([]string, error) {
	out, err := t.git(args...)
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// git runs git in the repository. Arguments are fixed by this tool or
// tags already listed by git, never shell-interpreted.
func (t tool) git(args ...string) (string, error) {
	cmd := exec.CommandContext(context.Background(), "git", args...) //nolint:gosec // fixed git subcommands; tags come from git itself
	cmd.Dir = t.dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func (t tool) path(file string) string {
	if filepath.IsAbs(file) {
		return file
	}
	return filepath.Join(t.dir, file)
}
