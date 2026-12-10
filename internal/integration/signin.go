package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Host-side sign-in with a password (ADR 0062). The host logs in to the
// connection's own origin, keeps the session in memory and sends it back to
// that origin only; integrations never see the password or the session.
// Nothing in this file logs, and no error text carries a header, a body or a
// cookie.

// Sign-in limits (ADR 0062 Decisions 2, 3 and 5).
const (
	// sessionIdle drops a session that was not used for this long.
	sessionIdle = time.Hour
	// minLoginInterval is the shortest time between two logins of one session key.
	minLoginInterval = time.Minute
	// minRetryAfter and maxRetryAfter clamp a 429's Retry-After.
	minRetryAfter = 5 * time.Minute
	maxRetryAfter = time.Hour
	// maxSessionValue is the longest session value taken from a login answer.
	maxSessionValue = 512
	// maxLoginBody is how much of a login answer is read before it is dropped.
	maxLoginBody = 4096
	// refusalBudget logins per origin may end without a success (a refusal, or
	// a Test that did not work) within refusalWindow before nothing more is
	// sent, until one works (ADR 0062 Decision 5). The window slides: a spent
	// slot is free again refusalWindow after it was taken. It stays under
	// qBittorrent's default ban at 5 wrong passwords.
	refusalBudget = 4
	refusalWindow = 2 * time.Hour
	// gateForget is how long after a wait (a 429's) ended its key is forgotten.
	gateForget = 6 * time.Hour
)

// errLoginTooSoon is returned when a login would come less than a minute
// after a successful one of the same key.
var errLoginTooSoon = &Error{Code: CodeUpstreamUnauthorized, Err: errors.New("signing in again too soon")}

// SessionKey identifies one session: the integration, the connection, its
// origin, whether it skips certificate checks, the revision of its secret and
// its options (the user name and the address are options). Any change is
// another key, so a session of the old connection can no longer be reached
// (ADR 0062 Decision 2). conn.SecretRev is the secret's revision.
func SessionKey(integrationID string, conn Connection) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00%t\x00%s\x00", integrationID, conn.ID, conn.Origin, conn.InsecureTLS, conn.SecretRev)
	h.Write(compact(conn.Options))
	return hex.EncodeToString(h.Sum(nil))
}

type session struct {
	// name is the cookie name or the header name the session is sent under.
	name, value string
	// extra is the value of the spec's extra header ("" when the login gave none).
	extra    string
	lastUsed time.Time
	// out is how to log the session out; nil when the spec has no logout.
	out *logoutTarget
	// used: a request already got this stored session. fresh is set only on the
	// copy a request gets the first time (the login's own result): an "expired"
	// answer to it is a storm sign (see expiredStraight).
	used, fresh bool
}

// gate is the credential gate of one session key (ADR 0062 Decision 3). A
// refused password closes it until the secret changes (another key), a Test
// signs in with it, or the process restarts; a 429 closes it for a while.
type gate struct {
	refusals int
	// refused: the saved password was refused; only a forced Test opens it.
	refused bool
	// until is the end of a 429's wait, which a forced Test does not shorten.
	until time.Time
	// err is what a request fails with during that wait.
	err *Error
}

type loginCall struct {
	done chan struct{}
	sess *session
	err  error
	// reserved is the time of the budget slot the login holds.
	reserved time.Time
}

// lastLogin is the last login of a key: when it started and how it ended.
type lastLogin struct {
	at   time.Time
	kind loginKind
	err  error
}

// signInStore holds the sessions and gates. It lives in memory only: not in
// secrets.json, not in the cache key, not in any value, log or answer.
type signInStore struct {
	mu        sync.Mutex
	sessions  map[string]*session
	gates     map[string]*gate
	flights   map[string]*loginCall
	lastLogin map[string]lastLogin
	// verified are the Basic keys whose password the service accepted, and when
	// it last did (signin_basic.go).
	verified map[string]time.Time
	// live are the keys of the connections cards use now, as of the last
	// retain; nil before the first one.
	live map[string]bool
	// logouts frees sessions the store drops while the service may hold them.
	logouts *logoutQueue
	// straight counts, per key, the fresh sessions in a row that the service
	// called expired on their first request.
	straight map[string]int
}

