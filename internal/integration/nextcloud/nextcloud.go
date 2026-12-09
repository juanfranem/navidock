// Package nextcloud is the built-in "Nextcloud" integration (M14g2): how many
// people use a Nextcloud server and how loaded it is, from the serverinfo
// app's API. The serverinfo token is a connection secret the host injects as
// the `NC-Token` header (ADR 0023); this package never sees it.
package nextcloud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const maxBodyBytes = 1 << 20

// infoPath is the serverinfo endpoint below the connection's address.
var infoPath = []string{"ocs", "v2.php", "apps", "serverinfo", "api", "v1", "info"}

// Nextcloud implements integration.Integration and ConnectionTester.
type Nextcloud struct{}

// New returns the Nextcloud integration.
func New() Nextcloud { return Nextcloud{} }

// Manifest implements integration.Integration.
func (Nextcloud) Manifest() integration.Manifest {
	conn := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true}
	return integration.Manifest{
		ID: "nextcloud", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryApps,
		// User activity and pending app updates are not for guests.
		Private: true,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			Fields: []integration.Field{
				{Key: "url", Type: integration.FieldURL, LabelKey: "url", HelpKey: "urlHelp", Required: true},
			},
			URLField:    "url",
			InsecureTLS: true,
			Secret: &integration.SecretSpec{
				LabelKey: "key", HelpKey: "keyHelp",
				In: integration.SecretInHeader, Name: "NC-Token",
			},
		},
		Cards: []integration.CardSpec{{
			// skipApps=false makes Nextcloud ask the app store: slow refresh.
			Type: "nextcloud.stats", LabelKey: "stats", View: "counts", Stat: true,
			TTL: 10 * time.Minute, W: 2, H: 2, Fields: []integration.Field{conn},
		}, {
			Type: "nextcloud.system", LabelKey: "system", View: "gauge", Stat: false,
			TTL: time.Minute, W: 2, H: 2, Fields: []integration.Field{conn},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":  "Nextcloud server",
				"url":         "Server address",
				"urlHelp":     "The address you open Nextcloud at, e.g. https://cloud.example.com or http://192.168.1.10:8080 (a sub-path such as /nextcloud works).",
				"key":         "Server info token",
				"keyHelp":     "Needs the Server info app (installed by default). Choose any long random text and set it on the server with: occ config:app:set serverinfo token --value YOUR_TOKEN. Type the same text here. It does not expire.",
				"server":      "Nextcloud server",
				"stats":       "Nextcloud: usage",
				"system":      "Nextcloud: system",
				"activeUsers": "Active users (24 h)",
				"files":       "Files",
				"shares":      "Shares",
				"appUpdates":  "App updates",
				"memory":      "Memory",
				"swap":        "Swap",
				"cpu":         "CPU load",
			},
			"es": {
				"connection":  "Servidor Nextcloud",
				"url":         "Dirección del servidor",
				"urlHelp":     "La dirección con la que abres Nextcloud, p. ej. https://cloud.example.com o http://192.168.1.10:8080 (también vale un subdirectorio como /nextcloud).",
				"key":         "Token de información del servidor",
				"keyHelp":     "Necesita la app Server info (viene instalada). Elige un texto largo y aleatorio y guárdalo en el servidor con: occ config:app:set serverinfo token --value TU_TOKEN. Escribe aquí el mismo texto. No caduca.",
				"server":      "Servidor Nextcloud",
				"stats":       "Nextcloud: uso",
				"system":      "Nextcloud: sistema",
				"activeUsers": "Usuarios activos (24 h)",
				"files":       "Archivos",
				"shares":      "Compartidos",
				"appUpdates":  "Apps por actualizar",
				"memory":      "Memoria",
				"swap":        "Swap",
				"cpu":         "Carga de CPU",
			},
		},
	}
}

type connOptions struct {
	URL string `json:"url"`
}

// baseURL is the connection's URL without query or fragment and without a
// trailing slash; a sub-path is kept.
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
func (Nextcloud) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch card.Type {
	case "nextcloud.stats":
		// The apps block is skipped by default; asking for it makes Nextcloud
		// contact the app store.
		d, err := get(ctx, env, base, true)
		if err != nil {
			return integration.Value{}, err
		}
		return statsValue(d)
	case "nextcloud.system":
		d, err := get(ctx, env, base, false)
		if err != nil {
			return integration.Value{}, err
		}
		return systemValue(d)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown card " + card.Type)}
}

// TestConnection implements integration.ConnectionTester: one serverinfo
// request, refused without the right token.
func (Nextcloud) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	base, err := baseURL(&conn)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	_, err = get(ctx, env, base, false)
	return err
}

// get asks serverinfo (with the apps block when withApps) and returns the
// parsed `ocs.data`.
func get(ctx context.Context, env integration.Env, base *url.URL, withApps bool) (*infoData, error) {
	u := base.JoinPath(infoPath...)
	q := url.Values{"format": {"json"}}
	if withApps {
		q.Set("skipApps", "false")
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("OCS-APIRequest", "true")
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
	return parseInfo(body)
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}
