// Package release computes NaviDock's next version, changelog and image
// tags from Conventional Commits and git tags (ADR 0051, ADR 0052, ADR
// 0053). It is pure: cmd/release runs git and hands the output here.
package release

import (
	"regexp"
	"strconv"
	"strings"
)

// Commit is one commit on main as the changelog sees it.
type Commit struct {
	Hash string
	// Conventional is false for subjects that are not Conventional Commits
	// (merge commits, uppercase types, free text); they never reach the
	// changelog or the version.
	Conventional bool
	Type, Scope  string
	Breaking     bool
	Description  string
	// PR is the pull request number from a trailing "(#N)", or 0.
	PR int
}

var (
	subjectRe = regexp.MustCompile(`^([a-z]+)(?:\(([a-z0-9-]+)\))?(!)?: (\S.*)$`)
	prRe      = regexp.MustCompile(`\s*\(#([1-9][0-9]*)\)$`)
	// gitRevertRe is the subject "git revert" writes.
	gitRevertRe = regexp.MustCompile(`^Revert "(.+)"$`)
	breakingRe  = regexp.MustCompile(`^BREAKING[ -]CHANGE: \S`)
)

// ParseCommit reads a full commit message. Only the subject (first line)
// and BREAKING CHANGE / BREAKING-CHANGE footers count: the body of a squash
// commit lists the PR's own commits, which must not be counted again.
func ParseCommit(message string) Commit {
	message = strings.ReplaceAll(message, "\r\n", "\n")
	subject, body, _ := strings.Cut(strings.TrimLeft(message, "\n"), "\n")
	subject = strings.TrimSpace(subject)
	var c Commit
	if m := prRe.FindStringSubmatch(subject); m != nil {
		c.PR, _ = strconv.Atoi(m[1])
		subject = strings.TrimSpace(subject[:len(subject)-len(m[0])])
	}
	if m := gitRevertRe.FindStringSubmatch(subject); m != nil {
		c.Conventional, c.Type, c.Description = true, "revert", subject
	} else if m := subjectRe.FindStringSubmatch(subject); m != nil {
		c.Conventional, c.Type, c.Scope, c.Breaking, c.Description = true, m[1], m[2], m[3] == "!", m[4]
	} else {
		c.Description = subject
		return c
	}
	for line := range strings.SplitSeq(body, "\n") {
		if breakingRe.MatchString(line) {
			c.Breaking = true
		}
	}
	return c
}

// LogFormat is the git log --format that ParseLog reads: hash, unit
// separator, full message, record separator.
const LogFormat = "%H%x1f%B%x1e"

// ParseLog reads git log output in LogFormat, keeping git's order (newest
// first).
func ParseLog(out string) []Commit {
	var commits []Commit
	for rec := range strings.SplitSeq(out, "\x1e") {
		hash, msg, ok := strings.Cut(strings.TrimLeft(rec, "\r\n"), "\x1f")
		if !ok {
			continue
		}
		c := ParseCommit(msg)
		c.Hash = strings.TrimSpace(hash)
		commits = append(commits, c)
	}
	return commits
}
