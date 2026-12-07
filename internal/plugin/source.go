package plugin

import (
	"regexp"
	"strings"
)

// CodeInvalidSource is the code of a source that is not a GitHub repository.
const CodeInvalidSource = "invalid_source"

// Owner and repository names (ADR 0021 Decision 1).
var (
	ownerPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	repoPattern  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

const githubHost = "github.com/"

// ParseSource accepts https://github.com/<owner>/<repo>, github.com/<owner>/<repo>
// or <owner>/<repo>, each optionally ending in "/" or ".git", and returns the
// canonical form github.com/<owner>/<repo>. Anything else is invalid_source.
func ParseSource(s string) (string, error) {
	rest, isURL := strings.CutPrefix(s, "https://")
	if hasHost := len(rest) >= len(githubHost) && strings.EqualFold(rest[:len(githubHost)], githubHost); hasHost {
		rest = rest[len(githubHost):]
	} else if isURL {
		return "", fail("", CodeInvalidSource)
	}
	rest = strings.TrimSuffix(rest, "/")
	rest = strings.TrimSuffix(rest, ".git")
	owner, repo, ok := strings.Cut(rest, "/")
	if !ok || !ownerPattern.MatchString(owner) || !repoPattern.MatchString(repo) || repo == "." || repo == ".." {
		return "", fail("", CodeInvalidSource)
	}
	return githubHost + owner + "/" + repo, nil
}
