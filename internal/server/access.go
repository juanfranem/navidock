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

// route is one registered API pattern and whether it skips the gate.
type route struct {
	pattern string
	public  bool
}

// routeTable registers API routes with their access class and records them,
// so a test can check that every route has one.
type routeTable struct {
	mux    *http.ServeMux
	gate   Gate
	routes []route
}

func (t *routeTable) public(pattern string, h http.HandlerFunc) {
	t.routes = append(t.routes, route{pattern: pattern, public: true})
	t.mux.Handle(pattern, h)
}

func (t *routeTable) protected(pattern string, h http.HandlerFunc) {
	t.routes = append(t.routes, route{pattern: pattern})
	if t.gate == nil {
		t.mux.Handle(pattern, h)
		return
	}
	gate := t.gate
	t.mux.Handle(pattern, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !gate.Allow(r, accessFor(r.Method)) {
			writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
			return
		}
		h(w, r)
	}))
}

// sessionHandler answers GET /api/auth/session. Login does not exist yet
// (M3b), so it is always off; the shape is fixed by ADR 0012.
func sessionHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, struct {
			Enabled bool `json:"enabled"`
			User    any  `json:"user"`
		}{})
	}
}
