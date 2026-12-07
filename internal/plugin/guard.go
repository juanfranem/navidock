package plugin

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/juanfranem/navidock/internal/outbound"
)

// guarded returns a copy of the host's client (outbound rules, User-Agent,
// redirect limits) whose transport is wrapped by the destination guard. It
// is the only place the plugin runtime touches a client's transport; the
// lint rule allows it in this file only.
func guarded(host *http.Client, hosts []hostPattern, origins []string) (*http.Client, error) {
	if host == nil || host.Transport == nil {
		return nil, errors.New("plugin: no host HTTP client")
	}
	c := *host
	c.Transport = guard{base: host.Transport, hosts: hosts, origins: origins}
	return &c, nil
}

// guard wraps the host's transport: every request, the first and each
// redirect hop, must go to a permitted destination (ADR 0021 Q5 = A), or it
// fails as blocked before any connection is made.
type guard struct {
	base    http.RoundTripper
	hosts   []hostPattern
	origins []string
}

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if !permitted(r.URL, g.hosts, g.origins) {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, fmt.Errorf("plugin request to %s: %w", r.URL.Host, outbound.ErrBlocked)
	}
	return g.base.RoundTrip(r)
}
