// Package adguard is the built-in "AdGuard Home" integration (M14b2): how many
// DNS queries an AdGuard Home server answered and blocked, whether protection
// is on, and the queries over time. It reads the REST API under /control
// (https://github.com/AdguardTeam/AdGuardHome/blob/master/openapi/openapi.yaml).
//
// AdGuard Home signs in with HTTP Basic on every request. The user name is an
// ordinary connection field and the password the secret the host builds the
// header from, for the connection's own origin only (ADR 0062): this package
// never sees either and never builds an Authorization header. It sends GET
// requests for aggregate numbers (never clients, domains or the query log)
// and, for the "blocked" card's actions (M17c, ADR 0073), POST
// /control/protection.
package adguard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/dnsstats"
)

const maxBodyBytes = 1 << 20

// AdGuard implements integration.Integration and ConnectionTester.
type AdGuard struct{}

// New returns the AdGuard Home integration.
func New() AdGuard { return AdGuard{} }

// Manifest implements integration.Integration.
func (AdGuard) Manifest() integration.Manifest {
	server := func(help string) integration.Field {
		return integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}
	}
	return integration.Manifest{
		ID: "adguard", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryNetwork,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
				{Key: "username", Type: integration.FieldText, LabelKey: "username", HelpKey: "usernameHelp", MaxLength: 100},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "password", HelpKey: "passwordHelp",
				In: integration.SecretInBasic, UserField: "username", Optional: true,
			},
		},
		Cards: []integration.CardSpec{{
			Type: "adguard.summary", LabelKey: "summary", View: "counts", Stat: true,
			TTL: time.Minute, W: 2, H: 2, Fields: []integration.Field{server("summaryHelp")},
		}, {
			Type: "adguard.blocked", LabelKey: "blockedCard", View: "gauge", Stat: false,
			TTL: time.Minute, W: 1, H: 2, Fields: []integration.Field{server("blockedHelp")},
		}, {
			Type: "adguard.activity", LabelKey: "activity", View: "chart", Stat: false,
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
				"connection":    "AdGuard Home server",
				"server":        "AdGuard Home server",
				"url":           "Server address",
				"urlHelp":       "The address you open AdGuard Home at, e.g. http://192.168.1.2:3000 or https://adguard.example.com, including the sub-path if it sits behind a reverse proxy.",
				"username":      "User name",
				"usernameHelp":  "The user of the AdGuard Home web interface. Leave it empty if no users are set up in AdGuard Home.",
				"password":      "Password",
				"passwordHelp":  "The password of that user. NaviDock sends it as HTTP Basic to this address only. It reads, and pauses or resumes protection when actions are allowed. AdGuard Home blocks an address for a while after several wrong passwords, so after a refusal NaviDock sends nothing more until you fix the password and press Test. Leave it empty if no users are set up.",
				"summary":       "AdGuard Home: summary",
				"summaryHelp":   "Shows the DNS queries AdGuard Home answered and how many it blocked; the big number is the share of blocked queries.",
				"blockedCard":   "AdGuard Home: blocked",
				"blockedHelp":   "Shows the share of blocked queries as a ring, and whether protection is on.",
				"activity":      "AdGuard Home: activity",
				"activityHelp":  "Shows the queries over time as a chart. The time span follows the statistics setting of AdGuard Home.",
				"series":        "Lines",
				"seriesBoth":    "Queries and blocked",
				"seriesTotal":   "Queries",
				"seriesBlocked": "Blocked",
				"queries":       "Queries",
				"blocked":       "Blocked",
				"safeBrowsing":  "Safe browsing",
				"parental":      "Parental control",
				"safeSearch":    "Safe search",
				"avgMs":         "Average time (ms)",
				"blockedOff":    "Protection off",
				"notRunning":    "Not running",
			},
			"es": { //nolint:gosec // G101: UI texts, not credentials
				"connection":    "Servidor AdGuard Home",
				"server":        "Servidor AdGuard Home",
				"url":           "Dirección del servidor",
				"urlHelp":       "La dirección con la que abres AdGuard Home, p. ej. http://192.168.1.2:3000 o https://adguard.example.com, con su subruta si está detrás de un proxy inverso.",
				"username":      "Usuario",
				"usernameHelp":  "El usuario de la interfaz web de AdGuard Home. Déjalo vacío si en AdGuard Home no hay usuarios.",
				"password":      "Contraseña",
				"passwordHelp":  "La contraseña de ese usuario. NaviDock la envía como HTTP Basic solo a esta dirección. Lee y, si se permiten acciones, pausa o reanuda la protección. AdGuard Home bloquea una dirección un tiempo tras varias contraseñas erróneas, así que tras un rechazo NaviDock no envía nada más hasta que corrijas la contraseña y pulses Probar. Déjala vacía si no hay usuarios.",
				"summary":       "AdGuard Home: resumen",
				"summaryHelp":   "Muestra las consultas DNS que AdGuard Home ha respondido y cuántas ha bloqueado; el número grande es el porcentaje de consultas bloqueadas.",
				"blockedCard":   "AdGuard Home: bloqueadas",
				"blockedHelp":   "Muestra el porcentaje de consultas bloqueadas en un anillo, y si la protección está activa.",
				"activity":      "AdGuard Home: actividad",
				"activityHelp":  "Muestra las consultas a lo largo del tiempo en un gráfico. El periodo sigue el ajuste de estadísticas de AdGuard Home.",
				"series":        "Líneas",
				"seriesBoth":    "Consultas y bloqueadas",
				"seriesTotal":   "Consultas",
				"seriesBlocked": "Bloqueadas",
				"queries":       "Consultas",
				"blocked":       "Bloqueadas",
				"safeBrowsing":  "Navegación segura",
				"parental":      "Control parental",
				"safeSearch":    "Búsqueda segura",
				"avgMs":         "Tiempo medio (ms)",
				"blockedOff":    "Protección desactivada",
				"notRunning":    "No está en marcha",
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query, fragment, user info and
// trailing slash; a sub-path (a reverse proxy's) is kept. User info is
// dropped so that Go's client can never build a Basic header from it.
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
func (AdGuard) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "adguard.summary":
		body, err := get(ctx, env, base, "stats")
		if err != nil {
			return integration.Value{}, err
		}
		s, err := parseStats(body)
		if err != nil {
			return integration.Value{}, err
		}
		return summaryValue(base, s)
	case "adguard.blocked":
		statusBody, statsBody, err := getBoth(ctx, env, base)
		if err != nil {
			return integration.Value{}, err
		}
		st, err := parseStatus(statusBody)
		if err != nil {
			return integration.Value{}, err
		}
		s, err := parseStats(statsBody)
		if err != nil {
			return integration.Value{}, err
		}
		return blockedValue(st, s)
	case "adguard.activity":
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
		body, err := get(ctx, env, base, "stats")
		if err != nil {
			return integration.Value{}, err
		}
		s, err := parseStats(body)
		if err != nil {
			return integration.Value{}, err
		}
		now := time.Now
		if env.Now != nil {
			now = env.Now
		}
		return activityValue(s, o.Series, now())
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type " + card.Type)}
}

// Read is today's totals of the server of conn, read with the same request as
// adguard.summary, through env.HTTP (the host's client with its Basic header).
// The merged DNS card calls it (M18b, ADR 0072). A missing or unusable number
// of queries or blocked is invalid_response.
func Read(ctx context.Context, conn *integration.Connection, env integration.Env) (dnsstats.Snapshot, error) {
	base, err := baseURL(conn)
	if err != nil {
		return dnsstats.Snapshot{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, base, "stats")
	if err != nil {
		return dnsstats.Snapshot{}, err
	}
	s, err := parseStats(body)
	if err != nil {
		return dnsstats.Snapshot{}, err
	}
	q, okQ := count(s.Queries)
	b, okB := count(s.Blocked)
	if !okQ || !okB {
		return dnsstats.Snapshot{}, invalid(errors.New("statistics without usable queries or blocked"))
	}
	share, _ := share(s)
	return dnsstats.Snapshot{Queries: q, Blocked: b, Share: share, URL: base.String() + "/#"}, nil
}

// TestConnection implements integration.ConnectionTester: GET /control/status,
// which needs the password and answers with the version.
func (AdGuard) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, base, "status")
	if err != nil {
		return err
	}
	var r struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(body, &r); err != nil || strings.TrimSpace(r.Version) == "" {
		return invalid(errors.Join(err, errors.New("status without a version")))
	}
	return nil
}

// getBoth asks for status and stats in parallel (two requests at most) and
// fails if either fails; the status error wins when both do.
func getBoth(ctx context.Context, env integration.Env, base *url.URL) (status, stats []byte, err error) {
	var wg sync.WaitGroup
	var errStatus, errStats error
	wg.Add(2)
	go func() { defer wg.Done(); status, errStatus = get(ctx, env, base, "status") }()
	go func() { defer wg.Done(); stats, errStats = get(ctx, env, base, "stats") }()
	wg.Wait()
	if errStatus != nil {
		return nil, nil, errStatus
	}
	return status, stats, errStats
}

// get asks for <base>/control/<name> as JSON and returns the body of a 2xx
// answer, read with at most maxBodyBytes. It is always a GET, and the
// Authorization header is the host's, never this package's.
func get(ctx context.Context, env integration.Env, base *url.URL, name string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.JoinPath("control", name).String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return nil, serr
	}
	return integration.ReadBody(resp, maxBodyBytes)
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
