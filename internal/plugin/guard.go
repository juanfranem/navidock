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
//
// connOrigin, when set, is the card's connection origin: a redirect hop to
// it is refused once an earlier hop left it, so another server cannot pick
// the path on the user's server that receives the secret (M8f).
func guarded(host *http.Client, hosts []hostPattern, origins []string, connOrigin string) (*http.Client, error) {
	if host == nil || host.Transport == nil {
		return nil, errors.New("plugin: no host HTTP client")
	}
	c := *host
	c.Transport = guard{base: host.Transport, hosts: hosts, origins: origins, connOrigin: connOrigin}
	return &c, nil
}

// guard wraps the host's transport: every request, the first and each
// redirect hop, must go to a permitted destination (ADR 0021 Q5 = A), or it
// fails as blocked before any connection is made.
type guard struct {
	base       http.RoundTripper
	hosts      []hostPattern
	origins    []string
	connOrigin string
}

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if !permitted(r.URL, g.hosts, g.origins) || g.backToConnection(r) {
		if r.Body != nil {
			_ = r.Body.Close()
		}
		return nil, fmt.Errorf("plugin request to %s: %w", r.URL.Host, outbound.ErrBlocked)
	}
	return g.base.RoundTrip(r)
}

// backToConnection reports a redirect hop to the connection's origin after
// a hop that was not on it.
func (g guard) backToConnection(r *http.Request) bool {
	if g.connOrigin == "" {
		return false
	}
	if o, ok := origin(r.URL); !ok || o != g.connOrigin {
		return false
	}
	for resp := r.Response; resp != nil && resp.Request != nil; resp = resp.Request.Response {
		if o, ok := origin(resp.Request.URL); !ok || o != g.connOrigin {
			return true
		}
	}
	return false
}
