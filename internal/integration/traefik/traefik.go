// Package traefik is the built-in "Traefik" integration (M19f4): how many
// routers, services and middlewares a Traefik v3 reverse proxy runs, and which
// routers and services are not working. It reads Traefik's API under /api
// (https://doc.traefik.io/traefik/reference/install-configuration/api-dashboard/).
//
// Traefik's API has no sign-in of its own: it is either open on a LAN-only
// entry point (api.insecure) or behind a router with a basicAuth middleware.
// The connection therefore has an optional password: the user name is an
// ordinary connection field and the password the secret the host builds the
// Basic header from, for the connection's own origin only (ADR 0062). This
// package never sees either and never builds an Authorization header.
//
// The API describes the user's whole proxy setup (router rules, backend URLs,
// middleware settings). The decoding structs declare only the names, statuses
// and error texts that are shown, so nothing else is ever decoded, and every
// request is a GET.
package traefik

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxBodyBytes = 2 << 20
	pageSize     = "100"
	// maxParallel is how many requests one fetch has in flight.
	maxParallel  = 2
	defaultLimit = 10
	mostLimit    = 50
)

// Traefik implements integration.Integration and ConnectionTester.
type Traefik struct{}

// New returns the Traefik integration.
func New() Traefik { return Traefik{} }

// Manifest implements integration.Integration.
func (Traefik) Manifest() integration.Manifest {
	server := func(help string) integration.Field {
		return integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}
	}
	one, most := 1, mostLimit
	return integration.Manifest{
		ID: "traefik", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryNetwork,
		Private: true,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
				{Key: "username", Type: integration.FieldText, LabelKey: "username", HelpKey: "usernameHelp", MaxLength: 100},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "password", HelpKey: "passwordHelp",
				In: integration.SecretInBasic, UserField: "username", Optional: true,
			},
		},
		Cards: []integration.CardSpec{{
			Type: "traefik.overview", LabelKey: "overview", View: "counts", Stat: true,
			TTL: time.Minute, W: 2, H: 1, Fields: []integration.Field{server("overviewHelp")},
		}, {
			Type: "traefik.problems", LabelKey: "problems", View: "list", Stat: true,
			TTL: time.Minute, W: 2, H: 2, Fields: []integration.Field{
				server("problemsHelp"),
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
					Default: json.RawMessage("10")},
			},
		}},
		I18n: map[string]map[string]string{ //nolint:gosec // G101: UI texts, not credentials
			"en": {
				"connection":   "Traefik API",
				"server":       "Traefik API",
				"url":          "API address",
				"urlHelp":      "Where Traefik's API answers: the port of the api.insecure entry point on your LAN (e.g. http://192.168.1.2:8080), or a router to api@internal behind a basicAuth middleware (e.g. https://traefik.example.com). Never publish port 8080 to the internet. Add the sub-path if you set api.basePath. Traefik's API tells whoever reads it how your proxy is set up, and forwardAuth (Authelia, Authentik) is not supported.",
				"username":     "User name",
				"usernameHelp": "The user of the basicAuth middleware. Leave it empty for an open api.insecure port on your LAN.",
				"password":     "Password",
				"passwordHelp": "The password of that user, as set in the basicAuth middleware of the api@internal router. NaviDock sends it as HTTP Basic to this address only and only reads. Leave it empty for an open api.insecure port; forwardAuth is not supported.",
				"overview":     "Traefik: overview",
				"overviewHelp": "Shows how many routers, services and middlewares Traefik runs, and how many have warnings or errors.",
				"problems":     "Traefik: problems",
				"problemsHelp": "Lists the routers and services that are not working: disabled or with a warning, or with servers that are down. Reads the first 100 of each list.",
				"limit":        "How many to show",
				"routers":      "Routers",
				"services":     "Services",
				"middlewares":  "Middlewares",
				"warnings":     "Warnings",
				"errors":       "Errors",
				"allWorking":   "All routers and services are working",
			},
			"es": { //nolint:gosec // G101: UI texts, not credentials
				"connection":   "API de Traefik",
				"server":       "API de Traefik",
				"url":          "Dirección de la API",
				"urlHelp":      "Donde responde la API de Traefik: el puerto del punto de entrada api.insecure en tu red local (p. ej. http://192.168.1.2:8080), o un router a api@internal protegido con un middleware basicAuth (p. ej. https://traefik.example.com). No publiques nunca el puerto 8080 en internet. Añade la subruta si configuraste api.basePath. La API de Traefik cuenta a quien la lee cómo está montado tu proxy, y forwardAuth (Authelia, Authentik) no es compatible.",
				"username":     "Usuario",
				"usernameHelp": "El usuario del middleware basicAuth. Déjalo vacío si es un puerto api.insecure abierto en tu red local.",
				"password":     "Contraseña",
				"passwordHelp": "La contraseña de ese usuario, la del middleware basicAuth del router a api@internal. NaviDock la envía como HTTP Basic solo a esta dirección y solo lee. Déjala vacía si es un puerto api.insecure abierto; forwardAuth no es compatible.",
				"overview":     "Traefik: resumen",
				"overviewHelp": "Muestra cuántos routers, servicios y middlewares ejecuta Traefik, y cuántos tienen avisos o errores.",
				"problems":     "Traefik: incidencias",
				"problemsHelp": "Lista los routers y servicios que no funcionan: desactivados o con aviso, o con servidores caídos. Lee los 100 primeros de cada lista.",
				"limit":        "Cuántos mostrar",
				"routers":      "Routers",
				"services":     "Servicios",
				"middlewares":  "Middlewares",
				"warnings":     "Avisos",
				"errors":       "Errores",
				"allWorking":   "Todos los routers y servicios funcionan",
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query, fragment, user info and
// trailing slash; a sub-path (api.basePath, a reverse proxy's) is kept. User
// info is dropped so that Go's client can never build a Basic header from it.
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

// Fetch implements integration.Integration.
func (Traefik) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "traefik.overview":
		body, err := get(ctx, env, base, "", "overview")
		if err != nil {
			return integration.Value{}, err
		}
		return overviewValue(body)
	case "traefik.problems":
		limit := defaultLimit
		if len(card.Options) > 0 {
			var o struct {
				Limit *int `json:"limit"`
			}
			if err := json.Unmarshal(card.Options, &o); err != nil {
				return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
			}
			if o.Limit != nil {
				limit = *o.Limit
			}
		}
		if limit < 1 || limit > mostLimit {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("limit out of range")}
		}
		entries, err := fetchLists(ctx, env, base)
		if err != nil {
			return integration.Value{}, err
		}
		return problemsValue(entries, limit)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: GET /api/overview,
// which must answer with the sections of Traefik's overview.
func (Traefik) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, base, "", "overview")
	if err != nil {
		return err
	}
	_, err = parseOverview(body)
	return err
}

