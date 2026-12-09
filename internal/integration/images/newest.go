package images

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// tag is an image tag: its name and, on Docker Hub, when it was pushed.
type tag struct {
	name   string
	pushed time.Time
}

var (
	versionPattern = regexp.MustCompile(`^[vV]?(\d{1,9}(?:\.\d{1,9}){0,3})`)
	suffixPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)
)

var prereleaseWords = map[string]bool{
	"alpha": true, "beta": true, "rc": true, "pre": true, "preview": true, "dev": true, "nightly": true,
	"snapshot": true, "canary": true, "unstable": true, "next": true, "test": true,
}

// version is a tag that looks like a release (ADR 0075 Decision 1).
type version struct {
	tag    tag
	core   []int
	suffix string
}

// parseVersion returns the parsed tag, or false for anything that is not a
// version or is a pre-release.
func parseVersion(t tag) (version, bool) {
	m := versionPattern.FindStringSubmatch(t.name)
	if m == nil {
		return version{}, false
	}
	var core []int
	for _, p := range strings.Split(m[1], ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return version{}, false
		}
		core = append(core, n)
	}
	suffix := t.name[len(m[0]):]
	if suffix != "" {
		if strings.ContainsRune("-_.+", rune(suffix[0])) {
			suffix = suffix[1:]
		}
		// A digit right after the core means a longer number than the core allows.
		if !suffixPattern.MatchString(suffix) || (t.name[len(m[0])] >= '0' && t.name[len(m[0])] <= '9') {
			return version{}, false
		}
		if isPrerelease(suffix) {
			return version{}, false
		}
	}
	return version{tag: t, core: core, suffix: suffix}, true
}

// isPrerelease reports whether a suffix has a pre-release word (ADR 0075
// Decision 2).
func isPrerelease(suffix string) bool {
	for _, tok := range strings.FieldsFunc(suffix, func(r rune) bool { return strings.ContainsRune("-_.+", r) }) {
		end := 0
		for end < len(tok) && (tok[end]|0x20) >= 'a' && (tok[end]|0x20) <= 'z' {
			end++
		}
		word := strings.ToLower(tok[:end])
		if prereleaseWords[word] {
			return true
		}
		if (word == "a" || word == "b") && end < len(tok) && tok[end] >= '0' && tok[end] <= '9' {
			return true
		}
	}
	return false
}

// better reports whether a ranks above b (ADR 0075 Decision 3).
func better(a, b version) bool {
	if da, db := len(a.core) >= 2, len(b.core) >= 2; da != db {
		return da
	}
	for i := 0; i < len(a.core) || i < len(b.core); i++ {
		var x, y int
		if i < len(a.core) {
			x = a.core[i]
		}
		if i < len(b.core) {
			y = b.core[i]
		}
		if x != y {
			return x > y
		}
	}
	if len(a.core) != len(b.core) {
		return len(a.core) > len(b.core)
	}
	if (a.suffix == "") != (b.suffix == "") {
		return a.suffix == ""
	}
	if !a.tag.pushed.Equal(b.tag.pushed) {
		return a.tag.pushed.After(b.tag.pushed)
	}
	if c := naturalCompare(a.suffix, b.suffix); c != 0 {
		return c > 0
	}
	return a.tag.name > b.tag.name
}

// naturalCompare compares strings with digit runs read as numbers.
func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		ca, ra := chunk(a)
		cb, rb := chunk(b)
		a, b = ra, rb
		if isDigit(ca[0]) && isDigit(cb[0]) {
			ca, cb = strings.TrimLeft(ca, "0"), strings.TrimLeft(cb, "0")
			if len(ca) != len(cb) {
				if len(ca) < len(cb) {
					return -1
				}
				return 1
			}
		}
		if c := strings.Compare(ca, cb); c != 0 {
			return c
		}
	}
	return strings.Compare(a, b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// chunk splits off the leading run of digits or of non-digits.
func chunk(s string) (head, rest string) {
	d := isDigit(s[0])
	i := 1
	for i < len(s) && isDigit(s[i]) == d {
		i++
	}
	return s[:i], s[i:]
}

// newest picks the tag that is the image's newest version (ADR 0075); false
// when no tag looks like a release.
func newest(tags []tag) (tag, bool) {
	var best version
	found := false
	for _, t := range tags {
		v, ok := parseVersion(t)
		if !ok {
			continue
		}
		if !found || better(v, best) {
			best, found = v, true
		}
	}
	return best.tag, found
}
