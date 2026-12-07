package server

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/auth"
)

func TestUsersListAndAdd(t *testing.T) {
	h, cookie := enabledServer(t, Options{}, enableBody)
	list := func() string {
		t.Helper()
		res := send(t, h, authReq{method: http.MethodGet, path: "/api/auth/users", cookie: cookie})
		wantStatus(t, res, http.StatusOK, "")
		if res.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control = %q", res.Header().Get("Cache-Control"))
		}
		return strings.TrimSpace(res.Body.String())
	}
	if got := list(); got != `{"users":[{"name":"admin","linked":false}]}` {
		t.Fatalf("list = %s", got)
	}
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/auth/users"}), http.StatusUnauthorized, "unauthenticated")

	res := send(t, h, authReq{method: http.MethodPost, path: "/api/auth/users", body: `{"username":"Bob","password":"password2"}`, cookie: cookie})
	wantStatus(t, res, http.StatusCreated, "")
	if got := strings.TrimSpace(res.Body.String()); got != `{"name":"bob","linked":false}` {
		t.Fatalf("created = %s", got)
	}
	if got := list(); got != `{"users":[{"name":"admin","linked":false},{"name":"bob","linked":false}]}` {
		t.Fatalf("list = %s", got)
	}
	for body, code := range map[string]string{
		`{"username":"bob","password":"password2"}`: "username_taken",
		`{"username":"b b","password":"password2"}`: "invalid_username",
		`{"username":"carol","password":"short"}`:   "password_too_short",
	} {
		res := send(t, h, authReq{method: http.MethodPost, path: "/api/auth/users", body: body, cookie: cookie})
		wantStatus(t, res, http.StatusUnprocessableEntity, "invalid_user")
		if !strings.Contains(res.Body.String(), `"code":"`+code+`"`) {
			t.Fatalf("%s: body = %s, want %s", body, res.Body, code)
		}
	}
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: "/api/auth/users", cookie: cookie}), http.StatusMethodNotAllowed, "method_not_allowed")
	res = send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"bob","password":"password2"}`})
	wantStatus(t, res, http.StatusNoContent, "")
}

func TestUsersNeedLoginOnHTTP(t *testing.T) {
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Auth: testAuth(t)})
	for _, r := range []authReq{
		{method: http.MethodGet, path: "/api/auth/users"},
		{method: http.MethodPost, path: "/api/auth/users", body: `{"username":"bob","password":"password2"}`},
		{method: http.MethodDelete, path: "/api/auth/users/bob"},
		{method: http.MethodPut, path: "/api/auth/users/bob/password", body: `{"new":"password2"}`},
	} {
		wantStatus(t, send(t, h, r), http.StatusConflict, "login_disabled")
	}
}

func TestDeleteUserHTTP(t *testing.T) {
	h, admin := enabledServer(t, Options{}, enableBody)
	wantStatus(t, send(t, h, authReq{method: http.MethodPost, path: "/api/auth/users", body: `{"username":"bob","password":"password2"}`, cookie: admin}), http.StatusCreated, "")
	res := send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"bob","password":"password2"}`})
	bob := sessionCookie(t, res)

	wantStatus(t, send(t, h, authReq{method: http.MethodDelete, path: "/api/auth/users/ghost", cookie: admin}), http.StatusNotFound, "unknown_user")
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/auth/users/bob", cookie: admin}), http.StatusMethodNotAllowed, "method_not_allowed")

	// Bob removes himself: his cookie is cleared and no longer works.
	res = send(t, h, authReq{method: http.MethodDelete, path: "/api/auth/users/BOB", cookie: bob})
	wantStatus(t, res, http.StatusNoContent, "")
	if c := sessionCookie(t, res); c.MaxAge >= 0 {
		t.Fatalf("cookie not cleared: %+v", c)
	}
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/auth/users", cookie: bob}), http.StatusUnauthorized, "unauthenticated")

	wantStatus(t, send(t, h, authReq{method: http.MethodDelete, path: "/api/auth/users/admin", cookie: admin}), http.StatusConflict, "last_user")
}

func TestResetAnotherUsersPassword(t *testing.T) {
	h, admin := enabledServer(t, Options{}, enableBody)
	wantStatus(t, send(t, h, authReq{method: http.MethodPost, path: "/api/auth/users", body: `{"username":"bob","password":"password2"}`, cookie: admin}), http.StatusCreated, "")
	bob := sessionCookie(t, send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"bob","password":"password2"}`}))

	path := "/api/auth/users/bob/password"
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: path, body: `{"new":"short"}`, cookie: admin}), http.StatusUnprocessableEntity, "invalid_password")
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: "/api/auth/users/ghost/password", body: `{"new":"password3"}`, cookie: admin}), http.StatusNotFound, "unknown_user")
	wantStatus(t, send(t, h, authReq{method: http.MethodPut, path: path, body: `{"new":"password3"}`, cookie: admin}), http.StatusNoContent, "")

	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/auth/users", cookie: bob}), http.StatusUnauthorized, "unauthenticated")
	wantStatus(t, send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"bob","password":"password2"}`}), http.StatusUnauthorized, "invalid_credentials")
	wantStatus(t, send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"bob","password":"password3"}`}), http.StatusNoContent, "")
	// The admin's own session is untouched.
	wantStatus(t, send(t, h, authReq{method: http.MethodGet, path: "/api/auth/users", cookie: admin}), http.StatusOK, "")
}

// turnOnWhileRead is a request body that turns login on while the handler
// reads it: a request let through while login was off must not finish as if
// it still were (security review of M3c).
type turnOnWhileRead struct {
	t    *testing.T
	svc  *auth.Service
	body *strings.Reader
	done bool
}

func (b *turnOnWhileRead) Read(p []byte) (int, error) {
	if !b.done {
		b.done = true
		if _, err := b.svc.Enable("10.0.0.9", "admin", "password1", false); err != nil {
			b.t.Fatal(err)
		}
	}
	return b.body.Read(p)
}

func TestHeldBodyCannotOutliveLoginOff(t *testing.T) {
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/auth/users", `{"username":"eve","password":"password9"}`},
		{http.MethodPut, "/api/auth/users/admin/password", `{"new":"password9"}`},
		{http.MethodPut, "/api/auth/settings", `{"enabled":false,"guestView":false}`},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			svc := testAuth(t)
			h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Auth: svc})
			body := &turnOnWhileRead{t: t, svc: svc, body: strings.NewReader(tc.body)}
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, body)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.Host = "localhost"
			req.RemoteAddr = "10.0.0.66:40000"
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			wantStatus(t, res, http.StatusUnauthorized, "unauthenticated")
			if !svc.Settings().Enabled {
				t.Fatal("login was turned off")
			}
			if got, _ := svc.Users(); !slices.Equal(got, []string{"admin"}) {
				t.Fatalf("users = %v", got)
			}
			if _, err := svc.Login("10.0.0.9", "admin", "password1"); err != nil {
				t.Fatalf("admin password changed: %v", err)
			}
		})
	}
}
