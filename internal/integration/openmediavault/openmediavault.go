// Package openmediavault is the built-in "OpenMediaVault" integration
// (M19d2): CPU, memory and uptime and the file systems of an OpenMediaVault 6
// or 7 server, read through its JSON-RPC endpoint (POST /rpc.php). Read-only:
// no background RPC (the "…Bg" methods) and no action is ever called.
//
// OpenMediaVault signs in with a user name and password that are the
// connection's secret. The host signs in with them (service "session", method
// "login"), keeps the session cookie in memory, sends it to the connection's
// own origin only and signs out when it drops it (ADR 0062, ADR 0078). This
// package never sees the password or the session; a sign-in error comes back
// from the host as an *integration.Error that is handed on unchanged. The
// cards show load and file system names, so the integration is public.
package openmediavault

import (
	"bytes"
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

// OpenMediaVault implements integration.Integration and ConnectionTester.
type OpenMediaVault struct{}

// New returns the OpenMediaVault integration.
func New() OpenMediaVault { return OpenMediaVault{} }

// Manifest implements integration.Integration.
func (OpenMediaVault) Manifest() integration.Manifest {
	server := func(help string) integration.Field {
		return integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}
	}
	return integration.Manifest{
		ID: "openmediavault", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryServer,
		Connection: connection(),
		Cards: []integration.CardSpec{{
			Type: "openmediavault.system", LabelKey: "system", View: "gauge", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2, Fields: []integration.Field{server("systemHelp")},
		}, {
			Type: "openmediavault.filesystems", LabelKey: "filesystems", View: "status", Stat: true,
			TTL: 5 * time.Minute, W: 2, H: 3, Fields: []integration.Field{server("filesystemsHelp")},
		}},
		I18n: texts(),
	}
}

// connection is the address, the user name and the password the host signs in
// with: a JSON POST to <address>/rpc.php with the service and method as
// constants and the user and password inside "params", success when
// response.authenticated is true, the session in a cookie, 401 meaning "sign
// in again" and a logout POST (ADR 0078).
func connection() *integration.ConnectionSpec {
	const path = "/rpc.php"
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
					Path: path, Body: "json", User: "username", Password: "password", Nest: "params",
					Constants: map[string]string{"service": "session", "method": "login"},
					Success:   &integration.SessionMatch{Pointer: "/response/authenticated", Equals: "true"},
				},
				Value:   integration.SessionValue{From: "cookie", Names: []string{"X-OPENMEDIAVAULT-SESSIONID"}},
				Send:    integration.SessionSend{In: "cookie"},
				Expired: []int{http.StatusUnauthorized},
				Logout: &integration.SessionLogout{
					Path: path, Method: http.MethodPost, Body: `{"service":"session","method":"logout","params":null}`,
				},
			},
		},
	}
}

// Fetch implements integration.Integration.
func (OpenMediaVault) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "openmediavault.system":
		var info information
		if err := call(ctx, env, base, "system", "getInformation", nil, &info); err != nil {
			return integration.Value{}, err
		}
		now := time.Now()
		if env.Now != nil {
			now = env.Now()
		}
		return systemValue(info, now)
	case "openmediavault.filesystems":
		var fs []filesystem
		if err := call(ctx, env, base, "filesystemmgmt", "enumerateMountedFilesystems", map[string]bool{"includeroot": true}, &fs); err != nil {
			return integration.Value{}, err
		}
		return filesystemsValue(fs)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: system.getInformation.
func (OpenMediaVault) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var info information
	return call(ctx, env, base, "system", "getInformation", nil, &info)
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

// call sends one JSON-RPC request (constants only; params are fixed by the
// caller) and decodes "response" into v. An answer with a non-null "error" is
// upstream_status and its message is never shown; errors of the host's
// sign-in come back unchanged inside the transport error.
func call(ctx context.Context, env integration.Env, base *url.URL, service, method string, params any, v any) error {
	payload, err := json.Marshal(map[string]any{"service": service, "method": method, "params": params, "options": nil})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.JoinPath("rpc.php").String(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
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
	var e struct {
		Response json.RawMessage `json:"response"`
		Error    json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return invalid(err)
	}
	if isSet(e.Error) {
		return &integration.Error{Code: integration.CodeUpstreamStatus, Err: fmt.Errorf("%s.%s answered an RPC error", service, method)}
	}
	if !isSet(e.Response) {
		return invalid(errors.New("no response member"))
	}
	if err := json.Unmarshal(e.Response, v); err != nil {
		return invalid(err)
	}
	return nil
}

// isSet says whether a raw member is present and not null.
func isSet(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null"
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
