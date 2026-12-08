package plugin

import (
	"strings"

	"github.com/juanfranem/navidock/internal/semver"
)

// Version is a semantic version MAJOR.MINOR.PATCH[-prerelease] (semver 2.0
// without build metadata, ADR 0021 Decision 1).
type Version = semver.Version

// ParseVersion parses a version or a release tag (one leading "v" allowed).
// Leading zeros, build metadata and anything else are refused.
func ParseVersion(s string) (Version, error) {
	return semver.Parse(strings.TrimPrefix(s, "v"))
}

// Compare returns -1, 0 or +1 following semver 2.0 precedence.
func Compare(a, b Version) int { return semver.Compare(a, b) }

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
