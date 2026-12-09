// Package jackett is the built-in "Jackett" integration (M19c): how many of the
// indexers a Jackett server proxies work and which ones fail. The API key is a
// connection secret the host injects as the `apikey` query parameter (ADR 0023);
// this package never sees it.
package jackett

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxBodyBytes = 1 << 20
	// maxRows is the status view's item limit (ADR 0042).
	maxRows = 50
)

// Jackett implements integration.Integration and ConnectionTester.
type Jackett struct{}

// New returns the Jackett integration.
func New() Jackett { return Jackett{} }

// Manifest implements integration.Integration.
func (Jackett) Manifest() integration.Manifest {
	conn := func(help string) []integration.Field {
		return []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}}
	}
	return integration.Manifest{
		ID: "jackett", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryArr,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret:      &integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInQuery, Name: "apikey"},
		},
		Cards: []integration.CardSpec{{
			Type: "jackett.summary", LabelKey: "summary", View: "counts",
			TTL: 5 * time.Minute, W: 2, H: 2,
			Fields: conn("summaryHelp"),
		}, {
			// Indexer names show which trackers the user belongs to: signed-in
			// only (ADR 0065).
			Type: "jackett.indexers", LabelKey: "indexers", View: "status", Private: true,
			TTL: 5 * time.Minute, W: 2, H: 3,
			Fields: conn("indexersHelp"),
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":   "Jackett server",
				"url":          "Server address",
				"urlHelp":      "The address you open Jackett at, e.g. http://192.168.1.10:9117 or https://jackett.example.com.",
				"key":          "API key",
				"keyHelp":      "Shown at the top right of the Jackett dashboard as \"API Key\". It does not expire unless you regenerate it; NaviDock only reads. Jackett must have no admin password set, or the key is not enough.",
				"server":       "Jackett server",
				"summary":      "Jackett: indexers",
				"summaryHelp":  "Shows how many indexers are set up and how many currently report an error.",
				"indexers":     "Jackett: indexer status",
				"indexersHelp": "Lists every configured indexer with OK or error. Only signed-in users see it.",
				"configured":   "Indexers",
				"withErrors":   "With errors",
			},
			"es": {
				"connection":   "Servidor Jackett",
				"url":          "Dirección del servidor",
				"urlHelp":      "La dirección con la que abres Jackett, p. ej. http://192.168.1.10:9117 o https://jackett.example.com.",
				"key":          "Clave de API",
				"keyHelp":      "Aparece arriba a la derecha en el panel de Jackett como \"API Key\". No caduca salvo que la regeneres; NaviDock solo lee. Jackett no debe tener contraseña de administrador, o la clave no basta.",
				"server":       "Servidor Jackett",
				"summary":      "Jackett: indexadores",
				"summaryHelp":  "Muestra cuántos indexadores hay configurados y cuántos informan de un error ahora.",
				"indexers":     "Jackett: estado de indexadores",
				"indexersHelp": "Lista cada indexador configurado con OK o error. Solo lo ven los usuarios con sesión iniciada.",
				"configured":   "Indexadores",
				"withErrors":   "Con errores",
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

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

func notConfigured(err error) error {
	return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
}

// indexer holds the fields of an indexer the cards use (Jackett's
// /api/v2.0/indexers); other fields are ignored.
type indexer struct {
	Name       string  `json:"name"`
	Configured *bool   `json:"configured"`
	LastError  *string `json:"last_error"`
}

func (i indexer) failing() bool { return i.LastError != nil && strings.TrimSpace(*i.LastError) != "" }

// indexers is GET /api/v2.0/indexers?configured=true: the configured, named
// indexers. The upstream's error text is never kept.
func indexers(ctx context.Context, env integration.Env, base *url.URL) ([]indexer, error) {
	u := base.JoinPath("api", "v2.0", "indexers")
	u.RawQuery = url.Values{"configured": {"true"}}.Encode()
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
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return nil, err
	}
	var all []indexer
	if err := json.Unmarshal(body, &all); err != nil || all == nil {
		if err == nil {
			err = errors.New("no indexers array")
		}
		return nil, invalid(err)
	}
	out := all[:0]
	for _, i := range all {
		i.Name = strings.TrimSpace(i.Name)
		if i.Name != "" && (i.Configured == nil || *i.Configured) {
			out = append(out, i)
		}
	}
	return out, nil
}

// Fetch implements integration.Integration.
func (Jackett) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "jackett.summary" && card.Type != "jackett.indexers" {
		return integration.Value{}, notConfigured(errors.New("unknown card type"))
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, notConfigured(err)
	}
	list, err := indexers(ctx, env, base)
	if err != nil {
		return integration.Value{}, err
	}
	var data any
	if card.Type == "jackett.summary" {
		failing := 0
		for _, i := range list {
			if i.failing() {
				failing++
			}
		}
		data = integration.CountsData{Items: []integration.CountItem{
			{LabelKey: "configured", Value: int64(len(list))},
			{LabelKey: "withErrors", Value: int64(failing)},
		}}
	} else {
		data = statusData(list)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// statusData has one row per indexer, failing ones first, then by name.
func statusData(list []indexer) integration.StatusData {
	sort.SliceStable(list, func(a, b int) bool {
		if fa, fb := list[a].failing(), list[b].failing(); fa != fb {
			return fa
		}
		return strings.ToLower(list[a].Name) < strings.ToLower(list[b].Name)
	})
	out := integration.StatusData{Items: []integration.StatusRow{}}
	for _, i := range list {
		if len(out.Items) == maxRows {
			break
		}
		state := "ok"
		if i.failing() {
			state = "error"
		}
		out.Items = append(out.Items, integration.StatusRow{Name: i.Name, State: state})
	}
	return out
}

// TestConnection implements integration.ConnectionTester: the indexers
// request, cheap and refused without a valid key.
func (Jackett) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return notConfigured(err)
	}
	_, err = indexers(ctx, env, base)
	return err
}
