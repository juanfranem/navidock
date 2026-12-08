package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/secrets"
	"github.com/juanfranem/navidock/internal/server"
)

func noEnv(string) string { return "" }

func freeAddr(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

func TestRunServesAndShutsDown(t *testing.T) {
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"-addr", addr, "-data", t.TempDir()}, noEnv, io.Discard) }()

	var res *http.Response
	var err error
	for range 50 {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/api/health", nil)
		res, err = http.DefaultClient.Do(req)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("server never answered: %v", err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(string(b), `"version":"dev"`) {
		t.Fatalf("health = %d %s", res.StatusCode, b)
	}

	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit code = %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down")
	}
}

func TestRunAddrFromEnv(t *testing.T) {
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dataDir := t.TempDir()
	env := func(k string) string {
		switch k {
		case "NAVIDOCK_ADDR":
			return addr
		case "NAVIDOCK_DATA_DIR":
			return dataDir
		}
		return ""
	}
	done := make(chan int, 1)
	go func() { done <- run(ctx, nil, env, io.Discard) }()
	defer func() { cancel(); <-done }()
	for range 50 {
		if code := run(context.Background(), []string{"-healthcheck"}, env, io.Discard); code == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("server from NAVIDOCK_ADDR never became healthy")
}

func TestRunDataDirFromEnvIsUsed(t *testing.T) {
	addr := freeAddr(t)
	dataDir := filepath.Join(t.TempDir(), "data")
	env := func(k string) string {
		switch k {
		case "NAVIDOCK_ADDR":
			return addr
		case "NAVIDOCK_DATA_DIR":
			return dataDir
		}
		return ""
	}
	flagDir := filepath.Join(t.TempDir(), "flag")
	tests := []struct {
		name    string
		args    []string
		wantDir string
		notDir  string
	}{
		{"env", []string{"-addr", addr}, dataDir, ""},
		{"flag wins over env", []string{"-addr", addr, "-data", flagDir}, flagDir, dataDir},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_ = os.RemoveAll(dataDir)
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan int, 1)
			go func() { done <- run(ctx, tt.args, env, io.Discard) }()
			defer func() { cancel(); <-done }()
			for range 50 {
				if _, err := os.Stat(filepath.Join(tt.wantDir, "config.json")); err == nil {
					if tt.notDir != "" {
						if _, err := os.Stat(tt.notDir); err == nil {
							t.Fatalf("%s should not have been created", tt.notDir)
						}
					}
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			t.Fatalf("config.json was not created in %s", tt.wantDir)
		})
	}
}

func TestRunFailsOnUnusableDataDir(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	code := run(context.Background(), []string{"-addr", freeAddr(t), "-data", blocker}, noEnv, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), blocker) {
		t.Fatalf("exit = %d, stderr = %q", code, stderr.String())
	}
}

func TestRunVersion(t *testing.T) {
	// A data path that is a file: opening it would fail, so exit 0 shows
	// -version never touches the data dir (nor binds an address).
	blocker := filepath.Join(t.TempDir(), "data")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := version
	version = "1.2.3"
	t.Cleanup(func() { version = old })
	var out, stderr strings.Builder
	stdout = &out
	t.Cleanup(func() { stdout = os.Stdout })
	code := run(context.Background(), []string{"-version", "-data", blocker}, noEnv, &stderr)
	if code != 0 || out.String() != "1.2.3\n" || stderr.String() != "" {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q; want 0, %q", code, out.String(), stderr.String(), "1.2.3\n")
	}
}

