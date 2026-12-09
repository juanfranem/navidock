// Package jellyfin is the built-in "Jellyfin" integration: the newest
// items of a Jellyfin server (M5a), what it is playing now (M5b) and what
// its libraries hold (M5c). The API key is a connection secret the host
// injects as `Authorization: MediaBrowser Token="…"` (ADR 0023, ADR 0025);
// this package never sees it.
package jellyfin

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
	"github.com/juanfranem/navidock/internal/integration/nowplaying"
)

const (
	defaultKind  = "all"
	defaultLimit = 10
	// defaultPostersLimit: a grid of covers shows more than a text list.
	defaultPostersLimit = 12
	maxLimit            = 20
	maxBodyBytes        = 1 << 20
)

// Jellyfin implements integration.Integration and ConnectionTester.
type Jellyfin struct{}

// New returns the Jellyfin integration.
func New() Jellyfin { return Jellyfin{} }

// Manifest implements integration.Integration.
func (Jellyfin) Manifest() integration.Manifest {
	one, most := 1, maxLimit
	return integration.Manifest{
		ID: "jellyfin", Version: "1.3.0", Contract: integration.ContractVersion, Category: integration.CategoryMedia,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "Authorization",
				Prefix: `MediaBrowser Token="`, Suffix: `"`,
			},
		},
		Cards: []integration.CardSpec{{
			Type: "jellyfin.latest", LabelKey: "latest", View: "list", Stat: false,
			TTL: 10 * time.Minute, W: 2, H: 2,
			Fields: latestFields(one, most, defaultLimit),
		}, {
			// The same items as a grid of covers (ADR 0064 Decision 4).
			Type: "jellyfin.latest-posters", LabelKey: "latestPosters", View: "posters", Stat: false,
			TTL: 10 * time.Minute, W: 4, H: 4,
			Fields: latestFields(one, most, defaultPostersLimit),
		}, {
			// Live (ADR 0026): playback changes within seconds.
			Type: "jellyfin.now-playing", LabelKey: "nowPlaying", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true},
				{Key: "showUsers", Type: integration.FieldBoolean, LabelKey: "showUsers", HelpKey: "showUsersHelp",
					Default: json.RawMessage("false")},
				{Key: "covers", Type: integration.FieldBoolean, LabelKey: "covers", HelpKey: "coversHelp",
					Default: json.RawMessage("true")},
			},
		}, {
			// Libraries change slowly; 1 + up to 20 requests per fetch.
			Type: "jellyfin.libraries", LabelKey: "libraries", View: "counts", Stat: false,
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "librariesHelp", Required: true},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":    "Jellyfin server",
				"url":           "Server address",
				"urlHelp":       "The address you open Jellyfin at, e.g. http://192.168.1.10:8096 or https://media.example.com/jellyfin.",
				"key":           "API key",
				"keyHelp":       "In Jellyfin: Dashboard → API Keys → add a key named NaviDock. The key has administrator rights; NaviDock only reads.",
				"latest":        "Jellyfin: recently added",
				"latestPosters": "Jellyfin: recently added (covers)",
				"covers":        "Show covers",
				"coversHelp":    "Shows the poster or album cover next to each stream. Only signed-in users see covers (everyone, if login is off).",
				"server":        "Jellyfin server",
				"kind":          "Show",
				"cardHelp":      "Shows the whole server's newest items (not a single user's).",
				"kindAll":       "Movies, episodes and albums",
				"kindMovies":    "Movies",
				"kindEpisodes":  "Episodes",
				"kindAlbums":    "Music albums",
				"limit":         "Items shown",
				"nowPlaying":    "Jellyfin: now playing",
				"showUsers":     "Show user and device names",
				"showUsersHelp": "Off: only the app is shown (e.g. Android TV). Turn on only if everyone who sees this board may see who is watching what.",
				"libraries":     "Jellyfin: libraries",
				"librariesHelp": "Shows how much each library of the whole server holds: movies, shows, music albums, books…",
			},
			"es": {
				"connection":    "Servidor Jellyfin",
				"url":           "Dirección del servidor",
				"urlHelp":       "La dirección con la que abres Jellyfin, p. ej. http://192.168.1.10:8096 o https://media.example.com/jellyfin.",
				"key":           "Clave de la API",
				"keyHelp":       "En Jellyfin: Panel de control → Claves API → añade una clave llamada NaviDock. La clave tiene permisos de administrador; NaviDock solo lee.",
				"latest":        "Jellyfin: añadido recientemente",
				"latestPosters": "Jellyfin: añadido recientemente (carátulas)",
				"covers":        "Mostrar carátulas",
				"coversHelp":    "Muestra el póster o la carátula del álbum junto a cada reproducción. Solo los usuarios con sesión iniciada ven las carátulas (todos, si el inicio de sesión está desactivado).",
				"server":        "Servidor Jellyfin",
				"kind":          "Mostrar",
				"cardHelp":      "Muestra lo más nuevo de todo el servidor (no de un usuario concreto).",
				"kindAll":       "Películas, episodios y álbumes",
				"kindMovies":    "Películas",
				"kindEpisodes":  "Episodios",
				"kindAlbums":    "Álbumes de música",
				"limit":         "Elementos mostrados",
				"nowPlaying":    "Jellyfin: reproduciendo ahora",
				"showUsers":     "Mostrar nombres de usuario y dispositivo",
				"showUsersHelp": "Desactivado: solo se muestra la aplicación (p. ej. Android TV). Actívalo solo si todos los que ven este tablero pueden saber quién ve qué.",
				"libraries":     "Jellyfin: bibliotecas",
				"librariesHelp": "Muestra el número de elementos de cada biblioteca de todo el servidor: películas, series, álbumes de música, libros…",
			},
		},
	}
}