func newSignInStore() *signInStore {
	return &signInStore{
		sessions:  map[string]*session{},
		gates:     map[string]*gate{},
		flights:   map[string]*loginCall{},
		lastLogin: map[string]lastLogin{},
		logouts:   newLogoutQueue(),
		verified:  map[string]time.Time{},
		straight:  map[string]int{},
	}
}

// retain forgets the sessions, gates and login times of keys not in live.
func (s *signInStore) retain(live map[string]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live = maps.Clone(live)
	for k, v := range s.sessions {
		if !live[k] {
			s.logouts.send(v)
			delete(s.sessions, k)
		}
	}
	for k := range s.gates {
		if !live[k] {
			delete(s.gates, k)
		}
	}
	for k := range s.straight {
		if !live[k] {
			delete(s.straight, k)
		}
	}
	for k := range s.lastLogin {
		if !live[k] {
			delete(s.lastLogin, k)
		}
	}
	for k := range s.verified {
		if !live[k] {
			delete(s.verified, k)
		}
	}
}

// sweep drops sessions unused for sessionIdle, waits that ended long ago and
// login times older than the minimum interval. s.mu is held.
func (s *signInStore) sweep(now time.Time) {
	for k, v := range s.sessions {
		if now.Sub(v.lastUsed) > sessionIdle {
			s.logouts.send(v)
			delete(s.sessions, k)
		}
	}
	for k, at := range s.verified {
		if now.Sub(at) > sessionIdle {
			delete(s.verified, k)
		}
	}
	for k, g := range s.gates {
		if !g.refused && now.Sub(g.until) > gateForget {
			delete(s.gates, k)
		}
	}
	for k, l := range s.lastLogin {
		if s.flights[k] == nil && now.Sub(l.at) >= minLoginInterval {
			delete(s.lastLogin, k)
		}
	}
}

// mayKeep says whether the outcome of a login of key may be stored: not for a
// key no card uses any more, and a forced Test only for a key a card uses (its
// connection may be a draft). s.mu is held.
func (s *signInStore) mayKeep(key string, forced bool) bool {
	if forced {
		return s.live[key]
	}
	return s.live == nil || s.live[key]
}

// loginBudget is the refusal budget of ADR 0062 Decision 5, one per bound
// origin, shared by the cards' sign-ins and every Test. A slot is taken before
// a login is sent and given back only when the login worked (or, for a card,
// ended in something that is not a refusal), so logins in parallel cannot
// pass it. Each slot remembers the credential (session key) that took it: a
// success clears only the refusals of that same credential, never another
// service's on the same origin, while the limit stays per origin.
type loginBudget struct {
	mu    sync.Mutex
	spent map[string][]slot
}

type slot struct {
	at  time.Time
	key string
}

func newLoginBudget() *loginBudget { return &loginBudget{spent: map[string][]slot{}} }

// reserve takes a slot of origin for key at now; false when none is left.
func (b *loginBudget) reserve(origin, key string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	// Origins with nothing left in the window are forgotten, so Tests naming
	// many origins cannot grow the map.
	for o, taken := range b.spent {
		if kept := slices.DeleteFunc(taken, func(t slot) bool { return now.Sub(t.at) >= refusalWindow }); len(kept) == 0 {
			delete(b.spent, o)
		} else {
			b.spent[o] = kept
		}
	}
	taken := b.spent[origin]
	if len(taken) >= refusalBudget {
		return false
	}
	b.spent[origin] = append(taken, slot{now, key})
	return true
}

