package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/auth/oidctest"
)

const ssoRedirect = "https://navidock.test/api/auth/oidc/callback"

// ssoClock is the OIDC flows' clock in these tests.
type ssoClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *ssoClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *ssoClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type ssoEnv struct {
	h     http.Handler
	p     *oidctest.Provider
	admin *http.Cookie
	clock *ssoClock
	svc   *auth.Service
}

// ssoServer has login on (admin/password1), Remote-User trusted from
// 10.0.0.2 and OIDC configured against a mock provider.
func ssoServer(t *testing.T) *ssoEnv {
	t.Helper()
	p := oidctest.New(t)
	clock := &ssoClock{t: time.Now()}
	o := auth.NewOIDC(auth.OIDCConfig{
		Issuer: p.Issuer, ClientID: oidctest.ClientID, ClientSecret: oidctest.ClientSecret,
		RedirectURL: ssoRedirect, Name: "Authentik",
	}, p.Client(), clock.Now)
	svc := testAuth(t)
	trusted, err := ParseTrustedProxies("10.0.0.2")
	if err != nil {
		t.Fatal(err)
	}
	h, admin := enabledServer(t, Options{Auth: svc, OIDC: o, AuthHeader: "Remote-User", TrustedProxies: trusted}, enableBody)
	return &ssoEnv{h: h, p: p, admin: admin, clock: clock, svc: svc}
}

// do sends a same-origin request with any number of cookies.
func (e *ssoEnv) do(t *testing.T, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequestWithContext(t.Context(), method, path, nil)
	}
	req.Host = "localhost"
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.RemoteAddr = "10.0.0.1:40000"
	for _, c := range cookies {
		if c != nil {
			req.AddCookie(c)
		}
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func cookieNamed(res *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range res.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// authorize plays the browser at the provider: it opens the authorization
// URL and returns the callback path the provider sends it back to.
func (e *ssoEnv) authorize(t *testing.T, authURL string) string {
	t.Helper()
	client := *e.p.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, authURL, nil)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("authorize = %d", res.StatusCode)
	}
	back, err := url.Parse(res.Header.Get("Location"))
	if err != nil || back.Scheme+"://"+back.Host+back.Path != ssoRedirect {
		t.Fatalf("provider sent the browser to %q", res.Header.Get("Location"))
	}
	return back.Path + "?" + back.RawQuery
}

// startLogin opens the SSO login link and returns the provider URL and the
// flow cookie.
func (e *ssoEnv) startLogin(t *testing.T, next string) (string, *http.Cookie) {
	t.Helper()
	res := e.do(t, http.MethodGet, "/api/auth/oidc/login?next="+url.QueryEscape(next), "")
	if res.Code != http.StatusFound {
		t.Fatalf("login start = %d %s", res.Code, res.Body)
	}
	flow := cookieNamed(res, "navidock_oidc")
	if flow == nil {
		t.Fatal("no flow cookie")
	}
	return res.Header().Get("Location"), flow
}

// startLink starts linking for the session cookie and returns the provider
// URL and the flow cookie.
func (e *ssoEnv) startLink(t *testing.T, session *http.Cookie, password string) (string, *http.Cookie) {
	t.Helper()
	res := e.do(t, http.MethodPost, "/api/auth/oidc/link", `{"password":"`+password+`"}`, session)
	wantStatus(t, res, http.StatusOK, "")
	var body struct{ URL string }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.URL, cookieNamed(res, "navidock_oidc")
}

// linkAdmin links the admin's account through the API and the provider.
func (e *ssoEnv) linkAdmin(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	authURL, flow := e.startLink(t, e.admin, "password1")
	return e.do(t, http.MethodGet, e.authorize(t, authURL), "", flow)
}

func wantRedirect(t *testing.T, res *httptest.ResponseRecorder, to string) {
	t.Helper()
	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != to {
		t.Fatalf("got %d to %q, want 303 to %q (body %s)", res.Code, res.Header().Get("Location"), to, res.Body)
	}
	if c := cookieNamed(res, "navidock_oidc"); c == nil || c.MaxAge >= 0 {
		t.Fatalf("flow cookie not cleared: %v", c)
	}
}

func stateOf(t *testing.T, authURL string) string {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state")
}

