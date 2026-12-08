package plugin

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/outbound"
)

// connScope is where a connection card's requests may go on the user's
// server: its origin, and the path of the URL the user typed (#90 = A).
// The zero value is no connection.
type connScope struct {
	origin string
	// prefix is the typed URL's path without a trailing slash; "" allows
	// every path.
	prefix string
}

// newConnScope builds the scope of a connection whose typed URL is typed and
// whose host-derived origin is origin.
func newConnScope(origin, typed string) connScope {
	s := connScope{origin: origin}
	if u, err := url.Parse(typed); err == nil {
		s.prefix = strings.TrimRight(u.Path, "/")
	}
	return s
}

// guarded returns a copy of the host's client (outbound rules, User-Agent,
// redirect limits) whose transport is wrapped by the destination guard. It
// is the only place the plugin runtime touches a client's transport; the
// lint rule allows it in this file only.
//
// conn, when set, is the card's connection: a redirect hop to its origin is
// refused once an earlier hop left it, so another server cannot pick the
// path on the user's server that receives the secret (M8f), and every
// request to its origin must stay under the typed URL's path (#90 = A).
func guarded(host *http.Client, hosts []hostPattern, origins []string, conn connScope) (*http.Client, error) {
	if host == nil || host.Transport == nil {
		return nil, errors.New("plugin: no host HTTP client")
	}
	c := *host
	c.Transport = guard{base: host.Transport, hosts: hosts, origins: origins, conn: conn}
	return &c, nil
}

// guard wraps the host's transport: every request, the first and each
// redirect hop, must go to a permitted destination (ADR 0021 Q5 = A), or it
// fails as blocked before any connection is made.
type guard struct {
	base    http.RoundTripper
	hosts   []hostPattern
	origins []string
	conn    connScope
}

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	if !permitted(r.URL, g.hosts, g.origins) || g.backToConnection(r) || g.outsidePath(r.URL) {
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
	if g.conn.origin == "" {
		return false
	}
	if o, ok := origin(r.URL); !ok || o != g.conn.origin {
		return false
	}
	for resp := r.Response; resp != nil && resp.Request != nil; resp = resp.Request.Response {
		if o, ok := origin(resp.Request.URL); !ok || o != g.conn.origin {
			return true
		}
	}
	return false
}

// outsidePath reports a request to the connection's origin that is not
// under the typed URL's path. It reads the decoded path, so escaped dots and
// slashes count as what a server or proxy may decode them to, and fails
// closed: a "." or ".." segment or a backslash is outside, whatever it would
// resolve to. An option value escaped into one segment ("a%2Fb") stays
// under the path.
func (g guard) outsidePath(u *url.URL) bool {
	if g.conn.origin == "" {
		return false
	}
	if o, ok := origin(u); !ok || o != g.conn.origin {
		return false
	}
	if strings.Contains(u.Path, `\`) || hasEscapedSeparator(u.Path) {
		return true
	}
	for _, seg := range strings.Split(u.Path, "/") {
		// Tomcat and Jetty drop ";params" before resolving dot segments.
		seg, _, _ = strings.Cut(seg, ";")
		if seg == "." || seg == ".." {
			return true
		}
	}
	p := g.conn.prefix
	return p != "" && u.Path != p && !strings.HasPrefix(u.Path, p+"/")
}

// hasEscapedSeparator reports a decoded path that still holds an escaped
// dot, slash, backslash or semicolon ("%2e"): a proxy that decodes twice
// would see a dot segment or another path.
func hasEscapedSeparator(p string) bool {
	p = strings.ToLower(p)
	for _, e := range []string{"%2e", "%2f", "%5c", "%3b"} {
		if strings.Contains(p, e) {
			return true
		}
	}
	return false
}
