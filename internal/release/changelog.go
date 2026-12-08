package release

import (
	"fmt"
	"strconv"
	"strings"
)

// Header starts a new CHANGELOG.md (Keep a Changelog 1.1.0 layout).
const Header = `# Changelog

All notable changes to NaviDock are documented in this file. The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and NaviDock follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html) as described in [ADR 0051](docs/adr/0051-versioning.md). Sections are written at release time by ` + "`make release-prepare`" + ` from the Conventional Commits on ` + "`main`" + ` and may be edited in the release PR.
`

// PRURL is the link prefix for "(#N)" pull request numbers.
const PRURL = "https://github.com/juanfranem/navidock/pull/"

// group is a changelog subsection and the commits it takes.
type group struct {
	title string
	takes func(Commit) bool
}

var groups = []group{
	{"Breaking changes", func(c Commit) bool { return c.Breaking }},
	{"Features", func(c Commit) bool { return !c.Breaking && c.Type == "feat" }},
	{"Bug fixes", func(c Commit) bool { return !c.Breaking && (c.Type == "fix" || c.Type == "revert") }},
	{"Performance", func(c Commit) bool { return !c.Breaking && c.Type == "perf" }},
}

// heading is a version's section heading up to the date.
func heading(version string) string { return "## [" + version + "]" }

// Render writes the changelog section for version: the heading, then one
// subsection per non-empty group (Breaking changes, Features, Bug fixes,
// Performance), each listing its commits in the given (git log, newest
// first) order. Other types and non-conventional commits are left out; a
// breaking commit is listed only under Breaking changes.
func Render(version, date string, commits []Commit) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s - %s\n", heading(version), date)
	for _, g := range groups {
		first := true
		for _, c := range commits {
			if !c.Conventional || !g.takes(c) {
				continue
			}
			if first {
				fmt.Fprintf(&b, "\n### %s\n\n", g.title)
				first = false
			}
			b.WriteString(line(c))
		}
	}
	return b.String()
}

func line(c Commit) string {
	s := "- "
	if c.Scope != "" {
		s += "**" + c.Scope + ":** "
	}
	s += c.Description
	if c.PR > 0 {
		n := strconv.Itoa(c.PR)
		s += " ([#" + n + "](" + PRURL + n + "))"
	}
	return s + "\n"
}

// Insert adds a section made by Render above the newest one in file (after
// the header), or starts the file with Header when it is empty. It refuses
// a version the file already has.
func Insert(file, section string) (string, error) {
	first, _, _ := strings.Cut(section, "\n")
	version, ok := sectionVersion(first)
	if !ok {
		return "", fmt.Errorf("section does not start with %q", "## [X.Y.Z] - YYYY-MM-DD")
	}
	file = strings.ReplaceAll(file, "\r\n", "\n")
	if _, found := Section(file, version); found {
		return "", fmt.Errorf("CHANGELOG.md already has a section for %s", version)
	}
	section = strings.TrimRight(section, "\n") + "\n"
	if strings.TrimSpace(file) == "" {
		return Header + "\n" + section, nil
	}
	lines := strings.SplitAfter(file, "\n")
	for i, l := range lines {
		if _, ok := sectionVersion(l); ok {
			return strings.Join(lines[:i], "") + section + "\n" + strings.Join(lines[i:], ""), nil
		}
	}
	return strings.TrimRight(file, "\n") + "\n\n" + section, nil
}

// Section returns the body of version's section in file (the text between
// its heading and the next section, without surrounding blank lines),
// exactly as written, so hand edits made in the release PR reach the
// release notes.
func Section(file, version string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(file, "\r\n", "\n"), "\n")
	start := -1
	for i, l := range lines {
		if v, ok := sectionVersion(l); ok && v == version {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return "", false
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if _, ok := sectionVersion(lines[i]); ok {
			end = i
			break
		}
	}
	body := strings.Trim(strings.Join(lines[start:end], "\n"), "\n")
	if body == "" {
		return "", true
	}
	return body + "\n", true
}

// sectionVersion reads "## [X.Y.Z]..." headings.
func sectionVersion(line string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "## [")
	if !ok {
		return "", false
	}
	v, _, ok := strings.Cut(rest, "]")
	return v, ok && v != ""
}
