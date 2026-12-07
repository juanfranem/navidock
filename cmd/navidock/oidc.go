package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/outbound"
)

// OIDC settings come from env/flags only (ADR 0020 Q1 = A): who signs
// people in is a host-level decision, like the proxy header (M3d).

const oidcCallbackPath = "/api/auth/oidc/callback"

type oidcFlags struct {
	issuer, clientID, secretFile, redirectURL, name *string
}

func addOIDCFlags(fs *flag.FlagSet, getenv func(string) string) oidcFlags {
	name := getenv("NAVIDOCK_OIDC_NAME")
	if name == "" {
		name = "SSO"
	}
	return oidcFlags{
		issuer: fs.String("oidc-issuer", getenv("NAVIDOCK_OIDC_ISSUER"),
			"OpenID Connect issuer URL for single sign-on, https (env NAVIDOCK_OIDC_ISSUER)"),
		clientID: fs.String("oidc-client-id", getenv("NAVIDOCK_OIDC_CLIENT_ID"),
			"OpenID Connect client id (env NAVIDOCK_OIDC_CLIENT_ID)"),
		secretFile: fs.String("oidc-client-secret-file", getenv("NAVIDOCK_OIDC_CLIENT_SECRET_FILE"),
			"file holding the OpenID Connect client secret (env NAVIDOCK_OIDC_CLIENT_SECRET_FILE, or the secret itself in NAVIDOCK_OIDC_CLIENT_SECRET)"),
		redirectURL: fs.String("oidc-redirect-url", getenv("NAVIDOCK_OIDC_REDIRECT_URL"),
			"redirect URL registered at the provider, https://<host>"+oidcCallbackPath+" (env NAVIDOCK_OIDC_REDIRECT_URL)"),
		name: fs.String("oidc-name", name, "provider name on the sign-in button (env NAVIDOCK_OIDC_NAME)"),
	}
}

// oidcConfig checks the settings: none set means single sign-on is off;
// otherwise issuer, client id, secret and redirect URL are all required.
// The secret is never part of an error.
func oidcConfig(f oidcFlags, getenv func(string) string) (*auth.OIDCConfig, error) {
	secret := getenv("NAVIDOCK_OIDC_CLIENT_SECRET")
	if *f.secretFile != "" {
		data, err := os.ReadFile(*f.secretFile)
		if err != nil {
			var pe *os.PathError
			if errors.As(err, &pe) {
				err = pe.Err // the path is named below; nothing of the content
			}
			return nil, fmt.Errorf("-oidc-client-secret-file %s: %w", *f.secretFile, err)
		}
		secret = strings.TrimRight(string(data), "\r\n")
		if secret == "" {
			return nil, fmt.Errorf("-oidc-client-secret-file %s is empty", *f.secretFile)
		}
	}
	required := []struct{ value, flag, env string }{
		{*f.issuer, "-oidc-issuer", "NAVIDOCK_OIDC_ISSUER"},
		{*f.clientID, "-oidc-client-id", "NAVIDOCK_OIDC_CLIENT_ID"},
		{secret, "-oidc-client-secret-file", "NAVIDOCK_OIDC_CLIENT_SECRET_FILE or NAVIDOCK_OIDC_CLIENT_SECRET"},
		{*f.redirectURL, "-oidc-redirect-url", "NAVIDOCK_OIDC_REDIRECT_URL"},
	}
	var missing []string
	for _, r := range required {
		if r.value == "" {
			missing = append(missing, r.flag+" (env "+r.env+")")
		}
	}
	if len(missing) == len(required) {
		return nil, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("single sign-on needs all of its settings; missing %s", strings.Join(missing, ", "))
	}
	if err := checkOIDCURL("-oidc-issuer", *f.issuer); err != nil {
		return nil, err
	}
	if err := checkOIDCURL("-oidc-redirect-url", *f.redirectURL); err != nil {
		return nil, err
	}
	if u, _ := url.Parse(*f.redirectURL); u.Path != oidcCallbackPath || u.RawQuery != "" {
		return nil, fmt.Errorf("-oidc-redirect-url must be https://<your NaviDock host>%s", oidcCallbackPath)
	}
	return &auth.OIDCConfig{
		Issuer: *f.issuer, ClientID: *f.clientID, ClientSecret: secret,
		RedirectURL: *f.redirectURL, Name: *f.name,
	}, nil
}

// checkOIDCURL accepts an absolute https URL, or http on a loopback host.
func checkOIDCURL(name, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("%s %q is not an absolute URL", name, raw)
	}
	switch {
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && loopback(u.Hostname()):
		return nil
	}
	return fmt.Errorf("%s %q must use https (http only on localhost)", name, raw)
}

func loopback(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// newOIDC is the production provider client: the outbound rules of the
// integrations (no proxy env, link-local and metadata addresses refused,
// TLS ≥ 1.2), no redirects, 10 s per call.
func newOIDC(cfg *auth.OIDCConfig) *auth.OIDC {
	if cfg == nil {
		return nil
	}
	return auth.NewOIDC(*cfg, outbound.NewClient(outbound.Options{Timeout: 10 * time.Second}), time.Now)
}
