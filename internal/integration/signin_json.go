package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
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
	// maxExpiredBody is how much of a "200" answer is read to look for an
	// expired code; a larger answer goes through unchecked (ADR 0081).
	maxExpiredBody = 64 << 10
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
		form := url.Values{}
		for k, v := range l.Constants {
			form.Set(k, v)
		}
		form.Set(l.Password, password)
		if l.User != "" {
			form.Set(l.User, user)
		}
		return form.Encode(), "application/x-www-form-urlencoded", nil
	}
	if l.Array && l.Nest != "" {
		top := map[string]any{l.Nest: []string{password}}
		for k, v := range l.Constants {
			top[k] = v
		}
		b, err := json.Marshal(top)
		if err != nil {
			return "", "", err
		}
		return string(b), "application/json", nil
	}
	members := map[string]string{l.Password: password}
	if l.User != "" {
		members[l.User] = user
	}
	var doc any = members
	if l.Nest != "" || len(l.Constants) > 0 {
		top := map[string]any{}
		for k, v := range l.Constants {
			top[k] = v
		}
		if l.Nest != "" {
			top[l.Nest] = members
		} else {
			for k, v := range members {
				top[k] = v
			}
		}
		doc = top
	}
	b, err := json.Marshal(doc)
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
	if len(answer) > maxJSONLoginBody {
		return "", false
	}
	v, ok := jsonAt(answer, pointer)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	if !ok || !validSessionValue(s) {
		return "", false
	}
	return s, true
}

// jsonScalarAt reads a string, boolean or number at pointer as text.
func jsonScalarAt(answer []byte, pointer string) (string, bool) {
	v, ok := jsonAt(answer, pointer)
	if !ok {
		return "", false
	}
	switch c := v.(type) {
	case string:
		return c, true
	case bool:
		return strconv.FormatBool(c), true
	case float64:
		return strconv.FormatFloat(c, 'f', -1, 64), true
	}
	return "", false
}

// jsonAt follows an RFC 6901 pointer in a JSON document.
func jsonAt(answer []byte, pointer string) (any, bool) {
	if len(answer) == 0 || len(answer) > maxExpiredBody {
		return nil, false
	}
	var v any
	if err := json.Unmarshal(answer, &v); err != nil || !strings.HasPrefix(pointer, "/") {
		return nil, false
	}
	for tok := range strings.SplitSeq(pointer[1:], "/") {
		tok = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
		switch c := v.(type) {
		case map[string]any:
			next, found := c[tok]
			if !found {
				return nil, false
			}
			v = next
		case []any:
			i, err := strconv.Atoi(tok)
			if err != nil || i < 0 || i >= len(c) || strconv.Itoa(i) != tok {
				return nil, false
			}
			v = c[i]
		default:
			return nil, false
		}
	}
	return v, true
}

// expiredByBody reads a "200" answer up to maxExpiredBody and says whether
// the number at the spec's pointer is one of its codes. The body is put back
// whole, whatever its size, so the integration reads the same answer.
func expiredByBody(resp *http.Response, spec *SessionExpiredBody) bool {
	if spec == nil || resp.StatusCode != http.StatusOK || resp.Body == nil {
		return false
	}
	buf, _ := io.ReadAll(io.LimitReader(resp.Body, maxExpiredBody+1))
	resp.Body = readCloser{io.MultiReader(bytes.NewReader(buf), resp.Body), resp.Body}
	if len(buf) > maxExpiredBody {
		return false
	}
	v, ok := jsonAt(buf, spec.Pointer)
	n, isNum := v.(float64)
	return ok && isNum && n == float64(int(n)) && slices.Contains(spec.Codes, int(n))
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
	// post, body and contentType: a POST logout with a constant body (ADR 0081).
	post              bool
	body, contentType string
	// extraName and extraValue: the header of the extra login value, if any.
	extraName, extraValue string
}

// logoutTarget returns how to log the session value out, nil when the spec
// has no logout. extra is the extra value of this login, "" when none.
func (s *signIn) logoutTarget(base http.RoundTripper, value, extra string) *logoutTarget {
	if s.logoutURL == "" {
		return nil
	}
	t := &logoutTarget{
		url: s.logoutURL, origin: s.origin, cookie: s.spec.Send.In != "header",
		name: s.spec.Send.Name, value: value, base: base,
	}
	if lo := s.spec.Logout; lo != nil && lo.Method == http.MethodPost {
		t.post, t.body, t.contentType = true, lo.Body, "application/x-www-form-urlencoded"
		if s.spec.Login.Body == "json" {
			t.contentType = "application/json"
		}
	}
	if s.spec.Extra != nil && extra != "" {
		t.extraName, t.extraValue = s.spec.Extra.Header, extra
	}
	return t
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
	method, body := http.MethodDelete, io.Reader(http.NoBody)
	if t.post {
		method, body = http.MethodPost, strings.NewReader(t.body)
	}
	req, err := http.NewRequestWithContext(ctx, method, t.url, body)
	if err != nil {
		return
	}
	if t.post {
		req.Header.Set("Content-Type", t.contentType)
	}
	if t.cookie {
		req.Header.Set("Cookie", name+"="+value)
	} else {
		req.Header.Set(name, value)
	}
	if t.extraName != "" {
		setSessionHeader(req.Header, t.extraName, t.extraValue)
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
