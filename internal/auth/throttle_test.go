package auth

import (
	"errors"
	"fmt"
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
