package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
