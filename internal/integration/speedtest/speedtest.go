// Package speedtest is the built-in "Speedtest Tracker" integration (M14g2):
// the last internet speed test and the history of a Speedtest Tracker server
// (alexjustesen/speedtest-tracker, API v1). The API token is a connection
// secret the host injects as `Authorization: Bearer …` (ADR 0023); this
// package never sees it. The service keeps its own history, so nothing is
// recorded here.
package speedtest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxBodyBytes = 1 << 20
	// historyLimit is how many results the history asks for: the chart view's
	// point limit.
	historyLimit = integration.MaxChartPoints
)

// Speedtest implements integration.Integration and ConnectionTester.
type Speedtest struct{}

// New returns the Speedtest Tracker integration.
func New() Speedtest { return Speedtest{} }

// Manifest implements integration.Integration.
func (Speedtest) Manifest() integration.Manifest {
	conn := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true}
	return integration.Manifest{
		ID: "speedtest", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryNetwork,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer ",
			},
		},
		Cards: []integration.CardSpec{{
			Type: "speedtest.latest", LabelKey: "latest", View: "counts", Stat: true,
			TTL: 5 * time.Minute, W: 2, H: 2, Fields: []integration.Field{conn},
		}, {
			Type: "speedtest.history", LabelKey: "history", View: "chart", Stat: false,
			TTL: 10 * time.Minute, W: 2, H: 2, Fields: []integration.Field{conn},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection": "Speedtest Tracker server",
				"url":        "Server address",
				"urlHelp":    "The address you open Speedtest Tracker at, e.g. http://192.168.1.10:8080 or https://speed.example.com.",
				"key":        "API token",
				"keyHelp":    "In Speedtest Tracker: your profile menu → API Tokens → create a token with only the \"Read results\" ability. Copy it when it is shown (it is shown once); it does not expire unless you gave it a date.",
				"server":     "Speedtest Tracker server",
				"latest":     "Speedtest: last test",
				"history":    "Speedtest: history",
				"download":   "Download (Mbps)",
				"upload":     "Upload (Mbps)",
				"ping":       "Ping (ms)",
			},
			"es": {
				"connection": "Servidor Speedtest Tracker",
				"url":        "Dirección del servidor",
				"urlHelp":    "La dirección con la que abres Speedtest Tracker, p. ej. http://192.168.1.10:8080 o https://speed.example.com.",
				"key":        "Token de la API",
				"keyHelp":    "En Speedtest Tracker: menú de tu perfil → API Tokens → crea un token solo con el permiso \"Read results\". Cópialo cuando se muestre (solo se muestra una vez); no caduca salvo que le pongas fecha.",
				"server":     "Servidor Speedtest Tracker",
				"latest":     "Speedtest: último test",
				"history":    "Speedtest: historial",
				"download":   "Bajada (Mbps)",
				"upload":     "Subida (Mbps)",
				"ping":       "Ping (ms)",
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path is kept.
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
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

// Fetch implements integration.Integration.
func (Speedtest) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "speedtest.latest":
		body, err := get(ctx, env, base.JoinPath("api", "v1", "results", "latest"), nil)
		if err != nil {
			return integration.Value{}, err
		}
		return latestValue(body)
	case "speedtest.history":
		// The documented parameter is "per.page"; PHP reads it as per_page.
		body, err := get(ctx, env, base.JoinPath("api", "v1", "results"),
			url.Values{"per_page": {itoa(historyLimit)}, "sort": {"-created_at"}})
		if err != nil {
			return integration.Value{}, err
		}
		return historyValue(body)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: the first result
// of the list (an empty list works too, unlike /results/latest).
func (Speedtest) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, base.JoinPath("api", "v1", "results"), url.Values{"per_page": {"1"}})
	if err != nil {
		return err
	}
	_, err = parseList(body)
	return err
}

// get asks for u as JSON and returns the body of a 2xx answer.
func get(ctx context.Context, env integration.Env, u *url.URL, q url.Values) ([]byte, error) {
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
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
