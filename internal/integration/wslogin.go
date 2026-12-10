package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Host-side JSON-RPC sign-in over a WebSocket (ADR 0077, maintainer decision
// in issue #187 = A), the way TrueNAS 25.04+ takes an API key: the first
// message of every socket the host opens to the connection's origin is
// auth.login_ex with the API_KEY_PLAIN mechanism. The integration only gets
// Env.Call on an already signed-in socket; it never holds the key, the socket
// or a URL. Only wss (an https:// connection address): TrueNAS revokes an API
// key that was ever sent in clear. The credential gate and the refusal budget
// are the ones of the Basic sign-in (basicAuth.admit and finish). Nothing in
// this file logs, and no error text carries the key, a frame or an upstream
// message.

// SecretInWSLogin is the "wslogin" secret mode; built-ins only.
const SecretInWSLogin = "wslogin"

const (
	// wsReadLimit caps one message of the socket.
	wsReadLimit = 4 << 20
	// wsPath follows the typed address (sub-path kept).
	wsPath = "/api/current"
	// wsPermission is the role the docs ask for, named in missing_permission.
	wsPermission = "READONLY_ADMIN"
	// wsMaxCalls bounds the messages of one fetch: the login plus at most 3
	// RPC calls (ADR 0077 Decision 2).
	wsMaxCalls = 4
)

// wsLogin is what one fetch (or test) needs for a bound secret of kind
// "wslogin". The socket opens on the first Call and closes with the fetch.
type wsLogin struct {
	origin, base, user, key string
	gate                    *basicAuth
	client                  *http.Client //nolint:forbidigo // the host builds it: a copy of the outbound client without a timeout (ADR 0077)

	mu     sync.Mutex
	conn   *websocket.Conn
	failed error
	nextID int
}

// newWSLogin builds the sign-in of connection conn with secret sec; an address
// that is not https is refused before anything is sent.
func newWSLogin(integrationID string, spec SecretSpec, conn Connection, sec Secret, store *signInStore, now func() time.Time) (*wsLogin, error) {
	if o := conn.Origin; o == "" || o != sec.Origin {
		return nil, &Error{Code: CodeMissingSecret}
	}
	base, ok := wsBase(conn.URL, conn.Origin)
	if !ok {
		return nil, &Error{Code: CodeNotConfigured, Err: errors.New("the address must start with https://: TrueNAS revokes an API key sent over plain http")}
	}
	keyed := conn
	keyed.SecretRev = sec.Rev
	return &wsLogin{
		origin: conn.Origin, base: base, user: connectionUser(spec.UserField, conn.Options), key: sec.Value,
		gate: &basicAuth{store: store, key: SessionKey(integrationID, keyed), origin: conn.Origin, now: now},
	}, nil
}

// wsBase returns the https address the socket opens: the typed address with
// its sub-path, without query or fragment, plus wsPath.
func wsBase(typed, origin string) (string, bool) {
	if typed == "" {
		typed = origin
	}
	u, err := url.Parse(typed)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", false
	}
	u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery = "", "", "", false
	u.Path = strings.TrimRight(u.Path, "/") + wsPath
	u.RawPath = ""
	return u.String(), true
}

// call is Env.Call: it opens and signs in the socket on first use, sends one
// request and decodes its result into out (nil to ignore it).
func (a *wsLogin) call(ctx context.Context, method string, params, out any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failed != nil {
		return a.failed
	}
	if a.conn == nil {
		if err := a.open(ctx); err != nil {
			a.failed = err
			return err
		}
	}
	if a.nextID >= wsMaxCalls {
		return &Error{Code: CodeNotConfigured, Err: errors.New("too many calls in one fetch")}
	}
	res, err := a.roundTrip(ctx, method, params)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(res, out); err != nil {
		return &Error{Code: CodeInvalidResponse, Err: errors.New("the result has an unexpected shape")}
	}
	return nil
}

// open dials the socket and signs in, through the gate: a refused key closes
// it and costs a slot of the origin's budget.
func (a *wsLogin) open(ctx context.Context) error {
	probe, err := a.gate.admit(ctx)
	if err != nil {
		return err
	}
	status, err := a.dialAndLogin(ctx)
	if status != 0 {
		// The service answered: the gate reads the status, not the error.
		a.gate.finish(probe, status, nil)
	} else {
		a.gate.finish(probe, 0, err)
	}
	return err
}

