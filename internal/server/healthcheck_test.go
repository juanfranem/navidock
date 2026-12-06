package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckHealth(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		wantErr bool
	}{
		{"healthy", http.StatusOK, false},
		{"unhealthy", http.StatusServiceUnavailable, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/health" {
					t.Errorf("path = %q", r.URL.Path)
				}
				if r.Host != "localhost" {
					t.Errorf("Host = %q, want localhost so the allowed-hosts check passes", r.Host)
				}
				w.WriteHeader(tt.status)
			}))
			defer srv.Close()
			err := CheckHealth(context.Background(), srv.URL)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
	t.Run("unreachable", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		url := srv.URL
		srv.Close()
		if err := CheckHealth(context.Background(), url); err == nil {
			t.Fatal("want error for closed server")
		}
	})
}

func TestHealthURL(t *testing.T) {
	tests := []struct{ addr, want string }{
		{":8080", "http://127.0.0.1:8080"},
		{"0.0.0.0:9000", "http://127.0.0.1:9000"},
		{"[::]:9000", "http://127.0.0.1:9000"},
		{"192.168.1.5:80", "http://192.168.1.5:80"},
		{"localhost:3000", "http://localhost:3000"},
	}
	for _, tt := range tests {
		if got := HealthBaseURL(tt.addr); got != tt.want {
			t.Errorf("HealthBaseURL(%q) = %q, want %q", tt.addr, got, tt.want)
		}
	}
}
