// Package tdarr is the built-in "Tdarr" integration (M19c): the transcode and
// health-check queues and the space transcoding has saved. The optional API key
// is a connection secret the host injects as the `x-api-key` header (ADR 0023);
// this package never sees it.
package tdarr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const maxBodyBytes = 1 << 20

// statsQuery is the constant body of Tdarr's read-only statistics query
// (POST /api/v2/cruddb); nothing the user types enters it.
const statsQuery = `{"data":{"collection":"StatisticsJSONDB","mode":"getById","docID":"statistics"}}`

// Tdarr implements integration.Integration and ConnectionTester.
type Tdarr struct{}

// New returns the Tdarr integration.
func New() Tdarr { return Tdarr{} }

// Manifest implements integration.Integration.
func (Tdarr) Manifest() integration.Manifest {
	conn := func(help string) []integration.Field {
		return []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}}
	}
	return integration.Manifest{
		ID: "tdarr", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryMedia,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			// Servers without API-key protection work with no key (ADR 0045).
			Secret: &integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "x-api-key", Optional: true},
		},
		Cards: []integration.CardSpec{{
			// The user's own LAN service, no quotas: a short TTL is fine (ADR 0032).
			Type: "tdarr.queue", LabelKey: "queue", View: "counts",
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: conn("queueHelp"),
		}, {
			Type: "tdarr.savings", LabelKey: "savings", View: "counts",
			TTL: 10 * time.Minute, W: 2, H: 2,
			Fields: conn("savingsHelp"),
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":     "Tdarr server",
				"url":            "Server address",
				"urlHelp":        "The address you open Tdarr at, e.g. http://192.168.1.10:8265 or https://tdarr.example.com.",
				"key":            "API key (optional)",
				"keyHelp":        "Only if you turned on API-key protection in Tdarr (Options → Security → API keys); leave empty otherwise. NaviDock only reads.",
				"server":         "Tdarr server",
				"queue":          "Tdarr: queue",
				"queueHelp":      "Shows how many files wait to be transcoded and health-checked, and how many failed.",
				"savings":        "Tdarr: space saved",
				"savingsHelp":    "Shows how much disk space transcoding has saved (in GB) and how many files were processed (transcoded or not required).",
				"transcodeQueue": "Transcode queue",
				"healthQueue":    "Health-check queue",
				"errors":         "Errors",
				"spaceSaved":     "Space saved (GB)",
				"processed":      "Files processed",
			},
			"es": {
				"connection":     "Servidor Tdarr",
				"url":            "Dirección del servidor",
				"urlHelp":        "La dirección con la que abres Tdarr, p. ej. http://192.168.1.10:8265 o https://tdarr.example.com.",
				"key":            "Clave de API (opcional)",
				"keyHelp":        "Solo si has activado la protección por clave de API en Tdarr (Opciones → Seguridad → Claves API); si no, déjala vacía. NaviDock solo lee.",
				"server":         "Servidor Tdarr",
				"queue":          "Tdarr: cola",
				"queueHelp":      "Muestra cuántos archivos esperan transcodificación y comprobación de salud, y cuántos han fallado.",
				"savings":        "Tdarr: espacio ahorrado",
				"savingsHelp":    "Muestra el espacio en disco (en GB) que ha ahorrado la transcodificación y el número de archivos procesados (transcodificados o que no lo necesitaban).",
				"transcodeQueue": "Cola de transcodificación",
				"healthQueue":    "Cola de comprobación",
				"errors":         "Errores",
				"spaceSaved":     "Espacio ahorrado (GB)",
				"processed":      "Archivos procesados",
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

// do sends the request and returns the body of a 2xx answer, read with at
// most maxBodyBytes.
func do(env integration.Env, req *http.Request) ([]byte, error) {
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

// stats is Tdarr's statistics document: the fields the cards read. Counters
// 1-3 are the transcode queue, successes and errors; 4-6 the same for health
// checks. A missing field is nil so it can be told from zero.
type stats struct {
	Transcodeq *float64 `json:"table1Count"`
	Transcoded *float64 `json:"table2Count"`
	Transerr   *float64 `json:"table3Count"`
	Healthq    *float64 `json:"table4Count"`
	Healtherr  *float64 `json:"table6Count"`
	SizeDiff   *float64 `json:"sizeDiff"`
}

// count is a counter as a whole number; missing, negative or absurd values
// are invalid.
func count(f *float64) (int64, error) {
	if f == nil || *f < 0 || *f > 1<<53 || math.IsNaN(*f) {
		return 0, invalid(errors.New("missing or invalid counter"))
	}
	return int64(*f), nil
}

func readStats(ctx context.Context, env integration.Env, base *url.URL) (stats, error) {
	u := base.JoinPath("api", "v2", "cruddb")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader([]byte(statsQuery)))
	if err != nil {
		return stats{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	body, err := do(env, req)
	if err != nil {
		return stats{}, err
	}
	var s stats
	if err := json.Unmarshal(body, &s); err != nil {
		return stats{}, invalid(err)
	}
	return s, nil
}

// Fetch implements integration.Integration.
func (Tdarr) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	if card.Type != "tdarr.queue" && card.Type != "tdarr.savings" {
		return integration.Value{}, notConfigured(errors.New("unknown card type"))
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, notConfigured(err)
	}
	s, err := readStats(ctx, env, base)
	if err != nil {
		return integration.Value{}, err
	}
	var items []integration.CountItem
	if card.Type == "tdarr.queue" {
		items, err = queueItems(s)
	} else {
		items, err = savingsItems(s)
	}
	if err != nil {
		return integration.Value{}, err
	}
	raw, err := json.Marshal(integration.CountsData{Items: items})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

func queueItems(s stats) ([]integration.CountItem, error) {
	var v [4]int64
	for i, f := range []*float64{s.Transcodeq, s.Healthq, s.Transerr, s.Healtherr} {
		n, err := count(f)
		if err != nil {
			return nil, err
		}
		v[i] = n
	}
	return []integration.CountItem{
		{LabelKey: "transcodeQueue", Value: v[0]},
		{LabelKey: "healthQueue", Value: v[1]},
		{LabelKey: "errors", Value: v[2] + v[3]},
	}, nil
}

func savingsItems(s stats) ([]integration.CountItem, error) {
	done, err := count(s.Transcoded)
	if err != nil {
		return nil, err
	}
	if s.SizeDiff == nil || math.IsNaN(*s.SizeDiff) || math.IsInf(*s.SizeDiff, 0) {
		return nil, invalid(errors.New("no sizeDiff"))
	}
	// Tdarr reports GB; a negative difference (output larger than input) is 0.
	saved := int64(math.Round(math.Max(0, math.Min(*s.SizeDiff, 1<<40))))
	return []integration.CountItem{
		{LabelKey: "spaceSaved", Value: saved},
		{LabelKey: "processed", Value: done},
	}, nil
}

// TestConnection implements integration.ConnectionTester: GET /api/v2/status,
// which answers `{"status":"good",…}` and is refused with a wrong key.
func (Tdarr) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return notConfigured(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.JoinPath("api", "v2", "status").String(), nil)
	if err != nil {
		return err
	}
	body, err := do(env, req)
	if err != nil {
		return err
	}
	var r struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return invalid(err)
	}
	if r.Status == "" {
		return invalid(errors.New("no status"))
	}
	return nil
}
