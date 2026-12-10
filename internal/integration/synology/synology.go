// Package synology is the built-in "Synology" integration (M19d2): CPU and
// memory meters and the volumes of a Synology DiskStation running DSM 7, read
// through DSM's web API (POST /webapi/entry.cgi to sign in, GET
// /webapi/entry.cgi?api=… for data). Accounts with two-factor authentication
// are not supported (issue #187, Q4 = A).
//
// DSM signs in with a user name and password that are the connection's
// secret. The host signs in with them, keeps the session cookie and the token
// in memory, sends them to the connection's own origin only and signs out
// when it drops them (ADR 0062, ADR 0081). This package never sees the
// password, the session or the token; a sign-in error comes back from the host
// as an *integration.Error that is handed on unchanged. DSM answers 200 with
// {"success":false,"error":{"code":N}} to most failures: get maps the codes.
// The cards show system load and volume names, so the integration is public
// (guests may see them).
package synology

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxBodyBytes caps every response.
const maxBodyBytes = 1 << 20

// Synology implements integration.Integration and ConnectionTester.
type Synology struct{}

// New returns the Synology integration.
func New() Synology { return Synology{} }

// Manifest implements integration.Integration.
func (Synology) Manifest() integration.Manifest {
	server := func(help string) integration.Field {
		return integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}
	}
	return integration.Manifest{
		ID: "synology", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryServer,
		Connection: connection(),
		Cards: []integration.CardSpec{{
			Type: "synology.system", LabelKey: "system", View: "gauge", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2, Fields: []integration.Field{server("systemHelp")},
		}, {
			Type: "synology.volumes", LabelKey: "volumes", View: "status", Stat: true,
			TTL: 5 * time.Minute, W: 2, H: 2, Fields: []integration.Field{server("volumesHelp")},
		}},
		I18n: texts(),
	}
}

// connection is the address, the user name and the password the host signs in
// with: a form POST to <address>/webapi/entry.cgi, a "success" in the JSON
// answer, the session in cookie id and the token (data.synotoken) in
// X-SYNO-TOKEN, expired codes in a 200 body, and a logout POST (ADR 0081).
func connection() *integration.ConnectionSpec {
	const path = "/webapi/entry.cgi"
	return &integration.ConnectionSpec{
		LabelKey: "connection",
		Fields: []integration.Field{
			{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			{Key: "username", Type: integration.FieldText, LabelKey: "username", HelpKey: "usernameHelp", Required: true, MaxLength: 100},
		},
		URLField:    "url",
		InsecureTLS: true,
		Secret: &integration.SecretSpec{
			LabelKey: "password", HelpKey: "passwordHelp",
			In: integration.SecretInSession, UserField: "username",
			Session: &integration.SessionSpec{
				Login: integration.SessionLogin{
					Path: path, Body: "form", User: "account", Password: "passwd",
					Constants: map[string]string{
						"api": "SYNO.API.Auth", "version": "6", "method": "login",
						"format": "cookie", "enable_syno_token": "yes",
					},
					Success: &integration.SessionMatch{Pointer: "/success", Equals: "true"},
				},
				Value:       integration.SessionValue{From: "cookie", Names: []string{"id"}},
				Send:        integration.SessionSend{In: "cookie"},
				Extra:       &integration.SessionExtra{Pointer: "/data/synotoken", Header: "X-SYNO-TOKEN"},
				Expired:     []int{http.StatusUnauthorized},
				ExpiredBody: &integration.SessionExpiredBody{Pointer: "/error/code", Codes: []int{106, 107, 119}},
				Logout: &integration.SessionLogout{
					Path: path, Method: http.MethodPost, Body: "api=SYNO.API.Auth&version=6&method=logout",
				},
			},
		},
	}
}

// Fetch implements integration.Integration.
func (Synology) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "synology.system":
		var u utilization
		if err := get(ctx, env, base, "SYNO.Core.System.Utilization", "get", &u); err != nil {
			return integration.Value{}, err
		}
		return systemValue(u)
	case "synology.volumes":
		var s storage
		if err := get(ctx, env, base, "SYNO.Storage.CGI.Storage", "load_info", &s); err != nil {
			return integration.Value{}, err
		}
		return volumesValue(s)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: one
// SYNO.Core.System.Utilization call, which needs the session.
func (Synology) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var u utilization
	return get(ctx, env, base, "SYNO.Core.System.Utilization", "get", &u)
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's address without query, fragment or user info
// and without a trailing slash; a sub-path (a reverse proxy's) is kept.
func baseURL(c *integration.Connection) (*url.URL, error) {
	if c == nil {
		return nil, errors.New("no connection")
	}
	var o connOptions
	if err := json.Unmarshal(c.Options, &o); err != nil {
		return nil, err
	}
	u, err := url.Parse(o.URL)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("not an http(s) URL")
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u, nil
}

// envelope is DSM's answer: always HTTP 200, success true or false.
type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code int `json:"code"`
	} `json:"error"`
}

// get asks for <base>/webapi/entry.cgi?api=…&version=1&method=… (constants
// only in the query) and decodes data into v. Errors of the host's sign-in
// come back unchanged inside the transport error.
func get(ctx context.Context, env integration.Env, base *url.URL, api, method string, v any) error {
	u := base.JoinPath("webapi", "entry.cgi")
	u.RawQuery = url.Values{"api": {api}, "version": {"1"}, "method": {method}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return err
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return serr
	}
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return err
	}
	var e envelope
	if err := json.Unmarshal(body, &e); err != nil {
		return invalid(err)
	}
	if !e.Success {
		return apiError(e)
	}
	if err := json.Unmarshal(e.Data, v); err != nil {
		return invalid(err)
	}
	return nil
}

// apiError maps DSM's error code: 105 is "no permission", 106, 107 and 119 are
// an expired session the host already tried to renew once, anything else is an
// upstream error whose text is never shown.
func apiError(e envelope) error {
	code := 0
	if e.Error != nil {
		code = e.Error.Code
	}
	switch code {
	case 105:
		return &integration.Error{Code: integration.CodeMissingPermission, Permission: "administrators"}
	case 106, 107, 119:
		return &integration.Error{Code: integration.CodeUpstreamUnauthorized}
	}
	return &integration.Error{Code: integration.CodeUpstreamStatus, Err: fmt.Errorf("DSM error code %d", code)}
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
