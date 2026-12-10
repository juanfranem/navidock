// Package beszel is the built-in "Beszel" integration (M19e1): the systems a
// Beszel hub (https://beszel.dev, built on PocketBase) monitors, as up/down
// rows read from its records API (GET /api/collections/systems/records). The
// host signs in with the user's e-mail and password (POST
// /api/collections/users/auth-with-password) and sends the token as the raw
// Authorization header, to the hub's origin only (ADR 0062, 0069, 0083); this
// package never sees the password or the token. Names are untrusted: plain
// text, cut. Only GET requests are sent.
package beszel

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
	perPage      = "200"
)

// Beszel implements integration.Integration and ConnectionTester.
type Beszel struct{}

// New returns the Beszel integration.
func New() Beszel { return Beszel{} }

// Manifest implements integration.Integration.
func (Beszel) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "beszel", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMonitoring,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
				{Key: "email", Type: integration.FieldText, LabelKey: "email", HelpKey: "emailHelp", Required: true, MaxLength: 200},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "password", HelpKey: "passwordHelp",
				In: integration.SecretInSession, UserField: "email",
				Session: &integration.SessionSpec{
					Login:              integration.SessionLogin{Path: "/api/collections/users/auth-with-password", Body: "json", User: "identity", Password: "password", Refused: []int{http.StatusBadRequest}},
					Value:              integration.SessionValue{From: "json", Pointer: "/token"},
					Send:               integration.SessionSend{In: "header", Name: "Authorization"},
					Expired:            []int{http.StatusUnauthorized, http.StatusForbidden},
					AllowAuthorization: true,
				},
			},
		},
		Cards: []integration.CardSpec{{
			// System names show what runs inside the network: signed-in only (ADR 0065).
			Type: "beszel.systems", LabelKey: "systems", View: "status", Stat: true, Private: true,
			TTL: time.Minute, W: 2, H: 3,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "systemsHelp", Required: true},
				{Key: "show", Type: integration.FieldSelect, LabelKey: "show", Default: json.RawMessage(`"all"`),
					Choices: []integration.Choice{{Value: "all", LabelKey: "showAll"}, {Value: "problems", LabelKey: "showProblems"}}},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":   "Beszel hub",
				"url":          "Hub address",
				"urlHelp":      "The address you open Beszel at, e.g. http://192.168.1.10:8090 or https://beszel.example.com.",
				"email":        "E-mail",
				"emailHelp":    "The e-mail of a Beszel user. A read-only user is enough; NaviDock only reads the list of systems.",
				"password":     "Password",
				"passwordHelp": "The password of that user. NaviDock keeps it on the server, signs in itself and sends the session token to this address only. Users with two-factor sign-in are not supported.",
				"server":       "Beszel hub",
				"systems":      "Beszel: systems",
				"systemsHelp":  "Shows the systems Beszel monitors as up, down or paused. Only signed-in users see it (everyone, if login is off), because system names show what runs on your network.",
				"show":         "Show",
				"showAll":      "All systems",
				"showProblems": "Only problems",
			},
			"es": { //nolint:gosec // UI labels, not credentials
				"connection":   "Hub de Beszel",
				"url":          "Dirección del hub",
				"urlHelp":      "La dirección con la que abres Beszel, p. ej. http://192.168.1.10:8090 o https://beszel.example.com.",
				"email":        "Correo electrónico",
				"emailHelp":    "El correo de un usuario de Beszel. Basta un usuario de solo lectura; NaviDock solo lee la lista de sistemas.",
				"password":     "Contraseña",
				"passwordHelp": "La contraseña de ese usuario. NaviDock la guarda en el servidor, inicia sesión por sí mismo y envía el token de sesión solo a esta dirección. Los usuarios con doble factor no están soportados.",
				"server":       "Hub de Beszel",
				"systems":      "Beszel: sistemas",
				"systemsHelp":  "Muestra los sistemas que vigila Beszel como activos, caídos o en pausa. Solo lo ven los usuarios con sesión iniciada (todos, si el login está desactivado), porque los nombres muestran qué hay en tu red.", //nolint:misspell // Spanish text
				"show":         "Mostrar",
				"showAll":      "Todos los sistemas",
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

// system is what the card reads of one record of the systems collection.
type system struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// list asks for the systems (the host adds the token) and parses them.
func list(ctx context.Context, env integration.Env, base *url.URL) ([]system, error) {
	u := base.JoinPath("api", "collections", "systems", "records")
	u.RawQuery = url.Values{"perPage": {perPage}, "sort": {"name"}, "fields": {"name,status"}}.Encode()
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
	var page struct {
		Items []system `json:"items"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, invalid(err)
	}
	if page.Items == nil {
		return nil, invalid(errors.New("no items array"))
	}
	return page.Items, nil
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

// value builds the status data: `up` is ok, `down` error, `paused` paused,
// `pending` and anything else unknown.
func value(systems []system, onlyProblems bool) (integration.Value, error) {
	rows := make([]integration.StatusRow, 0, min(len(systems), maxRows))
	up, down, unknown := 0, false, false
	for _, s := range systems {
		st := "unknown"
		switch s.Status {
		case "up":
			st = "ok"
			up++
		case "down":
			st = "error"
			down = true
		case "paused":
			st = "paused"
		default:
			unknown = true
		}
		name := clean(s.Name, maxName)
		if name == "" || onlyProblems && (st == "ok" || st == "paused") || len(rows) == maxRows {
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
	data, err := json.Marshal(integration.StatusData{Summary: &integration.StatusRow{Name: "Beszel", State: summary}, Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(up) + "/" + strconv.Itoa(len(systems))}}, nil
}

// Fetch implements integration.Integration.
func (Beszel) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "beszel.systems" {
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
	systems, err := list(ctx, env, base)
	if err != nil {
		return integration.Value{}, err
	}
	return value(systems, o.Show == "problems")
}

// TestConnection implements integration.ConnectionTester: the list itself,
// one request after the host's sign-in.
func (Beszel) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return notConfigured(err)
	}
	_, err = list(ctx, env, base)
	return err
}