// release gives back the slot key took at at.
func (b *loginBudget) release(origin, key string, at time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	taken := b.spent[origin]
	if i := slices.IndexFunc(taken, func(t slot) bool { return t.key == key && t.at.Equal(at) }); i >= 0 {
		b.spent[origin] = slices.Delete(taken, i, i+1)
	}
}

// clear forgets what key spent at origin: its credential worked.
func (b *loginBudget) clear(origin, key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if kept := slices.DeleteFunc(b.spent[origin], func(t slot) bool { return t.key == key }); len(kept) == 0 {
		delete(b.spent, origin)
	} else {
		b.spent[origin] = kept
	}
}

// signIn is what one fetch (or test) needs to sign in and keep a session for
// a bound secret of kind "session".
type signIn struct {
	store *signInStore
	key   string
	// origin is the origin the secret is bound to; loginURL is on it.
	origin   string
	loginURL string
	// logoutURL is the address of the logout request, "" without a logout.
	logoutURL string
	user      string
	password  string
	spec      SessionSpec
	now       func() time.Time
	// forced is a Test with the saved secret: it signs in even while a refusal
	// gate is closed (never a 429's), and its result updates the gate.
	forced bool
	// test is any Test: a login that does not end in a success stays counted
	// against the budget, and a worked login is cleared when the Test passes.
	test   bool
	budget *loginBudget
	// typed: a Test with a secret that is not saved yet; its store is its own
	// and its session is logged out when the Test ends.
	typed bool

	mu sync.Mutex
	// orphans are sessions a Test got that no store kept: logged out when it ends.
	orphans []*session
	// finished: the Test ended; a login still in flight logs its own session out.
	finished bool
	// signedIn: a login started by this sign-in was accepted.
	signedIn bool
	// seen are the session values this fetch sent, for the echo check.
	seen []string
}

// newSignIn builds the sign-in of a bound session secret of connection conn:
// the login address is the connection's typed address plus the manifest's
// constant path, and must have the bound origin.
func newSignIn(integrationID string, spec SecretSpec, conn Connection, sec Secret, store *signInStore, now func() time.Time) (*signIn, error) {
	if spec.Session == nil {
		return nil, &Error{Code: CodeNotConfigured, Err: errors.New("session secret without a session")}
	}
	base := conn.URL
	if base == "" {
		base = conn.Origin
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return nil, &Error{Code: CodeNotConfigured, Err: errors.New("no address to sign in at")}
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	prefix := strings.TrimRight(u.Path, "/")
	u.Path = prefix + spec.Session.Login.Path
	u.RawPath = ""
	if o, ok := Origin(u); !ok || o != conn.Origin || o != sec.Origin {
		return nil, &Error{Code: CodeMissingSecret}
	}
	loginURL, logoutURL := u.String(), ""
	if spec.Session.Logout != nil {
		u.Path = prefix + spec.Session.Logout.Path
		logoutURL = u.String()
	}
	var user string
	if spec.UserField != "" {
		var values map[string]json.RawMessage
		if json.Unmarshal(conn.Options, &values) == nil {
			_ = json.Unmarshal(values[spec.UserField], &user)
		}
	}
	keyed := conn
	keyed.SecretRev = sec.Rev
	return &signIn{
		store: store, key: SessionKey(integrationID, keyed), origin: conn.Origin,
		loginURL: loginURL, logoutURL: logoutURL, user: user, password: sec.Value, spec: *spec.Session, now: now,
	}, nil
}

// values returns the session values sent so far (for the echo check).
func (s *signIn) values() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.seen)
}

func (s *signIn) noteSent(value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains(s.seen, value) {
		s.seen = append(s.seen, value)
	}
}

// signInTransport adds the session to every request, and every redirect hop,
// whose origin is the one the secret is bound to, signing in first when there
// is none. Requests to other origins go out as they are, and no answer keeps
// a Set-Cookie header: the clients have no cookie jar and a session is taken
// only from the host's own login (ADR 0062 Decisions 2 and 4).
type signInTransport struct {
	base http.RoundTripper
	s    *signIn
}

