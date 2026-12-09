// Package immich is the built-in "Immich" integration (M14g1): how many
// photos and videos an Immich server holds and how full its disk is. The API
// key is a connection secret the host injects as `x-api-key` (ADR 0023);
// this package never sees it.
package immich

import (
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

const (
	maxBodyBytes = 1 << 20
	gib          = 1 << 30
	// Disk usage levels (percent) the storage gauge warns at.
	warnPercent  = 85
	errorPercent = 95
)

// Immich implements integration.Integration and ConnectionTester.
type Immich struct{}

// New returns the Immich integration.
func New() Immich { return Immich{} }

// Manifest implements integration.Integration.
func (Immich) Manifest() integration.Manifest {
	server := func(help string) []integration.Field {
		return []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", HelpKey: help, Required: true}}
	}
	return integration.Manifest{
		ID: "immich", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryApps,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "x-api-key",
			},
		},
		Cards: []integration.CardSpec{{
			Type: "immich.stats", LabelKey: "stats", View: "counts", Stat: false,
			TTL: 10 * time.Minute, W: 2, H: 2, Fields: server("statsHelp"),
		}, {
			Type: "immich.storage", LabelKey: "storage", View: "gauge", Stat: false,
			TTL: 5 * time.Minute, W: 2, H: 2, Fields: server("storageHelp"),
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":    "Immich server",
				"url":           "Server address",
				"urlHelp":       "The address you open Immich at, e.g. http://192.168.1.10:2283 or https://photos.example.com.",
				"key":           "API key",
				"keyHelp":       "In Immich: Account Settings → API Keys → New API Key. Tick only server.about, server.statistics and server.storage. The key must belong to an administrator, because Immich only gives server statistics to administrators.",
				"server":        "Immich server",
				"stats":         "Immich: library",
				"statsHelp":     "Shows how many photos and videos the whole server holds and how much space they take.",
				"stats.photos":  "Photos",
				"stats.videos":  "Videos",
				"stats.library": "Library size (GiB)",
				"storage":       "Immich: disk",
				"storageHelp":   "Shows how full the disk Immich stores its library on is.",
				"storage.disk":  "Disk",
			},
			"es": {
				"connection":    "Servidor Immich",
				"url":           "Dirección del servidor",
				"urlHelp":       "La dirección con la que abres Immich, p. ej. http://192.168.1.10:2283 o https://fotos.example.com.",
				"key":           "Clave de la API",
				"keyHelp":       "En Immich: Ajustes de la cuenta → Claves API → Nueva clave API. Marca solo server.about, server.statistics y server.storage. La clave debe ser de un administrador, porque Immich solo da las estadísticas del servidor a los administradores.",
				"server":        "Servidor Immich",
				"stats":         "Immich: biblioteca",
				"statsHelp":     "Muestra cuántas fotos y vídeos tiene todo el servidor y el espacio que ocupan.",
				"stats.photos":  "Fotos",
				"stats.videos":  "Vídeos",
				"stats.library": "Tamaño de la biblioteca (GiB)",
				"storage":       "Immich: disco",
				"storageHelp":   "Muestra lo lleno que está el disco donde Immich guarda su biblioteca.",
				"storage.disk":  "Disco",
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
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = strings.TrimRight(u.RawPath, "/")
	return u, nil
}

// Fetch implements integration.Integration.
func (Immich) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var data any
	switch card.Type {
	case "immich.stats":
		body, err := get(ctx, env, base.JoinPath("api", "server", "statistics").String())
		if err != nil {
			return integration.Value{}, err
		}
		if data, err = parseStats(body); err != nil {
			return integration.Value{}, err
		}
	case "immich.storage":
		body, err := get(ctx, env, base.JoinPath("api", "server", "storage").String())
		if err != nil {
			return integration.Value{}, err
		}
		if data, err = parseStorage(body); err != nil {
			return integration.Value{}, err
		}
	default:
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card type " + card.Type)}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// TestConnection implements integration.ConnectionTester: GET
// /api/server/about, which needs a valid key (unlike /api/server/ping).
func (Immich) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	body, err := get(ctx, env, base.JoinPath("api", "server", "about").String())
	if err != nil {
		return err
	}
	var about map[string]json.RawMessage
	if err := json.Unmarshal(body, &about); err != nil || about == nil {
		return invalid(errors.Join(err, errors.New("server about is not an object")))
	}
	return nil
}

// parseStats reads ServerStatsResponseDto: photos, videos and the library
// size. usageByUser (user names) is never read.
func parseStats(body []byte) (integration.CountsData, error) {
	var r struct {
		Photos *int64 `json:"photos"`
		Videos *int64 `json:"videos"`
		Usage  *int64 `json:"usage"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return integration.CountsData{}, invalid(err)
	}
	if r.Photos == nil || r.Videos == nil || r.Usage == nil || *r.Photos < 0 || *r.Videos < 0 || *r.Usage < 0 {
		return integration.CountsData{}, invalid(errors.New("statistics without photos, videos and usage"))
	}
	return integration.CountsData{Items: []integration.CountItem{
		{LabelKey: "stats.photos", Value: *r.Photos},
		{LabelKey: "stats.videos", Value: *r.Videos},
		{LabelKey: "stats.library", Value: int64(math.Round(float64(*r.Usage) / gib))},
	}}, nil
}

// parseStorage reads ServerStorageResponseDto into one gauge.
func parseStorage(body []byte) (integration.GaugeData, error) {
	var r struct {
		Use     *int64   `json:"diskUseRaw"`
		Percent *float64 `json:"diskUsagePercentage"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return integration.GaugeData{}, invalid(err)
	}
	if r.Percent == nil || r.Use == nil || *r.Use < 0 || math.IsNaN(*r.Percent) {
		return integration.GaugeData{}, invalid(errors.New("storage without diskUseRaw and diskUsagePercentage"))
	}
	percent := int64(math.Round(min(max(*r.Percent, 0), 100)))
	used := math.Round(float64(*r.Use)/gib*10) / 10
	item := integration.GaugeItem{LabelKey: "storage.disk", Percent: percent, Value: &used, Unit: "GiB"}
	switch {
	case percent >= errorPercent:
		item.Level = "error"
	case percent >= warnPercent:
		item.Level = "warning"
	}
	return integration.GaugeData{Items: []integration.GaugeItem{item}}, nil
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
