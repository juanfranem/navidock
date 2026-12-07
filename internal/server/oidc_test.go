package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/auth/oidctest"
)

func TestSSONotConfigured(t *testing.T) {
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Auth: testAuth(t)})
	for _, r := range []authReq{
		{method: http.MethodGet, path: "/api/auth/oidc/login?next=/"},
		{method: http.MethodGet, path: "/api/auth/oidc/callback?state=x&code=y"},
		{method: http.MethodPost, path: "/api/auth/oidc/link", body: `{}`},
		{method: http.MethodDelete, path: "/api/auth/oidc/link"},
	} {
		wantStatus(t, send(t, h, r), http.StatusNotFound, "sso_not_configured")
	}
	res := send(t, h, authReq{method: http.MethodGet, path: "/api/auth/session"})
	if !strings.Contains(res.Body.String(), `"sso":null`) {
		t.Fatalf("session = %s, want sso null", res.Body)
	}
}

func TestSessionNamesTheProvider(t *testing.T) {
	p := oidctest.New(t)
	o := auth.NewOIDC(auth.OIDCConfig{
		Issuer: p.Issuer, ClientID: oidctest.ClientID, ClientSecret: oidctest.ClientSecret,
		RedirectURL: "https://navidock.test/api/auth/oidc/callback", Name: "Authentik",
	}, p.Client(), time.Now)
	h := New(Options{Version: "t", Static: builtUI, Config: testStore(t), Auth: testAuth(t), OIDC: o})
	res := send(t, h, authReq{method: http.MethodGet, path: "/api/auth/session"})
	if !strings.Contains(res.Body.String(), `"sso":{"name":"Authentik"}`) {
		t.Fatalf("session = %s", res.Body)
	}
	if n := p.Hits("/.well-known/openid-configuration"); n != 0 {
		t.Fatalf("the session endpoint ran discovery %d times", n)
	}
}