// latestFields are the fields of the two "recently added" cards.
func latestFields(one, most, limit int) []integration.Field {
	return []integration.Field{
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
			Default: json.RawMessage(strconv.Itoa(limit))},
	}
}

// includeTypes is the includeItemTypes query value of each kind.
var includeTypes = map[string]string{
	"all":      "Movie,Episode,MusicAlbum",
	"movies":   "Movie",
	"episodes": "Episode",
	"albums":   "MusicAlbum",
}

type options struct {
	Kind      string `json:"kind"`
	Limit     int    `json:"limit"`
	ShowUsers bool   `json:"showUsers"`
	// Covers is on unless the card says otherwise, so cards saved before the
	// option existed get it (ADR 0064 Decision 4).
	Covers *bool `json:"covers"`
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path (a reverse proxy's /jellyfin) is kept.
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
func (Jellyfin) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	err := json.Unmarshal(card.Options, &o)
	base, berr := baseURL(card.Connection)
	if card.Type == "jellyfin.libraries" {
		if berr != nil {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: berr}
		}
		return libraries(ctx, env, base)
	}
	if card.Type == "jellyfin.now-playing" {
		if err != nil || berr != nil {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(err, berr)}
		}
		return nowPlaying(ctx, env, base, o.ShowUsers, o.Covers == nil || *o.Covers)
	}
	if o.Kind == "" {
		o.Kind = defaultKind
	}
	if o.Limit == 0 {
		o.Limit = defaultLimit
		if card.Type == "jellyfin.latest-posters" {
			o.Limit = defaultPostersLimit
		}
	}
	types, known := includeTypes[o.Kind]
	if err != nil || berr != nil || !known || o.Limit < 1 || o.Limit > maxLimit {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(err, berr)}
	}
	posters := card.Type == "jellyfin.latest-posters"
	u := base.JoinPath("Items")
	q := url.Values{
		"recursive":              {"true"},
		"sortBy":                 {"DateCreated"},
		"sortOrder":              {"Descending"},
		"isMissing":              {"false"},
		"fields":                 {"DateCreated"},
		"enableTotalRecordCount": {"false"},
		"includeItemTypes":       {types},
		"limit":                  {strconv.Itoa(o.Limit)},
	}
	if posters {
		// Ask for the image tags of the primary image only (ADR 0064).
		q.Set("enableImageTypes", "Primary")
		q.Set("imageTypeLimit", "1")
	}
	u.RawQuery = q.Encode()
	body, err := get(ctx, env, u.String())
	if err != nil {
		return integration.Value{}, err
	}
	var list any
	if posters {
		list, err = parsePosters(body, base, o.Limit)
	} else {
		list, err = parseItems(body, base, o.Limit)
	}
	if err != nil {
		return integration.Value{}, err
	}
	data, err := json.Marshal(list)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data}, nil
}

// nowPlaying is the server's sessions that play something (ADR 0025
// Decision 2): GET /Sessions with the key alone, no user needed.
func nowPlaying(ctx context.Context, env integration.Env, base *url.URL, showUsers, covers bool) (integration.Value, error) {
	d, err := readSessions(ctx, env, base, showUsers, covers)
	if err != nil {
		return integration.Value{}, err
	}
	data, err := json.Marshal(d)
	if err != nil {
		return integration.Value{}, err
	}
	// The stat label stays empty: the UI shows the card's name (ADR 0024).
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(len(d.Items))}}, nil
}

// readSessions asks for the sessions and maps them to progress items.
func readSessions(ctx context.Context, env integration.Env, base *url.URL, showUsers, covers bool) (progressData, error) {
	u := base.JoinPath("Sessions")
	u.RawQuery = url.Values{"activeWithinSeconds": {"960"}}.Encode()
	body, err := get(ctx, env, u.String())
	if err != nil {
		return progressData{}, err
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	return parseSessions(body, base, showUsers, covers, now())
}

// Read returns what the server is playing, without covers, for the merged
// now-playing card (M18d). It sends the request of the jellyfin.now-playing
// card on env.HTTP.
func Read(ctx context.Context, conn *integration.Connection, env integration.Env, showUsers bool) ([]nowplaying.Session, error) {
	base, err := baseURL(conn)
	if err != nil {
		return nil, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	d, err := readSessions(ctx, env, base, showUsers, false)
	if err != nil {
		return nil, err
	}
	out := make([]nowplaying.Session, len(d.Items))
	for i, it := range d.Items {
		out[i] = nowplaying.Session{Title: it.Title, Subtitle: it.Subtitle, Summary: it.Summary,
			URL: it.URL, Progress: it.Progress, State: it.State, ETA: it.ETA}
	}
	return out, nil
}

// TestConnection implements integration.ConnectionTester: GET /System/Info,
// cheap and refused without a valid key.
func (Jellyfin) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, base.JoinPath("System", "Info").String())
	if err != nil {
		return err
	}
	var info map[string]json.RawMessage
	if err := json.Unmarshal(body, &info); err != nil || info == nil {
		return invalid(errors.Join(err, errors.New("system info is not an object")))
	}
	return nil
}

// get asks for u as JSON and returns the body of a 2xx answer, read with
// at most maxBodyBytes.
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