// list is one of the six lists of problems candidates.
type list struct {
	proto string // "http", "tcp" or "udp"
	kind  string // "routers" or "services"
}

var lists = []list{
	{"http", "routers"}, {"http", "services"},
	{"tcp", "routers"}, {"tcp", "services"},
	{"udp", "routers"}, {"udp", "services"},
}

// fetchLists reads the first page of the six lists, two requests at a time.
// A 404 on a tcp or udp list (no such entry point) is an empty list; the first
// error that happens wins and stops the rest.
func fetchLists(ctx context.Context, env integration.Env, base *url.URL) ([]entry, error) {
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out := make([][]entry, len(lists))
	var once sync.Once
	var first error
	fail := func(err error) {
		once.Do(func() { first = err; cancel() })
	}
	sem := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup
	for i, l := range lists {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			body, err := get(ctx, env, base, "per_page="+pageSize, l.proto, l.kind)
			var ie *integration.Error
			if err != nil && l.proto != "http" && errors.As(err, &ie) && ie.Status == http.StatusNotFound {
				return
			}
			if err == nil {
				out[i], err = parseList(body, l)
			}
			if err != nil {
				fail(err)
			}
		}()
	}
	wg.Wait()
	if first == nil {
		// Goroutines that gave up on a cancelled caller left lists empty.
		first = parent.Err()
	}
	if first != nil {
		return nil, first
	}
	var all []entry
	for _, es := range out {
		all = append(all, es...)
	}
	return all, nil
}

// get asks for <base>/api/<elem...> as JSON and returns the body of a 2xx
// answer, read with at most maxBodyBytes. It is always a GET, and the
// Authorization header is the host's, never this package's.
func get(ctx context.Context, env integration.Env, base *url.URL, query string, elem ...string) ([]byte, error) {
	u := base.JoinPath(append([]string{"api"}, elem...)...)
	u.RawQuery = query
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