func TestSSOLoginStart(t *testing.T) {
	e := ssoServer(t)
	res := e.do(t, http.MethodGet, "/api/auth/oidc/login?next=/b/home", "")
	if res.Code != http.StatusFound {
		t.Fatalf("status %d", res.Code)
	}
	u, err := url.Parse(res.Header().Get("Location"))
	if err != nil || u.Scheme+"://"+u.Host+u.Path != e.p.Issuer+"/authorize" {
		t.Fatalf("Location %q", res.Header().Get("Location"))
	}
	q := u.Query()
	for k, want := range map[string]string{
		"response_type": "code", "client_id": oidctest.ClientID, "redirect_uri": ssoRedirect,
		"scope": "openid", "code_challenge_method": "S256",
	} {
		if q.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, q.Get(k), want)
		}
	}
	if q.Get("nonce") == "" || q.Get("code_challenge") == "" {
		t.Error("no nonce or code_challenge")
	}
	c := cookieNamed(res, "navidock_oidc")
	if c == nil || c.Value != q.Get("state") || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode ||
		c.Path != "/api/auth/oidc/" || c.MaxAge != 600 || !c.Secure {
		t.Fatalf("flow cookie = %+v", c)
	}
}

func TestSafeReturnPath(t *testing.T) {
	// The same cases as safeReturnPath in web/src/lib/api/auth.spec.ts. Go's
	// URL resolver drops the empty segment that `..` leaves behind, so the
	// last two give a same-site path where the browser's gives `//host`
	// (refused there): both stay on this site.
	for in, want := range map[string]string{
		"/": "/", "/b/home": "/b/home", "/b/home?x=1#y": "/b/home?x=1#y",
		"//evil.example": "/", `/\evil.example`: "/", "https://evil.example": "/",
		"javascript:alert(1)": "/", "b/home": "/", "": "/", "/login": "/", "/login?next=/x": "/",
		"/\t/evil.example": "/", "/\n/evil.example": "/", "/\r\\evil.example": "/",
		"/%2F/evil.example": "/%2F/evil.example", "/./b/home": "/b/home", "/.//evil.example": "/",
		"/x/..//evil.example": "/evil.example", "/b/..//evil.example?x#y": "/evil.example?x#y",
	} {
		if got := safeReturnPath(in); got != want {
			t.Errorf("safeReturnPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSSOSignsInALinkedUser(t *testing.T) {
	e := ssoServer(t)
	if res := e.do(t, http.MethodGet, "/api/auth/session", "", e.admin); !strings.Contains(res.Body.String(), `"source":"session","linked":false`) {
		t.Fatalf("session before linking = %s", res.Body)
	}
	wantRedirect(t, e.linkAdmin(t), "/?sso=linked")
	if res := e.do(t, http.MethodGet, "/api/auth/session", "", e.admin); !strings.Contains(res.Body.String(), `"linked":true`) {
		t.Fatalf("session after linking = %s", res.Body)
	}

	authURL, flow := e.startLogin(t, "/b/home")
	res := e.do(t, http.MethodGet, e.authorize(t, authURL), "", flow)
	wantRedirect(t, res, "/b/home")
	sess := sessionCookie(t, res)
	if sess.MaxAge != int(sessionMaxAge/time.Second) || !sess.HttpOnly || sess.Path != "/" {
		t.Fatalf("session cookie = %+v, want the password login's", sess)
	}
	if res := e.do(t, http.MethodGet, "/api/auth/session", "", sess); !strings.Contains(res.Body.String(), `"user":{"name":"admin","source":"session","linked":true}`) {
		t.Fatalf("session = %s", res.Body)
	}
	// Password login keeps working.
	wantStatus(t, send(t, e.h, authReq{method: http.MethodPost, path: "/api/auth/login",
		body: `{"username":"admin","password":"password1"}`}), http.StatusNoContent, "")
}

func TestSSOUnsafeNextBecomesRoot(t *testing.T) {
	e := ssoServer(t)
	wantRedirect(t, e.linkAdmin(t), "/?sso=linked")
	authURL, flow := e.startLogin(t, "//evil.example")
	wantRedirect(t, e.do(t, http.MethodGet, e.authorize(t, authURL), "", flow), "/")
}

func TestSSOUnlinkedIdentity(t *testing.T) {
	e := ssoServer(t)
	authURL, flow := e.startLogin(t, "/")
	res := e.do(t, http.MethodGet, e.authorize(t, authURL), "", flow)
	wantRedirect(t, res, "/login?sso_error=not_linked")
	if cookieNamed(res, "navidock_session") != nil {
		t.Fatal("an unlinked identity got a session")
	}
}

type ssoRun func(t *testing.T, e *ssoEnv) *httptest.ResponseRecorder

// knobRun signs in with the provider answering per k at the token step.
func knobRun(k oidctest.Knobs) ssoRun {
	return func(t *testing.T, e *ssoEnv) *httptest.ResponseRecorder {
		authURL, flow := e.startLogin(t, "/")
		path := e.authorize(t, authURL)
		e.p.Set(k)
		return e.do(t, http.MethodGet, path, "", flow)
	}
}

func claimsRun(c map[string]any) ssoRun { return knobRun(oidctest.Knobs{Claims: c}) }

func TestSSOCallbackRefusals(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  ssoRun
		want string
	}{
		{"missing cookie", func(t *testing.T, e *ssoEnv) *httptest.ResponseRecorder {
			authURL, _ := e.startLogin(t, "/")
			return e.do(t, http.MethodGet, e.authorize(t, authURL), "")
		}, "expired"},
		{"cookie of another flow", func(t *testing.T, e *ssoEnv) *httptest.ResponseRecorder {
			authURL, _ := e.startLogin(t, "/")
			_, other := e.startLogin(t, "/")
			return e.do(t, http.MethodGet, e.authorize(t, authURL), "", other)
		}, "expired"},
		{"unknown state", func(t *testing.T, e *ssoEnv) *httptest.ResponseRecorder {
			c := &http.Cookie{Name: "navidock_oidc", Value: "made-up"}
			return e.do(t, http.MethodGet, "/api/auth/oidc/callback?state=made-up&code=x", "", c)
		}, "expired"},
		{"state used twice", func(t *testing.T, e *ssoEnv) *httptest.ResponseRecorder {
			authURL, flow := e.startLogin(t, "/")
			path := e.authorize(t, authURL)
			e.do(t, http.MethodGet, path, "", flow)
			return e.do(t, http.MethodGet, path, "", flow)
		}, "expired"},
		{"flow older than 10 min", func(t *testing.T, e *ssoEnv) *httptest.ResponseRecorder {
			authURL, flow := e.startLogin(t, "/")
			path := e.authorize(t, authURL)
			e.clock.Advance(10*time.Minute + time.Second)
			return e.do(t, http.MethodGet, path, "", flow)
		}, "expired"},
		{"provider denied", func(t *testing.T, e *ssoEnv) *httptest.ResponseRecorder {
			authURL, flow := e.startLogin(t, "/")
			return e.do(t, http.MethodGet, "/api/auth/oidc/callback?error=access_denied&state="+stateOf(t, authURL), "", flow)
		}, "denied"},
		{"token endpoint error", knobRun(oidctest.Knobs{TokenError: true}), "failed"},
		{"no id_token", knobRun(oidctest.Knobs{NoIDToken: true}), "failed"},
		{"bad signature", knobRun(oidctest.Knobs{WrongKey: true}), "failed"},
		{"alg none", knobRun(oidctest.Knobs{Alg: "none"}), "failed"},
		{"alg HS256", knobRun(oidctest.Knobs{Alg: "HS256"}), "failed"},
		{"wrong iss", claimsRun(map[string]any{"iss": "https://evil.example"}), "failed"},
		{"aud without the client", claimsRun(map[string]any{"aud": "other"}), "failed"},
		{"several audiences, wrong azp", claimsRun(map[string]any{"aud": []string{"other", oidctest.ClientID}, "azp": "other"}), "failed"},
		{"expired token", claimsRun(map[string]any{"exp": time.Now().Add(-time.Hour).Unix()}), "failed"},
		{"wrong nonce", claimsRun(map[string]any{"nonce": "other"}), "failed"},
		{"no nonce", claimsRun(map[string]any{"nonce": nil}), "failed"},
		{"login off", func(t *testing.T, e *ssoEnv) *httptest.ResponseRecorder {
			authURL, flow := e.startLogin(t, "/")
			path := e.authorize(t, authURL)
			if err := e.svc.SetSettings(false, false); err != nil {
				t.Fatal(err)
			}
			return e.do(t, http.MethodGet, path, "", flow)
		}, "login_disabled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := ssoServer(t)
			wantRedirect(t, e.linkAdmin(t), "/?sso=linked")
			res := tc.run(t, e)
			want := "/login?sso_error=" + tc.want
			if tc.want == "login_disabled" { // the sign-in page would only redirect
				want = "/?sso_error=login_disabled"
			}
			wantRedirect(t, res, want)
			if cookieNamed(res, "navidock_session") != nil {
				t.Fatal("a refused callback set a session")
			}
		})
	}
}

func TestSSOStartRefusals(t *testing.T) {
	e := ssoServer(t)
	e.p.Set(oidctest.Knobs{DiscoveryDown: true})
	res := e.do(t, http.MethodGet, "/api/auth/oidc/login", "")
	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/login?sso_error=unavailable" {
		t.Fatalf("provider down: %d %q", res.Code, res.Header().Get("Location"))
	}
	wantStatus(t, e.do(t, http.MethodPost, "/api/auth/oidc/link", `{"password":"password1"}`, e.admin), http.StatusServiceUnavailable, "sso_unavailable")

	off := ssoServer(t)
	if err := off.svc.SetSettings(false, false); err != nil {
		t.Fatal(err)
	}
	res = off.do(t, http.MethodGet, "/api/auth/oidc/login", "")
	if res.Header().Get("Location") != "/?sso_error=login_disabled" {
		t.Fatalf("login off: %q", res.Header().Get("Location"))
	}
}

