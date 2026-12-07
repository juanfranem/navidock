package server

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"unicode"
)

// TrustedProxies are the peers whose forwarding headers are believed
// (ADR 0013 Q5): X-Forwarded-For/-Proto and the auth header.
type TrustedProxies []netip.Prefix

// ParseTrustedProxies reads a comma-separated list of IPs and CIDRs.
func ParseTrustedProxies(s string) (TrustedProxies, error) {
	var out TrustedProxies
	if strings.TrimSpace(s) == "" {
		return out, nil
	}
	for _, item := range strings.Split(s, ",") {
		item = strings.TrimSpace(item)
		if strings.Contains(item, "/") {
			p, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, fmt.Errorf("trusted proxies: %q is not an IP or CIDR", item)
			}
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("trusted proxies: %q is not an IP or CIDR", item)
		}
		a = a.Unmap()
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

func (p TrustedProxies) contains(a netip.Addr) bool {
	a = a.Unmap()
	for _, prefix := range p {
		if prefix.Contains(a) {
			return true
		}
	}
	return false
}

func (p TrustedProxies) containsString(s string) bool {
	a, err := netip.ParseAddr(s)
	return err == nil && p.contains(a)
}

// peer is the TCP peer address of r.
func peer(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// fromTrusted reports whether r came straight from a trusted proxy.
func (p TrustedProxies) fromTrusted(r *http.Request) bool {
	return len(p) > 0 && p.containsString(peer(r))
}

// clientIP is the address throttling counts: the TCP peer, or behind a
// trusted proxy the right-most X-Forwarded-For entry that is not itself a
// trusted proxy (entries further left can be written by the client).
func (p TrustedProxies) clientIP(r *http.Request) string {
	ip := peer(r)
	if !p.fromTrusted(r) {
		return ip
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])
		if host, _, err := net.SplitHostPort(hop); err == nil {
			hop = host
		}
		a, err := netip.ParseAddr(hop)
		if err != nil {
			return ip
		}
		if !p.contains(a) {
			return a.Unmap().String()
		}
	}
	return ip
}

// isHTTPS reports whether the client used HTTPS: directly, or as told by a
// trusted proxy.
func (p TrustedProxies) isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return p.fromTrusted(r) && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

// maxProxyUser caps the header value; longer values are ignored.
const maxProxyUser = 128

// headerAuth signs in the user a trusted proxy names in header.
type headerAuth struct {
	header  string
	proxies TrustedProxies
}

// user returns the proxy-authenticated user of r, if any.
func (h headerAuth) user(r *http.Request) (string, bool) {
	if h.header == "" || !h.proxies.fromTrusted(r) {
		return "", false
	}
	name := strings.TrimSpace(r.Header.Get(h.header))
	if name == "" || len(name) > maxProxyUser || strings.ContainsFunc(name, unicode.IsControl) {
		return "", false
	}
	return name, true
}
