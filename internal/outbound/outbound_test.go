package outbound

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBlockedDestinations(t *testing.T) {
	tests := []struct {
		addr    string
		blocked bool
	}{
		{"169.254.169.254:80", true},
		{"169.254.0.1:443", true},
		{"[fe80::1]:80", true},
		{"[fd00:ec2::254]:80", true},
		{"[::ffff:169.254.169.254]:80", true},
		{"10.0.0.1:80", false},
		{"192.168.1.1:443", false},
		{"127.0.0.1:8096", false},
		{"[fd00:ec2::253]:80", false},
		{"[2001:db8::1]:80", false},
		// Alibaba Cloud metadata (#17); the rest of CGNAT (Tailscale) stays allowed.
		{"100.100.100.200:80", true},
		{"[::ffff:100.100.100.200]:80", true},
		{"100.100.100.201:80", false},
		{"100.64.0.1:80", false},
		// NAT64 (RFC 6052 / RFC 8215) with a blocked IPv4 inside (#17).
		{"[64:ff9b::a9fe:a9fe]:80", true},         // /96: 169.254.169.254
		{"[64:ff9b::6464:64c8]:80", true},         // /96: 100.100.100.200
		{"[64:ff9b::a00:1]:80", false},            // /96: 10.0.0.1
		{"[64:ff9b:0:0:a9fe:a9fe:0:1]:80", false}, // outside 64:ff9b::/96 (link-local bytes in the wrong place)
		{"[64:ff9b:1::a9fe:a9fe]:80", true},       // local-use /48, /96 position
		{"[64:ff9b:1:a9fe:a9:fe00::]:80", true},   // /48 position (bytes 6-7, 9-10)
		{"[64:ff9b:1:00a9:00fe:a9fe::]:80", true}, // /56 position (bytes 7, 9-11)
		{"[64:ff9b:1:0:a9:fea9:fe00:0]:80", true}, // /64 position (bytes 9-12)
		{"[64:ff9b:1::a00:1]:80", false},
		// Accepted false positive: the /48 position of this local-use address
		// reads 169.254.0.0, and the prefix length in use is unknown.
		{"[64:ff9b:1:a9fe::a00:1]:80", true}, // 10.0.0.1
	}
	for _, tt := range tests {
		err := control("tcp", tt.addr, nil)
		if got := errors.Is(err, ErrBlocked); got != tt.blocked {
			t.Errorf("%s: blocked=%v (%v), want %v", tt.addr, got, err, tt.blocked)
		}
	}
}

func TestRedirects(t *testing.T) {
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer final.Close()
	hops := 0
	var chain *httptest.Server
	chain = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/to-final":
			http.Redirect(w, r, final.URL, http.StatusFound)
		case "/to-metadata":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		case "/to-file":
			http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
		case "/loop":
			hops++
			http.Redirect(w, r, chain.URL+"/loop", http.StatusFound)
		}
	}))
	defer chain.Close()

	get := func(c *http.Client, path string) (int, error) {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, chain.URL+path, nil)
		res, err := c.Do(req)
		if err != nil {
			return 0, err
		}
		_ = res.Body.Close()
		return res.StatusCode, nil
	}
	none := NewClient(Options{Timeout: time.Second})
	follow := NewClient(Options{Timeout: time.Second, MaxRedirects: 3})

	if code, err := get(none, "/to-final"); err != nil || code != http.StatusFound {
		t.Errorf("MaxRedirects 0: %d %v, want the 302 itself", code, err)
	}
	if code, err := get(follow, "/to-final"); err != nil || code != http.StatusOK {
		t.Errorf("followed: %d %v", code, err)
	}
	for _, path := range []string{"/to-metadata", "/to-file"} {
		if _, err := get(follow, path); !errors.Is(err, ErrBlocked) {
			t.Errorf("%s: %v, want ErrBlocked", path, err)
		}
	}
	if code, err := get(follow, "/loop"); err != nil || code != http.StatusFound || hops != 4 {
		t.Errorf("loop: %d %v after %d hops, want the 4th 302", code, err, hops)
	}
}
