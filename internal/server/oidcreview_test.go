package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/auth/oidctest"
)

// withBob adds user bob/password2 and returns his session cookie.
func (e *ssoEnv) withBob(t *testing.T) *http.Cookie {
	t.Helper()
	wantStatus(t, e.do(t, http.MethodPost, "/api/auth/users", `{"username":"bob","password":"password2"}`, e.admin), http.StatusCreated, "")
	return sessionCookie(t, send(t, e.h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"bob","password":"password2"}`}))
}

func TestUsersListShowsLinks(t *testing.T) {
	e := ssoServer(t)
	bob := e.withBob(t)
	wantRedirect(t, e.linkAdmin(t), "/?sso=linked")
	res := e.do(t, http.MethodGet, "/api/auth/users", "", bob)
	if got := strings.TrimSpace(res.Body.String()); got != `{"users":[{"name":"admin","linked":true},{"name":"bob","linked":false}]}` {
		t.Fatalf("users = %s", got)
	}
}

func TestAnotherUserRemovesALink(t *testing.T) {
	e := ssoServer(t)
	bob := e.withBob(t)
	wantRedirect(t, e.linkAdmin(t), "/?sso=linked")

	// Not signed in: 401; unknown user: 404; no link: 204.
	wantStatus(t, e.do(t, http.MethodDelete, "/api/auth/users/admin/oidc", ""), http.StatusUnauthorized, "")
	wantStatus(t, e.do(t, http.MethodDelete, "/api/auth/users/nobody/oidc", "", bob), http.StatusNotFound, "unknown_user")
	wantStatus(t, e.do(t, http.MethodDelete, "/api/auth/users/bob/oidc", "", bob), http.StatusNoContent, "")
	if _, ok := e.svc.SessionUser(bob.Value); !ok {
		t.Fatal("unlinking bob, who had no link, ended his session")
	}

	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	wantStatus(t, e.do(t, http.MethodDelete, "/api/auth/users/Admin/oidc", "", bob), http.StatusNoContent, "")
	if e.svc.HasLink("admin") {
		t.Fatal("admin still linked")
	}
	if _, ok := e.svc.SessionUser(e.admin.Value); ok {
		t.Fatal("admin's session survived the unlink")
	}
	if _, ok := e.svc.SessionUser(bob.Value); !ok {
		t.Fatal("the caller was signed out")
	}
	if !strings.Contains(logs.String(), "single sign-on unlinked") || !strings.Contains(logs.String(), "by=bob") {
		t.Fatalf("not audited: %s", logs.String())
	}
	// A proxy user may too.
	wantStatus(t, viaProxy(t, e.h, http.MethodDelete, "/api/auth/users/admin/oidc", "10.0.0.2", map[string]string{"Remote-User": "ana"}),
		http.StatusNoContent, "")
}

func TestUnlinkingYourselfKeepsYourSession(t *testing.T) {
	e := ssoServer(t)
	wantRedirect(t, e.linkAdmin(t), "/?sso=linked")
	other := sessionCookie(t, send(t, e.h, authReq{method: http.MethodPost, path: "/api/auth/login",
		body: `{"username":"admin","password":"password1"}`}))
	wantStatus(t, e.do(t, http.MethodDelete, "/api/auth/oidc/link", "", e.admin), http.StatusNoContent, "")
	if _, ok := e.svc.SessionUser(e.admin.Value); !ok {
		t.Fatal("your own session ended")
	}
	if _, ok := e.svc.SessionUser(other.Value); ok {
		t.Fatal("your other session survived")
	}
	// The same through the users route.
	wantRedirect(t, e.linkAdmin(t), "/?sso=linked")
	wantStatus(t, e.do(t, http.MethodDelete, "/api/auth/users/admin/oidc", "", e.admin), http.StatusNoContent, "")
	if _, ok := e.svc.SessionUser(e.admin.Value); !ok {
		t.Fatal("your own session ended")
	}
}

func TestPasswordResetRemovesTheLink(t *testing.T) {
	e := ssoServer(t)
	bob := e.withBob(t)
	wantRedirect(t, e.linkAdmin(t), "/?sso=linked")
	wantStatus(t, e.do(t, http.MethodPut, "/api/auth/users/admin/password", `{"new":"password9"}`, bob), http.StatusNoContent, "")
	if e.svc.HasLink("admin") {
		t.Fatal("a reset kept the link")
	}
	authURL, flow := e.startLogin(t, "/")
	wantRedirect(t, e.do(t, http.MethodGet, e.authorize(t, authURL), "", flow), "/login?sso_error=not_linked")
}

func TestSSOStartRateLimitedPerAddress(t *testing.T) {
	e := ssoServer(t)
	for range 10 {
		if res := e.do(t, http.MethodGet, "/api/auth/oidc/login", ""); res.Code != http.StatusFound {
			t.Fatalf("start = %d", res.Code)
		}
	}
	res := e.do(t, http.MethodGet, "/api/auth/oidc/login", "")
	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/login?sso_error=too_many_attempts" {
		t.Fatalf("11th start: %d %q", res.Code, res.Header().Get("Location"))
	}
	wantStatus(t, e.do(t, http.MethodPost, "/api/auth/oidc/link", `{"password":"password1"}`, e.admin), http.StatusTooManyRequests, "too_many_attempts")
	e.clock.Advance(6 * time.Second)
	if res := e.do(t, http.MethodGet, "/api/auth/oidc/login", ""); res.Code != http.StatusFound {
		t.Fatalf("after 6 s: %d", res.Code)
	}
}

func TestProviderErrorIsTruncatedInTheLog(t *testing.T) {
	e := ssoServer(t)
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	authURL, flow := e.startLogin(t, "/")
	long := strings.Repeat("x", 500)
	e.do(t, http.MethodGet, "/api/auth/oidc/callback?error="+long+"&state="+stateOf(t, authURL), "", flow)
	if strings.Contains(logs.String(), strings.Repeat("x", 65)) || !strings.Contains(logs.String(), strings.Repeat("x", 64)) {
		t.Fatalf("log = %s", logs.String())
	}
}

func TestFlowCookieSecureFollowsTheRedirectURL(t *testing.T) {
	p := oidctest.New(t)
	o := auth.NewOIDC(auth.OIDCConfig{
		Issuer: p.Issuer, ClientID: oidctest.ClientID, ClientSecret: oidctest.ClientSecret,
		RedirectURL: "http://localhost:8080/api/auth/oidc/callback", Name: "x",
	}, p.Client(), time.Now)
	h, _ := enabledServer(t, Options{OIDC: o}, enableBody)
	res := send(t, h, authReq{method: http.MethodGet, path: "/api/auth/oidc/login"})
	if c := cookieNamed(res, "navidock_oidc"); c == nil || c.Secure {
		t.Fatalf("flow cookie over plain http with an http redirect URL = %+v", c)
	}
}

// #51 = A: linking needs the caller's current password, checked with the
// login throttle, so a borrowed session alone cannot add an identity.
func TestLinkNeedsThePassword(t *testing.T) {
	e := ssoServer(t)
	for _, body := range []string{`{}`, `{"password":""}`, `{"password":"wrong-one"}`} {
		res := e.do(t, http.MethodPost, "/api/auth/oidc/link", body, e.admin)
		wantStatus(t, res, http.StatusUnauthorized, "invalid_credentials")
		if cookieNamed(res, "navidock_oidc") != nil {
			t.Fatalf("%s: a link flow started", body)
		}
	}
	if url, flow := e.startLink(t, e.admin, "password1"); url == "" || flow == nil {
		t.Fatal("the right password did not start linking")
	}
}

// Guessing the password through the link route hits the login throttle.
func TestLinkPasswordIsThrottled(t *testing.T) {
	e := ssoServer(t)
	for range 5 {
		e.do(t, http.MethodPost, "/api/auth/oidc/link", `{"password":"wrong-one"}`, e.admin)
	}
	res := e.do(t, http.MethodPost, "/api/auth/oidc/link", `{"password":"password1"}`, e.admin)
	wantStatus(t, res, http.StatusTooManyRequests, "too_many_attempts")
	if res.Header().Get("Retry-After") == "" || cookieNamed(res, "navidock_oidc") != nil {
		t.Fatalf("blocked link: Retry-After %q, flow cookie %v", res.Header().Get("Retry-After"), cookieNamed(res, "navidock_oidc"))
	}
}
