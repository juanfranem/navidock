package integration

import (
	"regexp"
	"strings"
)

// maxRemoteImageURL is the longest remote image URL a list item may carry.
const maxRemoteImageURL = 2048

var (
	// remoteImageShape is the whole URL: https, a host of letters, digits,
	// hyphens and dots, an optional :443, then an optional path and query of
	// printable ASCII. Nothing else (userinfo, other ports, brackets, spaces,
	// control characters, non-ASCII) matches. The UI mirrors it (views.ts).
	remoteImageShape = regexp.MustCompile(`^https://([A-Za-z0-9.-]+)(?::443)?(?:[/?][!-~]*)?$`)
	dnsLabel         = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
	// topLabel is the last label: letters, or punycode. It is never a number,
	// so no browser reads the host as an IPv4 address (127.1, 0x7f.0.0.1).
	topLabel = regexp.MustCompile(`^(?:[A-Za-z]{2,63}|[Xx][Nn]--[A-Za-z0-9-]{1,59})$`)
)

// specialUseSuffix reports whether the lower-case labels of a host end in a
// name that is not on the public internet (local, lan, internal, test,
// invalid, example, localdomain, home.arpa): such names mean a device on the
// viewer's own network. A public name that points at a home address cannot be
// told apart without looking it up, which the server does not do.
func specialUseSuffix(labels []string) bool {
	n := len(labels)
	switch labels[n-1] {
	case "local", "lan", "internal", "test", "invalid", "example", "localdomain":
		return true
	case "arpa":
		return n >= 2 && labels[n-2] == "home"
	}
	return false
}

// IsRemoteImageURL reports whether s may be loaded by viewers' browsers as a
// list item image of a card type with CardSpec.RemoteImages (ADR 0067, M13d1):
// an absolute https URL of at most 2048 bytes, without userinfo, fragment,
// spaces or control characters, whose host is a DNS name with a dot, never an
// IP address (v4 or v6), `localhost` or `*.localhost`, with no port or 443.
// These host rules keep a feed from pointing a browser at a device on the
// LAN by address. The UI reader uses the same rule (isRemoteImageURL).
func IsRemoteImageURL(s string) bool {
	if len(s) > maxRemoteImageURL || strings.ContainsAny(s, "#\\") {
		return false
	}
	m := remoteImageShape.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	host := strings.ToLower(m[1])
	if len(host) > 253 || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 || !topLabel.MatchString(labels[len(labels)-1]) {
		return false
	}
	if specialUseSuffix(labels) {
		return false
	}
	for _, l := range labels {
		if !dnsLabel.MatchString(l) {
			return false
		}
	}
	return true
}
