// Package bazarr is the built-in "Bazarr" integration (M5f, ADR 0027): the
// health issues of a Bazarr server and how many episodes and movies still
// want subtitles. Bazarr is not a Servarr app, so it has its own small
// client; it only borrows the plain URL and error helpers of
// internal/integration/arr. The API key is a connection secret the host
// injects as `X-API-KEY` (ADR 0023); this package never sees it. Only GET
// requests are sent.
package bazarr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
)

const (
	// maxBodyBytes caps every response: the badges and the status are a few
	// hundred bytes, the health list a few kilobytes.
	maxBodyBytes = 1 << 20
	// maxItems is the `list` view's item limit (ADR 0017).
	maxItems = 50
)

// Bazarr implements integration.Integration and ConnectionTester.
type Bazarr struct{}

// New returns the Bazarr integration.
func New() Bazarr { return Bazarr{} }

// Manifest implements integration.Integration.
func (Bazarr) Manifest() integration.Manifest {
	server := func(help string) []integration.Field {
		return []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}}
	}
	return integration.Manifest{
		ID: "bazarr", Version: "1.0.0", Contract: integration.ContractVersion,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "X-API-KEY",
			},
		},
		Cards: []integration.CardSpec{{
			Type: "bazarr.health", LabelKey: "health", View: "list", Stat: true,
			TTL: 5 * time.Minute, W: 2, H: 2, Fields: server("healthHelp"),
		}, {
			Type: "bazarr.wanted", LabelKey: "wanted", View: "counts", Stat: false,
			TTL: 15 * time.Minute, W: 2, H: 2, Fields: server("wantedHelp"),
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":       "Bazarr server",
				"server":           "Bazarr server",
				"url":              "Server address",
				"urlHelp":          "The address you open Bazarr at, e.g. http://192.168.1.10:6767, including its Base URL if you set one (e.g. https://example.com/bazarr).",
				"key":              "API key",
				"keyHelp":          "In Bazarr: Settings → General → Security → API Key. It does not expire; it has full rights in Bazarr, but NaviDock only reads.",
				"health":           "Bazarr: health",
				"healthHelp":       "Shows the problems Bazarr reports (System → Status → Health); the stat is the number of problems.",
				"wanted":           "Bazarr: wanted",
				"wantedHelp":       "Shows how many episodes and movies still miss subtitles, and how many subtitle providers are paused.",
				"wanted.episodes":  "Episodes",
				"wanted.movies":    "Movies",
				"wanted.providers": "Providers paused",
			},
			"es": {
				"connection":       "Servidor Bazarr",
				"server":           "Servidor Bazarr",
				"url":              "Dirección del servidor",
				"urlHelp":          "La dirección con la que abres Bazarr, p. ej. http://192.168.1.10:6767, con su Base URL si la configuraste (p. ej. https://example.com/bazarr).",
				"key":              "Clave de la API",
				"keyHelp":          "En Bazarr: Settings → General → Security → API Key. No caduca; tiene todos los permisos en Bazarr, pero NaviDock solo lee.",
				"health":           "Bazarr: estado",
				"healthHelp":       "Muestra las incidencias de las que avisa Bazarr (System → Status → Health); la estadística es el número de incidencias.",
				"wanted":           "Bazarr: pendientes",
				"wantedHelp":       "Muestra cuántos episodios y películas siguen sin subtítulos y cuántos proveedores de subtítulos están en pausa.",
				"wanted.episodes":  "Episodios",
				"wanted.movies":    "Películas",
				"wanted.providers": "Proveedores en pausa",
			},
		},
	}
}

// Fetch implements integration.Integration.
func (Bazarr) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	c, err := newClient(card.Connection, env)
	if err != nil {
		return integration.Value{}, err
	}
	switch card.Type {
	case "bazarr.health":
		return c.health(ctx)
	case "bazarr.wanted":
		return c.wanted(ctx)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("unknown card type %q", card.Type)}
}

// TestConnection implements integration.ConnectionTester: GET
// /api/system/status, cheap and refused without a valid key. Only an
// object with a `data` object is accepted, so a login page or another
// service answering 200 fails.
func (Bazarr) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	c, err := newClient(&conn, env)
	if err != nil {
		return err
	}
	body, err := c.get(ctx, "system/status")
	if err != nil {
		return err
	}
	var r struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil || r.Data == nil {
		return arr.Invalid(errors.Join(err, errors.New("system status has no data object")))
	}
	return nil
}

type client struct {
	env  integration.Env
	base *url.URL
}

func newClient(conn *integration.Connection, env integration.Env) (client, error) {
	base, err := arr.BaseURL(conn)
	if err != nil {
		return client{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	return client{env: env, base: base}, nil
}

// get asks for <base>/api/<path> as JSON and returns the body of a 2xx
// answer, read with at most maxBodyBytes.
func (c client) get(ctx context.Context, path string) ([]byte, error) {
	u := c.base.JoinPath(append([]string{"api"}, strings.Split(path, "/")...)...)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		return nil, serr
	}
	return integration.ReadBody(resp, maxBodyBytes)
}

// health reads /api/system/health ({"data": [{"object", "issue"}]}) as a
// `list`: title = issue, source = object. Bazarr gives no severity, so
// every issue is a warning; stat = the number of issues.
func (c client) health(ctx context.Context) (integration.Value, error) {
	body, err := c.get(ctx, "system/health")
	if err != nil {
		return integration.Value{}, err
	}
	var r struct {
		Data *[]struct {
			Object string `json:"object"`
			Issue  string `json:"issue"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return integration.Value{}, arr.Invalid(err)
	}
	if r.Data == nil {
		return integration.Value{}, arr.Invalid(errors.New("no health data array"))
	}
	out := arr.ListData{Items: []arr.ListItem{}}
	issues := 0
	for _, h := range *r.Data {
		issue := strings.TrimSpace(h.Issue)
		if issue == "" {
			continue
		}
		issues++
		if len(out.Items) < maxItems {
			out.Items = append(out.Items, arr.ListItem{Title: issue, Source: strings.TrimSpace(h.Object), Level: "warning"})
		}
	}
	// The stat label stays empty: the UI shows the card's name (ADR 0024).
	return value(out, &integration.Stat{Value: strconv.Itoa(issues)})
}

// wanted reads /api/badges as `counts`: episodes and movies wanting
// subtitles and throttled providers, each linking to its page in Bazarr.
func (c client) wanted(ctx context.Context) (integration.Value, error) {
	body, err := c.get(ctx, "badges")
	if err != nil {
		return integration.Value{}, err
	}
	var b struct {
		Episodes  *int64 `json:"episodes"`
		Movies    *int64 `json:"movies"`
		Providers *int64 `json:"providers"`
	}
	if err := json.Unmarshal(body, &b); err != nil {
		return integration.Value{}, arr.Invalid(err)
	}
	items := []struct {
		key  string
		n    *int64
		page string
	}{
		{"wanted.episodes", b.Episodes, "wanted/series"},
		{"wanted.movies", b.Movies, "wanted/movies"},
		{"wanted.providers", b.Providers, "system/providers"},
	}
	data := integration.CountsData{Items: make([]integration.CountItem, 0, len(items))}
	for _, it := range items {
		if it.n == nil || *it.n < 0 {
			return integration.Value{}, arr.Invalid(fmt.Errorf("badges: no %s count", it.key))
		}
		data.Items = append(data.Items, integration.CountItem{LabelKey: it.key, Value: *it.n, URL: c.base.String() + "/" + it.page})
	}
	return value(data, nil)
}

func value(data any, stat *integration.Stat) (integration.Value, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw, Stat: stat}, nil
}