// dialAndLogin returns, besides the error, the status the gate understands:
// 401 for a refusal, 200 for an accepted key, 0 with an error for the rest.
func (a *wsLogin) dialAndLogin(ctx context.Context) (int, error) {
	// Its own client: same transport (outbound rules, TLS choice), but a
	// handshake answered with a redirect is not followed, and no overall
	// timeout cuts the open socket (the context bounds it).
	client := *a.client
	client.Timeout = 0
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c, resp, err := websocket.Dial(ctx, a.base, &websocket.DialOptions{
		HTTPClient: &client, CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		if resp != nil {
			if resp.Body != nil {
				_ = resp.Body.Close()
			}
			if resp.StatusCode >= 300 && resp.StatusCode < 400 {
				return 0, &Error{Code: CodeInvalidResponse, Err: errors.New("the handshake was redirected")}
			}
			if se := StatusError(resp.StatusCode); se != nil {
				return resp.StatusCode, se
			}
		}
		return 0, err
	}
	c.SetReadLimit(wsReadLimit)
	a.conn = c
	res, err := a.roundTrip(ctx, "auth.login_ex", []any{map[string]string{
		"mechanism": "API_KEY_PLAIN", "username": a.user, "api_key": a.key,
	}})
	if err != nil {
		a.drop()
		var e *Error
		if errors.As(err, &e) && e.Code == CodeMissingPermission {
			err = &Error{Code: CodeInvalidResponse}
		}
		return 0, err
	}
	var login struct {
		ResponseType string `json:"response_type"`
	}
	if json.Unmarshal(res, &login) != nil {
		a.drop()
		return 0, &Error{Code: CodeInvalidResponse, Err: errors.New("the login answer has an unexpected shape")}
	}
	switch login.ResponseType {
	case "SUCCESS":
		return http.StatusOK, nil
	case "AUTH_ERR", "EXPIRED":
		a.drop()
		return http.StatusUnauthorized, &Error{Code: CodeUpstreamUnauthorized}
	case "OTP_REQUIRED":
		a.drop()
		return http.StatusUnauthorized, &Error{Code: CodeUpstreamUnauthorized, Err: errors.New("this account needs a one-time code; use an API key of an account without 2FA")}
	}
	a.drop()
	return 0, &Error{Code: CodeInvalidResponse, Err: errors.New("unsupported login answer")}
}

// roundTrip sends one JSON-RPC request and reads its answer.
func (a *wsLogin) roundTrip(ctx context.Context, method string, params any) (json.RawMessage, error) {
	a.nextID++
	id := a.nextID
	if params == nil {
		params = []any{}
	}
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return nil, &Error{Code: CodeNotConfigured}
	}
	if err := a.conn.Write(ctx, websocket.MessageText, req); err != nil {
		return nil, wsTransportError(err)
	}
	typ, data, err := a.conn.Read(ctx)
	if err != nil {
		return nil, wsTransportError(err)
	}
	if typ != websocket.MessageText {
		return nil, &Error{Code: CodeInvalidResponse, Err: errors.New("a binary frame")}
	}
	var ans struct {
		ID     json.RawMessage `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Data struct {
				Errname string `json:"errname"`
			} `json:"data"`
		} `json:"error"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if dec.Decode(&ans) != nil || dec.More() {
		return nil, &Error{Code: CodeInvalidResponse, Err: errors.New("not a JSON-RPC answer")}
	}
	var gotID int
	if json.Unmarshal(ans.ID, &gotID) != nil || gotID != id {
		return nil, &Error{Code: CodeInvalidResponse, Err: errors.New("the answer is for another request")}
	}
	if e := ans.Error; e != nil {
		switch e.Data.Errname {
		case "EACCES", "ENOTAUTHENTICATED":
			return nil, &Error{Code: CodeMissingPermission, Permission: wsPermission}
		case "ENOMETHOD":
			return nil, &Error{Code: CodeInvalidResponse, Err: errors.New("the method does not exist; TrueNAS 25.04 or later is needed")}
		}
		return nil, &Error{Code: CodeUpstreamStatus}
	}
	if len(ans.Result) == 0 {
		return nil, &Error{Code: CodeInvalidResponse, Err: errors.New("no result")}
	}
	return ans.Result, nil
}

// wsTransportError maps a socket read or write failure: a message over the
// cap is invalid_response, anything else is left to the fetcher (unreachable,
// timeout, blocked).
func wsTransportError(err error) error {
	var ce websocket.CloseError
	if errors.As(err, &ce) && ce.Code == websocket.StatusMessageTooBig {
		return &Error{Code: CodeInvalidResponse, Err: errors.New("the message is too large")}
	}
	if strings.Contains(err.Error(), "read limited") {
		return &Error{Code: CodeInvalidResponse, Err: errors.New("the message is too large")}
	}
	return err
}

func (a *wsLogin) drop() {
	if a.conn != nil {
		_ = a.conn.CloseNow()
		a.conn = nil
	}
}

// close ends the socket politely; the fetch is over.
func (a *wsLogin) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn == nil {
		return
	}
	c := a.conn // the goroutine may outlive this call, so it keeps its own copy
	done := make(chan struct{})
	go func() { _ = c.Close(websocket.StatusNormalClosure, ""); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		_ = c.CloseNow()
	}
	a.conn = nil
}

// checkWSLogin checks a secret of kind "wslogin": the host builds the message,
// so only the user name field may be named, and it must be.
func checkWSLogin(s SecretSpec, fields []Field, p string) []issue {
	var out []issue
	bad := func(path, msg string, args ...any) {
		out = append(out, *newIssue(p+path, codeInvalidFormat, msg, args...))
	}
	if s.Name != "" {
		bad(".name", "name is not used by a wslogin secret")
	}
	if s.Prefix != "" {
		bad(".prefix", "prefix is for header secrets only")
	}
	if s.Suffix != "" {
		bad(".suffix", "suffix is for header secrets only")
	}
	if s.Optional {
		bad(".optional", "a wslogin secret cannot be optional")
	}
	if !slices.ContainsFunc(fields, func(f Field) bool { return f.Key == s.UserField && f.Type == FieldText }) {
		bad(".userField", "userField %q must name a text field of the connection", s.UserField)
	}
	return out
}

// checkWSLoginAddress is the save-time check of a connection whose secret is a
// wslogin: its address must be https.
func checkWSLoginAddress(spec *ConnectionSpec, options json.RawMessage, path string) []Problem {
	if spec.URLField == "" {
		return nil
	}
	var values map[string]json.RawMessage
	var address string
	if json.Unmarshal(options, &values) == nil {
		_ = json.Unmarshal(values[spec.URLField], &address)
	}
	if u, err := url.Parse(strings.TrimSpace(address)); err != nil || u.Scheme != "https" {
		return []Problem{{path + "." + spec.URLField, codeInvalidFormat}}
	}
	return nil
}
