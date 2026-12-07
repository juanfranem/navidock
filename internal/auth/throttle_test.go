package auth

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestThrottleBlocksIPAfterFiveFailures(t *testing.T) {
	clock := newClock()
	th := newThrottle(clock.Now)
	for i := range 4 {
		th.fail("10.0.0.1", fmt.Sprintf("user%d", i))
		clock.Advance(time.Minute)
	}
	if _, blocked := th.blocked("10.0.0.1"); blocked {
		t.Fatal("blocked after 4 failures")
	}
	th.fail("10.0.0.1", "user4")
	retry, blocked := th.blocked("10.0.0.1")
	if !blocked || retry != 15*time.Minute {
		t.Fatalf("after 5 failures: blocked=%v retry=%v, want 15m", blocked, retry)
	}
	if _, blocked := th.blocked("10.0.0.2"); blocked {
		t.Fatal("another IP is blocked")
	}
	clock.Advance(15 * time.Minute)
	if _, blocked := th.blocked("10.0.0.1"); blocked {
		t.Fatal("still blocked 15 minutes after the 5th failure")
	}
}

func TestThrottleForgetsOldFailures(t *testing.T) {
	clock := newClock()
	th := newThrottle(clock.Now)
	for range 4 {
		th.fail("10.0.0.1", "admin")
	}
	clock.Advance(16 * time.Minute)
	th.fail("10.0.0.1", "admin")
	if _, blocked := th.blocked("10.0.0.1"); blocked {
		t.Fatal("failures older than 15 minutes still counted")
	}
}

func TestThrottleUsernameOnlyDelays(t *testing.T) {
	clock := newClock()
	th := newThrottle(clock.Now)
	if d := th.delay("admin"); d != 0 {
		t.Fatalf("delay with no failures = %v", d)
	}
	var last time.Duration
	for i := range 50 {
		th.fail(fmt.Sprintf("10.1.%d.%d", i/250, i%250), "admin")
		d := th.delay("admin")
		if d < last || d > 4*time.Second {
			t.Fatalf("delay after %d failures = %v (previous %v): must grow, capped at 4s", i+1, d, last)
		}
		last = d
	}
	if last != 4*time.Second {
		t.Fatalf("delay after many failures = %v, want the 4s cap", last)
	}
	th.success("10.9.9.9", "admin")
	if d := th.delay("admin"); d != 0 {
		t.Fatalf("delay after a successful login = %v, want 0", d)
	}
}

func TestThrottleIsBounded(t *testing.T) {
	clock := newClock()
	th := newThrottle(clock.Now)
	for i := range maxThrottleEntries + 500 {
		th.fail(fmt.Sprintf("ip-%d", i), fmt.Sprintf("user-%d", i))
	}
	if len(th.ips) > maxThrottleEntries || len(th.users) > maxThrottleEntries {
		t.Fatalf("tables grew to %d IPs / %d users, cap %d", len(th.ips), len(th.users), maxThrottleEntries)
	}
}

