package auth

import (
	"sync"
	"time"
)

// Login throttling (ADR 0013 Q4): 5 failures in 15 minutes from one IP block
// that IP for 15 minutes; failures for one username only slow its logins
// down, so nobody can lock the owner out by guessing their name.
const (
	throttleWindow     = 15 * time.Minute
	ipMaxFailures      = 5
	userBaseDelay      = 250 * time.Millisecond
	userMaxDelay       = 4 * time.Second
	maxThrottleEntries = 10000
)

type failures struct {
	times        []time.Time // within the window, oldest first
	blockedUntil time.Time
}

// prune drops failures older than the window and reports whether the entry
// holds nothing worth keeping.
func (f *failures) prune(now time.Time) bool {
	i := 0
	for i < len(f.times) && now.Sub(f.times[i]) >= throttleWindow {
		i++
	}
	f.times = f.times[i:]
	return len(f.times) == 0 && !now.Before(f.blockedUntil)
}

type throttle struct {
	now   func() time.Time
	mu    sync.Mutex
	ips   map[string]*failures
	users map[string]*failures
}

func newThrottle(now func() time.Time) *throttle {
	return &throttle{now: now, ips: map[string]*failures{}, users: map[string]*failures{}}
}

// blocked reports whether ip may not try to log in, and for how long.
func (t *throttle) blocked(ip string) (time.Duration, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f := t.ips[ip]
	if f == nil {
		return 0, false
	}
	now := t.now()
	if now.Before(f.blockedUntil) {
		return f.blockedUntil.Sub(now), true
	}
	return 0, false
}

// delay is how long a login for user waits before checking the password:
// doubling from 250 ms per recent failure, capped at 4 s.
func (t *throttle) delay(user string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	f := t.users[user]
	if f == nil {
		return 0
	}
	f.prune(t.now())
	n := len(f.times)
	if n == 0 {
		return 0
	}
	d := userBaseDelay
	for i := 1; i < n && d < userMaxDelay; i++ {
		d *= 2
	}
	return min(d, userMaxDelay)
}

// fail records a failed login.
func (t *throttle) fail(ip, user string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	f := t.entry(t.ips, ip, now)
	f.prune(now)
	f.times = append(f.times, now)
	if len(f.times) >= ipMaxFailures {
		f.blockedUntil = now.Add(throttleWindow)
	}
	u := t.entry(t.users, user, now)
	u.prune(now)
	u.times = append(u.times, now)
	if len(u.times) > ipMaxFailures*10 { // enough to keep the delay at its cap
		u.times = u.times[1:]
	}
}

// success forgets the failures of user and ip after a correct password.
func (t *throttle) success(ip, user string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.users, user)
	if f := t.ips[ip]; f != nil && !t.now().Before(f.blockedUntil) {
		delete(t.ips, ip)
	}
}

// entry returns the record for key, making room when the table is full:
// first by dropping stale records, then an arbitrary one, so memory stays
// bounded whatever an attacker sends.
func (t *throttle) entry(m map[string]*failures, key string, now time.Time) *failures {
	if f := m[key]; f != nil {
		return f
	}
	if len(m) >= maxThrottleEntries {
		for k, f := range m {
			if f.prune(now) {
				delete(m, k)
			}
		}
		for k := range m {
			if len(m) < maxThrottleEntries {
				break
			}
			delete(m, k)
		}
	}
	f := &failures{}
	m[key] = f
	return f
}
