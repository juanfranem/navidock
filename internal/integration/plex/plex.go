// Package plex is the built-in "Plex" integration (M14d): what a Plex Media
// Server is playing now, its newest items as a grid of covers and what its
// libraries hold. The Plex token is a connection secret the host injects as
// the `X-Plex-Token` header, only on requests to the connection's own origin
// (ADR 0023); this package never sees it. NaviDock never talks to plex.tv
// (ADR 0061 Q11): a connection to a plex.tv address is refused, and a
// redirect that leaves the server's address is not followed.
package plex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/nowplaying"
)

const (
	defaultKind  = "all"
	defaultLimit = 12
	maxLimit     = 24
	// maxBodyBytes bounds every answer (a library listing can be long).
	maxBodyBytes = 4 << 20
	// workers bounds the requests in flight per fetch.
	workers = 2
)

// Plex implements integration.Integration, ConnectionTester, Imager and
// ArtworkImager.
type Plex struct{}

// New returns the Plex integration.
func New() Plex { return Plex{} }

// Manifest implements integration.Integration.
func (Plex) Manifest() integration.Manifest {
	one, most := 1, maxLimit
	return integration.Manifest{
		ID: "plex", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMedia,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "token", HelpKey: "tokenHelp",
				In: integration.SecretInHeader, Name: "X-Plex-Token",
			},
		},
		Cards: []integration.CardSpec{{
			// Live (ADR 0026), and private (ADR 0065): it shows what is being
			// watched, and opted in, by whom.
			Type: "plex.now-playing", LabelKey: "nowPlaying", View: "progress", Stat: true, Private: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true},
				{Key: "showUsers", Type: integration.FieldBoolean, LabelKey: "showUsers", HelpKey: "showUsersHelp",
					Default: json.RawMessage("false")},
				{Key: "covers", Type: integration.FieldBoolean, LabelKey: "covers", HelpKey: "coversHelp",
					Default: json.RawMessage("true")},
			},
		}, {
			Type: "plex.latest", LabelKey: "latest", View: "posters", Stat: false,
			TTL: 10 * time.Minute, W: 4, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true},
				{Key: "kind", Type: integration.FieldSelect, LabelKey: "kind", HelpKey: "cardHelp",
					Default: json.RawMessage(strconv.Quote(defaultKind)),
					Choices: []integration.Choice{
						{Value: "all", LabelKey: "kindAll"},
						{Value: "movies", LabelKey: "kindMovies"},
						{Value: "shows", LabelKey: "kindShows"},
						{Value: "music", LabelKey: "kindMusic"},
					}},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
			},
		}, {
			// Libraries change slowly; 1 + up to 20 requests per fetch.
			Type: "plex.libraries", LabelKey: "libraries", View: "counts", Stat: false,
			TTL: 10 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: "librariesHelp", Required: true},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection": "Plex server",
				"url":        "Server address",
				"urlHelp":    "The address of your own Plex Media Server, e.g. http://192.168.1.10:32400 or its https address ending in .plex.direct:32400. NaviDock never uses plex.tv.",
				"token":      "Plex token",
				"tokenHelp": "A Plex token gives access to your whole Plex account, not only this server. NaviDock sends it only to the server address above, never to plex.tv. " +
					"To find it: in Plex Web open an item, then ⋯ → Get Info → View XML, and copy the X-Plex-Token value from the address.",
				"nowPlaying":    "Plex: now playing",
				"showUsers":     "Show user and device names",
				"showUsersHelp": "Off: only the app is shown (e.g. Plex for Android). Turn on only if everyone who sees this board may see who is watching what.",
				"covers":        "Show covers",
				"coversHelp":    "Shows the poster or album cover next to each stream. Only signed-in users see covers (everyone, if login is off).",
				"server":        "Plex server",
				"latest":        "Plex: recently added",
				"kind":          "Show",
				"cardHelp":      "Shows the newest items of every library of the server that are not hidden.",
				"kindAll":       "Movies, episodes and albums",
				"kindMovies":    "Movies",
				"kindShows":     "Episodes",
				"kindMusic":     "Music albums",
				"limit":         "Items shown",
				"libraries":     "Plex: libraries",
				"librariesHelp": "Shows how much each library of the server holds: movies, shows, music artists… Hidden libraries are left out.",
			},
			"es": { //nolint:gosec // texts that say "token", not a credential
				"connection": "Servidor Plex",
				"url":        "Dirección del servidor",
				"urlHelp":    "La dirección de tu propio servidor Plex Media Server, p. ej. http://192.168.1.10:32400 o su dirección https que acaba en .plex.direct:32400. NaviDock nunca usa plex.tv.",
				"token":      "Token de Plex",
				"tokenHelp": "Un token de Plex da acceso a toda tu cuenta de Plex, no solo a este servidor. NaviDock solo lo envía a la dirección del servidor de arriba, nunca a plex.tv. " +
					"Para encontrarlo: en Plex Web abre un elemento, luego ⋯ → Obtener información → Ver XML, y copia el valor de X-Plex-Token de la dirección.",
				"nowPlaying":    "Plex: reproduciendo ahora",
				"showUsers":     "Mostrar nombres de usuario y dispositivo",
				"showUsersHelp": "Desactivado: solo se muestra la aplicación (p. ej. Plex para Android). Actívalo solo si todos los que ven este tablero pueden saber quién ve qué.",
				"covers":        "Mostrar carátulas",
				"coversHelp":    "Muestra el póster o la carátula del álbum junto a cada reproducción. Solo los usuarios con sesión iniciada ven las carátulas (todos, si el inicio de sesión está desactivado).",
				"server":        "Servidor Plex",
				"latest":        "Plex: añadido recientemente",
				"kind":          "Mostrar",
				"cardHelp":      "Muestra lo más nuevo de todas las bibliotecas del servidor que no están ocultas.",
				"kindAll":       "Películas, episodios y álbumes",
				"kindMovies":    "Películas",
				"kindShows":     "Episodios",
				"kindMusic":     "Álbumes de música",
				"limit":         "Elementos mostrados",
				"libraries":     "Plex: bibliotecas",
				"librariesHelp": "Muestra el número de elementos de cada biblioteca del servidor: películas, series, música… Las bibliotecas ocultas no se muestran.",
			},
		},
	}
}

