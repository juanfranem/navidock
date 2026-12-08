package outbound

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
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

func TestNoLocalAfterPublic(t *testing.T) {
	tests := []struct {
		name  string
		hops  []string
		block int // index of the first refused hop; -1 for none
	}{
		{"local only", []string{"192.168.1.10:80", "127.0.0.1:8080", "[fd12::1]:80"}, -1},
		{"local, then public", []string{"10.0.0.2:80", "93.184.215.14:443"}, -1},
		{"public only", []string{"93.184.215.14:443", "[2606:4700::1]:443"}, -1},
		{"public, then private", []string{"93.184.215.14:443", "192.168.1.1:80"}, 1},
		{"public, then loopback", []string{"93.184.215.14:443", "127.0.0.1:8080"}, 1},
		{"public, then unspecified", []string{"93.184.215.14:443", "0.0.0.0:80"}, 1},
		{"public, then CGNAT (Tailscale)", []string{"93.184.215.14:443", "100.101.102.103:80"}, 1},
		{"public, then benchmarking range", []string{"93.184.215.14:443", "198.18.0.5:80"}, 1},
		{"public, then IPv6 site-local", []string{"[2606:4700::1]:443", "[fec0::1]:80"}, 1},
		{"public, then ULA", []string{"[2606:4700::1]:443", "[fd12::1]:80"}, 1},
		{"public, then private through NAT64", []string{"93.184.215.14:443", "[64:ff9b::c0a8:101]:80"}, 1},
		{"still blocked: metadata first", []string{"169.254.169.254:80"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			check := noLocalAfterPublic(new(atomic.Bool))
			for i, hop := range tt.hops {
				err := check("tcp", hop, nil)
				if want := i == tt.block; (err != nil) != want || (err != nil && !errors.Is(err, ErrBlocked)) {
					t.Fatalf("hop %d %s: err %v, want refused=%v", i, hop, err, want)
				}
				if err != nil {
					return
				}
			}
		})
	}
}

func TestSetPublicForTest(t *testing.T) {
	check := noLocalAfterPublic(new(atomic.Bool))
	restore := SetPublicForTest("127.0.0.1:8080")
	if err := check("tcp", "127.0.0.1:8080", nil); err != nil {
		t.Fatal(err)
	}
	if err := check("tcp", "127.0.0.1:9090", nil); !errors.Is(err, ErrBlocked) {
		t.Fatalf("local after a test-public address: %v", err)
	}
	restore()
	check = noLocalAfterPublic(new(atomic.Bool))
	for _, hop := range []string{"127.0.0.1:8080", "127.0.0.1:9090"} {
		if err := check("tcp", hop, nil); err != nil {
			t.Fatalf("after restore, %s: %v", hop, err)
		}
	}
}

// InsecureTLSFor limits skipping certificate checks to the URLs it accepts:
// a redirect to another server is verified.
func TestInsecureTLSFor(t *testing.T) {
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	defer other.Close()
	self := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/away" {
			http.Redirect(w, r, other.URL+"/", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer self.Close()
	client := NewClient(Options{Timeout: 5 * time.Second, MaxRedirects: 3, InsecureTLS: true, NoLocalAfterPublic: true,
		InsecureTLSFor: func(u *url.URL) bool { return u.Host == self.Listener.Addr().String() }})
	defer client.CloseIdleConnections()
	get := func(u string) error {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, u, nil)
		res, err := client.Do(req)
		if err == nil {
			_ = res.Body.Close()
		}
		return err
	}
	if err := get(self.URL + "/"); err != nil {
		t.Fatalf("the accepted server: %v", err)
	}
	if err := get(other.URL + "/"); err == nil {
		t.Fatal("another server was not verified")
	}
	if err := get(self.URL + "/away"); err == nil {
		t.Fatal("a redirect to another server was not verified")
	}
}

func TestHeaderTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	for _, tt := range []struct {
		name string
		o    Options
		ok   bool
	}{
		{"phase timeout", Options{Timeout: 100 * time.Millisecond}, false},
		{"longer header wait", Options{Timeout: 100 * time.Millisecond, HeaderTimeout: 2 * time.Second}, true},
		{"shorter header wait is ignored", Options{Timeout: 2 * time.Second, HeaderTimeout: time.Millisecond}, true},
	} {
		c := NewClient(tt.o)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		if (err == nil) != tt.ok {
			t.Errorf("%s: err = %v", tt.name, err)
		}
	}
}
