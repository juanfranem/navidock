// Package technitium is the built-in "Technitium DNS" integration (M19f1, ADR
// 0079): how many DNS queries a Technitium DNS Server answered and blocked in
// the last 24 hours, and the queries over time. It reads the HTTP API
// (https://github.com/TechnitiumSoftware/DnsServer/blob/master/APIDOCS.md).
//
// Technitium 15.0+ accepts an API token as "Authorization: Bearer <token>".
// The host builds that header from the connection's secret, for the
// connection's own origin only (ADR 0023): this package never sees the token
// and never builds an Authorization header. It only sends GET requests for
// aggregate numbers (never clients or domains).
package technitium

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

const (
	maxBodyBytes = 1 << 20
	permission   = "Dashboard: View"
)

// Technitium implements integration.Integration and ConnectionTester.
type Technitium struct{}

// New returns the Technitium DNS integration.
func New() Technitium { return Technitium{} }

// Manifest implements integration.Integration.
func (Technitium) Manifest() integration.Manifest {
	server := func(help string) integration.Field {
		return integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}
	}
	return integration.Manifest{
		ID: "technitium", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryNetwork,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "token", HelpKey: "tokenHelp",
				In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer ",
			},
		},
		Cards: []integration.CardSpec{{
			Type: "technitium.summary", LabelKey: "summary", View: "counts", Stat: true,
			TTL: time.Minute, W: 2, H: 2, Fields: []integration.Field{server("summaryHelp")},
		}, {
			Type: "technitium.activity", LabelKey: "activity", View: "chart", Stat: false,
			TTL: 5 * time.Minute, W: 2, H: 2, Fields: []integration.Field{
				server("activityHelp"),
				{Key: "series", Type: integration.FieldSelect, LabelKey: "series", Default: json.RawMessage(`"both"`),
					Choices: []integration.Choice{
						{Value: "both", LabelKey: "seriesBoth"},
						{Value: "total", LabelKey: "seriesTotal"},
						{Value: "blocked", LabelKey: "seriesBlocked"},
					}},
			},
		}},
		I18n: map[string]map[string]string{ //nolint:gosec // G101: UI texts, not credentials
			"en": {
				"connection":    "Technitium DNS server",
				"server":        "Technitium DNS server",
				"url":           "Server address",
				"urlHelp":       "The address you open the Technitium DNS web console at, e.g. http://192.168.1.2:5380 or https://dns.example.com, including the sub-path if it sits behind a reverse proxy.",
				"token":         "API token",
				"tokenHelp":     "Needs Technitium 15.0 or later. In the web console create a user that only has the Dashboard: View permission, sign in as that user, open My Profile (Administration, Sessions) and create an API token; it does not expire. NaviDock sends it as a Bearer token to this address only and only reads statistics.",
				"summary":       "Technitium DNS: summary",
				"summaryHelp":   "Shows the DNS queries Technitium answered in the last 24 hours and how many it blocked; the big number is the share of blocked queries.",
				"activity":      "Technitium DNS: activity",
				"activityHelp":  "Shows the queries of the last 24 hours, hour by hour, as a chart.",
				"series":        "Lines",
				"seriesBoth":    "Queries and blocked",
				"seriesTotal":   "Queries",
				"seriesBlocked": "Blocked",
				"queries":       "Queries",
				"blocked":       "Blocked",
				"nxDomain":      "Name not found",
				"serverFailure": "Server failures",
				"cached":        "From cache",
				"clients":       "Clients",
			},
			"es": { //nolint:gosec // G101: UI texts, not credentials
				"connection":    "Servidor Technitium DNS",
				"server":        "Servidor Technitium DNS",
				"url":           "Dirección del servidor",
				"urlHelp":       "La dirección con la que abres la consola web de Technitium DNS, p. ej. http://192.168.1.2:5380 o https://dns.example.com, con su subruta si está detrás de un proxy inverso.",
				"token":         "Token de API",
				"tokenHelp":     "Requiere Technitium 15.0 o posterior. En la consola web crea un usuario que solo tenga el permiso Dashboard: View, entra como ese usuario, abre Mi perfil (Administración, Sesiones) y crea un token de API; no caduca. NaviDock lo envía como token Bearer solo a esta dirección y solo lee estadísticas.",
				"summary":       "Technitium DNS: resumen",
				"summaryHelp":   "Muestra las consultas DNS que Technitium ha respondido en las últimas 24 horas y cuántas ha bloqueado; el número grande es el porcentaje de consultas bloqueadas.",
				"activity":      "Technitium DNS: actividad",
				"activityHelp":  "Muestra las consultas de las últimas 24 horas, hora a hora, en un gráfico.",
				"series":        "Líneas",
				"seriesBoth":    "Consultas y bloqueadas",
				"seriesTotal":   "Consultas",
				"seriesBlocked": "Bloqueadas",
				"queries":       "Consultas",
				"blocked":       "Bloqueadas",
				"nxDomain":      "Nombre no encontrado",
				"serverFailure": "Fallos del servidor",
				"cached":        "Desde la caché",
				"clients":       "Clientes",
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query, fragment, user info and
// trailing slash; a sub-path (a reverse proxy's) is kept.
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
	u.User = nil
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

// Fetch implements integration.Integration.
func (Technitium) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "technitium.summary":
		r, err := get(ctx, env, base, "LastDay")
		if err != nil {
			return integration.Value{}, err
		}
		return summaryValue(base, r)
	case "technitium.activity":
		var o struct {
			Series string `json:"series"`
		}
		if len(card.Options) > 0 {
			if err := json.Unmarshal(card.Options, &o); err != nil {
				return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
			}
		}
		if o.Series == "" {
			o.Series = "both"
		}
		if o.Series != "both" && o.Series != "total" && o.Series != "blocked" {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown series option")}
		}
		r, err := get(ctx, env, base, "LastDay")
		if err != nil {
			return integration.Value{}, err
		}
		return activityValue(r, o.Series)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type " + card.Type)}
}

// Read is the last 24 hours' totals of the server of conn, read with the same
// request as technitium.summary, through env.HTTP (the host's client with its
// Bearer header). The merged DNS card calls it (ADR 0072, ADR 0079).
func Read(ctx context.Context, conn *integration.Connection, env integration.Env) (dnsstats.Snapshot, error) {
	base, err := baseURL(conn)
	if err != nil {
		return dnsstats.Snapshot{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	r, err := get(ctx, env, base, "LastDay")
	if err != nil {
		return dnsstats.Snapshot{}, err
	}
	q, okQ := count(r.Stats.Queries)
	b, okB := count(r.Stats.Blocked)
	if !okQ || !okB {
		return dnsstats.Snapshot{}, invalid(errors.New("statistics without usable totalQueries or totalBlocked"))
	}
	return dnsstats.Snapshot{Queries: q, Blocked: b, Share: dnsstats.ShareOf(q, b), URL: base.String() + "/"}, nil
}

// TestConnection implements integration.ConnectionTester: the cheapest
// statistics (the last hour), which need the token.
func (Technitium) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	r, err := get(ctx, env, base, "LastHour")
	if err != nil {
		return err
	}
	if r.Stats.Queries == nil {
		return invalid(errors.New("statistics without totalQueries"))
	}
	return nil
}

// get asks for the statistics of one period and returns the checked response
// part. It is always a GET, and the Authorization header is the host's.
func get(ctx context.Context, env integration.Env, base *url.URL, period string) (response, error) {
	u := base.JoinPath("api", "dashboard", "stats", "get")
	u.RawQuery = "type=" + period + "&utc=true"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return response{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return response{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return response{}, serr
	}
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return response{}, err
	}
	return parse(body)
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
