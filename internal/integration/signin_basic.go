package integration

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Host-side HTTP Basic sign-in (ADR 0062). The host builds the
// Authorization header and adds it to requests to the connection's own origin
// only; integrations never see the password or the header. The credential
// gate and the refusal budget are the ones of the session sign-in: a refused
// password is not sent again until the secret changes or a Test signs in with
// it. Nothing in this file logs, and no error text carries a header or body.

// invalidBasicUser reports a user name RFC 7617 cannot carry: a ':' ends the
// user name, and a control character cannot be in a header.
func invalidBasicUser(user string) bool {
	return strings.ContainsFunc(user, func(r rune) bool { return r == ':' || r < 0x20 || r == 0x7f })
}

// connectionUser returns the value of the connection's user name field.
func connectionUser(userField string, options json.RawMessage) string {
	if userField == "" {
		return ""
	}
	var values map[string]json.RawMessage
	var user string
	if json.Unmarshal(options, &values) == nil {
		_ = json.Unmarshal(values[userField], &user)
	}
	return user
}

// CheckConnectionUser checks, when a connection is saved, the user name of an
// integration whose secret is Basic: no ':' and no control character
// (invalid_format at path.<userField>). Valid options for spec.Fields are
// assumed.
func CheckConnectionUser(spec *ConnectionSpec, options json.RawMessage, path string) []Problem {
	if spec != nil && spec.Secret != nil && spec.Secret.In == SecretInWSLogin {
		return checkWSLoginAddress(spec, options, path)
	}
	if spec == nil || spec.Secret == nil || spec.Secret.In != SecretInBasic || spec.Secret.UserField == "" {
		return nil
	}
	if invalidBasicUser(connectionUser(spec.Secret.UserField, options)) {
		return []Problem{{path + "." + spec.Secret.UserField, codeInvalidFormat}}
	}
	return nil
}

// basicAuth is what one fetch (or test) needs to sign in with HTTP Basic for
// a bound secret of kind "basic".
type basicAuth struct {
	store *signInStore
	key   string
	// origin is the origin the secret is bound to.
	origin string
	// header is the Authorization value; cred is its base64 part, looked for in
	// values (the echo check).
	header, cred string
	now          func() time.Time
	// forced is a Test with the saved secret: it sends even while a refusal
	// gate is closed (never a 429's: Basic has none), and its result updates it.
	forced bool
	// test is any Test: a request that does not end in a success stays counted
	// against the budget, and a worked one is cleared when the Test passes.
	test   bool
	budget *loginBudget

	mu sync.Mutex
	// signedIn: a request started by this Test, to see if the password is
	// right, was accepted.
	signedIn bool
	// accepted: this fetch or Test already saw the service accept the password
	// (a 2xx), so its other requests are not probes. It matters for a Test on a
	// connection no card uses, whose result is not stored.
	accepted bool
}

// newBasicAuth builds the Basic sign-in of connection conn with secret sec.
func newBasicAuth(integrationID string, spec SecretSpec, conn Connection, sec Secret, store *signInStore, now func() time.Time) (*basicAuth, error) {
	if o := conn.Origin; o == "" || o != sec.Origin {
		return nil, &Error{Code: CodeMissingSecret}
	}
	user := connectionUser(spec.UserField, conn.Options)
	if invalidBasicUser(user) {
		return nil, &Error{Code: CodeNotConfigured, Err: errors.New("the user name cannot go in a Basic header")}
	}
	keyed := conn
	keyed.SecretRev = sec.Rev
	cred := base64.StdEncoding.EncodeToString([]byte(user + ":" + sec.Value))
	return &basicAuth{
		store: store, key: SessionKey(integrationID, keyed), origin: conn.Origin,
		header: "Basic " + cred, cred: cred, now: now,
	}, nil
}

// testPassed tells the budget a Test worked, but only when a request this very
// Test sent to check the password was accepted: a Test that relied on a
// password already known to work proves nothing about the guesses before it.
func (b *basicAuth) testPassed() {
	b.mu.Lock()
	ok := b.signedIn
	b.mu.Unlock()
	if ok {
		b.budget.clear(b.origin, b.key)
	}
}

// basicTransport adds the Basic header to every request, and every redirect
// hop, whose origin is the one the secret is bound to (ADR 0062 Decision 4).
// Other requests go out as they are.
type basicTransport struct {
	base http.RoundTripper
	b    *basicAuth
}