func TestSSOLinkRules(t *testing.T) {
	e := ssoServer(t)
	// No session, or only a proxy user: 401.
	wantStatus(t, e.do(t, http.MethodPost, "/api/auth/oidc/link", `{}`), http.StatusUnauthorized, "")
	wantStatus(t, viaProxy(t, e.h, http.MethodDelete, "/api/auth/oidc/link", "10.0.0.2", map[string]string{"Remote-User": "admin"}),
		http.StatusUnauthorized, "")

	// The identity is already linked to another user.
	wantStatus(t, e.do(t, http.MethodPost, "/api/auth/users", `{"username":"bob","password":"password2"}`, e.admin), http.StatusCreated, "")
	wantRedirect(t, e.linkAdmin(t), "/?sso=linked")
	bob := sessionCookie(t, send(t, e.h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"bob","password":"password2"}`}))
	authURL, flow := e.startLink(t, bob, "password2")
	wantRedirect(t, e.do(t, http.MethodGet, e.authorize(t, authURL), "", flow), "/?sso_error=already_linked")
	if e.svc.Linked("bob", e.p.Issuer) {
		t.Fatal("bob was linked to admin's identity")
	}

	// Unlink; then the session that starts a link ends before the callback.
	wantStatus(t, e.do(t, http.MethodDelete, "/api/auth/oidc/link", "", e.admin), http.StatusNoContent, "")
	if e.svc.Linked("admin", e.p.Issuer) {
		t.Fatal("admin still linked after DELETE")
	}
	authURL, flow = e.startLink(t, bob, "password2")
	e.do(t, http.MethodPost, "/api/auth/logout", "", bob)
	wantRedirect(t, e.do(t, http.MethodGet, e.authorize(t, authURL), "", flow), "/?sso_error=expired")
	if e.svc.Linked("bob", e.p.Issuer) {
		t.Fatal("a link was stored for an ended session")
	}

	// A refused link flow goes back to the dashboard.
	authURL, flow = e.startLink(t, e.admin, "password1")
	wantRedirect(t, e.do(t, http.MethodGet, "/api/auth/oidc/callback?error=access_denied&state="+stateOf(t, authURL), "", flow),
		"/?sso_error=denied")
}

func TestSSOLinkIsCrossOriginProtected(t *testing.T) {
	e := ssoServer(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/oidc/link", strings.NewReader(`{"password":"password1"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Host = "localhost"
	req.AddCookie(e.admin)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	wantStatus(t, rec, http.StatusForbidden, "cross_origin")
}
