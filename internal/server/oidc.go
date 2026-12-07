package server

import (
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/auth"
)

// Single sign-on routes (M3e1, ADR 0020). The browser only follows
// redirects: the code exchange, the token checks and the session all happen
// here, and every callback outcome is a 303 to a UI page with a code.

const (
	flowCookieName = "navidock_oidc"
	flowCookiePath = "/api/auth/oidc/"
	flowMaxAge     = 600
)

type oidcHandlers struct {
	authHandlers
	o *auth.OIDC
}

func (h oidcHandlers) setFlowCookie(w http.ResponseWriter, r *http.Request, state string, maxAge int) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows the session cookie rule, ADR 0013 Q4
		Name: flowCookieName, Value: state, Path: flowCookiePath, MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.secure || h.proxies.isHTTPS(r) || h.o.SecureCookies(),
	})
}

// redirect answers 303 to page; codes come from a fixed list, never from
// the request.
func redirect(w http.ResponseWriter, page string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", page)
	w.WriteHeader(http.StatusSeeOther)
}

// maxIDPError is how much of the provider's error value is logged: it
// comes from the query string, so anyone can put anything there.
const maxIDPError = 64

// refuse logs why a sign-in or link failed (never codes or tokens) and
// sends the browser to the page that explains it: the dashboard for a link
// flow and while login is off (the sign-in page would only redirect there),
// the sign-in page otherwise.
func (h oidcHandlers) refuse(w http.ResponseWriter, r *http.Request, link bool, code string) {
	idpErr := r.URL.Query().Get("error")
	if len(idpErr) > maxIDPError {
		idpErr = strings.ToValidUTF8(idpErr[:maxIDPError], "")
	}
	slog.Warn("auth: SSO refused", "code", code, "ip", h.proxies.clientIP(r), "idp_error", idpErr)
	if link || code == "login_disabled" {
		redirect(w, "/?sso_error="+code)
		return
	}
	redirect(w, "/login?sso_error="+code)
}

// login answers GET /api/auth/oidc/login?next=<path>: a 302 to the
// provider with a new flow bound to this browser by the flow cookie.
func (h oidcHandlers) login(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodGet) {
		return
	}
	if !h.svc.Settings().Enabled {
		h.refuse(w, r, false, "login_disabled")
		return
	}
	target, state, err := h.o.Start(r.Context(), auth.Flow{
		Next: safeReturnPath(r.URL.Query().Get("next")), ClientIP: h.proxies.clientIP(r),
	})
	switch {
	case errors.Is(err, auth.ErrOIDCRateLimited):
		h.refuse(w, r, false, "too_many_attempts")
		return
	case err != nil:
		h.refuse(w, r, false, "unavailable")
		return
	}
	h.setFlowCookie(w, r, state, flowMaxAge)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusFound)
}

