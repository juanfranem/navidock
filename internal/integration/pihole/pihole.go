// Package pihole is the built-in "Pi-hole" integration (M14b1): DNS queries,
// the blocked share and the last 24 hours of a Pi-hole v6 server, read through
// its API (https://docs.pi-hole.net/api/). Pi-hole v5 (api.php) is not
// supported.
//
// Pi-hole signs in with a password (or an app password) that is the
// connection's optional secret. The host signs in with it, keeps the session
// in memory, sends it as X-FTL-SID to the connection's own origin only, and
// frees it with DELETE /api/auth when it drops it (ADR 0062, ADR 0069). This
// package never sees the password or the session; it sends GET requests and,
// for the "blocked" card's actions (M17c, ADR 0073), POST /api/dns/blocking;
// a sign-in error comes back from the host as an *integration.Error that
// is handed on unchanged. The cards show aggregate numbers only (no domain or
// client names), so the integration is public.
package pihole

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/dnsstats"
)

// maxBodyBytes caps every response: the 24-hour history is about 20 KiB.
const maxBodyBytes = 1 << 20

// Pihole implements integration.Integration and ConnectionTester.
type Pihole struct{}

// New returns the Pi-hole integration.
func New() Pihole { return Pihole{} }

// Manifest implements integration.Integration.
func (Pihole) Manifest() integration.Manifest {
	server := func(help string) integration.Field {
		return integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}
	}
	return integration.Manifest{
		ID: "pihole", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryNetwork,
		Connection: connection(),
		Cards: []integration.CardSpec{{
			Type: "pihole.summary", LabelKey: "summary", View: "counts", Stat: true,
			TTL: time.Minute, W: 2, H: 2, Fields: []integration.Field{server("summaryHelp")},
		}, {
			Type: "pihole.blocked", LabelKey: "blockedCard", View: "gauge",
			TTL: time.Minute, W: 1, H: 2, Fields: []integration.Field{server("blockedHelp")},
		}, {
			// The service keeps the history, so nothing is recorded here.
			Type: "pihole.activity", LabelKey: "activity", View: "chart",
			TTL: 5 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{server("activityHelp"), {
				Key: "series", Type: integration.FieldSelect, LabelKey: "series", Default: json.RawMessage(`"both"`),
				Choices: []integration.Choice{
					{Value: "both", LabelKey: "seriesBoth"},
					{Value: "total", LabelKey: "seriesTotal"},
					{Value: "blocked", LabelKey: "seriesBlocked"},
				},
			}},
		}},
		I18n: texts(),
	}
}

// connection is the address and the optional password the host signs in with:
// POST <address>/api/auth with JSON {"password": …}, the session id at
// session.sid sent as X-FTL-SID, 401 meaning "sign in again", DELETE
// <address>/api/auth to free the session (ADR 0069).
func connection() *integration.ConnectionSpec {
	return &integration.ConnectionSpec{
		LabelKey: "connection",
		Fields: []integration.Field{
			{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
		},
		URLField:    "url",
		InsecureTLS: true,
		Secret: &integration.SecretSpec{
			LabelKey: "password", HelpKey: "passwordHelp",
			In: integration.SecretInSession, Optional: true,
			Session: &integration.SessionSpec{
				Login:   integration.SessionLogin{Path: "/api/auth", Body: "json", Password: "password"},
				Value:   integration.SessionValue{From: "json", Pointer: "/session/sid"},
				Send:    integration.SessionSend{In: "header", Name: "X-FTL-SID"},
				Expired: []int{http.StatusUnauthorized},
				Logout:  &integration.SessionLogout{Path: "/api/auth"},
			},
		},
	}
}

// Fetch implements integration.Integration.
func (Pihole) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "pihole.summary":
		var s summary
		if err := get(ctx, env, base, "stats/summary", &s); err != nil {
			return integration.Value{}, err
		}
		return summaryValue(s, base)
	case "pihole.blocked":
		var s summary
		if err := get(ctx, env, base, "stats/summary", &s); err != nil {
			return integration.Value{}, err
		}
		var b blocking
		if err := get(ctx, env, base, "dns/blocking", &b); err != nil {
			return integration.Value{}, err
		}
		return blockedValue(s, b)
	case "pihole.activity":
		series, err := seriesOf(card.Options)
		if err != nil {
			return integration.Value{}, err
		}
		var h history
		if err := get(ctx, env, base, "history", &h); err != nil {
			return integration.Value{}, err
		}
		return activityValue(h, series)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: GET stats/summary,
// which needs the session when Pi-hole has a password.
func (Pihole) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var s summary
	if err := get(ctx, env, base, "stats/summary", &s); err != nil {
		return err
	}
	if s.Queries == nil {
		return invalid(errors.New("stats/summary has no queries object"))
	}
	return nil
}

// Read is today's totals of the server of conn, read with the same request as
// pihole.summary, through env.HTTP (the host's client with its sign-in). The
// merged DNS card calls it (M18b, ADR 0072). A missing or unusable number of
// queries or blocked is invalid_response.
func Read(ctx context.Context, conn *integration.Connection, env integration.Env) (dnsstats.Snapshot, error) {
	base, err := baseURL(conn)
	if err != nil {
		return dnsstats.Snapshot{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var s summary
	if err := get(ctx, env, base, "stats/summary", &s); err != nil {
		return dnsstats.Snapshot{}, err
	}
	if s.Queries == nil {
		return dnsstats.Snapshot{}, invalid(errors.New("stats/summary has no queries object"))
	}
	q, okQ := count(s.Queries.Total)
	b, okB := count(s.Queries.Blocked)
	if !okQ || !okB {
		return dnsstats.Snapshot{}, invalid(errors.New("stats/summary has no usable total or blocked"))
	}
	share := dnsstats.ShareOf(q, b)
	if p, ok := percent(s); ok {
		share = round1(p)
	}
	return dnsstats.Snapshot{Queries: q, Blocked: b, Share: share, URL: base.JoinPath("admin").String() + "/"}, nil
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's address without query, fragment or user info
// and without a trailing slash; a sub-path (a reverse proxy's) is kept. It
// does not end in /admin: the API lives under /api.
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

// get asks for <base>/api/<path> and decodes the JSON body of a 2xx answer
// into v. Every data request is a GET. Errors of the host's sign-in come back
// unchanged inside the transport error (errors.As finds the
// *integration.Error), never turned into upstream_unreachable here.
func get(ctx context.Context, env integration.Env, base *url.URL, path string, v any) error {
	u := base.JoinPath("api", path)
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
	if err := json.Unmarshal(body, v); err != nil {
		return invalid(err)
	}
	return nil
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
