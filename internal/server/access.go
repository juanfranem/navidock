package server

import "net/http"

// Access is what a request needs to be allowed (ADR 0012).
type Access int

// Access classes. Public routes never ask the gate; on protected routes the
// method decides between read and write.
const (
	AccessPublic Access = iota
	AccessRead
	AccessWrite
)

func (a Access) String() string {
	switch a {
	case AccessPublic:
		return "public"
	case AccessRead:
		return "read"
	default:
		return "write"
	}
}

// Gate decides whether a request may use a protected route. A nil Gate in
// Options allows everything (login off).
type Gate interface {
	Allow(r *http.Request, a Access) bool
}

// accessFor maps a method to its access class on a protected route.
func accessFor(method string) Access {
	if method == http.MethodGet || method == http.MethodHead {
		return AccessRead
	}
	return AccessWrite
}

// route is one registered API pattern and its access class: "public" (no
// gate), "method" (GET/HEAD read, others write) or "write" (always write).
type route struct {
	pattern string
	class   string
}

// routeTable registers API routes with their access class and records them,
// so a test can check that every route has one.
type routeTable struct {
	mux    *http.ServeMux
	gate   Gate
	routes []route
}

func (t *routeTable) public(pattern string, h http.HandlerFunc) {
	t.routes = append(t.routes, route{pattern: pattern, class: "public"})
	t.mux.Handle(pattern, h)
}

// protected registers a route whose method decides read or write.
func (t *routeTable) protected(pattern string, h http.HandlerFunc) {
	t.routes = append(t.routes, route{pattern: pattern, class: "method"})
	t.mux.Handle(pattern, t.guard(func(r *http.Request) Access { return accessFor(r.Method) }, h))
}

// writeOnly registers a route that needs write access for every method, GET
// included, so guests can never read it (auth management, ADR 0012).
func (t *routeTable) writeOnly(pattern string, h http.HandlerFunc) {
	t.routes = append(t.routes, route{pattern: pattern, class: "write"})
	t.mux.Handle(pattern, t.guard(func(*http.Request) Access { return AccessWrite }, h))
}

// canWrite reports whether r has write access: always while there is no
// gate (login off).
func (t *routeTable) canWrite(r *http.Request) bool {
	return t.gate == nil || t.gate.Allow(r, AccessWrite)
}

func (t *routeTable) guard(access func(*http.Request) Access, h http.HandlerFunc) http.Handler {
	if t.gate == nil {
		return h
	}
	gate := t.gate
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !gate.Allow(r, access(r)) {
			writeUnauthenticated(w)
			return
		}
		h(w, r)
	})
}

// writeUnauthenticated answers 401 with the WWW-Authenticate header RFC 9110
// requires; the custom scheme keeps browsers from showing a Basic-auth prompt.
func writeUnauthenticated(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Session")
	writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
}