// link answers POST /api/auth/oidc/link (start linking the caller's account)
// and DELETE (unlink it). Only a local session may: a proxy user has no
// account here to link. A GET could be triggered by another site, so
// linking only starts from this cross-origin protected POST, and only with
// the caller's current password: a borrowed session alone cannot add a way
// in (#51 = A).
func (h oidcHandlers) link(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	switch r.Method {
	case http.MethodPost:
		if !decodeAuthJSON(w, r, &body) {
			return
		}
	case http.MethodDelete:
	default:
		w.Header().Set("Allow", "POST, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	name, via, ok := h.caller(r)
	if !ok {
		h.notSignedIn(w)
		return
	}
	if via != bySession {
		writeUnauthenticated(w)
		return
	}
	if r.Method == http.MethodDelete {
		if err := h.svc.UnlinkOIDC(name, sessionToken(r)); err != nil {
			writeAuthError(w, err, "bad_request", "")
			return
		}
		h.logChange(r, "single sign-on unlinked", name, name, via)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := h.svc.VerifyPassword(h.proxies.clientIP(r), name, body.Password); err != nil {
		writeAuthError(w, err, "bad_request", "") // never an input error
		return
	}
	target, state, err := h.o.Start(r.Context(), auth.Flow{
		Next: "/", LinkUser: name, Session: sessionToken(r), ClientIP: h.proxies.clientIP(r),
	})
	switch {
	case errors.Is(err, auth.ErrOIDCRateLimited):
		w.Header().Set("Retry-After", "6")
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", nil)
		return
	case err != nil:
		writeError(w, http.StatusServiceUnavailable, "sso_unavailable", nil)
		return
	}
	h.setFlowCookie(w, r, state, flowMaxAge)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, struct {
		URL string `json:"url"`
	}{target})
}

// callback answers GET /api/auth/oidc/callback, checking in the order
// fixed by ADR 0020. The flow cookie is cleared whatever the outcome.
func (h oidcHandlers) callback(w http.ResponseWriter, r *http.Request) {
	if !onlyMethod(w, r, http.MethodGet) {
		return
	}
	h.setFlowCookie(w, r, "", -1)
	if !h.svc.Settings().Enabled {
		h.refuse(w, r, false, "login_disabled")
		return
	}
	q := r.URL.Query()
	state := q.Get("state")
	c, err := r.Cookie(flowCookieName)
	if err != nil || state == "" || subtle.ConstantTimeCompare([]byte(c.Value), []byte(state)) != 1 {
		h.refuse(w, r, false, "expired")
		return
	}
	f, err := h.o.Take(state)
	if err != nil {
		h.refuse(w, r, false, "expired")
		return
	}
	link := f.LinkUser != ""
	if q.Has("error") {
		h.refuse(w, r, link, "denied")
		return
	}
	id, err := h.o.Exchange(r.Context(), f, q.Get("code"))
	switch {
	case errors.Is(err, auth.ErrOIDCUnavailable):
		h.refuse(w, r, link, "unavailable")
		return
	case err != nil:
		h.refuse(w, r, link, "failed")
		return
	}
	if link {
		h.finishLink(w, r, f, id)
		return
	}
	token, err := h.svc.LoginOIDC(id)
	switch {
	case errors.Is(err, auth.ErrNotLinked):
		h.refuse(w, r, false, "not_linked")
		return
	case errors.Is(err, auth.ErrLoginDisabled):
		h.refuse(w, r, false, "login_disabled")
		return
	case err != nil:
		slog.Error("auth: SSO session", "err", err)
		h.refuse(w, r, false, "failed")
		return
	}
	h.setCookie(w, r, token)
	redirect(w, f.Next)
}

// finishLink stores the identity on the user who started the flow, if their
// session is still the one that started it.
func (h oidcHandlers) finishLink(w http.ResponseWriter, r *http.Request, f *auth.Flow, id auth.Identity) {
	if name, ok := h.svc.SessionUser(f.Session); !ok || name != f.LinkUser {
		h.refuse(w, r, true, "expired")
		return
	}
	err := h.svc.LinkOIDC(f.LinkUser, id)
	switch {
	case errors.Is(err, auth.ErrAlreadyLinked):
		h.refuse(w, r, true, "already_linked")
		return
	case errors.Is(err, auth.ErrUnknownUser):
		h.refuse(w, r, true, "expired")
		return
	case err != nil:
		slog.Error("auth: SSO link", "err", err)
		h.refuse(w, r, true, "failed")
		return
	}
	h.logChange(r, "single sign-on linked", f.LinkUser, f.LinkUser, bySession)
	redirect(w, "/?sso=linked")
}

const returnBase = "http://navidock.invalid"

// safeReturnPath keeps only a path on this site that is not the login page,
// with the same rules and cases as the UI's safeReturnPath (M3b2 AC2): the
// value is resolved as a browser would and rebuilt from the parsed parts.
func safeReturnPath(next string) string {
	if !strings.HasPrefix(next, "/") || strings.ContainsFunc(next, func(c rune) bool {
		return c < 0x20 || c == 0x7f || c == '\\'
	}) {
		return "/"
	}
	base, _ := url.Parse(returnBase + "/")
	ref, err := url.Parse(next)
	if err != nil {
		return "/"
	}
	u := base.ResolveReference(ref)
	if u.Scheme != base.Scheme || u.Host != base.Host || u.User != nil {
		return "/"
	}
	p := u.EscapedPath()
	if p == "/login" || strings.HasPrefix(p, "/login/") {
		return "/"
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	if u.Fragment != "" {
		p += "#" + u.EscapedFragment()
	}
	if strings.HasPrefix(p, "//") {
		return "/"
	}
	return p
}
