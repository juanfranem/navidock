// Package gatus is the built-in "Gatus" integration (M19e1): the endpoints a
// Gatus instance monitors as up/down rows, read from its status API
// (GET /api/v1/endpoints/statuses, https://github.com/TwiN/gatus). Gatus is
// public by default; when it sits behind a gateway that wants a token, the
// optional connection secret is sent by the host as `Authorization: Bearer`
// (ADR 0023) and this package never sees it. Names are untrusted: plain text,
// cut. Only GET requests are sent.
package gatus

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

// Gatus implements integration.Integration and ConnectionTester.
type Gatus struct{}

// New returns the Gatus integration.
func New() Gatus { return Gatus{} }

// Manifest implements integration.Integration.
func (Gatus) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "gatus", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMonitoring,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader,
				Name: "Authorization", Prefix: "Bearer ", Optional: true,
			},
		},
		Cards: []integration.CardSpec{{
			// Endpoint names show what runs inside the network: signed-in only (ADR 0065).
			Type: "gatus.endpoints", LabelKey: "endpoints", View: "status", Stat: true, Private: true,
			TTL: time.Minute, W: 2, H: 3,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "endpointsHelp", Required: true},
				{Key: "show", Type: integration.FieldSelect, LabelKey: "show", Default: json.RawMessage(`"all"`),
					Choices: []integration.Choice{{Value: "all", LabelKey: "showAll"}, {Value: "problems", LabelKey: "showProblems"}}},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":    "Gatus server",
				"url":           "Server address",
				"urlHelp":       "The address you open Gatus at, e.g. http://192.168.1.10:8080 or https://status.example.com, including the sub-path if it sits behind a reverse proxy.",
				"key":           "Access token (optional)",
				"keyHelp":       "Gatus needs none by default. Fill it only if a gateway or reverse proxy in front of Gatus asks for a Bearer token. NaviDock sends it as Authorization: Bearer to this address only.",
				"server":        "Gatus server",
				"endpoints":     "Gatus: endpoints",
				"endpointsHelp": "Shows the endpoints Gatus monitors as up or down, from the newest result of each. Only signed-in users see it (everyone, if login is off), because endpoint names show what runs on your network.",
				"show":          "Show",
				"showAll":       "All endpoints",
				"showProblems":  "Only problems",
			},
			"es": {
				"connection":    "Servidor Gatus",
				"url":           "Dirección del servidor",
				"urlHelp":       "La dirección con la que abres Gatus, p. ej. http://192.168.1.10:8080 o https://estado.example.com, con su subruta si está detrás de un proxy inverso.",
				"key":           "Token de acceso (opcional)",
				"keyHelp":       "Gatus no necesita ninguno por defecto. Rellénalo solo si una pasarela o proxy inverso delante de Gatus pide un token Bearer. NaviDock lo envía como Authorization: Bearer solo a esta dirección.",
				"server":        "Servidor Gatus",
				"endpoints":     "Gatus: endpoints",
				"endpointsHelp": "Muestra los endpoints que vigila Gatus como activos o caídos, según el último resultado de cada uno. Solo lo ven los usuarios con sesión iniciada (todos, si el login está desactivado), porque los nombres muestran qué hay en tu red.", //nolint:misspell // Spanish text
				"show":          "Mostrar",
				"showAll":       "Todos los endpoints",
				"showProblems":  "Solo problemas", //nolint:misspell // Spanish text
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

// endpoint is what the card reads of one entry of the statuses answer.
type endpoint struct {
	Name    string `json:"name"`
	Group   string `json:"group"`
	Results []struct {
		Success bool `json:"success"`
	} `json:"results"`
}

// list asks for the statuses and parses them. In Gatus page and pageSize
// page the results of each endpoint, not the endpoints (all are returned), so
// one result each (the newest) keeps the answer small.
func list(ctx context.Context, env integration.Env, base *url.URL) ([]endpoint, error) {
	u := base.JoinPath("api", "v1", "endpoints", "statuses")
	u.RawQuery = url.Values{"page": {"1"}, "pageSize": {"1"}}.Encode()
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
	var eps []endpoint
	if err := json.Unmarshal(body, &eps); err != nil {
		return nil, invalid(err)
	}
	if eps == nil {
		return nil, invalid(errors.New("no endpoints array"))
	}
	return eps, nil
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

// value builds the status data: the newest result of each endpoint decides
// (success `ok`, failure `error`, none `unknown`).
func value(eps []endpoint, onlyProblems bool) (integration.Value, error) {
	rows := make([]integration.StatusRow, 0, min(len(eps), maxRows))
	up, down, unknown := 0, false, false
	for _, e := range eps {
		st := "unknown"
		if n := len(e.Results); n > 0 {
			st = "error"
			if e.Results[n-1].Success {
				st = "ok"
			}
		}
		switch st {
		case "ok":
			up++
		case "error":
			down = true
		default:
			unknown = true
		}
		name := clean(e.Name, maxName)
		if g := clean(e.Group, maxName); g != "" && name != "" {
			name = clean(g+"/"+name, maxName)
		}
		if name == "" || onlyProblems && st == "ok" || len(rows) == maxRows {
			continue
		}
		rows = append(rows, integration.StatusRow{Name: name, State: st})
	}
	summary := "ok"
	switch {
	case down:
		summary = "error"
	case unknown:
		summary = "warning"
	}
	data, err := json.Marshal(integration.StatusData{Summary: &integration.StatusRow{Name: "Gatus", State: summary}, Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(up) + "/" + strconv.Itoa(len(eps))}}, nil
}

// Fetch implements integration.Integration.
func (Gatus) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "gatus.endpoints" {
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
	eps, err := list(ctx, env, base)
	if err != nil {
		return integration.Value{}, err
	}
	return value(eps, o.Show == "problems")
}

// TestConnection implements integration.ConnectionTester: the statuses
// themselves, one request.
func (Gatus) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return notConfigured(err)
	}
	_, err = list(ctx, env, base)
	return err
}