type options struct {
	Kind      string `json:"kind"`
	Limit     int    `json:"limit"`
	ShowUsers bool   `json:"showUsers"`
	// Covers is on unless the card says otherwise.
	Covers *bool `json:"covers"`
}

type connOptions struct {
	URL string `json:"url"`
}

// blockedHost reports whether host is plex.tv or one of its subdomains
// (app.plex.tv included), in any case and with or without a trailing dot.
func blockedHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(host), ".")
	return h == "plex.tv" || strings.HasSuffix(h, ".plex.tv")
}

func blocked(why string) error {
	return &integration.Error{Code: integration.CodeBlockedAddress, Err: errors.New(why)}
}

func notConfigured(err error) error {
	return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path is kept. A plex.tv address is blocked_address.
func baseURL(c *integration.Connection) (*url.URL, error) {
	if c == nil {
		return nil, notConfigured(errors.New("no connection"))
	}
	var o connOptions
	if err := json.Unmarshal(c.Options, &o); err != nil {
		return nil, notConfigured(err)
	}
	u, err := url.Parse(o.URL)
	if err != nil {
		return nil, notConfigured(err)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, notConfigured(errors.New("not an http(s) URL"))
	}
	if blockedHost(u.Hostname()) {
		return nil, blocked("plex.tv is not used")
	}
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

// Fetch implements integration.Integration.
func (Plex) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, err
	}
	var o options
	if err := json.Unmarshal(card.Options, &o); err != nil {
		return integration.Value{}, notConfigured(err)
	}
	switch card.Type {
	case "plex.libraries":
		return libraries(ctx, env, base)
	case "plex.now-playing":
		return nowPlaying(ctx, env, base, o.ShowUsers, o.Covers == nil || *o.Covers)
	case "plex.latest":
		if o.Kind == "" {
			o.Kind = defaultKind
		}
		if o.Limit == 0 {
			o.Limit = defaultLimit
		}
		if _, known := kindTypes[o.Kind]; !known || o.Limit < 1 || o.Limit > maxLimit {
			return integration.Value{}, notConfigured(errors.New("bad options"))
		}
		return latest(ctx, env, base, o.Kind, o.Limit)
	}
	return integration.Value{}, notConfigured(errors.New("unknown card type"))
}

// nowPlaying is the server's sessions: GET /status/sessions.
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
	var mc struct {
		Metadata []metadata `json:"Metadata"`
	}
	if err := get(ctx, env, base.JoinPath("status", "sessions"), nil, &mc); err != nil {
		return progressData{}, err
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	return parseSessions(mc.Metadata, showUsers, covers, now()), nil
}

// Read returns what the server is playing, without covers, for the merged
// now-playing card (M18d). It sends the request of the plex.now-playing card
// on env.HTTP.
func Read(ctx context.Context, conn *integration.Connection, env integration.Env, showUsers bool) ([]nowplaying.Session, error) {
	base, err := baseURL(conn)
	if err != nil {
		return nil, err
	}
	d, err := readSessions(ctx, env, base, showUsers, false)
	if err != nil {
		return nil, err
	}
	out := make([]nowplaying.Session, len(d.Items))
	for i, it := range d.Items {
		out[i] = nowplaying.Session{Title: it.Title, Subtitle: it.Subtitle, Progress: it.Progress, State: it.State, ETA: it.ETA}
	}
	return out, nil
}

