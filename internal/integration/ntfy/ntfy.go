// Package ntfy is the built-in "ntfy" integration (M19g): the latest messages
// of one topic on a ntfy server, read by polling. The optional access token is
// a connection secret the host injects as `Authorization: Bearer ...` (ADR
// 0023); this package never sees it. Message text is untrusted: it is returned
// as plain text, cut, and never turned into links.
package ntfy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"sort"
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
	defaultHours = 24
	defaultLimit = 10
)

// topicPattern is ntfy's topic charset; it keeps the topic safe as a URL path
// segment.
var topicPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func validTopic(s string) bool { return topicPattern.MatchString(s) }

// Ntfy implements integration.Integration and ConnectionTester.
type Ntfy struct{}

// New returns the ntfy integration.
func New() Ntfy { return Ntfy{} }

func intp(n int) *int { return &n }

// Manifest implements integration.Integration.
func (Ntfy) Manifest() integration.Manifest {
	return integration.Manifest{
		ID: "ntfy", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMonitoring,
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
			// Notification text is often sensitive: signed-in only (ADR 0065).
			Type: "ntfy.messages", LabelKey: "messages", View: "list", Private: true,
			TTL: time.Minute, W: 3, H: 3,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "messagesHelp", Required: true},
				{Key: "topic", Type: integration.FieldText, LabelKey: "topic", HelpKey: "topicHelp", Required: true, MaxLength: 64},
				{Key: "hours", Type: integration.FieldNumber, LabelKey: "hours", HelpKey: "hoursHelp", Min: intp(1), Max: intp(168), Default: json.RawMessage(`24`)},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", HelpKey: "limitHelp", Min: intp(1), Max: intp(20), Default: json.RawMessage(`10`)},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":   "ntfy server",
				"url":          "Server address",
				"urlHelp":      "The address of your ntfy server, e.g. http://192.168.1.10:8080 or https://ntfy.example.com.",
				"key":          "Access token",
				"keyHelp":      "Only needed for topics that need a login. Create it in the ntfy web app under Account, Access tokens (it starts with tk_); give the user read access to the topic only.",
				"server":       "ntfy server",
				"messages":     "ntfy: messages",
				"messagesHelp": "The latest messages of one topic. Only signed-in users see it (everyone, if login is off), because notifications can hold private details.",
				"topic":        "Topic",
				"topicHelp":    "The topic name: letters, digits, _ and -, up to 64 characters. Anyone who knows a public topic name can read it, so pick a hard-to-guess one or protect it with a token.",
				"hours":        "Look back (hours)",
				"hoursHelp":    "How far back to read messages, from 1 to 168 hours. Default 24.",
				"limit":        "Messages to show",
				"limitHelp":    "From 1 to 20. Default 10.",
			},
			"es": {
				"connection":   "Servidor ntfy",
				"url":          "Dirección del servidor",
				"urlHelp":      "La dirección de tu servidor ntfy, p. ej. http://192.168.1.10:8080 o https://ntfy.example.com.",
				"key":          "Token de acceso",
				"keyHelp":      "Solo hace falta para temas que piden inicio de sesión. Créalo en la web de ntfy, en Cuenta, Tokens de acceso (empieza por tk_); da al usuario acceso de lectura solo a ese tema.",
				"server":       "Servidor ntfy",
				"messages":     "ntfy: mensajes",
				"messagesHelp": "Los últimos mensajes de un tema. Solo lo ven los usuarios con sesión iniciada (todos, si el login está desactivado), porque las notificaciones pueden tener datos privados.",
				"topic":        "Tema",
				"topicHelp":    "El nombre del tema: letras, dígitos, _ y -, hasta 64 caracteres. Quien conozca el nombre de un tema público puede leerlo, así que elige uno difícil de adivinar o protégelo con un token.",
				"hours":        "Mirar atrás (horas)",
				"hoursHelp":    "Horas hacia atrás desde las que leer mensajes, de 1 a 168. Por defecto 24.",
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
	Topic string `json:"topic"`
	Hours int    `json:"hours"`
	Limit int    `json:"limit"`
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

// message is one line of the JSON stream the cards use; other fields (click,
// actions, attachments) are ignored.
type message struct {
	Time     int64  `json:"time"`
	Event    string `json:"event"`
	Title    string `json:"title"`
	Message  string `json:"message"`
	Priority int    `json:"priority"`
}

// messages polls the topic and returns the newest limit messages, newest first.
func messages(ctx context.Context, env integration.Env, base *url.URL, o cardOptions) ([]message, error) {
	u := base.JoinPath(o.Topic, "json")
	u.RawQuery = url.Values{"poll": {"1"}, "since": {strconv.Itoa(o.Hours) + "h"}}.Encode()
	body, err := get(ctx, env, u)
	if err != nil {
		return nil, err
	}
	var all []message
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 0, 64<<10), maxBodyBytes)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var m message
		if err := json.Unmarshal(line, &m); err != nil {
			return nil, invalid(err)
		}
		if m.Event == "message" {
			all = append(all, m)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, invalid(err)
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].Time > all[b].Time })
	if len(all) > o.Limit {
		all = all[:o.Limit]
	}
	return all, nil
}

type listItem struct {
	Title   string `json:"title"`
	Source  string `json:"source,omitempty"`
	Time    string `json:"time,omitempty"`
	Summary string `json:"summary,omitempty"`
	Level   string `json:"level,omitempty"`
}

func level(priority int) string {
	switch {
	case priority >= 5:
		return "error"
	case priority == 4:
		return "warning"
	}
	return ""
}

func listData(topic string, msgs []message) any {
	out := struct {
		Items []listItem `json:"items"`
	}{Items: []listItem{}}
	for _, m := range msgs {
		title, text := clean(m.Title, maxTitle), clean(m.Message, maxText)
		it := listItem{Title: title, Source: topic, Level: level(m.Priority)}
		if title == "" {
			it.Title = clean(m.Message, maxTitle)
		} else {
			it.Summary = text
		}
		if it.Title == "" {
			continue
		}
		if m.Time > 0 {
			it.Time = time.Unix(m.Time, 0).UTC().Format(time.RFC3339)
		}
		out.Items = append(out.Items, it)
	}
	return out
}

// Fetch implements integration.Integration.
func (Ntfy) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "ntfy.messages" {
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
	if !validTopic(o.Topic) {
		return integration.Value{}, notConfigured(errors.New("invalid topic"))
	}
	if o.Hours < 1 || o.Hours > 168 {
		o.Hours = defaultHours
	}
	if o.Limit < 1 || o.Limit > 20 {
		o.Limit = defaultLimit
	}
	msgs, err := messages(ctx, env, base, o)
	if err != nil {
		return integration.Value{}, err
	}
	raw, err := json.Marshal(listData(o.Topic, msgs))
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// TestConnection implements integration.ConnectionTester: ntfy's health
// endpoint. It needs no token, so a wrong token shows on the card instead.
func (Ntfy) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return notConfigured(err)
	}
	body, err := get(ctx, env, base.JoinPath("v1", "health"))
	if err != nil {
		return err
	}
	var h struct {
		Healthy bool `json:"healthy"`
	}
	if err := json.Unmarshal(body, &h); err != nil || !h.Healthy {
		if err == nil {
			err = errors.New("server reports not healthy")
		}
		return invalid(err)
	}
	return nil
}
