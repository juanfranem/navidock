package server

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
)

func testAuth(t *testing.T) *auth.Service {
	t.Helper()
	s, err := auth.Load(t.TempDir(), auth.Options{Sleep: func(time.Duration) {}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type authReq struct {
	method, path, body string
	cookie             *http.Cookie
	ip                 string
	tls                bool
}

func send(t *testing.T, h http.Handler, r authReq) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if r.body != "" {
		req = httptest.NewRequestWithContext(t.Context(), r.method, r.path, strings.NewReader(r.body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequestWithContext(t.Context(), r.method, r.path, nil)
	}
	req.Host = "localhost"
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	ip := r.ip
	if ip == "" {
		ip = "10.0.0.1"
	}
	req.RemoteAddr = ip + ":40000"
	if r.cookie != nil {
		req.AddCookie(r.cookie)
	}
	if r.tls {
		req.TLS = &tls.ConnectionState{}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(t *testing.T, res *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range res.Result().Cookies() {
		if c.Name == "navidock_session" {
			return c
		}
	}
	t.Fatalf("no session cookie (status %d, body %s)", res.Code, res.Body)
	return nil
}

func wantStatus(t *testing.T, res *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if res.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", res.Code, status, res.Body)
	}
	if code != "" && !strings.Contains(res.Body.String(), `"error":"`+code+`"`) {
		t.Fatalf("body = %s, want error %s", res.Body, code)
	}
}

const enableBody = `{"enabled":true,"guestView":false,"admin":{"username":"Admin","password":"password1"}}`

// enabledServer turns login on through the API and returns the handler and
// the admin's cookie.
func enabledServer(t *testing.T, opts Options, body string) (http.Handler, *http.Cookie) {
	t.Helper()
	opts.Version, opts.Static = "t", builtUI
	if opts.Config == nil {
		opts.Config = testStore(t)
	}
	if opts.Auth == nil {
		opts.Auth = testAuth(t)
	}
	h := New(opts)
	res := send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: body})
	wantStatus(t, res, http.StatusOK, "")
	return h, sessionCookie(t, res)
}

func TestLoginFlow(t *testing.T) {
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Auth: testAuth(t)})
	if res := send(t, h, authReq{method: http.MethodGet, path: "/api/auth/session"}); strings.TrimSpace(res.Body.String()) != `{"enabled":false,"guestView":false,"user":null,"sso":null}` {
		t.Fatalf("session before = %s", res.Body)
	}
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/config"}), http.StatusOK, "")

	// Turning login on needs the first admin.
	res := send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: `{"enabled":true,"guestView":false}`})
	wantStatus(t, res, http.StatusUnprocessableEntity, "invalid_settings")
	res = send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: `{"enabled":true,"guestView":false,"admin":{"username":"a b","password":"password1"}}`})
	wantStatus(t, res, http.StatusUnprocessableEntity, "invalid_settings")
	if !strings.Contains(res.Body.String(), `"path":"admin.username"`) {
		t.Fatalf("details = %s, want admin.username", res.Body)
	}

	res = send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: enableBody})
	wantStatus(t, res, http.StatusOK, "")
	if got := strings.TrimSpace(res.Body.String()); got != `{"enabled":true,"guestView":false,"hasUsers":true}` {
		t.Fatalf("settings = %s", got)
	}
	cookie := sessionCookie(t, res)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.MaxAge != 30*24*3600 || cookie.Secure {
		t.Fatalf("cookie = %+v, want HttpOnly, Lax, Path=/, 30 days, not Secure over http", cookie)
	}

	// Login is now on for everyone else: no restart needed.
	res = send(t, h, authReq{method: http.MethodGet, path: "/api/config"})
	wantStatus(t, res, http.StatusUnauthorized, "unauthenticated")
	if res.Header().Get("WWW-Authenticate") != "Session" {
		t.Fatalf("WWW-Authenticate = %q", res.Header().Get("WWW-Authenticate"))
	}
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/config", cookie: cookie}), http.StatusOK, "")
	res = send(t, h, authReq{method: http.MethodGet, path: "/api/auth/session", cookie: cookie})
	if got := strings.TrimSpace(res.Body.String()); got != `{"enabled":true,"guestView":false,"user":{"name":"admin","source":"session"},"sso":null}` {
		t.Fatalf("session = %s", got)
	}

	// Logout ends the session and clears the cookie.
	res = send(t, h, authReq{method: http.MethodPost, path: "/api/auth/logout", cookie: cookie})
	wantStatus(t, res, http.StatusNoContent, "")
	if c := sessionCookie(t, res); c.MaxAge >= 0 || c.Value != "" {
		t.Fatalf("logout cookie = %+v, want cleared", c)
	}
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/config", cookie: cookie}), http.StatusUnauthorized, "unauthenticated")
	wantStatus(t, send(t, h, authReq{method: http.MethodPost, path: "/api/auth/logout"}), http.StatusNoContent, "")

	// Wrong password and unknown user look the same.
	for _, body := range []string{`{"username":"admin","password":"nope-nope"}`, `{"username":"ghost","password":"password1"}`} {
		res := send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: body, ip: "10.0.0.7"})
		wantStatus(t, res, http.StatusUnauthorized, "invalid_credentials")
	}
	res = send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"ADMIN","password":"password1"}`})
	wantStatus(t, res, http.StatusNoContent, "")
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/config", cookie: sessionCookie(t, res)}), http.StatusOK, "")
}

func TestLoginRequestShape(t *testing.T) {
	h, _ := enabledServer(t, Options{}, enableBody)
	for name, tc := range map[string]struct {
		req    authReq
		status int
		code   string
	}{
		"GET":           {authReq{method: http.MethodGet, path: "/api/auth/login"}, http.StatusMethodNotAllowed, "method_not_allowed"},
		"no JSON":       {authReq{method: http.MethodPost, path: "/api/auth/login"}, http.StatusUnsupportedMediaType, "unsupported_media_type"},
		"unknown field": {authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"a","password":"b","x":1}`}, http.StatusBadRequest, "bad_request"},
		"too large":     {authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"` + strings.Repeat("a", 5000) + `"}`}, http.StatusRequestEntityTooLarge, "too_large"},
	} {
		t.Run(name, func(t *testing.T) { wantStatus(t, send(t, h, tc.req), tc.status, tc.code) })
	}
}

func TestLoginWhileOff(t *testing.T) {
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Auth: testAuth(t)})
	res := send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"a","password":"password1"}`})
	wantStatus(t, res, http.StatusConflict, "login_disabled")
}

