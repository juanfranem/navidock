package release

import (
	"errors"
	"strings"

	"github.com/juanfranem/navidock/internal/semver"
)

// Bump is how far a set of commits moves the version.
type Bump int

// Bumps, from none to major.
const (
	BumpNone Bump = iota
	BumpPatch
	BumpMinor
	BumpMajor
)

// BumpOf applies ADR 0051's rules: a breaking change is major, feat minor,
// fix/perf/revert patch, anything else (docs, chore, non-conventional...)
// no release.
func BumpOf(commits []Commit) Bump {
	b := BumpNone
	for _, c := range commits {
		if !c.Conventional {
			continue
		}
		switch {
		case c.Breaking:
			return BumpMajor
		case c.Type == "feat":
			b = max(b, BumpMinor)
		case c.Type == "fix", c.Type == "perf", c.Type == "revert":
			b = max(b, BumpPatch)
		}
	}
	return b
}

// Next is the version after last for commits made since it. last is the
// newest stable release (see LastStable); a pre-release part of last is
// ignored, as the base is always a stable version. While the major version is 0 a breaking change bumps the minor
// (SemVer §4). ok is false when nothing in commits warrants a release.
func Next(last semver.Version, commits []Commit) (next semver.Version, ok bool) {
	v := semver.Version{Major: last.Major, Minor: last.Minor, Patch: last.Patch}
	b := BumpOf(commits)
	if b == BumpMajor && v.Major == 0 {
		b = BumpMinor
	}
	switch b {
	case BumpMajor:
		return semver.Version{Major: v.Major + 1}, true
	case BumpMinor:
		return semver.Version{Major: v.Major, Minor: v.Minor + 1}, true
	case BumpPatch:
		return semver.Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch + 1}, true
	}
	return v, false
}

var errTag = errors.New(`not a release tag "vX.Y.Z" or "vX.Y.Z-pre"`)

// ParseTag reads a release tag: "v" then a version semver.Parse accepts
// (no build metadata, no leading zeros).
func ParseTag(tag string) (semver.Version, error) {
	rest, ok := strings.CutPrefix(tag, "v")
	if !ok {
		return semver.Version{}, errTag
	}
	v, err := semver.Parse(rest)
	if err != nil {
		return semver.Version{}, errTag
	}
	return v, nil
}

// Versions parses the release tags among tags, skipping anything else.
func Versions(tags []string) []semver.Version {
	var vs []semver.Version
	for _, t := range tags {
		if v, err := ParseTag(strings.TrimSpace(t)); err == nil {
			vs = append(vs, v)
		}
	}
	return vs
}

// LastStable is the greatest stable (non-pre-release) version among
// tags, the base for Next. ok is false when there is none.
func LastStable(tags []string) (last semver.Version, tag string, ok bool) {
	for _, t := range tags {
		t = strings.TrimSpace(t)
		v, err := ParseTag(t)
		if err != nil || len(v.Pre) > 0 {
			continue
		}
		if !ok || semver.Compare(v, last) > 0 {
			last, tag, ok = v, t, true
		}
	}
	return last, tag, ok
}
