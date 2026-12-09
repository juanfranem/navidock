// Package tautulli is the built-in "Tautulli" integration (M14c2): what Plex
// is playing now, what was watched last and what was added recently, read
// through Tautulli's API so NaviDock never holds a Plex token. The API key is
// a connection secret the host injects as the `X-Api-Key` header (ADR 0023);
// this package never sees it and never puts one in a URL (Tautulli 2.19 only
// accepts the header).
package tautulli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultKind         = "all"
	defaultHistoryLimit = 10
	maxHistoryLimit     = 25
	defaultAddedLimit   = 12
	maxAddedLimit       = 24
	maxBodyBytes        = 2 << 20

	typeActivity = "tautulli.activity"
	typeHistory  = "tautulli.history"
	typeAdded    = "tautulli.recently-added"
)

// Tautulli implements integration.Integration, ConnectionTester and the
// image interfaces (images.go).
type Tautulli struct{}

// New returns the Tautulli integration.
func New() Tautulli { return Tautulli{} }

// Manifest implements integration.Integration.
func (Tautulli) Manifest() integration.Manifest {
	one, historyMost, addedMost := 1, maxHistoryLimit, maxAddedLimit
	conn := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true}
	showUsers := integration.Field{Key: "showUsers", Type: integration.FieldBoolean, LabelKey: "showUsers", HelpKey: "showUsersHelp",
		Default: json.RawMessage("false")}
	return integration.Manifest{
		ID: "tautulli", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMedia,
		// Who watches what is not for guests (whole integration, spec M14c2).
		Private: true,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "X-Api-Key",
			},
		},
		Cards: []integration.CardSpec{{
			// Live (ADR 0026): playback changes within seconds.
			Type: typeActivity, LabelKey: "activity", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{
				conn, showUsers,
				{Key: "covers", Type: integration.FieldBoolean, LabelKey: "covers", HelpKey: "coversHelp",
					Default: json.RawMessage("true")},
			},
		}, {
			Type: typeHistory, LabelKey: "history", View: "list", Stat: false,
			TTL: 5 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				conn,
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &historyMost,
					Default: json.RawMessage(strconv.Itoa(defaultHistoryLimit))},
				{Key: "showUsers", Type: integration.FieldBoolean, LabelKey: "showNames", HelpKey: "showNamesHelp",
					Default: json.RawMessage("false")},
			},
		}, {
			Type: typeAdded, LabelKey: "recentlyAdded", View: "posters", Stat: false,
			TTL: 10 * time.Minute, W: 4, H: 4,
			Fields: []integration.Field{
				conn,
				{Key: "kind", Type: integration.FieldSelect, LabelKey: "kind", HelpKey: "kindHelp",
					Default: json.RawMessage(strconv.Quote(defaultKind)),
					Choices: []integration.Choice{
						{Value: "all", LabelKey: "kindAll"},
						{Value: "movie", LabelKey: "kindMovie"},
						{Value: "show", LabelKey: "kindShow"},
						{Value: "artist", LabelKey: "kindArtist"},
					}},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &addedMost,
					Default: json.RawMessage(strconv.Itoa(defaultAddedLimit))},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":    "Tautulli server",
				"url":           "Server address",
				"urlHelp":       "The address you open Tautulli at, e.g. http://192.168.1.10:8181 or https://tautulli.example.com (a sub-path set as HTTP root works).",
				"key":           "API key",
				"keyHelp":       "In Tautulli: Settings → Web Interface → API key. Needs Tautulli 2.18 or later. The key gives full access to Tautulli; NaviDock only reads.",
				"server":        "Tautulli server",
				"activity":      "Tautulli: activity",
				"history":       "Tautulli: history",
				"recentlyAdded": "Tautulli: recently added",
				"showUsers":     "Show user and player names",
				"showNames":     "Show user names",
				"showNamesHelp": "Off: nobody is named. Turn on only if everyone who sees this board may know who watched what.",
				"showUsersHelp": "Off: only the app is shown (e.g. Plex Web). Turn on only if everyone who sees this board may know who watches what.",
				"covers":        "Show covers",
				"coversHelp":    "Shows the poster or album cover next to each stream. Only signed-in users see covers (everyone, if login is off).",
				"limit":         "Items shown",
				"kind":          "Show",
				"kindHelp":      "Shows what was added to the whole Plex server.",
				"kindAll":       "Everything",
				"kindMovie":     "Movies",
				"kindShow":      "TV shows",
				"kindArtist":    "Music",
			},
			"es": {
				"connection":    "Servidor Tautulli",
				"url":           "Dirección del servidor",
				"urlHelp":       "La dirección con la que abres Tautulli, p. ej. http://192.168.1.10:8181 o https://tautulli.example.com (también vale un subdirectorio configurado como HTTP root).",
				"key":           "Clave de la API",
				"keyHelp":       "En Tautulli: Settings → Web Interface → API key. Necesita Tautulli 2.18 o posterior. La clave da acceso total a Tautulli; NaviDock solo lee.",
				"server":        "Servidor Tautulli",
				"activity":      "Tautulli: actividad",
				"history":       "Tautulli: historial",
				"recentlyAdded": "Tautulli: añadido recientemente",
				"showUsers":     "Mostrar nombres de usuario y reproductor",
				"showNames":     "Mostrar nombres de usuario",
				"showNamesHelp": "Desactivado: no se nombra a nadie. Actívalo solo si todos los que ven este tablero pueden saber quién vio qué.",
				"showUsersHelp": "Desactivado: solo se muestra la aplicación (p. ej. Plex Web). Actívalo solo si todos los que ven este tablero pueden saber quién ve qué.",
				"covers":        "Mostrar carátulas",
				"coversHelp":    "Muestra el póster o la carátula del álbum junto a cada reproducción. Solo los usuarios con sesión iniciada ven las carátulas (todos, si el inicio de sesión está desactivado).",
				"limit":         "Elementos mostrados",
				"kind":          "Mostrar",
				"kindHelp":      "Muestra lo que se añadió a todo el servidor Plex.",
				"kindAll":       "Todo",
				"kindMovie":     "Películas",
				"kindShow":      "Series",
				"kindArtist":    "Música",
			},
		},
	}
}

