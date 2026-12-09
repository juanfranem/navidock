// Package gotify is the built-in "Gotify" integration (M19g): the latest
// messages of a Gotify server. The client token is a connection secret the host
// injects as the `X-Gotify-Key` header (ADR 0023); this package never sees it.
// Message text is untrusted: it is returned as plain text, cut, and never
// turned into links.
package gotify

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
	maxBodyBytes = 1 << 20
	maxTitle     = 120
	maxText      = 300
	defaultLimit = 10
)

// Gotify implements integration.Integration and ConnectionTester.
type Gotify struct{}

// New returns the Gotify integration.
func New() Gotify { return Gotify{} }

func intp(n int) *int { return &n }

// Manifest implements integration.Integration.
func (Gotify) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "gotify", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMonitoring,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret:      &integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "X-Gotify-Key"},
		},
		Cards: []integration.CardSpec{{
			// Notification text is often sensitive: signed-in only (ADR 0065).
			Type: "gotify.messages", LabelKey: "messages", View: "list", Private: true,
			TTL: time.Minute, W: 3, H: 3,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "messagesHelp", Required: true},
				{Key: "appId", Type: integration.FieldNumber, LabelKey: "appId", HelpKey: "appIdHelp", Min: intp(1), Max: intp(1000000)},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", HelpKey: "limitHelp", Min: intp(1), Max: intp(20), Default: json.RawMessage(`10`)},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":   "Gotify server",
				"url":          "Server address",
				"urlHelp":      "The address you open Gotify at, e.g. http://192.168.1.10:8080 or https://gotify.example.com.",
				"key":          "Client token",
				"keyHelp":      "In the Gotify web app open Clients, create a client for NaviDock and copy its token. A client token can read all messages, so use a dedicated one; delete the client to revoke it. It does not expire.",
				"server":       "Gotify server",
				"messages":     "Gotify: messages",
				"messagesHelp": "The latest messages. Only signed-in users see it (everyone, if login is off), because notifications can hold private details.",
				"appId":        "App number (optional)",
				"appIdHelp":    "Leave empty for the messages of every app. To show one app, type its number: it is in the address when you open the app in Gotify.",
				"limit":        "Messages to show",
				"limitHelp":    "From 1 to 20. Default 10.",
			},
			"es": {
				"connection":   "Servidor Gotify",
				"url":          "Dirección del servidor",
				"urlHelp":      "La dirección con la que abres Gotify, p. ej. http://192.168.1.10:8080 o https://gotify.example.com.",
				"key":          "Token de cliente",
				"keyHelp":      "En la web de Gotify abre la sección \"Clients\", crea un cliente para NaviDock y copia su token. Un token de cliente puede leer todos los mensajes, así que usa uno exclusivo; borra el cliente para revocarlo. No caduca.",
				"server":       "Servidor Gotify",
				"messages":     "Gotify: mensajes",
				"messagesHelp": "Los últimos mensajes. Solo lo ven los usuarios con sesión iniciada (todos, si el login está desactivado), porque las notificaciones pueden tener datos privados.",
				"appId":        "Número de app (opcional)",
				"appIdHelp":    "Déjalo vacío para ver los mensajes de todas las apps. Para una sola app, escribe su número: aparece en la dirección al abrir la app en Gotify.",
				"limit":        "Mensajes a mostrar",
				"limitHelp":    "De 1 a 20. Por defecto 10.",
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

type cardOptions struct {
	AppID int `json:"appId"`
	Limit int `json:"limit"`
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

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

func notConfigured(err error) error {
	return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
}

// get does one GET and returns the body of a 200 answer.
func get(ctx context.Context, env integration.Env, u *url.URL) ([]byte, error) {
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

// clean makes untrusted text plain: control characters dropped, whitespace
// collapsed, cut to max characters.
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

// message holds the fields of a Gotify message the card uses.
type message struct {
	AppID    int    `json:"appid"`
	Title    string `json:"title"`
	Message  string `json:"message"`
	Priority int    `json:"priority"`
	Date     string `json:"date"`
}

func messages(ctx context.Context, env integration.Env, base *url.URL, o cardOptions) ([]message, error) {
	u := base.JoinPath("message")
	if o.AppID > 0 {
		u = base.JoinPath("application", strconv.Itoa(o.AppID), "message")
	}
	u.RawQuery = url.Values{"limit": {strconv.Itoa(o.Limit)}}.Encode()
	body, err := get(ctx, env, u)
	if err != nil {
		return nil, err
	}
	var page struct {
		Messages *[]message `json:"messages"`
	}
	if err := json.Unmarshal(body, &page); err != nil || page.Messages == nil {
		if err == nil {
			err = errors.New("no messages array")
		}
		return nil, invalid(err)
	}
	all := *page.Messages
	if len(all) > o.Limit {
		all = all[:o.Limit]
	}
	return all, nil
}

// appNames maps app ids to names. It is only a nicety: any failure gives an
// empty map and the messages have no source.
func appNames(ctx context.Context, env integration.Env, base *url.URL) map[int]string {
	names := map[int]string{}
	body, err := get(ctx, env, base.JoinPath("application"))
	if err != nil {
		return names
	}
	var apps []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	if json.Unmarshal(body, &apps) != nil {
		return names
	}
	for _, a := range apps {
		names[a.ID] = clean(a.Name, 100)
	}
	return names
}

type listItem struct {
	Title   string `json:"title"`
	Source  string `json:"source,omitempty"`
	Time    string `json:"time,omitempty"`
	Summary string `json:"summary,omitempty"`
	Level   string `json:"level,omitempty"`
}

// level maps Gotify's priority (0-10): 8 and up is an error, 5-7 a warning.
func level(priority int) string {
	switch {
	case priority >= 8:
		return "error"
	case priority >= 5:
		return "warning"
	}
	return ""
}

func listData(msgs []message, names map[int]string) any {
	out := struct {
		Items []listItem `json:"items"`
	}{Items: []listItem{}}
	for _, m := range msgs {
		title, text := clean(m.Title, maxTitle), clean(m.Message, maxText)
		it := listItem{Title: title, Source: names[m.AppID], Level: level(m.Priority)}
		if title == "" {
			it.Title = clean(m.Message, maxTitle)
		} else {
			it.Summary = text
		}
		if it.Title == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, m.Date); err == nil {
			it.Time = t.UTC().Format(time.RFC3339)
		}
		out.Items = append(out.Items, it)
	}
	return out
}

// Fetch implements integration.Integration.
func (Gotify) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "gotify.messages" {
		return integration.Value{}, notConfigured(errors.New("unknown card type"))
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, notConfigured(err)
	}
	var o cardOptions
	if err := json.Unmarshal(card.Options, &o); err != nil {
		return integration.Value{}, notConfigured(err)
	}
	if o.Limit < 1 || o.Limit > 20 {
		o.Limit = defaultLimit
	}
	msgs, err := messages(ctx, env, base, o)
	if err != nil {
		return integration.Value{}, err
	}
	raw, err := json.Marshal(listData(msgs, appNames(ctx, env, base)))
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// TestConnection implements integration.ConnectionTester: the current user,
// cheap and refused without a valid client token.
func (Gotify) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return notConfigured(err)
	}
	body, err := get(ctx, env, base.JoinPath("current", "user"))
	if err != nil {
		return err
	}
	var u struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &u); err != nil {
		return invalid(err)
	}
	if u.Name == "" {
		return invalid(errors.New("no user name in the answer"))
	}
	return nil
}