func TestLoginThrottledHTTP(t *testing.T) {
	h, _ := enabledServer(t, Options{}, enableBody)
	for range 5 {
		send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"admin","password":"wrong-one"}`, ip: "10.0.0.9"})
	}
	res := send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"admin","password":"password1"}`, ip: "10.0.0.9"})
	wantStatus(t, res, http.StatusTooManyRequests, "too_many_attempts")
	if ra := res.Header().Get("Retry-After"); ra != "900" && ra != "899" {
		t.Fatalf("Retry-After = %q, want ~900", ra)
	}
}

func TestSecureCookieFlag(t *testing.T) {
	for _, tc := range []struct {
		name   string
		opt    bool
		tls    bool
		secure bool
	}{
		{"plain http", false, false, false},
		{"https", false, true, true},
		{"forced", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := enabledServer(t, Options{SecureCookies: tc.opt}, enableBody)
			res := send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"admin","password":"password1"}`, tls: tc.tls})
			if c := sessionCookie(t, res); c.Secure != tc.secure {
				t.Fatalf("Secure = %v, want %v", c.Secure, tc.secure)
			}
		})
	}
}

func TestGuestView(t *testing.T) {
	store := testStore(t)
	h, cookie := enabledServer(t, Options{Config: store}, strings.Replace(enableBody, `"guestView":false`, `"guestView":true`, 1))
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/config"}), http.StatusOK, "")
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/custom.css"}), http.StatusOK, "")
	_, etag := store.Get()
	res := put(t, h, putReq{body: validBody, contentType: "application/json", ifMatch: etag, headers: map[string]string{"Sec-Fetch-Site": "same-origin"}})
	wantStatus(t, res, http.StatusUnauthorized, "unauthenticated")
	// Auth settings are write-only even for GET: guests cannot read them.
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/auth/settings"}), http.StatusUnauthorized, "unauthenticated")

	// Turning guest view off takes effect at once.
	res = send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: `{"enabled":true,"guestView":false}`, cookie: cookie})
	wantStatus(t, res, http.StatusOK, "")
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/config"}), http.StatusUnauthorized, "unauthenticated")
}

func TestTurnLoginOffAndOnAgain(t *testing.T) {
	h, cookie := enabledServer(t, Options{}, enableBody)
	res := send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: `{"enabled":false,"guestView":false}`, cookie: cookie})
	wantStatus(t, res, http.StatusOK, "")
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/config"}), http.StatusOK, "")

	// Users were kept: switching on again needs one of their passwords.
	res = send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: `{"enabled":true,"guestView":false,"admin":{"username":"someone","password":"password2"}}`})
	wantStatus(t, res, http.StatusUnauthorized, "invalid_credentials")
	res = send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: enableBody})
	wantStatus(t, res, http.StatusOK, "")
	sessionCookie(t, res)
}

func TestChangeOwnPassword(t *testing.T) {
	h, cookie := enabledServer(t, Options{}, enableBody)
	path := "/api/auth/users/admin/password"
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: path, body: `{"current":"password1","new":"password2"}`}), http.StatusUnauthorized, "unauthenticated")
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: path, body: `{"current":"wrong-one","new":"password2"}`, cookie: cookie}), http.StatusUnauthorized, "invalid_credentials")
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: "/api/auth/users/bob/password", body: `{"current":"password1","new":"password2"}`, cookie: cookie}), http.StatusNotFound, "unknown_user")
	res := send(t, h, authReq{method: http.MethodPut, path: path, body: `{"current":"password1","new":"short"}`, cookie: cookie})
	wantStatus(t, res, http.StatusUnprocessableEntity, "invalid_password")
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: path, cookie: cookie}), http.StatusMethodNotAllowed, "method_not_allowed")
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: path, body: `{"current":"password1","new":"password2"}`, cookie: cookie}), http.StatusNoContent, "")
	res = send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"admin","password":"password2"}`})
	wantStatus(t, res, http.StatusNoContent, "")
}