type options struct {
	Kind      string `json:"kind"`
	Limit     int    `json:"limit"`
	ShowUsers bool   `json:"showUsers"`
	// Covers is on unless the card says otherwise (ADR 0064 Decision 4).
	Covers *bool `json:"covers"`
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path (Tautulli's HTTP root) is kept.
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

func notConfigured(errs ...error) error {
	return &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(errs...)}
}

// Fetch implements integration.Integration.
func (Tautulli) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	oerr := json.Unmarshal(card.Options, &o)
	base, berr := baseURL(card.Connection)
	if oerr != nil || berr != nil {
		return integration.Value{}, notConfigured(oerr, berr)
	}
	switch card.Type {
	case typeActivity:
		return activity(ctx, env, base, o.ShowUsers, o.Covers == nil || *o.Covers)
	case typeHistory:
		if o.Limit == 0 {
			o.Limit = defaultHistoryLimit
		}
		if o.Limit < 1 || o.Limit > maxHistoryLimit {
			return integration.Value{}, notConfigured(errors.New("limit out of range"))
		}
		return history(ctx, env, base, o.Limit, o.ShowUsers)
	case typeAdded:
		if o.Kind == "" {
			o.Kind = defaultKind
		}
		if o.Limit == 0 {
			o.Limit = defaultAddedLimit
		}
		if !validKind(o.Kind) || o.Limit < 1 || o.Limit > maxAddedLimit {
			return integration.Value{}, notConfigured(errors.New("bad kind or limit"))
		}
		return recentlyAdded(ctx, env, base, o.Kind, o.Limit)
	}
	return integration.Value{}, notConfigured(errors.New("unknown card type"))
}

