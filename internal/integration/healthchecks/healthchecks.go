// Package healthchecks is the built-in "Healthchecks" integration (M19e1): the
// checks of a Healthchecks project (hosted healthchecks.io or self-hosted) as
// rows with their state, read through the Management API
// (GET /api/v3/checks/, https://healthchecks.io/docs/api/). The read-only API
// key is a connection secret the host injects as `X-Api-Key` (ADR 0023); this
// package never sees it. Names are untrusted: plain text, cut. Only GET
// requests are sent; pinging, pausing and deleting are never done.
package healthchecks

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxBodyBytes = 2 << 20
	maxRows      = 50
	maxName      = 100
)

// Healthchecks implements integration.Integration and ConnectionTester.
type Healthchecks struct{}

// New returns the Healthchecks integration.
func New() Healthchecks { return Healthchecks{} }

// Manifest implements integration.Integration.
func (Healthchecks) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "healthchecks", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMonitoring,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret:      &integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "X-Api-Key"},
		},
		Cards: []integration.CardSpec{{
			// Check names show your jobs and schedules: signed-in only (ADR 0065).
			Type: "healthchecks.checks", LabelKey: "checks", View: "status", Stat: true, Private: true,
			TTL: time.Minute, W: 2, H: 3,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "checksHelp", Required: true},
				{Key: "show", Type: integration.FieldSelect, LabelKey: "show", Default: json.RawMessage(`"all"`),
					Choices: []integration.Choice{{Value: "all", LabelKey: "showAll"}, {Value: "problems", LabelKey: "showProblems"}}},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":   "Healthchecks project",
				"url":          "Server address",
				"urlHelp":      "https://healthchecks.io for the hosted service, or the address of your own server, e.g. http://192.168.1.10:8000, including the sub-path if it sits behind a reverse proxy.",
				"key":          "API key (read-only)",
				"keyHelp":      "In your project open Settings, then API Access, and create a read-only API key (it starts with a letter and has 32 characters). A read-only key can only list checks; delete it there to revoke it. It does not expire.",
				"server":       "Healthchecks project",
				"checks":       "Healthchecks: checks",
				"checksHelp":   "Shows the checks of the project with their state: up, late (in grace time), down, paused or new. Only signed-in users see it (everyone, if login is off), because check names show your jobs.",
				"show":         "Show",
				"showAll":      "All checks",
				"showProblems": "Only problems",
			},
			"es": {
				"connection":   "Proyecto de Healthchecks",
				"url":          "Dirección del servidor",
				"urlHelp":      "https://healthchecks.io para el servicio alojado, o la dirección de tu propio servidor, p. ej. http://192.168.1.10:8000, con su subruta si está detrás de un proxy inverso.",
				"key":          "Clave de API (solo lectura)",
				"keyHelp":      "En tu proyecto abre Settings, luego API Access, y crea una clave de API de solo lectura (empieza por una letra y tiene 32 caracteres). Una clave de solo lectura solo puede listar checks; bórrala ahí para revocarla. No caduca.",
				"server":       "Proyecto de Healthchecks",
				"checks":       "Healthchecks: checks",
				"checksHelp":   "Muestra los checks del proyecto con su estado: activo, con retraso (en periodo de gracia), caído, en pausa o nuevo. Solo lo ven los usuarios con sesión iniciada (todos, si el login está desactivado), porque los nombres muestran tus tareas.",
				"show":         "Mostrar",
				"showAll":      "Todos los checks",
				"showProblems": "Solo problemas", //nolint:misspell // Spanish text
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query or fragment and without a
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

func notConfigured(err error) error {
	return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

type check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// list reads GET /api/v3/checks/ (the trailing slash is part of the path).
func list(ctx context.Context, env integration.Env, base *url.URL) ([]check, error) {
	u := base.JoinPath("api", "v3", "checks") // JoinPath drops the final slash
	u.Path += "/"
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
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return nil, err
	}
	var r struct {
		Checks *[]check `json:"checks"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, invalid(err)
	}
	if r.Checks == nil {
		return nil, invalid(errors.New("no checks array"))
	}
	return *r.Checks, nil
}

// clean makes untrusted text plain: control characters dropped, whitespace
// collapsed, cut to limit characters.
func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r) || !unicode.IsPrint(r):
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		s = strings.TrimSpace(string(r[:limit]))
	}
	return s
}

// stateOf maps a Healthchecks status onto the `status` vocabulary.
func stateOf(status string) string {
	switch status {
	case "up":
		return "ok"
	case "grace":
		return "warning"
	case "down":
		return "error"
	case "paused":
		return "paused"
	}
	return "unknown"
}

func value(cs []check, onlyProblems bool) (integration.Value, error) {
	rows := make([]integration.StatusRow, 0, min(len(cs), maxRows))
	up, down, late := 0, false, false
	for _, c := range cs {
		st := stateOf(c.Status)
		switch st {
		case "ok":
			up++
		case "error":
			down = true
		case "warning", "unknown":
			late = true
		}
		name := clean(c.Name, maxName)
		if name == "" || onlyProblems && (st == "ok" || st == "paused") || len(rows) == maxRows {
			continue
		}
		rows = append(rows, integration.StatusRow{Name: name, State: st})
	}
	summary := "ok"
	switch {
	case down:
		summary = "error"
	case late:
		summary = "warning"
	}
	data, err := json.Marshal(integration.StatusData{Summary: &integration.StatusRow{Name: "Healthchecks", State: summary}, Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(up) + "/" + strconv.Itoa(len(cs))}}, nil
}

// Fetch implements integration.Integration.
func (Healthchecks) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "healthchecks.checks" {
		return integration.Value{}, notConfigured(errors.New("unknown card type " + card.Type))
	}
	var o struct {
		Show string `json:"show"`
	}
	if len(card.Options) > 0 {
		if err := json.Unmarshal(card.Options, &o); err != nil {
			return integration.Value{}, notConfigured(err)
		}
	}
	if o.Show != "" && o.Show != "all" && o.Show != "problems" {
		return integration.Value{}, &integration.Error{Code: integration.CodeInvalidOptions, Err: errors.New("unknown show")}
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, notConfigured(err)
	}
	cs, err := list(ctx, env, base)
	if err != nil {
		return integration.Value{}, err
	}
	return value(cs, o.Show == "problems")
}

// TestConnection implements integration.ConnectionTester: the list of checks,
// refused without a valid key.
func (Healthchecks) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return notConfigured(err)
	}
	_, err = list(ctx, env, base)
	return err
}
