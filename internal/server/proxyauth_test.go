package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// proxyServer has login on (admin/password1), Remote-User trusted from
// 10.0.0.2, and returns the handler.
func proxyServer(t *testing.T) http.Handler {
	t.Helper()
	trusted, err := ParseTrustedProxies("10.0.0.2")
	if err != nil {
		t.Fatal(err)
	}
	h, _ := enabledServer(t, Options{AuthHeader: "Remote-User", TrustedProxies: trusted}, enableBody)
	return h
}

func viaProxy(t *testing.T, h http.Handler, method, path, peer string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
	req.Host = "localhost"
	req.RemoteAddr = peer + ":40000"
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestProxyHeaderSignsIn(t *testing.T) {
	h := proxyServer(t)
	user := map[string]string{"Remote-User": "ana@example.com"}
	wantStatus(t, viaProxy(t, h, http.MethodGet, "/api/config", "10.0.0.2", user), http.StatusOK, "")
	res := viaProxy(t, h, http.MethodGet, "/api/auth/session", "10.0.0.2", user)
	if got := strings.TrimSpace(res.Body.String()); got != `{"enabled":true,"guestView":false,"user":{"name":"ana@example.com","source":"proxy"},"sso":null}` {
		t.Fatalf("session = %s", got)
	}
	if len(res.Result().Cookies()) != 0 {
		t.Fatal("a proxy user got a cookie")
	}
	// The header from anyone else is ignored.
	wantStatus(t, viaProxy(t, h, http.MethodGet, "/api/config", "192.168.1.5", user), http.StatusUnauthorized, "unauthenticated")
	// No header through the proxy: a normal visitor.
	wantStatus(t, viaProxy(t, h, http.MethodGet, "/api/config", "10.0.0.2", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestCookieUserSource(t *testing.T) {
	h, cookie := enabledServer(t, Options{}, enableBody)
	res := send(t, h, authReq{method: http.MethodGet, path: "/api/auth/session", cookie: cookie})
	if !strings.Contains(res.Body.String(), `"user":{"name":"admin","source":"session"}`) {
		t.Fatalf("session = %s", res.Body)
	}
}

func TestProxyUserCannotChangePassword(t *testing.T) {
	h := proxyServer(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/auth/users/admin/password",
		strings.NewReader(`{"current":"password1","new":"password2"}`))
	req.Host = "localhost"
	req.RemoteAddr = "10.0.0.2:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Remote-User", "admin")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	wantStatus(t, rec, http.StatusUnauthorized, "unauthenticated")
}

func TestProxyUserLogoutIsHarmless(t *testing.T) {
	h := proxyServer(t)
	user := map[string]string{"Remote-User": "ana", "Content-Type": "application/json"}
	wantStatus(t, viaProxy(t, h, http.MethodPost, "/api/auth/logout", "10.0.0.2", user), http.StatusNoContent, "")
	wantStatus(t, viaProxy(t, h, http.MethodGet, "/api/config", "10.0.0.2", user), http.StatusOK, "")
}

func TestForwardedProtoSetsSecureCookie(t *testing.T) {
	trusted, _ := ParseTrustedProxies("10.0.0.2")
	h, _ := enabledServer(t, Options{TrustedProxies: trusted}, enableBody)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/login",
		strings.NewReader(`{"username":"admin","password":"password1"}`))
	req.Host = "localhost"
	req.RemoteAddr = "10.0.0.2:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if c := sessionCookie(t, rec); !c.Secure {
		t.Fatal("cookie not Secure behind an HTTPS proxy")
	}
}

func TestThrottleUsesForwardedClient(t *testing.T) {
	trusted, _ := ParseTrustedProxies("10.0.0.2")
	h, _ := enabledServer(t, Options{TrustedProxies: trusted}, enableBody)
	login := func(client, password string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/login",
			strings.NewReader(`{"username":"admin","password":"`+password+`"}`))
		req.Host = "localhost"
		req.RemoteAddr = "10.0.0.2:40000"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", client)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	for range 5 {
		login("203.0.113.7", "wrong-password")
	}
	wantStatus(t, login("203.0.113.7", "password1"), http.StatusTooManyRequests, "too_many_attempts")
	// Another client behind the same proxy is not blocked.
	wantStatus(t, login("203.0.113.8", "password1"), http.StatusNoContent, "")
}

func TestProxyUserCanResetAnotherUsersPassword(t *testing.T) {
	h := proxyServer(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/auth/users/admin/password",
		strings.NewReader(`{"new":"password9"}`))
	req.Host = "localhost"
	req.RemoteAddr = "10.0.0.2:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Remote-User", "ana")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	wantStatus(t, rec, http.StatusNoContent, "")
	res := send(t, h, authReq{method: http.MethodPost, path: "/api/auth/login", body: `{"username":"admin","password":"password9"}`})
	wantStatus(t, res, http.StatusNoContent, "")
}
