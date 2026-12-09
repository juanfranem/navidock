// Package emby is the built-in "Emby" integration (M19a1): the newest items
// of an Emby server, what it is playing now and what its libraries hold. The
// API key is a connection secret the host injects as the `X-Emby-Token`
// header (ADR 0023, as Jellyfin's in ADR 0025); this package never sees it.
// Emby's API is close to Jellyfin's but not the same (routes under /emby,
// whole-number item ids, other web links), so it has its own package.
package emby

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
	defaultKind  = "all"
	defaultLimit = 10
	maxLimit     = 20
	maxBodyBytes = 1 << 20
	// apiPrefix is the path every documented route lives under.
	apiPrefix = "emby"
)

// Emby implements integration.Integration and ConnectionTester.
type Emby struct{}

// New returns the Emby integration.
func New() Emby { return Emby{} }

// Manifest implements integration.Integration.
func (Emby) Manifest() integration.Manifest {
	one, most := 1, maxLimit
	return integration.Manifest{
		ID: "emby", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMedia,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "X-Emby-Token",
			},
		},
		Cards: []integration.CardSpec{{
			Type: "emby.latest", LabelKey: "latest", View: "list", Stat: false,
			TTL: 10 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true},
				{Key: "kind", Type: integration.FieldSelect, LabelKey: "kind", HelpKey: "cardHelp",
					Default: json.RawMessage(strconv.Quote(defaultKind)),
					Choices: []integration.Choice{
						{Value: "all", LabelKey: "kindAll"},
						{Value: "movies", LabelKey: "kindMovies"},
						{Value: "episodes", LabelKey: "kindEpisodes"},
						{Value: "albums", LabelKey: "kindAlbums"},
					}},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
			},
		}, {
			// Live (ADR 0026): playback changes within seconds.
			Type: "emby.now-playing", LabelKey: "nowPlaying", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true},
				{Key: "showUsers", Type: integration.FieldBoolean, LabelKey: "showUsers", HelpKey: "showUsersHelp",
					Default: json.RawMessage("false")},
			},
		}, {
			// Libraries change slowly; 1 + up to 20 requests per fetch.
			Type: "emby.libraries", LabelKey: "libraries", View: "counts", Stat: false,
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "librariesHelp", Required: true},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":    "Emby server",
				"url":           "Server address",
				"urlHelp":       "The address you open Emby at, e.g. http://192.168.1.10:8096 or https://media.example.com.",
				"key":           "API key",
				"keyHelp":       "In Emby: Dashboard → Advanced → API Keys → New API Key, named NaviDock. The key has administrator rights; NaviDock only reads.",
				"latest":        "Emby: recently added",
				"server":        "Emby server",
				"kind":          "Show",
				"cardHelp":      "Shows the whole server's newest items (not a single user's).",
				"kindAll":       "Movies, episodes and albums",
				"kindMovies":    "Movies",
				"kindEpisodes":  "Episodes",
				"kindAlbums":    "Music albums",
				"limit":         "Items shown",
				"nowPlaying":    "Emby: now playing",
				"showUsers":     "Show user and device names",
				"showUsersHelp": "Off: only the app is shown (e.g. Emby for Android TV). Turn on only if everyone who sees this board may see who is watching what.",
				"libraries":     "Emby: libraries",
				"librariesHelp": "Shows how much each library of the whole server holds: movies, shows, music albums…",
			},
			"es": {
				"connection":    "Servidor Emby",
				"url":           "Dirección del servidor",
				"urlHelp":       "La dirección con la que abres Emby, p. ej. http://192.168.1.10:8096 o https://media.example.com.",
				"key":           "Clave de la API",
				"keyHelp":       "En Emby: Panel de control → Avanzado → Claves API → Nueva clave API, llamada NaviDock. La clave tiene permisos de administrador; NaviDock solo lee.",
				"latest":        "Emby: añadido recientemente",
				"server":        "Servidor Emby",
				"kind":          "Mostrar",
				"cardHelp":      "Muestra lo más nuevo de todo el servidor (no de un usuario concreto).",
				"kindAll":       "Películas, episodios y álbumes",
				"kindMovies":    "Películas",
				"kindEpisodes":  "Episodios",
				"kindAlbums":    "Álbumes de música",
				"limit":         "Elementos mostrados",
				"nowPlaying":    "Emby: reproduciendo ahora",
				"showUsers":     "Mostrar nombres de usuario y dispositivo",
				"showUsersHelp": "Desactivado: solo se muestra la aplicación (p. ej. Emby for Android TV). Actívalo solo si todos los que ven este tablero pueden saber quién ve qué.",
				"libraries":     "Emby: bibliotecas",
				"librariesHelp": "Muestra el número de elementos de cada biblioteca de todo el servidor: películas, series, álbumes de música…",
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
	u.User = nil // links with userinfo are dropped by the host; keep them working
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

// api is the address of an API route under the server's /emby prefix.
func api(base *url.URL, elem ...string) *url.URL {
	return base.JoinPath(append([]string{apiPrefix}, elem...)...)
}

// Fetch implements integration.Integration.
func (Emby) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	switch card.Type {
	case "emby.latest":
		return latest(ctx, card, env)
	case "emby.now-playing":
		return nowPlaying(ctx, card, env)
	case "emby.libraries":
		return libraries(ctx, card, env)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type")}
}

// TestConnection implements integration.ConnectionTester: GET
// /emby/System/Info, cheap and refused without a valid key.
func (Emby) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, api(base, "System", "Info").String())
	if err != nil {
		return err
	}
	var info map[string]json.RawMessage
	if err := json.Unmarshal(body, &info); err != nil || info == nil {
		return invalid(errors.Join(err, errors.New("system info is not an object")))
	}
	return nil
}

// get asks for u as JSON and returns the body of a 2xx answer, read with at
// most maxBodyBytes.
func get(ctx context.Context, env integration.Env, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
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