// TestConnection implements integration.ConnectionTester: GET
// /library/sections/all, which needs the token (/identity does not).
func (Plex) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return err
	}
	var mc struct{}
	return getSections(ctx, env, base, &mc)
}

// getSections asks for the library listing: /library/sections/all, or, when a
// server answers 404 to it (an older one), the long-standing /library/sections.
func getSections(ctx context.Context, env integration.Env, base *url.URL, v any) error {
	err := get(ctx, env, base.JoinPath("library", "sections", "all"), nil, v)
	var e *integration.Error
	if errors.As(err, &e) && e.Code == integration.CodeUpstreamStatus && e.Status == http.StatusNotFound {
		return get(ctx, env, base.JoinPath("library", "sections"), nil, v)
	}
	return err
}

// window is the X-Plex-Container-Start and -Size of a paged request.
type window struct{ start, size int }

// redirectGuard is a CheckRedirect that refuses to follow a redirect that
// leaves the server's own scheme and host: the token is bound to that origin
// by the host, and nothing may be requested anywhere else (plex.tv least of
// all). It then defers to the host's own policy, prev.
func redirectGuard(prev func(*http.Request, []*http.Request) error, base *url.URL) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if blockedHost(req.URL.Hostname()) || req.URL.Scheme != base.Scheme || !strings.EqualFold(req.URL.Host, base.Host) {
			return blocked("redirect leaves the server's address")
		}
		if prev != nil {
			return prev(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
}

// get asks u as JSON and decodes the MediaContainer of a 2xx answer into v.
// Only GET, only the server's own address, the token never in the URL (the
// host adds it as a header). XML, anything not JSON and an answer without a
// MediaContainer object are invalid_response.
func get(ctx context.Context, env integration.Env, u *url.URL, w *window, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Product", "NaviDock")
	req.Header.Set("X-Plex-Client-Identifier", "navidock")
	if w != nil {
		req.Header.Set("X-Plex-Container-Start", strconv.Itoa(w.start))
		req.Header.Set("X-Plex-Container-Size", strconv.Itoa(w.size))
	}
	client := *env.HTTP // a copy: only its redirect policy changes
	client.CheckRedirect = redirectGuard(client.CheckRedirect, u)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return serr
	}
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return err
	}
	var outer struct {
		MediaContainer json.RawMessage `json:"MediaContainer"`
	}
	if err := json.Unmarshal(body, &outer); err != nil {
		return invalid(err)
	}
	if mc := bytes.TrimSpace(outer.MediaContainer); len(mc) == 0 || mc[0] != '{' {
		return invalid(errors.New("no MediaContainer"))
	}
	if err := json.Unmarshal(outer.MediaContainer, v); err != nil {
		return invalid(err)
	}
	return nil
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

// flexString reads a JSON string or number as text (Plex sends keys as
// either).
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*f = flexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexString(n.String())
	return nil
}

// flag reads a JSON boolean or number as a boolean: anything but false, 0 and
// null is true (Plex's "hidden" is 0, 1 or 2).
type flag bool

func (f *flag) UnmarshalJSON(b []byte) error {
	switch strings.Trim(strings.TrimSpace(string(b)), `"`) {
	case "", "0", "false", "null":
		*f = false
	default:
		*f = true
	}
	return nil
}

// section holds the library fields the cards use (Directory of
// /library/sections/all).
type section struct {
	Key    flexString `json:"key"`
	Type   string     `json:"type"`
	Title  string     `json:"title"`
	Hidden flag       `json:"hidden"`
}

// sectionKey is what a library key looks like: whole digits.
var sectionKey = regexp.MustCompile(`^[0-9]{1,9}$`)

// sections lists the libraries that are not hidden and have a usable key and
// title, in upstream order.
func sections(ctx context.Context, env integration.Env, base *url.URL) ([]section, error) {
	var mc struct {
		Directory []section `json:"Directory"`
	}
	if err := getSections(ctx, env, base, &mc); err != nil {
		return nil, err
	}
	var out []section
	for _, s := range mc.Directory {
		s.Title = strings.TrimSpace(s.Title)
		if !bool(s.Hidden) && s.Title != "" && sectionKey.MatchString(string(s.Key)) {
			out = append(out, s)
		}
	}
	return out, nil
}

// each runs fn for 0..n-1, at most workers at a time, and stops starting new
// ones when ctx ends; it returns after all started calls finished.
func each(ctx context.Context, n int, fn func(i int)) {
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i := range n {
		sem <- struct{}{}
		if ctx.Err() != nil {
			<-sem
			break
		}
		wg.Go(func() {
			defer func() { <-sem }()
			fn(i)
		})
	}
	wg.Wait()
}