func TestAuthSettingsGet(t *testing.T) {
	h, cookie := enabledServer(t, Options{}, enableBody)
	res := send(t, h, authReq{method: http.MethodGet, path: "/api/auth/settings", cookie: cookie})
	wantStatus(t, res, http.StatusOK, "")
	var got map[string]any
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil || got["enabled"] != true || got["hasUsers"] != true {
		t.Fatalf("settings = %v (%v)", got, err)
	}
	if res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", res.Header().Get("Cache-Control"))
	}
}

func TestChangePasswordNameIsCaseInsensitive(t *testing.T) {
	h, cookie := enabledServer(t, Options{}, enableBody)
	res := send(t, h, authReq{method: http.MethodPut, path: "/api/auth/users/ADMIN/password", body: `{"current":"password1","new":"password2"}`, cookie: cookie})
	wantStatus(t, res, http.StatusNoContent, "")
}

func TestOldCookieAfterLoginOffAndOn(t *testing.T) {
	h, cookie := enabledServer(t, Options{}, enableBody)
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: `{"enabled":false,"guestView":false}`, cookie: cookie}), http.StatusOK, "")
	res := send(t, h, authReq{method: http.MethodGet, path: "/api/auth/session", cookie: cookie})
	if strings.Contains(res.Body.String(), "admin") {
		t.Fatalf("session while off shows a user: %s", res.Body)
	}
	// Keeping login on while it is off is a conflict, not a 500.
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: `{"enabled":false,"guestView":true}`}), http.StatusOK, "")
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: "/api/auth/settings", body: enableBody, ip: "10.0.0.5"}), http.StatusOK, "")
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/config", cookie: cookie}), http.StatusUnauthorized, "unauthenticated")
}