func (t signInTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if o, ok := Origin(r.URL); !ok || o != t.s.origin {
		resp, err := t.base.RoundTrip(r)
		stripSetCookie(resp)
		return resp, err
	}
	sess, err := t.s.acquire(r.Context(), t.base)
	if err != nil {
		return nil, err
	}
	resp, err := t.send(r, sess)
	if err != nil {
		return resp, err
	}
	if !t.expired(resp) {
		if sess.fresh {
			t.s.expiredStraight(sess, false)
		}
		return resp, nil
	}
	if sess.fresh && t.s.expiredStraight(sess, true) {
		return resp, nil // a login storm: the gate is closed, the answer goes on as it is
	}
	// The session was refused: sign in once more and repeat the request once,
	// when it can be sent again.
	body, again := replayBody(r)
	if !again {
		// The request cannot be sent again, but the session is refused: the next
		// request signs in.
		t.s.drop(sess)
		return resp, nil
	}
	t.s.drop(sess)
	next, err := t.s.acquire(r.Context(), t.base)
	switch {
	case errors.Is(err, errLoginTooSoon):
		return resp, nil // the answer goes to the integration as it is
	case err != nil:
		_ = resp.Body.Close()
		return nil, err
	}
	_ = resp.Body.Close()
	r2 := r.Clone(r.Context())
	r2.Body = body
	resp2, err := t.send(r2, next)
	if err == nil && next.fresh {
		t.s.expiredStraight(next, t.expired(resp2))
	}
	return resp2, err
}

// expired says whether the service called the session of resp expired.
func (t signInTransport) expired(resp *http.Response) bool {
	return slices.Contains(t.s.spec.Expired, resp.StatusCode) || expiredByBody(resp, t.s.spec.ExpiredBody)
}

// maxStraightExpired is how many fresh sessions in a row may be called expired
// on their first request before it counts as a refusal.
const maxStraightExpired = 2

// expiredStraight records how a fresh session's first request went. Two in a
// row called "expired" (the login gives a session the service rejects at once,
// or the extra token is missing) close the gate like a refused password, so the
// budget of ADR 0062 applies and NaviDock stops signing in every minute; the
// session is dropped and logged out. It reports whether the gate was closed.
func (s *signIn) expiredStraight(sess session, expired bool) bool {
	st := s.store
	st.mu.Lock()
	defer st.mu.Unlock()
	if !expired {
		delete(st.straight, s.key)
		return false
	}
	st.straight[s.key]++
	if st.straight[s.key] < maxStraightExpired {
		return false
	}
	delete(st.straight, s.key)
	if cur := st.sessions[s.key]; cur != nil && cur.name == sess.name && cur.value == sess.value {
		st.logouts.send(cur)
		delete(st.sessions, s.key)
	}
	if st.mayKeep(s.key, s.forced) {
		g := st.gates[s.key]
		if g == nil {
			g = &gate{}
			st.gates[s.key] = g
		}
		g.refusals++
		g.refused = true
		s.budget.reserve(s.origin, s.key, s.now())
	}
	return true
}

// send sends r with the session; the response points at r, the integration's
// own request, which never carried the session.
func (t signInTransport) send(r *http.Request, sess session) (*http.Response, error) {
	sent := r.Clone(r.Context())
	if t.s.spec.Send.In == "header" {
		setSessionHeader(sent.Header, sess.name, sess.value)
	} else {
		sent.Header.Set("Cookie", sess.name+"="+sess.value)
	}
	if sess.extra != "" && t.s.spec.Extra != nil {
		setSessionHeader(sent.Header, t.s.spec.Extra.Header, sess.extra)
		t.s.noteSent(sess.extra)
	}
	if t.s.spec.Referer {
		sent.Header.Set("Referer", t.s.origin+"/")
		sent.Header.Set("Origin", t.s.origin)
	}
	t.s.noteSent(sess.value)
	resp, err := t.base.RoundTrip(sent)
	if resp != nil {
		resp.Request = r
		stripSetCookie(resp)
	}
	return resp, err
}