func (t basicTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if o, ok := Origin(r.URL); !ok || o != t.b.origin {
		return t.base.RoundTrip(r)
	}
	probe, err := t.b.admit(r.Context())
	if err != nil {
		return nil, err
	}
	sent := r.Clone(r.Context())
	sent.Header.Set("Authorization", t.b.header)
	resp, err := t.base.RoundTrip(sent)
	status := 0
	if resp != nil {
		// The response points at the request the integration made, so the
		// header never reaches its code through resp.Request.
		resp.Request = r
		status = resp.StatusCode
	}
	t.b.finish(probe, status, err)
	return resp, err
}

// CloseIdleConnections passes http.Client.CloseIdleConnections through.
func (t basicTransport) CloseIdleConnections() {
	if c, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// admit says whether a request carrying the header may go out: the gate is
// open (a forced Test opens a refused password's) and, while the service has
// not yet accepted this password, one request at a time asks it, taking a
// slot of the origin's budget; the others wait for its answer. It returns the
// probe that request is, or nil when the password is already known to work.
func (b *basicAuth) admit(ctx context.Context) (*loginCall, error) {
	st := b.store
	for {
		st.mu.Lock()
		now := b.now()
		st.sweep(now)
		if g := st.gates[b.key]; g != nil {
			if now.Before(g.until) {
				st.mu.Unlock()
				return nil, g.err
			}
			if g.refused && !b.forced {
				st.mu.Unlock()
				return nil, &Error{Code: CodeUpstreamUnauthorized}
			}
		}
		if _, ok := st.verified[b.key]; ok || b.sawAccepted() {
			st.mu.Unlock()
			return nil, nil
		}
		call := st.flights[b.key]
		if call == nil {
			if !b.budget.reserve(b.origin, b.key, now) {
				st.mu.Unlock()
				if b.test {
					return nil, &Error{Code: CodeUpstreamRateLimited, Err: errors.New("too many wrong passwords")}
				}
				return nil, &Error{Code: CodeUpstreamUnauthorized, Err: errors.New("too many wrong passwords")}
			}
			call = &loginCall{done: make(chan struct{}), reserved: now}
			st.flights[b.key] = call
			st.mu.Unlock()
			return call, nil
		}
		st.mu.Unlock()
		select {
		case <-call.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (b *basicAuth) sawAccepted() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.accepted
}

// finish records how a request that carried the header ended: a 401 is a
// refusal and closes the gate; only a 2xx proves the password; any other
// answer (a 3xx, 403, 404, Transmission's 409, a 429, a 5xx, a network error)
// says nothing about it, and the probe's own slot is given back. probe is
// what admit returned.
func (b *basicAuth) finish(probe *loginCall, status int, err error) {
	kind := loginOther
	switch {
	case err != nil:
	case status == http.StatusUnauthorized:
		kind = loginRefused
	case status >= 200 && status < 300:
		kind = loginOK
	}
	st := b.store
	st.mu.Lock()
	defer st.mu.Unlock()
	now := b.now()
	keep := st.mayKeep(b.key, b.forced)
	switch kind {
	case loginOK:
		b.mu.Lock()
		b.accepted = true
		if probe != nil && b.test {
			b.signedIn = true
		}
		b.mu.Unlock()
		if probe != nil && !b.test {
			b.budget.clear(b.origin, b.key)
		}
		if keep {
			st.verified[b.key] = now
			delete(st.gates, b.key)
		}
	case loginRefused:
		// What this fetch or Test saw accepted is refused now: its next request
		// is a probe again.
		b.mu.Lock()
		b.accepted = false
		b.mu.Unlock()
		if probe == nil {
			// The password worked before and is refused now: it counts like any
			// other refusal.
			b.budget.reserve(b.origin, b.key, now)
		}
		if keep {
			g := st.gates[b.key]
			if g == nil {
				g = &gate{}
				st.gates[b.key] = g
			}
			g.refusals++
			g.refused = true
			delete(st.verified, b.key)
		}
	default:
		// Not a refusal and not a proof. A Test keeps the slot only after a
		// failure of its own (a network error, a 5xx, a 429); an answer that is
		// merely not a 2xx costs nothing.
		if probe != nil && (!b.test || err == nil && status < 500 && status != http.StatusTooManyRequests) {
			b.budget.release(b.origin, b.key, probe.reserved)
		}
	}
	if probe != nil {
		delete(st.flights, b.key)
		close(probe.done)
	}
}
