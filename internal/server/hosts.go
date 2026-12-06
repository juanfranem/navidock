package server

import (
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
)

// ParseAllowedHosts splits a comma-separated host list (NAVIDOCK_ALLOWED_HOSTS),
// normalising case and trailing dots and dropping empty entries.
func ParseAllowedHosts(s string) []string {
	var hosts []string
	for h := range strings.SplitSeq(s, ",") {
		if h = hostOnly(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// hostOnly drops any port and IPv6 brackets, then lowercases and trims one
// trailing dot, so "Dash.LAN.:8080" and "dash.lan" compare equal.
func hostOnly(h string) string {
	h = strings.TrimSpace(h)
	if name, _, err := net.SplitHostPort(h); err == nil {
		h = name
	}
	return strings.TrimSuffix(strings.ToLower(strings.Trim(h, "[]")), ".")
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
		allowed[hostOnly(h)] = true
	}
	// Log each refused host once (at most 32) so a misconfigured proxy is easy
	// to spot without letting a flood of requests flood the log.
	var mu sync.Mutex
	logged := map[string]bool{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := hostOnly(r.Host)
		if host == "" || (!allowed[host] && net.ParseIP(host) == nil) {
			mu.Lock()
			if !logged[host] && len(logged) < 32 {
				logged[host] = true
				slog.Warn("request refused: host not allowed (set NAVIDOCK_ALLOWED_HOSTS)", "host", host)
			}
			mu.Unlock()
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(hostDenied))
			return
		}
		next.ServeHTTP(w, r)
	})
}
