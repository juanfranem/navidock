package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// HealthBaseURL turns a listen address into a URL the local process can dial.
// Wildcard hosts (":8080", "0.0.0.0", "::") become 127.0.0.1.
func HealthBaseURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// CheckHealth calls baseURL/api/health and returns an error unless it answers 200.
func CheckHealth(ctx context.Context, baseURL string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/health", nil)
	if err != nil {
		return err
	}
	// Always allowed by the host check, whatever name -addr uses.
	req.Host = "localhost"
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("health check: status %d", res.StatusCode)
	}
	return nil
}
