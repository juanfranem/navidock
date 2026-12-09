package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/config"
)

const (
	sessionCookieName = "navidock_session"
	maxAuthBody       = 4 << 10
	sessionMaxAge     = 30 * 24 * time.Hour
	retryAfterUnit    = time.Second
)

// authGate allows everything while login is off; with login on, reads need a
// session unless guests may view, and writes always need one (ADR 0013 Q1).
// A user named by a trusted proxy's header counts as signed in (M3d).
type authGate struct {
	svc   *auth.Service
	proxy headerAuth
}

func (g authGate) Allow(r *http.Request, a Access) bool {
	st := g.svc.Settings()
	if !st.Enabled || (a == AccessRead && st.GuestView) {
		return true
	}
	if _, ok := g.proxy.user(r); ok {
		return true
	}
	_, ok := requestUser(g.svc, r)
	return ok
}

// requestUser returns the user of the request's session cookie, if valid.
func requestUser(svc *auth.Service, r *http.Request) (string, bool) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return "", false
	}
	return svc.SessionUser(c.Value)
}

func sessionToken(r *http.Request) string {
	if c, err := r.Cookie(sessionCookieName); err == nil {
		return c.Value
	}
	return ""
}

// sessionHandler answers GET /api/auth/session (ADR 0012).
func sessionHandler(svc *auth.Service, proxy headerAuth, sso *auth.OIDC) http.HandlerFunc {
	type userJSON struct {
		Name string `json:"name"`
		// Source is "proxy" (header from a trusted proxy) or "session" (cookie).
		Source string `json:"source"`
		// Linked is set for session users when single sign-on is configured:
		// whether their account is linked to the provider.
		Linked *bool `json:"linked,omitempty"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		type ssoJSON struct {
			// Name is shown on the "Sign in with …" button.
			Name string `json:"name"`
		}
		body := struct {
			Enabled   bool      `json:"enabled"`
			GuestView bool      `json:"guestView"`
			User      *userJSON `json:"user"`
			SSO       *ssoJSON  `json:"sso"`
		}{}
		if sso != nil {
			body.SSO = &ssoJSON{Name: sso.Name()}
		}
		if svc != nil {
			st := svc.Settings()
			body.Enabled, body.GuestView = st.Enabled, st.GuestView
			if st.Enabled { // while off, a stale cookie is neither shown nor refreshed
				if name, ok := proxy.user(r); ok {
					body.User = &userJSON{Name: name, Source: "proxy"}
				} else if name, ok := requestUser(svc, r); ok {
					body.User = &userJSON{Name: name, Source: "session"}
					if sso != nil {
						linked := svc.Linked(name, sso.Issuer())
						body.User.Linked = &linked
					}
				}
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, body)
	}
}

// ssoNotConfigured answers the OIDC routes when no provider is set up.
func ssoNotConfigured(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "sso_not_configured", nil)
}

type authHandlers struct {
	svc     *auth.Service
	secure  bool
	proxies TrustedProxies
	proxy   headerAuth
	// cfg and writes let turning login on clear the "Allow actions"
	// switches (issue #165); nil cfg skips it.
	cfg    *config.Store
	writes *sync.Mutex
}

func (a authHandlers) setCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, a.cookie(r, token, int(sessionMaxAge/time.Second)))
}

func (a authHandlers) clearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, a.cookie(r, "", -1))
}

// cookie builds the session cookie. Secure is set over HTTPS (direct, or
// as a trusted proxy reports it) or when forced:
// plain-http LAN use must keep working (ADR 0013 Q4).
func (a authHandlers) cookie(r *http.Request, value string, maxAge int) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // G124: Secure is conditional by design, see ADR 0013 Q4
		Name: sessionCookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: a.secure || a.proxies.isHTTPS(r),
	}
}

func onlyMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	w.Header().Set("Allow", method)
	writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
	return false
}

// decodeAuthJSON reads a small JSON body with no unknown fields into v.
func decodeAuthJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
		return false
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAuthBody))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", nil)
		} else {
			writeError(w, http.StatusBadRequest, "bad_request", nil)
		}
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", nil)
		return false
	}
	return true
}

// writeAuthError maps service errors to responses. invalid names the 422
// code and prefix is prepended to the field path of an InputError.
func writeAuthError(w http.ResponseWriter, err error, invalid, prefix string) {
	var ie *auth.InputError
	var be *auth.BlockedError
	switch {
	case errors.As(err, &ie):
		writeError(w, http.StatusUnprocessableEntity, invalid, []config.Problem{{Path: prefix + ie.Field, Code: ie.Code}})
	case errors.As(err, &be):
		secs := int(math.Ceil(float64(be.RetryAfter) / float64(retryAfterUnit)))
		w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", nil)
	case errors.Is(err, auth.ErrInvalidCredentials):
		w.Header().Set("WWW-Authenticate", "Session")
		writeError(w, http.StatusUnauthorized, "invalid_credentials", nil)
	case errors.Is(err, auth.ErrLoginDisabled), errors.Is(err, auth.ErrNotEnabled):
		writeError(w, http.StatusConflict, "login_disabled", nil)
	case errors.Is(err, auth.ErrLastUser):
		writeError(w, http.StatusConflict, "last_user", nil)
	case errors.Is(err, auth.ErrUnknownUser):
		writeError(w, http.StatusNotFound, "unknown_user", nil)
	case errors.Is(err, auth.ErrBusy):
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusServiceUnavailable, "busy", nil)
	default:
		slog.Error("auth", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// login answers POST /api/auth/login.
func (a authHandlers) login(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeAuthJSON(w, r, &body) {
		return
	}
	token, err := a.svc.Login(a.proxies.clientIP(r), body.Username, body.Password)
	if err != nil {
		writeAuthError(w, err, "bad_request", "")
		return
	}
	a.setCookie(w, r, token)
	w.WriteHeader(http.StatusNoContent)
}

// logout answers POST /api/auth/logout. It is public: it only ends the
// caller's own session.
func (a authHandlers) logout(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodPost) {
		return
	}
	if token := sessionToken(r); token != "" {
		a.svc.Logout(token)
	}
	a.clearCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

type settingsJSON struct {
	Enabled   bool `json:"enabled"`
	GuestView bool `json:"guestView"`
	HasUsers  bool `json:"hasUsers"`
}

func (a authHandlers) writeSettings(w http.ResponseWriter) {
	st := a.svc.Settings()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, settingsJSON{Enabled: st.Enabled, GuestView: st.GuestView, HasUsers: st.HasUsers})
}

// settings answers GET/PUT /api/auth/settings (class write for both).
func (a authHandlers) settings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		a.writeSettings(w)
		return
	case http.MethodPut:
	default:
		w.Header().Set("Allow", "GET, HEAD, PUT")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	var body struct {
		Enabled   bool `json:"enabled"`
		GuestView bool `json:"guestView"`
		Admin     *struct {
			Username string `json:"username"`
			Password string `json:"password"`
		} `json:"admin"`
	}
	if !decodeAuthJSON(w, r, &body) {
		return
	}
	// The gate ran before the body was read: if login was turned on
	// meanwhile, this request must come from a signed-in user after all.
	if a.svc.Settings().Enabled {
		if _, _, ok := a.caller(r); !ok {
			writeUnauthenticated(w)
			return
		}
	}
	if body.Enabled && !a.svc.Settings().Enabled {
		// Turning login on: create the first admin, or prove to be a user.
		if body.Admin == nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_settings", []config.Problem{{Path: "admin", Code: "required"}})
			return
		}
		// Issue #165: switches set while login was off are not trusted. They
		// are cleared first and saved, under the config write lock, then login
		// is turned on; if that fails the previous document is put back.
		var cleared []config.Connection
		restore := func() error { return nil }
		if a.cfg != nil {
			a.writes.Lock()
			defer a.writes.Unlock()
			var err error
			if cleared, restore, err = clearActionSwitches(a.cfg); err != nil {
				slog.Error("clearing action switches", "err", err)
				writeError(w, http.StatusInternalServerError, "internal", nil)
				return
			}
		}
		ip := a.proxies.clientIP(r)
		token, err := a.svc.Enable(ip, body.Admin.Username, body.Admin.Password, body.GuestView)
		if err != nil {
			if a.svc.Settings().Enabled {
				// Enable saved "login on" before it failed (the session write):
				// login is on, so the old switches must stay off.
				logClearedSwitches(cleared, "-", "none", ip)
			} else if rerr := restore(); rerr != nil {
				slog.Error("restoring action switches after a failed login enable: the switches stay off", "err", rerr)
			}
			writeAuthError(w, err, "invalid_settings", "admin.")
			return
		}
		name, _ := a.svc.SessionUser(token)
		logClearedSwitches(cleared, name, bySession, ip)
		a.setCookie(w, r, token)
	} else if err := a.svc.SetSettings(body.Enabled, body.GuestView); err != nil {
		writeAuthError(w, err, "invalid_settings", "")
		return
	}
	a.writeSettings(w)
}

// password answers PUT /api/auth/users/{name}/password. Your own password
// needs the current one; another user's is set without it (any signed-in
// user may, ADR 0013 Q1, M3c) and ends all of their sessions.
func (a authHandlers) password(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodPut) {
		return
	}
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decodeAuthJSON(w, r, &body) {
		return
	}
	caller, via, ok := a.caller(r)
	if !ok {
		a.notSignedIn(w)
		return
	}
	name := strings.ToLower(r.PathValue("name"))
	var err error
	switch {
	case name == caller && via == bySession:
		err = a.svc.ChangePassword(a.proxies.clientIP(r), caller, body.Current, body.New, sessionToken(r))
	case name == caller:
		// Your own password is changed only from a local session (M3d): the
		// proxy, not NaviDock, checks who you are.
		a.notSignedIn(w)
		return
	default:
		err = a.svc.SetPassword(name, body.New)
		if err == nil {
			a.logChange(r, "password reset", name, caller, via)
		}
	}
	if err != nil {
		writeAuthError(w, err, "invalid_password", "")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

const (
	bySession = "session"
	byProxy   = "proxy"
)

// caller is the signed-in user of r and how they were recognized: the
// session cookie, or a trusted proxy header (M3d). A request with both is
// the session's. Handlers that read a body call it after reading: the gate
// ran before, and login may have been turned on meanwhile.
func (a authHandlers) caller(r *http.Request) (name, via string, ok bool) {
	if name, ok := requestUser(a.svc, r); ok {
		return name, bySession, true
	}
	if name, ok := a.proxy.user(r); ok {
		return strings.ToLower(name), byProxy, true
	}
	return "", "", false
}

// logChange records who changed which user: any signed-in user may (ADR
// 0013 Q1), so the log is the trail. Never logs passwords.
func (a authHandlers) logChange(r *http.Request, action, user, caller, via string) {
	slog.Info("auth: "+action, "user", user, "by", caller, "via", via, "ip", a.proxies.clientIP(r))
}

// notSignedIn answers a user-management call without a usable signed-in
// user: 409 while login is off (management needs it on), 401 otherwise.
func (a authHandlers) notSignedIn(w http.ResponseWriter) {
	if !a.svc.Settings().Enabled {
		writeError(w, http.StatusConflict, "login_disabled", nil)
		return
	}
	writeUnauthenticated(w)
}

type userJSON struct {
	Name string `json:"name"`
	// Linked: the user has a single sign-on link (to any issuer), so other
	// users can see and remove it (M3e).
	Linked bool `json:"linked"`
}

// users answers GET /api/auth/users (the list) and POST (add a user).
func (a authHandlers) users(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if _, _, ok := a.caller(r); !ok {
			a.notSignedIn(w)
			return
		}
		names, err := a.svc.Users()
		if err != nil {
			writeAuthError(w, err, "invalid_user", "")
			return
		}
		list := make([]userJSON, len(names))
		for i, n := range names {
			list[i] = userJSON{Name: n, Linked: a.svc.HasLink(n)}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, struct {
			Users []userJSON `json:"users"`
		}{list})
	case http.MethodPost:
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if !decodeAuthJSON(w, r, &body) {
			return
		}
		caller, via, ok := a.caller(r)
		if !ok {
			a.notSignedIn(w)
			return
		}
		name, err := a.svc.AddUser(body.Username, body.Password)
		if err != nil {
			writeAuthError(w, err, "invalid_user", "")
			return
		}
		a.logChange(r, "user added", name, caller, via)
		writeJSON(w, http.StatusCreated, userJSON{Name: name})
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
	}
}

// userOIDC answers DELETE /api/auth/users/{name}/oidc: any signed-in user
// may remove a user's single sign-on link (ADR 0013 Q1), which also ends
// that user's sessions except the caller's own current one.
func (a authHandlers) userOIDC(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodDelete) {
		return
	}
	caller, via, ok := a.caller(r)
	if !ok {
		a.notSignedIn(w)
		return
	}
	name := strings.ToLower(r.PathValue("name"))
	keep := ""
	if name == caller && via == bySession {
		keep = sessionToken(r)
	}
	if err := a.svc.UnlinkOIDC(name, keep); err != nil {
		writeAuthError(w, err, "invalid_user", "")
		return
	}
	a.logChange(r, "single sign-on unlinked", name, caller, via)
	w.WriteHeader(http.StatusNoContent)
}

// user answers DELETE /api/auth/users/{name}. Deleting yourself also clears
// your cookie (the session is already gone).
func (a authHandlers) user(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodDelete) {
		return
	}
	caller, via, ok := a.caller(r) // read before the session goes away
	if !ok {
		a.notSignedIn(w)
		return
	}
	name := strings.ToLower(r.PathValue("name"))
	if err := a.svc.DeleteUser(name); err != nil {
		writeAuthError(w, err, "invalid_user", "")
		return
	}
	a.logChange(r, "user deleted", name, caller, via)
	if caller == name && via == bySession {
		a.clearCookie(w, r)
	}
	w.WriteHeader(http.StatusNoContent)
}
