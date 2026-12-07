package main

import (
	"context"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testSecret = "s3cr3t-value"

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func parseOIDC(t *testing.T, args []string, env map[string]string) (string, error) {
	t.Helper()
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	f := addOIDCFlags(fs, envOf(env))
	if err := fs.Parse(args); err != nil {
		t.Fatal(err)
	}
	cfg, err := oidcConfig(f, envOf(env))
	if cfg == nil {
		return "", err
	}
	return strings.Join([]string{cfg.Issuer, cfg.ClientID, cfg.ClientSecret, cfg.RedirectURL, cfg.Name}, " "), err
}

func fullOIDCEnv() map[string]string {
	return map[string]string{
		"NAVIDOCK_OIDC_ISSUER":        "https://auth.example.lan/application/o/navidock/",
		"NAVIDOCK_OIDC_CLIENT_ID":     "navidock",
		"NAVIDOCK_OIDC_CLIENT_SECRET": testSecret,
		"NAVIDOCK_OIDC_REDIRECT_URL":  "https://dash.example.lan/api/auth/oidc/callback",
	}
}

func TestOIDCSettings(t *testing.T) {
	secretFile := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secretFile, []byte("from-file\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	with := func(k, v string) map[string]string {
		env := fullOIDCEnv()
		if v == "" {
			delete(env, k)
		} else {
			env[k] = v
		}
		return env
	}
	for _, tc := range []struct {
		name string
		args []string
		env  map[string]string
		// want is the config as "issuer id secret redirect name", or empty.
		want    string
		wantErr string
	}{
		{name: "none set is off", env: map[string]string{}},
		{name: "only a name is off", env: map[string]string{"NAVIDOCK_OIDC_NAME": "Authentik"}},
		{name: "from env", env: fullOIDCEnv(),
			want: "https://auth.example.lan/application/o/navidock/ navidock " + testSecret + " https://dash.example.lan/api/auth/oidc/callback SSO"},
		{name: "flags and secret file", env: map[string]string{},
			args: []string{"-oidc-issuer", "https://id.example", "-oidc-client-id", "c", "-oidc-client-secret-file", secretFile,
				"-oidc-redirect-url", "https://d.example/api/auth/oidc/callback", "-oidc-name", "Keycloak"},
			want: "https://id.example c from-file https://d.example/api/auth/oidc/callback Keycloak"},
		{name: "secret file wins over the env secret", env: with("NAVIDOCK_OIDC_CLIENT_SECRET_FILE", secretFile),
			want: "https://auth.example.lan/application/o/navidock/ navidock from-file https://dash.example.lan/api/auth/oidc/callback SSO"},
		{name: "loopback http", env: map[string]string{
			"NAVIDOCK_OIDC_ISSUER": "http://127.0.0.1:9000", "NAVIDOCK_OIDC_CLIENT_ID": "c", "NAVIDOCK_OIDC_CLIENT_SECRET": "x",
			"NAVIDOCK_OIDC_REDIRECT_URL": "http://localhost:8080/api/auth/oidc/callback"},
			want: "http://127.0.0.1:9000 c x http://localhost:8080/api/auth/oidc/callback SSO"},
		{name: "missing issuer", env: with("NAVIDOCK_OIDC_ISSUER", ""), wantErr: "NAVIDOCK_OIDC_ISSUER"},
		{name: "missing client id", env: with("NAVIDOCK_OIDC_CLIENT_ID", ""), wantErr: "NAVIDOCK_OIDC_CLIENT_ID"},
		{name: "missing secret", env: with("NAVIDOCK_OIDC_CLIENT_SECRET", ""), wantErr: "NAVIDOCK_OIDC_CLIENT_SECRET"},
		{name: "missing redirect", env: with("NAVIDOCK_OIDC_REDIRECT_URL", ""), wantErr: "NAVIDOCK_OIDC_REDIRECT_URL"},
		{name: "http issuer on the LAN", env: with("NAVIDOCK_OIDC_ISSUER", "http://auth.example.lan"), wantErr: "https"},
		{name: "http redirect on the LAN", env: with("NAVIDOCK_OIDC_REDIRECT_URL", "http://192.168.1.5/api/auth/oidc/callback"), wantErr: "https"},
		{name: "wrong redirect path", env: with("NAVIDOCK_OIDC_REDIRECT_URL", "https://dash.example.lan/callback"), wantErr: "/api/auth/oidc/callback"},
		{name: "relative issuer", env: with("NAVIDOCK_OIDC_ISSUER", "auth.example.lan"), wantErr: "-oidc-issuer"},
		{name: "unreadable secret file", env: with("NAVIDOCK_OIDC_CLIENT_SECRET_FILE", filepath.Join(t.TempDir(), "none")), wantErr: "-oidc-client-secret-file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseOIDC(t, tc.args, tc.env)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want one naming %q", err, tc.wantErr)
				}
				if strings.Contains(err.Error(), testSecret) {
					t.Fatalf("the error shows the secret: %v", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestOIDCSettingsStopStartup(t *testing.T) {
	env := fullOIDCEnv()
	env["NAVIDOCK_OIDC_ISSUER"] = "http://auth.example.lan"
	var out strings.Builder
	if code := run(t.Context(), []string{"-addr", freeAddr(t), "-data", t.TempDir()}, envOf(env), &out); code != 2 {
		t.Fatalf("exit %d, want 2; output %s", code, out.String())
	}
	if !strings.Contains(out.String(), "-oidc-issuer") || strings.Contains(out.String(), testSecret) {
		t.Fatalf("output %q", out.String())
	}
}

func TestOIDCSettingsReachTheServer(t *testing.T) {
	addr := freeAddr(t)
	env := fullOIDCEnv()
	env["NAVIDOCK_OIDC_NAME"] = "Authentik"
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	var out strings.Builder
	go func() { done <- run(ctx, []string{"-addr", addr, "-data", t.TempDir()}, envOf(env), io.Discard) }()
	defer func() { cancel(); <-done }()
	var body []byte
	for range 50 {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/api/auth/session", nil)
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			body, _ = io.ReadAll(res.Body)
			_ = res.Body.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(string(body), `"sso":{"name":"Authentik"}`) {
		t.Fatalf("session = %s (log %s)", body, out.String())
	}
}
