package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseTrustedProxies(t *testing.T) {
	p, err := ParseTrustedProxies(" 10.0.0.2, 192.168.1.0/24,fd00::/8 ,::1,::ffff:172.16.0.0/108")
	if err != nil {
		t.Fatal(err)
	}
	for addr, want := range map[string]bool{
		"10.0.0.2": true, "10.0.0.3": false, "192.168.1.77": true, "192.168.2.1": false,
		"fd12::5": true, "::1": true, "2001:db8::1": false, "::ffff:10.0.0.2": true,
	} {
		if got := p.containsString(addr); got != want {
			t.Errorf("%s: trusted = %v, want %v", addr, got, want)
		}
	}
	if p, err := ParseTrustedProxies(""); err != nil || len(p) != 0 {
		t.Fatalf("empty: %v %v", p, err)
	}
	for _, bad := range []string{"10.0.0", "10.0.0.0/33", "proxy.lan", "10.0.0.1,,x", "0.0.0.0/0", "::/0", "::ffff:0.0.0.0/96"} {
		if _, err := ParseTrustedProxies(bad); err == nil || !strings.Contains(err.Error(), "trusted proxies") {
			t.Errorf("%q: err = %v, want a trusted proxies error", bad, err)
		}
	}
}

func TestClientIPAndScheme(t *testing.T) {
	trusted, _ := ParseTrustedProxies("10.0.0.2,10.0.0.3")
	for _, tc := range []struct {
		name, peer, xff, proto string
		ip                     string
		https                  bool
	}{
		{"direct", "192.168.1.5", "", "", "192.168.1.5", false},
		{"untrusted peer ignores headers", "192.168.1.5", "1.2.3.4", "https", "192.168.1.5", false},
		{"trusted peer", "10.0.0.2", "1.2.3.4", "https", "1.2.3.4", true},
		{"spoofed prefix", "10.0.0.2", "6.6.6.6, 1.2.3.4", "", "1.2.3.4", false},
		{"chain of proxies", "10.0.0.2", "1.2.3.4, 10.0.0.3", "", "1.2.3.4", false},
		{"only proxies", "10.0.0.2", "10.0.0.3", "", "10.0.0.2", false},
		{"garbage", "10.0.0.2", "not-an-ip", "", "10.0.0.2", false},
		{"ipv6 with port", "10.0.0.2", "[2001:db8::1]:443", "", "2001:db8::1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			r.RemoteAddr = tc.peer + ":5000"
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if tc.proto != "" {
				r.Header.Set("X-Forwarded-Proto", tc.proto)
			}
			if got := trusted.clientIP(r); got != tc.ip {
				t.Errorf("clientIP = %q, want %q", got, tc.ip)
			}
			if got := trusted.isHTTPS(r); got != tc.https {
				t.Errorf("isHTTPS = %v, want %v", got, tc.https)
			}
		})
	}
}

func TestProxyUser(t *testing.T) {
	trusted, _ := ParseTrustedProxies("10.0.0.2")
	h := headerAuth{header: "Remote-User", proxies: trusted}
	for _, tc := range []struct {
		name, peer, value string
		extra             string // a second header line, as an appending proxy sends
		want              string
		ok                bool
	}{
		{"trusted", "10.0.0.2", "ana@example.com", "", "ana@example.com", true},
		{"trimmed", "10.0.0.2", "  ana ", "", "ana", true},
		{"untrusted peer", "192.168.1.5", "ana", "", "", false},
		{"empty", "10.0.0.2", "   ", "", "", false},
		{"too long", "10.0.0.2", strings.Repeat("a", 129), "", "", false},
		{"control char", "10.0.0.2", "ana\x01", "", "", false},
		{"client value kept by an appending proxy", "10.0.0.2", "admin", "ana", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			r.RemoteAddr = tc.peer + ":5000"
			r.Header.Set("Remote-User", tc.value)
			if tc.extra != "" {
				r.Header.Add("Remote-User", tc.extra)
			}
			got, ok := h.user(r)
			if got != tc.want || ok != tc.ok {
				t.Errorf("user = %q %v, want %q %v", got, ok, tc.want, tc.ok)
			}
		})
	}
	if _, ok := (headerAuth{}).user(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)); ok {
		t.Fatal("header auth off still found a user")
	}
}