// CloseIdleConnections passes http.Client.CloseIdleConnections through.
func (t signInTransport) CloseIdleConnections() {
	if c, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

func stripSetCookie(resp *http.Response) {
	if resp != nil {
		resp.Header.Del("Set-Cookie")
	}
}

// replayBody returns a fresh body for sending r again, and false when r
// cannot be sent again.
func replayBody(r *http.Request) (io.ReadCloser, bool) {
	if r.Body == nil || r.Body == http.NoBody {
		return nil, true
	}
	if r.GetBody == nil {
		return nil, false
	}
	b, err := r.GetBody()
	return b, err == nil
}

// drop forgets sess if it is still the session of the key.
func (s *signIn) drop(sess session) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	if cur := s.store.sessions[s.key]; cur != nil && cur.name == sess.name && cur.value == sess.value {
		delete(s.store.sessions, s.key)
	}
}

// acquire returns the session of the key: the stored one, the result of the
// login another request already started, or the result of one it starts. At
// most one login per key is in flight; the others wait for it, each inside
// its own deadline.
func (s *signIn) acquire(ctx context.Context, base http.RoundTripper) (session, error) {
	st := s.store
	st.mu.Lock()
	now := s.now()
	st.sweep(now)
	if cur := st.sessions[s.key]; cur != nil {
		cur.lastUsed = now
		out := *cur
		out.fresh = !cur.used
		cur.used = true
		st.mu.Unlock()
		return out, nil
	}
	call := st.flights[s.key]
	if call == nil {
		if err := s.mayLogin(now); err != nil {
			st.mu.Unlock()
			return session{}, err
		}
		call = &loginCall{done: make(chan struct{}), reserved: now}
		st.flights[s.key] = call
		st.lastLogin[s.key] = lastLogin{at: now}
		// The login outlives the request that started it: the waiters share
		// its result, so one caller's cancellation must not fail the others.
		go s.runLogin(base, call) //nolint:gosec // G118: deliberately detached

	}
	st.mu.Unlock()
	select {
	case <-call.done:
	case <-ctx.Done():
		return session{}, ctx.Err()
	}
	if call.err != nil {
		return session{}, call.err
	}
	return *call.sess, nil
}

// mayLogin says whether a login may be sent now, and takes its budget slot:
// the gate is open (a forced Test opens a refused password's, not a 429's), the last
// login was over a minute ago (a forced Test may follow one that failed) and
// the origin's budget has a slot. A failed last login answers with its own
// error: a network error is not a wrong password. st.mu is held.
func (s *signIn) mayLogin(now time.Time) error {
	if g := s.store.gates[s.key]; g != nil {
		if now.Before(g.until) {
			return g.err
		}
		if g.refused && !s.forced {
			return &Error{Code: CodeUpstreamUnauthorized}
		}
	}
	if last, ok := s.store.lastLogin[s.key]; ok && now.Before(last.at.Add(minLoginInterval)) &&
		(last.kind == loginOK || !s.forced) {
		if last.kind != loginOK && last.err != nil {
			return last.err
		}
		return errLoginTooSoon
	}
	if !s.budget.reserve(s.origin, s.key, now) {
		if s.test {
			return &Error{Code: CodeUpstreamRateLimited, Err: errors.New("too many wrong passwords")}
		}
		return &Error{Code: CodeUpstreamUnauthorized, Err: errors.New("too many wrong passwords")}
	}
	return nil
}

// loginKind is how a login ended.
type loginKind int

const (
	loginOK loginKind = iota
	loginRefused
	loginRateLimited
	loginOther
)

