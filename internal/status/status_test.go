package status

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestChecker() *Checker {
	c := New("NaviDock/test")
	c.timeout = 500 * time.Millisecond
	return c
}

func TestCheckSemantics(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		state   string
		code    int
	}{
		{"200 is up", func(http.ResponseWriter, *http.Request) {}, Up, 200},
		{"404 is up (reachable)", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) }, Up, 404},
		{"500 is down", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }, Down, 500},
		{"503 is down", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }, Down, 503},
		{"redirect is not followed and is up", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://169.254.169.254/", http.StatusFound)
		}, Up, 302},
		{"HEAD 405 retried as GET", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.WriteHeader(405)
			}
		}, Up, 200},
		{"HEAD 501 retried as GET", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.WriteHeader(501)
				return
			}
			w.WriteHeader(204)
		}, Up, 204},
		{"slow server times out", func(http.ResponseWriter, *http.Request) {
			time.Sleep(time.Second)
		}, Down, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			res := newTestChecker().Check("c", Target{URL: srv.URL})
			if res.State != tt.state || res.Code != tt.code {
				t.Fatalf("got %s/%d, want %s/%d", res.State, res.Code, tt.state, tt.code)
			}
			if res.CheckedAt.IsZero() {
				t.Error("CheckedAt not set")
			}
		})
	}
}

func TestCheckSendsUserAgentAndHead(t *testing.T) {
	var method, ua string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		method, ua = r.Method, r.UserAgent()
	}))
	defer srv.Close()
	newTestChecker().Check("c", Target{URL: srv.URL})
	if method != http.MethodHead || ua != "NaviDock/test" {
		t.Fatalf("method %q, user agent %q", method, ua)
	}
}

func TestConnectionRefusedIsDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	if res := newTestChecker().Check("c", Target{URL: url}); res.State != Down {
		t.Fatalf("got %+v", res)
	}
}

func TestTLSVerification(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	if res := newTestChecker().Check("a", Target{URL: srv.URL}); res.State != Down {
		t.Errorf("self-signed with verification: got %s, want down", res.State)
	}
	if res := newTestChecker().Check("b", Target{URL: srv.URL, InsecureTLS: true}); res.State != Up {
		t.Errorf("self-signed with insecureTls: got %s, want up", res.State)
	}
}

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
		if got := errors.Is(err, errBlocked); got != tt.blocked {
			t.Errorf("%s: blocked=%v (%v), want %v", tt.addr, got, err, tt.blocked)
		}
	}
	// End to end: the dialer refuses before connecting, so this sends nothing.
	if res := newTestChecker().Check("m", Target{URL: "http://169.254.169.254/latest/meta-data/"}); res.State != Down {
		t.Fatalf("metadata address: got %+v, want down", res)
	}
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (f *fakeClock) Now() time.Time      { f.mu.Lock(); defer f.mu.Unlock(); return f.now }
func (f *fakeClock) Add(d time.Duration) { f.mu.Lock(); f.now = f.now.Add(d); f.mu.Unlock() }

func TestCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	clock := &fakeClock{now: time.Unix(1_000_000, 0)}
	c := newTestChecker()
	c.now = clock.Now

	c.Check("c", Target{URL: srv.URL})
	clock.Add(29 * time.Second)
	c.Check("c", Target{URL: srv.URL})
	if n := hits.Load(); n != 1 {
		t.Fatalf("within 30 s: %d requests, want 1", n)
	}
	clock.Add(2 * time.Second)
	c.Check("c", Target{URL: srv.URL})
	if n := hits.Load(); n != 2 {
		t.Fatalf("after 30 s: %d requests, want 2", n)
	}
	c.Check("c", Target{URL: srv.URL + "/other"})
	if n := hits.Load(); n != 3 {
		t.Fatalf("after a URL change: %d requests, want 3", n)
	}
	c.Check("c", Target{URL: srv.URL + "/other", InsecureTLS: true})
	if n := hits.Load(); n != 4 {
		t.Fatalf("after a TLS option change: %d requests, want 4", n)
	}
}

func TestConcurrentChecksOfOneCardShareARequest(t *testing.T) {
	var hits atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		hits.Add(1)
		<-release
	}))
	defer srv.Close()
	c := newTestChecker()
	c.timeout = 5 * time.Second

	var wg sync.WaitGroup
	results := make([]Result, 8)
	for i := range results {
		wg.Go(func() { results[i] = c.Check("c", Target{URL: srv.URL}) })
	}
	time.Sleep(100 * time.Millisecond) // let them all join the first check
	close(release)
	wg.Wait()
	if n := hits.Load(); n != 1 {
		t.Fatalf("%d requests, want 1", n)
	}
	for _, r := range results {
		if r.State != Up {
			t.Fatalf("result %+v", r)
		}
	}
}

func TestAtMostFourChecksAtOnce(t *testing.T) {
	var inFlight, peak atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		n := inFlight.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
		inFlight.Add(-1)
	}))
	defer srv.Close()
	c := newTestChecker()

	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() { c.Check(string(rune('a'+i)), Target{URL: srv.URL}) })
	}
	wg.Wait()
	if p := peak.Load(); p > 4 || p == 0 {
		t.Fatalf("peak concurrency %d, want 1..4", p)
	}
}

func TestWaitGivesUpButTheCheckFinishesAndIsCached(t *testing.T) {
	var hits atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		hits.Add(1)
		<-release
	}))
	defer srv.Close()
	c := newTestChecker()
	c.timeout = 5 * time.Second

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, ok := c.Start("c", Target{URL: srv.URL}).Wait(ctx); ok {
		t.Fatal("Wait returned a result before the check finished")
	}
	close(release)
	if res := c.Check("c", Target{URL: srv.URL}); res.State != Up {
		t.Fatalf("got %+v", res)
	}
	if res := c.Check("c", Target{URL: srv.URL}); res.State != Up || hits.Load() != 1 {
		t.Fatalf("got %+v after %d requests, want a cached up after 1", res, hits.Load())
	}
}

func TestRetainDropsRemovedCards(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	c := newTestChecker()
	for _, id := range []string{"a", "b", "c"} {
		c.Check(id, Target{URL: srv.URL})
	}
	c.Retain(map[string]Target{"b": {URL: srv.URL}})
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.cache["b"]; len(c.cache) != 1 || !ok {
		t.Fatalf("cache has %d entries, want only b", len(c.cache))
	}
}
