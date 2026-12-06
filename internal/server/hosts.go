package server

import (
	"net"
	"net/http"
	"strings"
)

// ParseAllowedHosts splits a comma-separated host list (NAVIDOCK_ALLOWED_HOSTS),
// normalising case and trailing dots and dropping empty entries.
func ParseAllowedHosts(s string) []string {
	var hosts []string
	for h := range strings.SplitSeq(s, ",") {
		if h = normalizeHost(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

func normalizeHost(h string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
}

const hostDenied = `This host name is not allowed. Add it to NAVIDOCK_ALLOWED_HOSTS ` +
	`(comma-separated) or the -allowed-hosts flag and restart NaviDock. ` +
	`Access by IP address or localhost always works.` + "\n"

// allowedHosts rejects requests whose Host is not localhost, an IP literal or
// a configured name. This defeats DNS rebinding: a foreign domain resolving
// to NaviDock's IP still sends its own name as Host (ADR 0007).
func allowedHosts(extra []string, next http.Handler) http.Handler {
	allowed := map[string]bool{"localhost": true}
	for _, h := range extra {
		allowed[normalizeHost(h)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = normalizeHost(strings.Trim(host, "[]"))
		if host == "" || (!allowed[host] && net.ParseIP(host) == nil) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(hostDenied))
			return
		}
		next.ServeHTTP(w, r)
	})
}