// runLogin signs in, stores the session or closes the gate, and wakes the
// requests waiting for it. It runs on its own deadline, not the caller's, so
// one request giving up does not fail the others.
func (s *signIn) runLogin(base http.RoundTripper, call *loginCall) {
	ctx, cancel := context.WithTimeout(context.Background(), phaseTimeout)
	defer cancel()
	sess, kind, wait, err := s.login(ctx, base)

	st := s.store
	st.mu.Lock()
	defer st.mu.Unlock()
	now := s.now()
	keep := st.mayKeep(s.key, s.forced)
	switch kind {
	case loginOK:
		if s.test {
			s.mu.Lock()
			s.signedIn = true
			s.mu.Unlock()
		} else {
			s.budget.clear(s.origin, s.key)
		}
		sess.lastUsed = now
		// A Test that already ended (its caller went away mid-login) has no one
		// left to log the session out, and its typed store is thrown away.
		s.mu.Lock()
		ended := s.finished
		if s.test && !ended && !keep {
			// No store keeps it: the Test logs it out when it ends.
			s.orphans = append(s.orphans, sess)
		}
		s.mu.Unlock()
		switch {
		case keep && (!s.typed || !ended):
			st.sessions[s.key] = sess
			delete(st.gates, s.key)
		case s.test && !ended:
		default:
			// Nothing will keep the session: free it now.
			st.logouts.send(sess)
		}
		// The waiters get their own copy: the stored session is written
		// (lastUsed) under st.mu, and they read theirs without it.
		sess.used = true
		result := *sess
		result.fresh = true
		call.sess = &result
	case loginRefused:
		if keep {
			g := st.gates[s.key]
			if g == nil {
				g = &gate{}
				st.gates[s.key] = g
			}
			g.refusals++
			g.refused = true
		}
	case loginRateLimited:
		if keep {
			g := st.gates[s.key]
			if g == nil {
				g = &gate{}
				st.gates[s.key] = g
			}
			g.until = now.Add(min(max(wait, minRetryAfter), maxRetryAfter))
			g.err = &Error{Code: CodeUpstreamRateLimited, Status: http.StatusTooManyRequests}
		}
		if !s.test {
			s.budget.release(s.origin, s.key, call.reserved)
		}
	default:
		if !s.test {
			s.budget.release(s.origin, s.key, call.reserved)
		}
	}
	if l, ok := st.lastLogin[s.key]; ok {
		st.lastLogin[s.key] = lastLogin{at: l.at, kind: kind, err: err}
	}
	call.err = err
	delete(st.flights, s.key)
	close(call.done)
}

// testPassed tells the budget a Test worked, but only when a login this very
// Test sent was accepted: a Test that reused a stored session proves nothing
// about the password a wrong guess is compared with.
func (s *signIn) testPassed() {
	s.mu.Lock()
	ok := s.signedIn
	s.mu.Unlock()
	if ok {
		s.budget.clear(s.origin, s.key)
	}
}

