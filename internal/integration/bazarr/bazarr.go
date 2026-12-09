// Package bazarr is the built-in "Bazarr" integration (M5f, ADR 0027): the
// health issues of a Bazarr server and how many episodes and movies still
// want subtitles. Bazarr is not a Servarr app: it shares only the request
// helper of internal/integration/arr (API root "api"); the parsing is its
// own. The API key is a connection secret the host
// injects as `X-API-KEY` (ADR 0023); this package never sees it. Only GET
// requests are sent.
package bazarr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
)

const (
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
		ID: "bazarr", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryArr,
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
		return health(ctx, c)
	case "bazarr.wanted":
		return wanted(ctx, c)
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
	body, err := c.Get(ctx, "system/status", nil)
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

// apiRoot is Bazarr's API root: requests go to <url>/api/<path> through
// the shared arr request helper (GET, JSON, status mapping, body cap).
const apiRoot = "api"

func newClient(conn *integration.Connection, env integration.Env) (arr.Client, error) {
	return arr.NewClient(conn, env, apiRoot)
}

// health reads /api/system/health ({"data": [{"object", "issue"}]}) as a
// `list`: title = issue, source = object. Bazarr gives no severity, so
// every issue is a warning; stat = the number of issues.
func health(ctx context.Context, c arr.Client) (integration.Value, error) {
	body, err := c.Get(ctx, "system/health", nil)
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
	return arr.Value(out, &integration.Stat{Value: strconv.Itoa(issues)})
}

// wanted reads /api/badges as `counts`: episodes and movies wanting
// subtitles and throttled providers, each linking to its page in Bazarr.
func wanted(ctx context.Context, c arr.Client) (integration.Value, error) {
	body, err := c.Get(ctx, "badges", nil)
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
		data.Items = append(data.Items, integration.CountItem{LabelKey: it.key, Value: *it.n, URL: c.Base.String() + "/" + it.page})
	}
	return arr.Value(data, nil)
}
