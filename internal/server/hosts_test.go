package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllowedHosts(t *testing.T) {
	allowed := []string{"navidock.home.lan", " Dash.Example.com ", "proxy.lan:8443"}
	tests := []struct {
		host string
		want int
	}{
		{"localhost", 200},
		{"localhost:8080", 200},
		{"LOCALHOST:8080", 200},
		{"127.0.0.1:8080", 200},
		{"192.168.1.10", 200},
		{"192.168.1.10:8080", 200},
		{"[::1]:8080", 200},
		{"[fd00::5]", 200},
		{"navidock.home.lan:8080", 200},
		{"navidock.home.lan.", 200},
		{"dash.example.com", 200},
		{"proxy.lan", 200},
		{"localhost.", 200},
		{"[fe80::1%25eth0]", 403},
		{"evil.example.com", 403},
		{"evil.example.com:8080", 403},
		{"navidock.home.lan.evil.example", 403},
		{"", 403},
	}
	h := New(Options{Version: "dev", Static: builtUI, Config: testStore(t), AllowedHosts: allowed})
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			for _, path := range []string{"/api/health", "/api/config", "/"} {
				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
				req.Host = tt.host
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != tt.want {
					t.Fatalf("%s %s = %d, want %d", tt.host, path, rec.Code, tt.want)
				}
				if tt.want == 403 && !strings.Contains(rec.Body.String(), "NAVIDOCK_ALLOWED_HOSTS") {
					t.Fatalf("403 body should explain how to allow the host: %q", rec.Body.String())
				}
			}
		})
	}
}

func TestParseAllowedHosts(t *testing.T) {
	got := ParseAllowedHosts(" a.lan, B.lan ,,c.lan. ,d.lan:8080,[fd00::1]:80")
	want := []string{"a.lan", "b.lan", "c.lan", "d.lan", "fd00::1"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v, want %v", got, want)
	}
	if len(ParseAllowedHosts("")) != 0 {
		t.Fatal("empty input must give no hosts")
	}
}
