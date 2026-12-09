package integration

import (
	"crypto/md5" //nolint:gosec // the Subsonic protocol demands md5(password+salt); not used for anything else
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"slices"
)

// Host-side Subsonic token auth (ADR 0062 addendum, maintainer decision in
// issue #167 = A). Every request to the connection's own origin gets
// u=<user>, s=<fresh random salt> and t=md5(password+salt) added by the host;
// the integration never sees the password and the password never goes on the
// wire. Requests to any other origin, redirect hops included, go out as they
// are.

// subsonicAuth is what one fetch (or test) needs for a bound secret of kind
// "subsonic".
type subsonicAuth struct {
	origin, user, password string
}

// newSubsonicAuth builds the auth of connection conn with secret sec.
func newSubsonicAuth(spec SecretSpec, conn Connection, sec Secret) (*subsonicAuth, error) {
	if o := conn.Origin; o == "" || o != sec.Origin {
		return nil, &Error{Code: CodeMissingSecret}
	}
	return &subsonicAuth{origin: conn.Origin, user: connectionUser(spec.UserField, conn.Options), password: sec.Value}, nil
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
	user, salt, token, err := t.a.params()
	if err != nil {
		return nil, err
	}
	sent := r.Clone(r.Context())
	q := sent.URL.RawQuery
	for _, kv := range [][2]string{{"u", user}, {"s", salt}, {"t", token}} {
		q = withQueryParam(q, kv[0], kv[1])
	}
	sent.URL.RawQuery = q
	resp, err := t.base.RoundTrip(sent)
	if resp != nil {
		// The response points at the request the integration made, so the
		// token never reaches its code through resp.Request.
		resp.Request = r
	}
	return resp, err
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