func TestLoginThroughThrottle(t *testing.T) {
	clock := newClock()
	var slept []time.Duration
	s, err := Load(t.TempDir(), Options{Now: clock.Now, Sleep: func(d time.Duration) { slept = append(slept, d) }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login("10.0.0.1", "admin", "password1"); !errors.Is(err, ErrLoginDisabled) {
		t.Fatalf("login while off: err = %v", err)
	}
	if _, err := s.Enable("10.0.0.9", "admin", "password1", false); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if _, err := s.Login("10.0.0.1", "nobody", "password1"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("unknown user: err = %v", err)
		}
	}
	_, err = s.Login("10.0.0.1", "admin", "password1")
	var be *BlockedError
	if !errors.As(err, &be) || be.RetryAfter != 15*time.Minute {
		t.Fatalf("6th attempt from a blocked IP: err = %v, want BlockedError 15m", err)
	}
	if _, err := s.Login("10.0.0.2", "admin", "password1"); err != nil {
		t.Fatalf("owner from another IP: %v", err)
	}
	if len(slept) == 0 {
		t.Fatal("username failures never slowed a login")
	}
}

func TestParallelLoginsCannotPassTheBlock(t *testing.T) {
	var hashes atomic.Int32
	hashHook = func() func() {
		hashes.Add(1)
		time.Sleep(2 * time.Millisecond)
		return func() {}
	}
	t.Cleanup(func() { hashHook = nil })
	s, err := Load(t.TempDir(), Options{Sleep: func(time.Duration) {}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Enable("10.0.0.9", "admin", "password1", false); err != nil {
		t.Fatal(err)
	}
	hashes.Store(0)
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() { _, _ = s.Login("10.0.0.1", "admin", "wrong-password") })
	}
	wg.Wait()
	// Sequential retries after the burst are blocked too.
	for range 20 {
		_, _ = s.Login("10.0.0.1", "admin", "wrong-password")
	}
	if n := hashes.Load(); n > ipMaxFailures {
		t.Fatalf("%d password checks from one IP, want at most %d", n, ipMaxFailures)
	}
}

func TestInvalidUsernamesAreNotTracked(t *testing.T) {
	s, err := Load(t.TempDir(), Options{Sleep: func(time.Duration) {}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Enable("10.0.0.9", "admin", "password1", false); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", 3000)
	if _, err := s.Login("10.0.0.1", long, "password1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("err = %v", err)
	}
	if len(s.throttle.users) != 0 {
		t.Fatalf("user table holds %d entries for an invalid name", len(s.throttle.users))
	}
	if _, blocked := s.throttle.ips["10.0.0.1"]; !blocked {
		t.Fatal("failure with an invalid name not counted for the IP")
	}
}

func TestEvictionKeepsBlockedIPs(t *testing.T) {
	clock := newClock()
	th := newThrottle(clock.Now)
	for range ipMaxFailures {
		th.fail("attacker", "")
	}
	for i := range maxThrottleEntries + 100 {
		th.fail(fmt.Sprintf("ip-%d", i), "")
	}
	if _, blocked := th.blocked("attacker"); !blocked {
		t.Fatal("a blocked IP was evicted by flooding the table")
	}
}

func TestBusyHashSlot(t *testing.T) {
	old := hashWait
	hashWait = 10 * time.Millisecond
	hashSlot <- struct{}{} // occupy the only slot
	t.Cleanup(func() { <-hashSlot; hashWait = old })
	if _, err := verifyPassword("x", dummyHash); !errors.Is(err, ErrBusy) {
		t.Fatalf("err = %v, want ErrBusy", err)
	}
}

func TestRightPasswordOnFifthTryLeavesIPFree(t *testing.T) {
	s, err := Load(t.TempDir(), Options{Sleep: func(time.Duration) {}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Enable("10.0.0.9", "admin", "password1", false); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		_, _ = s.Login("10.0.0.1", "admin", "wrong-password")
	}
	if _, err := s.Login("10.0.0.1", "admin", "password1"); err != nil {
		t.Fatalf("5th try with the right password: %v", err)
	}
	if _, blocked := s.throttle.blocked("10.0.0.1"); blocked {
		t.Fatal("IP blocked after a successful login")
	}
}

func TestBusyDoesNotCountAsFailure(t *testing.T) {
	s, err := Load(t.TempDir(), Options{Sleep: func(time.Duration) {}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Enable("10.0.0.9", "admin", "password1", false); err != nil {
		t.Fatal(err)
	}
	old := hashWait
	hashWait = time.Millisecond
	hashSlot <- struct{}{}
	for range 6 {
		if _, err := s.Login("10.0.0.1", "admin", "password1"); !errors.Is(err, ErrBusy) {
			t.Fatalf("err = %v, want ErrBusy", err)
		}
	}
	<-hashSlot
	hashWait = old
	if d := s.throttle.delay("admin"); d != 0 {
		t.Fatalf("username delay after busy answers = %v, want 0", d)
	}
	if _, err := s.Login("10.0.0.1", "admin", "password1"); err != nil {
		t.Fatalf("login after busy answers: %v (IP should not be blocked)", err)
	}
}

// #32 (C): global IPv6 addresses share one budget per /64; private, local and
// IPv4 addresses keep their own.
func TestThrottleCountsGlobalIPv6PerPrefix(t *testing.T) {
	tests := []struct {
		name, first, other string
		shared             bool
	}{
		{"global IPv6 in one /64", "2001:db8:1:2::1", "2001:db8:1:2:ffff::9", true},
		{"global IPv6, other /64", "2001:db8:1:2::1", "2001:db8:1:3::1", false},
		{"unique local IPv6", "fd00:1:2:3::1", "fd00:1:2:3::2", false},
		{"link-local IPv6", "fe80::1", "fe80::2", false},
		{"IPv4", "10.0.0.1", "10.0.0.2", false},
		{"IPv4-mapped IPv6 is the IPv4 address", "::ffff:10.0.0.1", "10.0.0.1", true},
		{"IPv4-mapped global IPv4", "::ffff:203.0.113.7", "203.0.113.8", false},
		{"loopback IPv6", "::1", "::2", false},
		{"zones do not make new keys", "fe80::1%eth0", "fe80::1%eth1", true},
		{"zoned global IPv6 shares its /64", "2001:db8:1:2::1%x", "2001:db8:1:2::5", true},
		{"NAT64 clients count per IPv4", "64:ff9b::203.0.113.7", "64:ff9b::203.0.113.8", false},
		{"NAT64 client is its IPv4 address", "64:ff9b::203.0.113.7", "203.0.113.7", true},
		{"local-use NAT64 clients count per IPv4", "64:ff9b:1::cb00:7107", "64:ff9b:1::cb00:7108", false},
		{"6to4 clients count per IPv4", "2002:cb00:7107::1", "2002:cb00:7108::1", false},
		{"6to4 client is its IPv4 address", "2002:cb00:7107:5::1", "203.0.113.7", true},
		{"text that is not an address is its own key", "ip-1", "ip-2", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			th := newThrottle(newClock().Now)
			for i := range ipMaxFailures {
				th.fail(tt.first, fmt.Sprintf("user%d", i))
			}
			if _, blocked := th.blocked(tt.other); blocked != tt.shared {
				t.Fatalf("%s blocked = %v after %s failed %d times, want %v", tt.other, blocked, tt.first, ipMaxFailures, tt.shared)
			}
		})
	}
}

// The one-attempt-in-flight rule and the success reset use the same /64 key.
func TestThrottleBeginUsesThePrefixKey(t *testing.T) {
	th := newThrottle(newClock().Now)
	done, err := th.begin("2001:db8:1:2::1", "alice")
	if err != nil {
		t.Fatal(err)
	}
	var blocked *BlockedError
	if _, err := th.begin("2001:db8:1:2::2", "bob"); !errors.As(err, &blocked) {
		t.Fatalf("second attempt in the same /64 = %v, want BlockedError", err)
	}
	done(attemptFailed)
	for i := range ipMaxFailures - 2 {
		th.fail("2001:db8:1:2::3", fmt.Sprintf("user%d", i))
	}
	th.success("2001:db8:1:2::4", "alice")
	if _, b := th.blocked("2001:db8:1:2::1"); b {
		t.Fatal("the /64 is blocked after a success, want its failures forgotten")
	}
	if got := len(th.ips); got != 0 {
		t.Fatalf("ip entries = %d after success, want 0", got)
	}
}