func validKind(k string) bool {
	switch k {
	case "all", "movie", "show", "artist":
		return true
	}
	return false
}

func activity(ctx context.Context, env integration.Env, base *url.URL, showUsers, covers bool) (integration.Value, error) {
	var d activityData
	if err := call(ctx, env, base, "get_activity", nil, &d); err != nil {
		return integration.Value{}, err
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	out, count, err := parseActivity(d, showUsers, covers, now())
	if err != nil {
		return integration.Value{}, err
	}
	data, err := json.Marshal(out)
	if err != nil {
		return integration.Value{}, err
	}
	// The stat label stays empty: the UI shows the card's name (ADR 0024).
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(count)}}, nil
}

func history(ctx context.Context, env integration.Env, base *url.URL, limit int, showUsers bool) (integration.Value, error) {
	var d historyData
	q := url.Values{"length": {strconv.Itoa(limit)}, "order_column": {"date"}, "order_dir": {"desc"}}
	if err := call(ctx, env, base, "get_history", q, &d); err != nil {
		return integration.Value{}, err
	}
	out, err := parseHistory(d, base, limit, showUsers)
	if err != nil {
		return integration.Value{}, err
	}
	data, err := json.Marshal(out)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data}, nil
}

func recentlyAdded(ctx context.Context, env integration.Env, base *url.URL, kind string, limit int) (integration.Value, error) {
	var d addedData
	q := url.Values{"count": {strconv.Itoa(limit)}}
	if kind != "all" {
		q.Set("media_type", kind)
	}
	if err := call(ctx, env, base, "get_recently_added", q, &d); err != nil {
		return integration.Value{}, err
	}
	out, err := parseAdded(d, base, limit)
	if err != nil {
		return integration.Value{}, err
	}
	data, err := json.Marshal(out)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data}, nil
}

// TestConnection implements integration.ConnectionTester: get_tautulli_info,
// cheap and refused without a valid key.
func (Tautulli) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return notConfigured(err)
	}
	var info map[string]json.RawMessage
	if err := call(ctx, env, base, "get_tautulli_info", nil, &info); err != nil {
		return err
	}
	if info == nil {
		return invalid(errors.New("info is not an object"))
	}
	return nil
}

// envelope is Tautulli's answer to every command.
type envelope struct {
	Response *struct {
		Result  string          `json:"result"`
		Message json.RawMessage `json:"message"`
		Data    json.RawMessage `json:"data"`
	} `json:"response"`
}

// call runs one command: GET <base>/api/v2?cmd=<cmd>&<params>, the key only
// in the header the host adds. It checks response.result and decodes
// response.data into v. Upstream messages are never copied into errors.
func call(ctx context.Context, env integration.Env, base *url.URL, cmd string, params url.Values, v any) error {
	q := url.Values{"cmd": {cmd}}
	for k, vs := range params {
		q[k] = vs
	}
	u := base.JoinPath("api", "v2")
	u.RawQuery = q.Encode()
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
	var e envelope
	if err := json.Unmarshal(body, &e); err != nil || e.Response == nil {
		return invalid(errors.Join(err, errors.New("no response object")))
	}
	if e.Response.Result != "success" {
		if keyMessage(e.Response.Message) {
			return &integration.Error{Code: integration.CodeUpstreamUnauthorized}
		}
		return invalid(errors.New("result is not success"))
	}
	if d := strings.TrimSpace(string(e.Response.Data)); d == "" || d == "null" {
		return invalid(errors.New("no data"))
	}
	if err := json.Unmarshal(e.Response.Data, v); err != nil {
		return invalid(err)
	}
	return nil
}

// keyMessage reports whether an error message says the API key is wrong
// ("Invalid apikey", "Missing API key"…).
func keyMessage(raw json.RawMessage) bool {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return false
	}
	s = strings.ToLower(s)
	return strings.Contains(s, "apikey") || strings.Contains(s, "api key")
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
