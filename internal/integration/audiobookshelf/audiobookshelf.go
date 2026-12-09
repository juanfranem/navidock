// Package audiobookshelf is the built-in "Audiobookshelf" integration
// (M19a3): the newest items of a server, what its libraries hold and what the
// token's user is listening to. The API token is a connection secret the host
// injects as `Authorization: Bearer …` (ADR 0023); this package never sees it.
package audiobookshelf

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultLimit = 10
	maxLimit     = 20
	maxBodyBytes = 1 << 20
	// workers bounds the requests in flight per fetch.
	workers = 2
)

// Audiobookshelf implements integration.Integration and ConnectionTester.
type Audiobookshelf struct{}

// New returns the Audiobookshelf integration.
func New() Audiobookshelf { return Audiobookshelf{} }

// Manifest implements integration.Integration.
func (Audiobookshelf) Manifest() integration.Manifest {
	one, most := 1, maxLimit
	conn := func(help string) integration.Field {
		return integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}
	}
	return integration.Manifest{
		ID: "audiobookshelf", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMedia,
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
			// 1 + up to 10 requests per fetch.
			Type: "audiobookshelf.latest", LabelKey: "latest", View: "list",
			TTL: 10 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{
				conn("latestHelp"),
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
					Default: json.RawMessage("10")},
			},
		}, {
			Type: "audiobookshelf.libraries", LabelKey: "libraries", View: "counts",
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{conn("librariesHelp")},
		}, {
			// Personal listening of the token's user: signed-in only (ADR 0065).
			Type: "audiobookshelf.in-progress", LabelKey: "inProgress", View: "progress", Private: true,
			TTL: time.Minute, W: 2, H: 2,
			Fields: []integration.Field{conn("inProgressHelp")},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":     "Audiobookshelf server",
				"url":            "Server address",
				"urlHelp":        "The address you open Audiobookshelf at, e.g. http://192.168.1.10:13378 or https://audio.example.com.",
				"key":            "API token",
				"keyHelp":        "In Audiobookshelf: Settings → Users → your user → API token (or Settings → API Keys). The token belongs to that user; NaviDock only reads.",
				"server":         "Audiobookshelf server",
				"latest":         "Audiobookshelf: recently added",
				"latestHelp":     "Shows the newest books and podcasts of all libraries the token's user can see.",
				"limit":          "Items shown",
				"libraries":      "Audiobookshelf: libraries",
				"librariesHelp":  "Shows how many items each library holds.",
				"inProgress":     "Audiobookshelf: listening",
				"inProgressHelp": "Shows what the token's user is listening to, with progress. Only signed-in users see it.",
			},
			"es": {
				"connection":     "Servidor Audiobookshelf",
				"url":            "Dirección del servidor",
				"urlHelp":        "La dirección con la que abres Audiobookshelf, p. ej. http://192.168.1.10:13378 o https://audio.example.com.",
				"key":            "Token de la API",
				"keyHelp":        "En Audiobookshelf: Ajustes → Usuarios → tu usuario → Token de API (o Ajustes → Claves API). El token pertenece a ese usuario; NaviDock solo lee.",
				"server":         "Servidor Audiobookshelf",
				"latest":         "Audiobookshelf: añadido recientemente",
				"latestHelp":     "Muestra los libros y podcasts más nuevos de todas las bibliotecas que ve el usuario del token.",
				"limit":          "Elementos mostrados",
				"libraries":      "Audiobookshelf: bibliotecas",
				"librariesHelp":  "Muestra cuántos elementos tiene cada biblioteca.",
				"inProgress":     "Audiobookshelf: escuchando",
				"inProgressHelp": "Muestra lo que escucha el usuario del token, con su progreso. Solo lo ven los usuarios con sesión iniciada.",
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

func api(base *url.URL, elem ...string) *url.URL {
	return base.JoinPath(append([]string{"api"}, elem...)...)
}

// id is an Audiobookshelf id (`lib_…`, `li_…`, `ep_…`): checked before it
// enters a path or a link.
var id = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// link opens an item in the web client.
func link(base *url.URL, itemID string) string {
	if base == nil || !id.MatchString(itemID) {
		return ""
	}
	return base.String() + "/item/" + itemID
}

// Fetch implements integration.Integration.
func (Audiobookshelf) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	switch card.Type {
	case "audiobookshelf.latest":
		return latest(ctx, card, env)
	case "audiobookshelf.libraries":
		return libraries(ctx, card, env)
	case "audiobookshelf.in-progress":
		return inProgress(ctx, card, env)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type")}
}

// TestConnection implements integration.ConnectionTester: GET /api/libraries,
// cheap and refused without a valid token.
func (Audiobookshelf) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	_, err = listLibraries(ctx, env, base, maxLimit)
	return err
}

// get asks for u as JSON and returns the body of a 2xx answer, read with at
// most maxBodyBytes.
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

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

func notConfigured(errs ...error) error {
	return &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(errs...)}
}

// library holds the fields of a library the cards use.
type library struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// listLibraries is GET /api/libraries: the first max libraries with a name and
// a valid id, in upstream order.
func listLibraries(ctx context.Context, env integration.Env, base *url.URL, most int) ([]library, error) {
	body, err := get(ctx, env, api(base, "libraries"))
	if err != nil {
		return nil, err
	}
	var r struct {
		Libraries *[]library `json:"libraries"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, invalid(err)
	}
	if r.Libraries == nil {
		return nil, invalid(errors.New("no libraries array"))
	}
	var out []library
	for _, l := range *r.Libraries {
		if len(out) == most {
			break
		}
		l.Name = strings.TrimSpace(l.Name)
		if l.Name != "" && id.MatchString(l.ID) {
			out = append(out, l)
		}
	}
	return out, nil
}

// perLibrary runs fn for every library, at most workers at a time, and stops
// starting new ones when ctx ends. Results and errors are by index.
func perLibrary[T any](ctx context.Context, libs []library, fn func(library) (T, error)) ([]T, []error) {
	res := make([]T, len(libs))
	errs := make([]error, len(libs))
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, l := range libs {
		sem <- struct{}{}
		if err := ctx.Err(); err != nil {
			<-sem
			for j := i; j < len(errs); j++ {
				errs[j] = err
			}
			break
		}
		wg.Go(func() {
			defer func() { <-sem }()
			res[i], errs[i] = fn(l)
		})
	}
	wg.Wait()
	return res, errs
}
