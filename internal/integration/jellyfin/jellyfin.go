// Package jellyfin is the built-in "Jellyfin" integration (M5a): the newest
// items of a Jellyfin server. The API key is a connection secret the host
// injects as `Authorization: MediaBrowser Token="…"` (ADR 0023, ADR 0025);
// this package never sees it.
package jellyfin

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultKind  = "all"
	defaultLimit = 10
	maxLimit     = 20
)

// Jellyfin implements integration.Integration and ConnectionTester.
type Jellyfin struct{}

// New returns the Jellyfin integration.
func New() Jellyfin { return Jellyfin{} }

// Manifest implements integration.Integration.
func (Jellyfin) Manifest() integration.Manifest {
	one, most := 1, maxLimit
	return integration.Manifest{
		ID: "jellyfin", Version: "1.0.0", Contract: integration.ContractVersion,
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
			Fields: []integration.Field{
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
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"connection":   "Jellyfin server",
				"url":          "Server address",
				"urlHelp":      "The address you open Jellyfin at, e.g. http://192.168.1.10:8096 or https://media.example.com/jellyfin.",
				"key":          "API key",
				"keyHelp":      "In Jellyfin: Dashboard → API Keys → add a key named NaviDock. The key has administrator rights; NaviDock only reads.",
				"latest":       "Jellyfin: recently added",
				"server":       "Jellyfin server",
				"kind":         "Show",
				"cardHelp":     "Shows the whole server's newest items (not a single user's).",
				"kindAll":      "Movies, episodes and albums",
				"kindMovies":   "Movies",
				"kindEpisodes": "Episodes",
				"kindAlbums":   "Music albums",
				"limit":        "Items shown",
			},
			"es": {
				"connection":   "Servidor Jellyfin",
				"url":          "Dirección del servidor",
				"urlHelp":      "La dirección con la que abres Jellyfin, p. ej. http://192.168.1.10:8096 o https://media.example.com/jellyfin.",
				"key":          "Clave de la API",
				"keyHelp":      "En Jellyfin: Panel de control → Claves API → añade una clave llamada NaviDock. La clave tiene permisos de administrador; NaviDock solo lee.",
				"latest":       "Jellyfin: añadido recientemente",
				"server":       "Servidor Jellyfin",
				"kind":         "Mostrar",
				"cardHelp":     "Muestra lo más nuevo de todo el servidor (no de un usuario concreto).",
				"kindAll":      "Películas, episodios y álbumes",
				"kindMovies":   "Películas",
				"kindEpisodes": "Episodios",
				"kindAlbums":   "Álbumes de música",
				"limit":        "Elementos mostrados",
			},
		},
	}
}

// Fetch implements integration.Integration.
func (Jellyfin) Fetch(context.Context, integration.Card, integration.Env) (integration.Value, error) {
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured}
}