func TestRunAllowedHosts(t *testing.T) {
	addr := freeAddr(t)
	env := func(k string) string {
		if k == "NAVIDOCK_ALLOWED_HOSTS" {
			return "navidock.home.lan"
		}
		return ""
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"-addr", addr, "-data", t.TempDir()}, env, io.Discard) }()
	defer func() { cancel(); <-done }()

	status := func(host string) int {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/api/health", nil)
		req.Host = host
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	for range 50 {
		if status(addr) == http.StatusOK {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := status("navidock.home.lan"); got != http.StatusOK {
		t.Fatalf("allowed host from env: status %d", got)
	}
	if got := status("evil.example.com"); got != http.StatusForbidden {
		t.Fatalf("foreign host: status %d, want 403", got)
	}
}

func TestHealthcheckFlag(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer healthy.Close()
	addr := strings.TrimPrefix(healthy.URL, "http://")
	if code := run(context.Background(), []string{"-healthcheck", "-addr", addr}, noEnv, io.Discard); code != 0 {
		t.Fatalf("healthy: exit = %d", code)
	}
	if code := run(context.Background(), []string{"-healthcheck", "-addr", freeAddr(t)}, noEnv, io.Discard); code == 0 {
		t.Fatal("unreachable: exit = 0, want non-zero")
	}
}

func TestBadFlag(t *testing.T) {
	if code := run(context.Background(), []string{"-nope"}, noEnv, io.Discard); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
}

func TestResetAuth(t *testing.T) {
	dir := t.TempDir()
	var out strings.Builder
	if code := run(t.Context(), []string{"-reset-auth", "-data", dir}, noEnv, &out); code != 0 {
		t.Fatalf("no auth.json: exit %d, output %s", code, out.String())
	}
	if !strings.Contains(out.String(), "login was not set up") {
		t.Fatalf("output = %q", out.String())
	}

	authJSON := `{"version":1,"enabled":true,"guestView":false,"users":[{"name":"admin","hash":"x"}]}`
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte(authJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sessions.json"), []byte(`{"version":1,"sessions":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run(t.Context(), []string{"-reset-auth", "-data", dir}, noEnv, &out); code != 0 {
		t.Fatalf("exit %d, output %s", code, out.String())
	}
	if !strings.Contains(out.String(), "login turned off") {
		t.Fatalf("output = %q", out.String())
	}
	data, _ := os.ReadFile(filepath.Join(dir, "auth.json"))
	if !strings.Contains(string(data), `"enabled": false`) || !strings.Contains(string(data), `"admin"`) {
		t.Fatalf("auth.json = %s, want login off and users kept", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "sessions.json")); !os.IsNotExist(err) {
		t.Fatal("sessions.json not removed")
	}
}

func TestCorruptAuthFileStopsStartup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if code := run(t.Context(), []string{"-addr", freeAddr(t), "-data", dir}, noEnv, &out); code != 1 {
		t.Fatalf("exit %d, want 1; output %s", code, out.String())
	}
}

func TestSecureCookiesFromEnv(t *testing.T) {
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	env := func(k string) string {
		if k == "NAVIDOCK_SECURE_COOKIES" {
			return "true"
		}
		return ""
	}
	go func() { done <- run(ctx, []string{"-addr", addr, "-data", t.TempDir()}, env, io.Discard) }()
	defer func() { cancel(); <-done }()

	body := `{"enabled":true,"guestView":false,"admin":{"username":"admin","password":"password1"}}`
	var res *http.Response
	var err error
	for range 50 {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPut, "http://"+addr+"/api/auth/settings", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err = http.DefaultClient.Do(req)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("server never answered: %v", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || len(res.Cookies()) != 1 || !res.Cookies()[0].Secure {
		t.Fatalf("status %d cookies %v, want a Secure session cookie over http", res.StatusCode, res.Cookies())
	}
}

func TestProxyFlagsValidated(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"header without proxies": {[]string{"-auth-header", "Remote-User"}, "-trusted-proxies"},
		"bad proxy":              {[]string{"-trusted-proxies", "proxy.lan"}, "proxy.lan"},
		"everyone":               {[]string{"-trusted-proxies", "0.0.0.0/0"}, "0.0.0.0/0"},
	} {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			full := append([]string{"-addr", freeAddr(t), "-data", t.TempDir()}, tc.args...)
			if code := run(t.Context(), full, noEnv, &out); code != 2 {
				t.Fatalf("exit %d, want 2; output %s", code, out.String())
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Fatalf("output %q does not name %q", out.String(), tc.want)
			}
		})
	}
}

func TestProxyHeaderFromEnv(t *testing.T) {
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	env := func(k string) string {
		switch k {
		case "NAVIDOCK_AUTH_HEADER":
			return "Remote-User"
		case "NAVIDOCK_TRUSTED_PROXIES":
			return "127.0.0.1"
		}
		return ""
	}
	go func() { done <- run(ctx, []string{"-addr", addr, "-data", t.TempDir()}, env, io.Discard) }()
	defer func() { cancel(); <-done }()

	body := `{"enabled":true,"guestView":false,"admin":{"username":"admin","password":"password1"}}`
	var res *http.Response
	var err error
	for range 50 {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPut, "http://"+addr+"/api/auth/settings", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err = http.DefaultClient.Do(req)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("server never answered: %v", err)
	}
	_ = res.Body.Close()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/api/config", nil)
	req.Header.Set("Remote-User", "ana")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("config via trusted proxy header = %d, want 200", res.StatusCode)
	}
}

func TestStartupMigratesV6Config(t *testing.T) {
	dir := t.TempDir()
	v6 := `{"version":6,"boards":[]}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(v6), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"-addr", freeAddr(t), "-data", dir}, noEnv, io.Discard) }()
	defer func() { cancel(); <-done }()
	// Start-up can be slow while the whole suite runs in parallel: poll for
	// up to 10 s instead of a fixed short count.
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		// The backup is written first, then the migrated file.
		if body, _ := os.ReadFile(filepath.Join(dir, "config.json")); strings.Contains(string(body), fmt.Sprintf(`"version": %d`, config.CurrentVersion)) {
			if bak, err := os.ReadFile(filepath.Join(dir, "config.v6.bak")); err != nil || string(bak) != v6 {
				t.Fatalf("backup = %s, %v", bak, err)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("config.json was not migrated")
}

func TestCorruptSecretsFileStopsStartup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, secrets.FileName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if code := run(t.Context(), []string{"-addr", freeAddr(t), "-data", dir}, noEnv, &out); code != 1 {
		t.Fatalf("exit %d, want 1; output %s", code, out.String())
	}
}

// At start-up, secrets of connections the document does not have are dropped.
func TestOpenSecretsDropsUnknownConnections(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, secrets.FileName)
	old, err := secrets.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Set("gone", "fake", "https://a.example", false, "v"); err != nil {
		t.Fatal(err)
	}
	store, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openSecrets(dir, store); err != nil {
		t.Fatal(err)
	}
	reloaded, err := secrets.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.Secret("gone"); ok {
		t.Fatal("secret of an unknown connection kept")
	}
}

// A card action (slot wait and upstream call within the action deadline,
// then the refresh wait) must finish before the server stops writing,
// with room to spare for the response itself.
func TestActionFitsWriteTimeout(t *testing.T) {
	if worst := integration.MaxActionDeadline + server.ActionRefreshWait; worst+5*time.Second > writeTimeout {
		t.Errorf("action may take %v, WriteTimeout is %v", worst, writeTimeout)
	}
}
