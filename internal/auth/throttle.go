package auth

import (
	"net/netip"
	"sync"
	"time"
)

// Login throttling (ADR 0013 Q4): 5 failures in 15 minutes from one IP block
// that IP for 15 minutes; failures for one username only slow its logins
// down, so nobody can lock the owner out by guessing their name.
//
// An attempt counts as a failure from the moment it starts (and is forgiven
// on success), and one IP may have only one attempt in progress, so parallel
// requests cannot get more than 5 password checks past the block.
//
// "One IP" is the key from ipKey: a global IPv6 address counts for its whole
// /64, since one attacker usually owns all of it (#32).
const (
	throttleWindow     = 15 * time.Minute
	ipMaxFailures      = 5
	userBaseDelay      = 250 * time.Millisecond
	userMaxDelay       = 4 * time.Second
	maxThrottleEntries = 10000
	busyRetry          = time.Second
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
	now      func() time.Time
	mu       sync.Mutex
	ips      map[string]*failures
	users    map[string]*failures
	inFlight map[string]bool // IPs with an attempt in progress
}

func newThrottle(now func() time.Time) *throttle {
	return &throttle{
		now: now, ips: map[string]*failures{}, users: map[string]*failures{},
		inFlight: map[string]bool{},
	}
}

// blocked reports whether ip may not try to log in, and for how long.
func (t *throttle) blocked(ip string) (time.Duration, bool) {
	ip = ipKey(ip)
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.blockedLocked(ip, t.now())
}

func (t *throttle) blockedLocked(ip string, now time.Time) (time.Duration, bool) {
	if f := t.ips[ip]; f != nil && now.Before(f.blockedUntil) {
		return f.blockedUntil.Sub(now), true
	}
	return 0, false
}

// outcome is how a login attempt ended.
type outcome int

const (
	attemptFailed    outcome = iota // wrong password: keep the counted failure
	attemptSucceeded                // right password: forget ip's and user's failures
	attemptCancelled                // password never checked (server busy): take the failure back
)

// begin starts a login attempt from ip for user ("" when the name is not a
// valid username, so junk names never fill the user table). The attempt is
// recorded as a failure right away and settled by done. It fails with a
// BlockedError while ip is blocked or already has an attempt in progress.
func (t *throttle) begin(ip, user string) (done func(outcome), err error) {
	ip = ipKey(ip)
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	if retry, blocked := t.blockedLocked(ip, now); blocked {
		return nil, &BlockedError{RetryAfter: retry}
	}
	if t.inFlight[ip] {
		return nil, &BlockedError{RetryAfter: busyRetry}
	}
	t.failLocked(ip, user, now)
	t.inFlight[ip] = true
	return func(o outcome) {
		t.mu.Lock()
		defer t.mu.Unlock()
		delete(t.inFlight, ip)
		switch o {
		case attemptSucceeded:
			// ip was not blocked when the attempt began, so any block now is
			// the one this attempt's pre-counted failure set.
			delete(t.ips, ip)
			delete(t.users, user)
		case attemptCancelled:
			if f := t.ips[ip]; f != nil {
				f.times = removeTime(f.times, now)
				if len(f.times) < ipMaxFailures {
					f.blockedUntil = time.Time{}
				}
			}
			if f := t.users[user]; f != nil && user != "" {
				f.times = removeTime(f.times, now)
			}
		}
	}, nil
}

// removeTime drops one occurrence of at, searching from the newest.
func removeTime(times []time.Time, at time.Time) []time.Time {
	for i := len(times) - 1; i >= 0; i-- {
		if times[i].Equal(at) {
			return append(times[:i], times[i+1:]...)
		}
	}
	return times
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

// fail records a failed login (tests; logins use begin).
func (t *throttle) fail(ip, user string) {
	ip = ipKey(ip)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.failLocked(ip, user, t.now())
}

func (t *throttle) failLocked(ip, user string, now time.Time) {
	if f := t.entry(t.ips, ip, now); f != nil {
		f.prune(now)
		f.times = append(f.times, now)
		if len(f.times) >= ipMaxFailures {
			f.blockedUntil = now.Add(throttleWindow)
		}
	}
	if user == "" {
		return
	}
	if u := t.entry(t.users, user, now); u != nil {
		u.prune(now)
		u.times = append(u.times, now)
		if len(u.times) > ipMaxFailures*10 { // enough to keep the delay at its cap
			u.times = u.times[1:]
		}
	}
}

// success forgets the failures of user and ip after a correct password.
func (t *throttle) success(ip, user string) {
	ip = ipKey(ip)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.successLocked(ip, user)
}

func (t *throttle) successLocked(ip, user string) {
	delete(t.users, user)
	if f := t.ips[ip]; f != nil && !t.now().Before(f.blockedUntil) {
		delete(t.ips, ip)
	}
}

// entry returns the record for key, making room when the table is full by
// dropping stale records, then unblocked ones; a blocked IP is never
// forgotten early. If every record is a live block it returns nil and the
// failure is not recorded, so memory stays bounded whatever an attacker sends.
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
		for k, f := range m {
			if len(m) < maxThrottleEntries {
				break
			}
			if !now.Before(f.blockedUntil) {
				delete(m, k)
			}
		}
		if len(m) >= maxThrottleEntries {
			return nil
		}
	}
	f := &failures{}
	m[key] = f
	return f
}

// ipKey is the throttle key for a client address (#32, option C): IPv4
// (also IPv4-mapped IPv6) and private or local IPv6 (ULA fc00::/7,
// link-local, loopback) count per address, so devices reaching NaviDock
// over those keep separate budgets; any other IPv6 address counts for its
// /64 (LAN devices using global addresses share it). IPv6 that embeds an
// IPv4 client (NAT64/SIIT, 6to4) counts as that IPv4 address, so a
// translator in front of NaviDock does not put every IPv4 visitor in one
// /64. Text that is not an address is its own key.
func ipKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap().WithZone("")
	if v4, ok := embeddedIPv4(a); ok {
		a = v4
	}
	if a.Is4() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLoopback() {
		return a.String()
	}
	return netip.PrefixFrom(a, 64).Masked().String()
}

// Prefixes of IPv6 addresses that carry an IPv4 client address.
var (
	nat64WellKnown = netip.MustParsePrefix("64:ff9b::/96")   // RFC 6052, last 32 bits
	nat64Local     = netip.MustParsePrefix("64:ff9b:1::/48") // RFC 8215, last 32 bits
	sixToFour      = netip.MustParsePrefix("2002::/16")      // RFC 3056, bits 16-47
)

// embeddedIPv4 returns the IPv4 address that a NAT64 or 6to4 address carries.
func embeddedIPv4(a netip.Addr) (netip.Addr, bool) {
	if !a.Is6() {
		return netip.Addr{}, false
	}
	b := a.As16()
	switch {
	case nat64WellKnown.Contains(a), nat64Local.Contains(a):
		return netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}), true
	case sixToFour.Contains(a):
		return netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}), true
	}
	return netip.Addr{}, false
}