// login sends the login request below the redirect logic: a 3xx answer is a
// failed login, never followed. The password is only in the body.
func (s *signIn) login(ctx context.Context, base http.RoundTripper) (sess *session, kind loginKind, wait time.Duration, err error) {
	l := s.spec.Login
	body, contentType, err := loginBody(l, s.user, s.password)
	if err != nil {
		return nil, loginOther, 0, &Error{Code: CodeNotConfigured}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.loginURL, strings.NewReader(body))
	if err != nil {
		return nil, loginOther, 0, &Error{Code: CodeNotConfigured}
	}
	req.Header.Set("Content-Type", contentType)
	if s.spec.Referer {
		req.Header.Set("Referer", s.origin+"/")
		req.Header.Set("Origin", s.origin)
	}
	resp, err := base.RoundTrip(req)
	if err != nil {
		// A transport error: not a refusal, and not counted.
		return nil, loginOther, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	var answer []byte
	readAnswer := s.spec.Value.From == "json" || l.Success != nil || s.spec.Extra != nil
	if readAnswer {
		answer, _ = io.ReadAll(io.LimitReader(resp.Body, maxJSONLoginBody+1))
	} else {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxLoginBody))
	}
	switch st := resp.StatusCode; {
	case st == http.StatusOK || st == http.StatusNoContent:
		// A service that answers 200 to a wrong password says so in the body: the
		// status alone is not a sign-in (ADR 0081).
		if m := l.Success; m != nil {
			if got, ok := jsonScalarAt(answer, m.Pointer); !ok || got != m.Equals {
				return nil, loginRefused, 0, &Error{Code: CodeUpstreamUnauthorized}
			}
		}
		var extra string
		if x := s.spec.Extra; x != nil {
			extra, _ = jsonSessionValue(answer, x.Pointer)
		}
		if s.spec.Value.From == "json" {
			// A missing, null, non-string, malformed or oversized session id is a
			// refusal, as a login without a cookie is (ADR 0069).
			value, ok := jsonSessionValue(answer, s.spec.Value.Pointer)
			if !ok {
				return nil, loginRefused, 0, &Error{Code: CodeUpstreamUnauthorized}
			}
			return &session{name: s.spec.Send.Name, value: value, extra: extra, out: s.logoutTarget(base, value, extra)}, loginOK, 0, nil
		}
		name, value, found, ok := sessionCookie(resp.Header.Values("Set-Cookie"), s.spec.Value.Names)
		switch {
		case !found:
			// qBittorrent before 5.2 answers 200 to a wrong password, without a cookie.
			return nil, loginRefused, 0, &Error{Code: CodeUpstreamUnauthorized}
		case !ok:
			return nil, loginOther, 0, &Error{Code: CodeInvalidResponse, Err: errors.New("malformed session value")}
		}
		return &session{name: name, value: value, extra: extra, out: s.logoutTarget(base, value, extra)}, loginOK, 0, nil
	case st >= 300 && st < 400:
		return nil, loginOther, 0, &Error{Code: CodeInvalidResponse, Err: errors.New("login answered with a redirect")}
	case st == http.StatusUnauthorized || st == http.StatusForbidden || slices.Contains(l.Refused, st):
		return nil, loginRefused, 0, &Error{Code: CodeUpstreamUnauthorized, Status: st}
	case st == http.StatusTooManyRequests:
		return nil, loginRateLimited, retryAfter(resp.Header.Get("Retry-After"), s.now()),
			&Error{Code: CodeUpstreamRateLimited, Status: st}
	}
	return nil, loginOther, 0, &Error{Code: CodeUpstreamStatus, Status: resp.StatusCode}
}

// retryAfter reads a Retry-After header (seconds or an HTTP date); 0 when it
// is neither. The caller clamps it.
func retryAfter(h string, now time.Time) time.Duration {
	h = strings.TrimSpace(h)
	if n, err := strconv.ParseInt(h, 10, 32); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		return max(t.Sub(now), 0)
	}
	return 0
}

// sessionCookie finds the first Set-Cookie whose name is in names (exact, or a
// prefix ending in "*"). found is false when none matches; ok is false when
// the one found is malformed: a name or a value of 1–512 characters made of
// visible ASCII without spaces, ';' or ','.
func sessionCookie(lines []string, names []string) (name, value string, found, ok bool) {
	for _, line := range lines {
		pair, _, _ := strings.Cut(line, ";")
		n, v, hasValue := strings.Cut(pair, "=")
		n, v = strings.TrimSpace(n), strings.TrimSpace(v)
		if !hasValue || !slices.ContainsFunc(names, func(want string) bool {
			if prefix, isPrefix := strings.CutSuffix(want, "*"); isPrefix {
				return strings.HasPrefix(n, prefix)
			}
			return n == want
		}) {
			continue
		}
		if !queryName.MatchString(n) || len(v) < 1 || len(v) > maxSessionValue ||
			strings.ContainsFunc(v, func(r rune) bool { return r <= ' ' || r > '~' || r == ';' || r == ',' }) {
			return "", "", true, false
		}
		return n, v, true, true
	}
	return "", "", false, false
}
