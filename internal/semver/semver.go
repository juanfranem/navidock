// Package semver parses and orders the semantic versions NaviDock uses for
// plugins (ADR 0021) and its own releases (ADR 0051): one implementation of
// the rules for both.
package semver

import (
	"errors"
	"strconv"
	"strings"
)

// Version is a semantic version MAJOR.MINOR.PATCH[-prerelease] (semver 2.0
// without build metadata, ADR 0021 Decision 1).
type Version struct {
	Major, Minor, Patch uint64
	// Pre holds the dot-separated pre-release identifiers; empty for a release.
	Pre []string
}

var errVersion = errors.New("not a MAJOR.MINOR.PATCH[-prerelease] version")

// Parse parses a version without a "v" prefix. Leading zeros, build
// metadata and anything else are refused.
func Parse(s string) (Version, error) {
	core, pre, hasPre := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}, errVersion
	}
	var nums [3]uint64
	for i, p := range parts {
		if !isNumeric(p) {
			return Version{}, errVersion
		}
		n, err := strconv.ParseUint(p, 10, 64)
		if err != nil {
			return Version{}, errVersion
		}
		nums[i] = n
	}
	v := Version{Major: nums[0], Minor: nums[1], Patch: nums[2]}
	if hasPre {
		v.Pre = strings.Split(pre, ".")
		for _, id := range v.Pre {
			if !isIdentifier(id) || (allDigits(id) && !isNumeric(id)) {
				return Version{}, errVersion
			}
		}
	}
	return v, nil
}

// String is the version without a leading "v".
func (v Version) String() string {
	s := strconv.FormatUint(v.Major, 10) + "." + strconv.FormatUint(v.Minor, 10) + "." + strconv.FormatUint(v.Patch, 10)
	if len(v.Pre) > 0 {
		s += "-" + strings.Join(v.Pre, ".")
	}
	return s
}

// Compare returns -1, 0 or +1 following semver 2.0 precedence.
func Compare(a, b Version) int {
	for _, d := range [][2]uint64{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if d[0] != d[1] {
			return sign(d[0] < d[1])
		}
	}
	switch {
	case len(a.Pre) == 0 && len(b.Pre) == 0:
		return 0
	case len(a.Pre) == 0:
		return 1
	case len(b.Pre) == 0:
		return -1
	}
	for i := 0; i < len(a.Pre) && i < len(b.Pre); i++ {
		if c := compareIdentifier(a.Pre[i], b.Pre[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(a.Pre) == len(b.Pre):
		return 0
	default:
		return sign(len(a.Pre) < len(b.Pre))
	}
}

// compareIdentifier orders numeric identifiers numerically (by length first,
// as they have no leading zeros), below alphanumeric ones, which are ASCII.
func compareIdentifier(x, y string) int {
	xn, yn := allDigits(x), allDigits(y)
	switch {
	case xn && yn:
		if len(x) != len(y) {
			return sign(len(x) < len(y))
		}
		return strings.Compare(x, y)
	case xn:
		return -1
	case yn:
		return 1
	}
	return strings.Compare(x, y)
}

func sign(less bool) int {
	if less {
		return -1
	}
	return 1
}

// isNumeric is a non-empty run of digits without a leading zero.
func isNumeric(s string) bool {
	return allDigits(s) && (s == "0" || s[0] != '0')
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// isIdentifier is a non-empty run of [0-9A-Za-z-].
func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '-':
		default:
			return false
		}
	}
	return true
}
