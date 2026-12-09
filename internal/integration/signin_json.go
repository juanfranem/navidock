package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The JSON login, the session in a header and the logout of ADR 0069. As in
// signin.go, nothing here logs and no error text carries the password or a
// session.

const (
	// maxJSONLoginBody is how much of a JSON login answer is read.
	maxJSONLoginBody = 64 << 10
	// maxLogouts is how many logouts may be in flight in one process; one more
	// is skipped and the session expires on the service.
	maxLogouts = 4
	// logoutTimeout bounds one logout request.
	logoutTimeout = 5 * time.Second
)

// loginBody builds the body of a login: a form, or a JSON object whose only
// members are the password and, when the secret has a user name, the user.
func loginBody(l SessionLogin, user, password string) (body, contentType string, err error) {
	if l.Body != "json" {
		form := url.Values{l.Password: {password}}
		if l.User != "" {
			form.Set(l.User, user)
		}
		return form.Encode(), "application/x-www-form-urlencoded", nil
	}
	members := map[string]string{l.Password: password}
	if l.User != "" {
		members[l.User] = user
	}
	b, err := json.Marshal(members)
	if err != nil {
		return "", "", err
	}
	return string(b), "application/json", nil
}

// jsonSessionValue reads the string pointer names in a login answer and
// checks it as a session value (1 to 512 bytes of visible ASCII without
// spaces, ';' or ','). ok is false for a missing, null, non-string, malformed
// or oversized value.
func jsonSessionValue(answer []byte, pointer string) (string, bool) {
	if len(answer) == 0 || len(answer) > maxJSONLoginBody {
		return "", false
	}
	var v any
	if err := json.Unmarshal(answer, &v); err != nil || !strings.HasPrefix(pointer, "/") {
		return "", false
	}
	for tok := range strings.SplitSeq(pointer[1:], "/") {
		tok = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
		switch c := v.(type) {
		case map[string]any:
			next, found := c[tok]
			if !found {
				return "", false
			}
			v = next
		case []any:
			i, err := strconv.Atoi(tok)
			if err != nil || i < 0 || i >= len(c) || strconv.Itoa(i) != tok {
				return "", false
			}
			v = c[i]
		default:
			return "", false
		}
	}
	s, ok := v.(string)
	if !ok || !validSessionValue(s) {
		return "", false
	}
	return s, true
}

// validSessionValue: 1 to maxSessionValue bytes of visible ASCII without
// spaces, ';' or ','.
func validSessionValue(v string) bool {
	return len(v) >= 1 && len(v) <= maxSessionValue &&
		!strings.ContainsFunc(v, func(r rune) bool { return r <= ' ' || r > '~' || r == ';' || r == ',' })
}

// setSessionHeader sets the session header, replacing any header of that name
// the integration set, whatever its spelling.
func setSessionHeader(h http.Header, name, value string) {
	for k := range h {
		if strings.EqualFold(k, name) {
			delete(h, k)
		}
	}
	h.Set(name, value)
}

// logoutTarget is what the host needs to log one session out: the address
// (on the origin that issued it), how the session is sent, and the transport
// that logged it in (the connection's outbound rules and TLS choice).
type logoutTarget struct {
	url, origin string
	cookie      bool
	name, value string
	base        http.RoundTripper
}

// logoutTarget returns how to log the session value out, nil when the spec
// has no logout.
func (s *signIn) logoutTarget(base http.RoundTripper, value string) *logoutTarget {
	if s.logoutURL == "" {
		return nil
	}
	return &logoutTarget{
		url: s.logoutURL, origin: s.origin, cookie: s.spec.Send.In != "header",
		name: s.spec.Send.Name, value: value, base: base,
	}
}

// logoutQueue sends logouts: best effort, never retried, never waited for by
// a fetch, at most maxLogouts at a time.
type logoutQueue struct {
	slots chan struct{}
	wg    sync.WaitGroup
}

func newLogoutQueue() *logoutQueue { return &logoutQueue{slots: make(chan struct{}, maxLogouts)} }

// send logs sess out in its own goroutine; it never blocks. A logout that
// would be one too many is skipped: the session expires on the service.
func (q *logoutQueue) send(sess *session) {
	if sess == nil || sess.out == nil {
		return
	}
	select {
	case q.slots <- struct{}{}:
	default:
		return
	}
	out, name, value := sess.out, sess.name, sess.value
	q.wg.Add(1)
	go func() {
		defer q.wg.Done()
		defer func() { <-q.slots }()
		sendLogout(out, name, value)
	}()
}

// sendLogout sends DELETE to the logout address, only to the origin that
// issued the session. The base transport applies the outbound rules (a
// blocked address is never dialled) and does not follow redirects; the
// answer is closed unread.
func sendLogout(t *logoutTarget, name, value string) {
	u, err := url.Parse(t.url)
	if err != nil {
		return
	}
	if o, ok := Origin(u); !ok || o != t.origin {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), logoutTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, t.url, http.NoBody)
	if err != nil {
		return
	}
	if t.cookie {
		req.Header.Set("Cookie", name+"="+value)
	} else {
		req.Header.Set(name, value)
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}

// finish ends a Test: it logs out the session of a typed secret (the store is
// the Test's own) and any session no store kept. The saved session of a
// connection stays, as it belongs to the cards.
func (s *signIn) finish() {
	s.mu.Lock()
	s.finished = true
	orphans := s.orphans
	s.orphans = nil
	s.mu.Unlock()
	for _, o := range orphans {
		s.store.logouts.send(o)
	}
	if !s.typed {
		return
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	for k, v := range s.store.sessions {
		s.store.logouts.send(v)
		delete(s.store.sessions, k)
	}
}

// waitLogouts waits for the logouts started so far (tests).
func (s *signInStore) waitLogouts() { s.logouts.wg.Wait() }
