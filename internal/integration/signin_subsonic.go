package integration

import (
	"bytes"
	"crypto/md5" //nolint:gosec // the Subsonic protocol demands md5(password+salt); not used for anything else
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"time"
)

// Host-side Subsonic token auth (ADR 0062 addendum, maintainer decision in
// issue #167 = A). Every request to the connection's own origin gets
// u=<user>, s=<fresh random salt> and t=md5(password+salt) added by the host;
// the integration never sees the password and the password never goes on the
// wire. Requests to any other origin, redirect hops included, go out as they
// are. The credential gate and the refusal budget are the ones of the Basic
// sign-in (basicAuth.admit and finish): Subsonic error 40 or 41 is a refusal,
// so a refused password is not sent again until the secret changes or a Test
// signs in with it, and wrong guesses spend the origin's budget.

// subsonicPeek is how much of a response is read to see if it is a failure
// envelope; the answers that carry an error are far smaller. A bigger body
// that starts like a Subsonic answer is data, so the credentials were accepted.
const subsonicPeek = 4096

// subsonicAuth is what one fetch (or test) needs for a bound secret of kind
// "subsonic".
type subsonicAuth struct {
	origin, user, password string
	// gate is the credential gate and budget (its header is not used).
	gate *basicAuth
}

// newSubsonicAuth builds the auth of connection conn with secret sec.
func newSubsonicAuth(integrationID string, spec SecretSpec, conn Connection, sec Secret, store *signInStore, now func() time.Time) (*subsonicAuth, error) {
	if o := conn.Origin; o == "" || o != sec.Origin {
		return nil, &Error{Code: CodeMissingSecret}
	}
	keyed := conn
	keyed.SecretRev = sec.Rev
	return &subsonicAuth{
		origin: conn.Origin, user: connectionUser(spec.UserField, conn.Options), password: sec.Value,
		gate: &basicAuth{store: store, key: SessionKey(integrationID, keyed), origin: conn.Origin, now: now},
	}, nil
}

// params returns the u, s and t values for one request with a new salt.
func (a *subsonicAuth) params() (user, salt, token string, err error) {
	raw := make([]byte, 8)
	if _, err = rand.Read(raw); err != nil {
		return "", "", "", err
	}
	salt = hex.EncodeToString(raw)
	sum := md5.Sum([]byte(a.password + salt)) //nolint:gosec // see import
	return a.user, salt, hex.EncodeToString(sum[:]), nil
}

type subsonicTransport struct {
	base http.RoundTripper
	a    *subsonicAuth
}

func (t subsonicTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if o, ok := Origin(r.URL); !ok || o != t.a.origin {
		return t.base.RoundTrip(r)
	}
	probe, err := t.a.gate.admit(r.Context())
	if err != nil {
		return nil, err
	}
	user, salt, token, err := t.a.params()
	if err != nil {
		t.a.gate.finish(probe, 0, err)
		return nil, err
	}
	sent := r.Clone(r.Context())
	q := sent.URL.RawQuery
	for _, kv := range [][2]string{{"u", user}, {"s", salt}, {"t", token}} {
		q = withQueryParam(q, kv[0], kv[1])
	}
	sent.URL.RawQuery = q
	resp, err := t.base.RoundTrip(sent)
	status := 0
	if resp != nil {
		// The response points at the request the integration made, so the
		// token never reaches its code through resp.Request.
		resp.Request = r
		status, err = subsonicOutcome(resp)
		if err != nil {
			// Never a response together with an error.
			_ = resp.Body.Close()
			resp = nil
		}
	}
	t.a.gate.finish(probe, status, err)
	return resp, err
}

// subsonicOutcome says how the server took the credentials, as the status the
// gate understands: 401 for a refusal (HTTP 401, or error 40 or 41 in a 200
// envelope), 200 when they were accepted, 400 for any other failure. The part
// of the body it reads is put back.
func subsonicOutcome(resp *http.Response) (int, error) {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, nil
	}
	head, err := io.ReadAll(io.LimitReader(resp.Body, subsonicPeek+1))
	resp.Body = readCloser{io.MultiReader(bytes.NewReader(head), resp.Body), resp.Body}
	if err != nil {
		return 0, err
	}
	if len(head) > subsonicPeek {
		// Data of a Subsonic answer proves the password; anything else (an HTML
		// login page of a proxy) proves nothing.
		if bytes.HasPrefix(bytes.TrimLeft(head, " \t\r\n"), []byte(`{"subsonic-response"`)) {
			return http.StatusOK, nil
		}
		return http.StatusBadRequest, nil
	}
	var env struct {
		R struct {
			Status string `json:"status"`
			Error  struct {
				Code int `json:"code"`
			} `json:"error"`
		} `json:"subsonic-response"`
	}
	if json.Unmarshal(head, &env) != nil {
		return http.StatusBadRequest, nil
	}
	switch {
	case env.R.Status == "ok":
		return http.StatusOK, nil
	case env.R.Error.Code == 40 || env.R.Error.Code == 41:
		return http.StatusUnauthorized, nil
	}
	return http.StatusBadRequest, nil
}

type readCloser struct {
	io.Reader
	io.Closer
}

// CloseIdleConnections passes http.Client.CloseIdleConnections through.
func (t subsonicTransport) CloseIdleConnections() {
	if c, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// checkSubsonic checks a secret of kind "subsonic": the host builds u, s and
// t, so only the user name field may be named, and it must be.
func checkSubsonic(s SecretSpec, fields []Field, p string) []issue {
	var out []issue
	bad := func(path, msg string, args ...any) {
		out = append(out, *newIssue(p+path, codeInvalidFormat, msg, args...))
	}
	if s.Name != "" {
		bad(".name", "name is not used by a subsonic secret")
	}
	if s.Prefix != "" {
		bad(".prefix", "prefix is for header secrets only")
	}
	if s.Suffix != "" {
		bad(".suffix", "suffix is for header secrets only")
	}
	if s.Optional {
		bad(".optional", "a subsonic secret cannot be optional")
	}
	if !slices.ContainsFunc(fields, func(f Field) bool { return f.Key == s.UserField && f.Type == FieldText }) {
		bad(".userField", "userField %q must name a text field of the connection", s.UserField)
	}
	return out
}
