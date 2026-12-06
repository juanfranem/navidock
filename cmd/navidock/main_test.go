package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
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
	go func() { done <- run(ctx, []string{"-addr", addr}, noEnv, io.Discard) }()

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
	env := func(k string) string {
		if k == "NAVIDOCK_ADDR" {
			return addr
		}
		return ""
	}
	go run(ctx, nil, env, io.Discard)
	for range 50 {
		if code := run(context.Background(), []string{"-healthcheck"}, env, io.Discard); code == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("server from NAVIDOCK_ADDR never became healthy")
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
