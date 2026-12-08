package plugin

import (
	"encoding/json"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxHosts is how many entries permissions.hosts may have.
const maxHosts = 20

// permissionKeys are the keys of the "permissions" object.
var permissionKeys = []string{"hosts"}

// hostPattern is one permissions.hosts entry: a host name or IP address, or
// "*." + a host name (suffix), which matches its subdomains only.
type hostPattern struct {
	name   string // lower case; IP addresses in canonical form
	suffix bool
}

// parseHostPattern checks an entry: a host name (labels of [a-z0-9-],
// RFC 1123), "*." + a host name, or an IP address (Q5 = A). No port, no
// scheme, no brackets.
func parseHostPattern(s string) (hostPattern, bool) {
	if ip := net.ParseIP(s); ip != nil {
		return hostPattern{name: ip.String()}, true
	}
	rest, wild := strings.CutPrefix(s, "*.")
	name := strings.ToLower(rest)
	if !validHostname(name) {
		return hostPattern{}, false
	}
	return hostPattern{name: name, suffix: wild}, true
}

func validHostname(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	labels := strings.Split(s, ".")
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for i := 0; i < len(l); i++ {
			if c := l[i]; (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	// "1.2.3" is neither a name nor an address.
	return !allDigits(labels[len(labels)-1])
}

// checkPermissions checks the "permissions" object and returns its hosts.
func checkPermissions(raw json.RawMessage, ps *problems) []hostPattern {
	if raw == nil {
		return nil
	}
	obj, ok := object(raw)
	if !ok {
		ps.add("permissions", CodeInvalidFormat)
		return nil
	}
	for _, k := range sortedKeys(obj) {
		if !slices.Contains(permissionKeys, k) {
			ps.add(child("permissions", k), CodeUnknownField)
		}
	}
	raw, ok = obj["hosts"]
	if !ok {
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		ps.add("permissions.hosts", CodeInvalidFormat)
		return nil
	}
	if len(list) > maxHosts {
		ps.add("permissions.hosts", CodeTooMany)
		return nil
	}
	hosts := make([]hostPattern, 0, len(list))
	for i, h := range list {
		p, ok := parseHostPattern(h)
		if !ok {
			ps.add("permissions.hosts["+strconv.Itoa(i)+"]", CodeInvalidHost)
			continue
		}
		hosts = append(hosts, p)
	}
	return hosts
}

// origin is the origin connections and secrets use too (ADR 0023), so
// "http://nas.lan" and "http://NAS.lan:80" are the same origin; ok is false
// for a URL that has none (integration.Origin fails closed).
func origin(u *url.URL) (string, bool) { return integration.Origin(u) }

func normalHost(h string) string {
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if ip := net.ParseIP(h); ip != nil {
		return ip.String()
	}
	return h
}

// permitted reports whether a request to u may be sent (ADR 0021 Q5 = A):
// its origin is one of origins (the card's url options), or its host
// matches a hosts entry on port 80 or 443.
func permitted(u *url.URL, hosts []hostPattern, origins []string) bool {
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	o, ok := origin(u)
	if !ok {
		return false
	}
	for _, allowed := range origins {
		if o == allowed {
			return true
		}
	}
	if p := u.Port(); p != "" && p != "80" && p != "443" {
		return false
	}
	host := normalHost(u.Hostname())
	for _, h := range hosts {
		if h.suffix && strings.HasSuffix(host, "."+h.name) || !h.suffix && host == h.name {
			return true
		}
	}
	return false
}

// Hosts lists a package's permissions.hosts as written, for the install
// preview; never nil.
func Hosts(pkg Package) []string {
	var perms struct {
		Hosts []string `json:"hosts"`
	}
	if pkg.Permissions != nil {
		_ = json.Unmarshal(pkg.Permissions, &perms) // Parse checked it
	}
	if perms.Hosts == nil {
		return []string{}
	}
	return perms.Hosts
}

// Risks of a permissions.hosts entry, marked in the install preview (M8c
// security review): the plugin may reach such hosts on ports 80 and 443.
const (
	RiskLoopback = "loopback"      // this machine: localhost, 127.0.0.0/8, ::1
	RiskPrivate  = "private"       // a private, link-local, shared or unspecified address, or a local-only name
	RiskWildcard = "wide_wildcard" // "*." + a single label: every host of a TLD ("*.lan", "*.com")
)

// sharedSpace is RFC 6598 shared address space (carrier-grade NAT, and the
// addresses of overlay networks such as Tailscale).
var sharedSpace = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// localSuffixes are names that only resolve on a local network (RFC 8375,
// RFC 6762, ICANN's .internal).
var localSuffixes = []string{"home.arpa", "internal", "local", "lan"}

// underAny reports whether name is one of suffixes or below one.
func underAny(name string, suffixes ...string) bool {
	for _, s := range suffixes {
		if name == s || strings.HasSuffix(name, "."+s) {
			return true
		}
	}
	return false
}

// HostRisk is the risk of one permissions.hosts entry, or "" for none.
// Unmarked entries are not known to be public: a public name may still
// resolve to a local address.
func HostRisk(entry string) string {
	p, ok := parseHostPattern(entry)
	switch {
	case !ok:
		return ""
	case p.suffix && !strings.Contains(p.name, "."):
		return RiskWildcard
	case underAny(p.name, "localhost"):
		return RiskLoopback
	case underAny(p.name, localSuffixes...):
		return RiskPrivate
	case p.suffix:
		return ""
	}
	if ip := net.ParseIP(p.name); ip != nil {
		switch {
		case ip.IsLoopback():
			return RiskLoopback
		case ip.IsPrivate(), ip.IsLinkLocalUnicast(), ip.IsUnspecified(), sharedSpace.Contains(ip):
			return RiskPrivate
		}
		return ""
	}
	return ""
}

// HostRisks maps each risky entry of hosts to its risk; never nil.
func HostRisks(hosts []string) map[string]string {
	out := map[string]string{}
	for _, h := range hosts {
		if r := HostRisk(h); r != "" {
			out[h] = r
		}
	}
	return out
}
