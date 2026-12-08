// Package lidarr is the built-in "Lidarr" integration (M5e, ADR 0027): the
// download queue, the calendar of upcoming albums and the health checks of
// a Lidarr server, read through its v1 API with the shared
// internal/integration/arr helper. The API key is a connection secret the
// host injects as `X-Api-Key` (ADR 0023); this package never sees it.
package lidarr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
)

const (
	defaultLimit = 10
	maxLimit     = 50
	defaultDays  = 7
	maxDays      = 30
)

// Lidarr implements integration.Integration and ConnectionTester.
type Lidarr struct{}

// New returns the Lidarr integration.
func New() Lidarr { return Lidarr{} }

// Manifest implements integration.Integration.
func (Lidarr) Manifest() integration.Manifest {
	one, most, mostDays := 1, maxLimit, maxDays
	server := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true}
	limit := integration.Field{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
		Default: json.RawMessage(strconv.Itoa(defaultLimit))}
	withHelp := func(f integration.Field, help string) integration.Field { f.HelpKey = help; return f }

	i18n := arr.ConnectionI18n("Lidarr", "http://192.168.1.10:8686")
	maps.Copy(i18n["en"], map[string]string{
		"queue":        "Lidarr: queue",
		"queueHelp":    "Shows the albums being downloaded with their progress and state; the stat is the number of items in the queue.",
		"calendar":     "Lidarr: calendar",
		"calendarHelp": "Shows the monitored albums that come out in the next days, soonest first.",
		"health":       "Lidarr: health",
		"healthHelp":   "Shows the problems Lidarr reports (System → Status → Health); the stat is the number of warnings and errors.",
		"limit":        "Items shown",
		"days":         "Days ahead",
	})
	maps.Copy(i18n["es"], map[string]string{
		"queue":        "Lidarr: cola",
		"queueHelp":    "Muestra los álbumes que se están descargando con su progreso y estado; la estadística es el número de elementos en la cola.",
		"calendar":     "Lidarr: calendario",
		"calendarHelp": "Muestra los álbumes vigilados que salen en los próximos días, los más cercanos primero.",
		"health":       "Lidarr: estado",
		"healthHelp":   "Muestra las incidencias de las que avisa Lidarr (System → Status → Health); la estadística es el número de avisos y errores.",
		"limit":        "Elementos mostrados",
		"days":         "Días por delante",
	})

	return integration.Manifest{
		ID: "lidarr", Version: "1.0.0", Contract: integration.ContractVersion,
		Connection: arr.Connection(),
		Cards: []integration.CardSpec{{
			// Live (ADR 0026, ADR 0027): downloads move within seconds.
			Type: "lidarr.queue", LabelKey: "queue", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "queueHelp"), limit},
		}, {
			Type: "lidarr.calendar", LabelKey: "calendar", View: "list", Stat: false,
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "calendarHelp"),
				{Key: "days", Type: integration.FieldNumber, LabelKey: "days", Min: &one, Max: &mostDays,
					Default: json.RawMessage(strconv.Itoa(defaultDays))},
				limit},
		}, {
			Type: "lidarr.health", LabelKey: "health", View: "list", Stat: true,
			TTL: 5 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "healthHelp")},
		}},
		I18n: i18n,
	}
}

type options struct {
	Limit int `json:"limit"`
	Days  int `json:"days"`
}

// Fetch implements integration.Integration.
func (Lidarr) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	if err := json.Unmarshal(card.Options, &o); err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	if o.Limit == 0 {
		o.Limit = defaultLimit
	}
	if o.Days == 0 {
		o.Days = defaultDays
	}
	if o.Limit < 1 || o.Limit > maxLimit || o.Days < 1 || o.Days > maxDays {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("options out of range")}
	}
	c, err := arr.NewClient(card.Connection, env, arr.APIv1)
	if err != nil {
		return integration.Value{}, err
	}
	switch card.Type {
	case "lidarr.queue":
		q := url.Values{"includeArtist": {"true"}, "includeAlbum": {"true"}}
		return c.Queue(ctx, o.Limit, q, describe)
	case "lidarr.calendar":
		now := time.Now
		if env.Now != nil {
			now = env.Now
		}
		entries, err := c.Calendar(ctx, now(), o.Days, url.Values{"includeArtist": {"true"}})
		if err != nil {
			return integration.Value{}, err
		}
		items, err := CalendarItems(entries, c.Base)
		if err != nil {
			return integration.Value{}, err
		}
		return arr.ListValue(items, o.Limit)
	case "lidarr.health":
		return c.Health(ctx)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("unknown card type %q", card.Type)}
}

// TestConnection implements integration.ConnectionTester: GET
// /api/v1/system/status.
func (Lidarr) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	return arr.TestStatus(ctx, conn, env, arr.APIv1)
}

// artist and album hold the ArtistResource and AlbumResource fields the
// cards use (Lidarr v1 OpenAPI); other fields are ignored.
type artist struct {
	ArtistName      string `json:"artistName"`
	ForeignArtistID string `json:"foreignArtistId"`
}

type album struct {
	Title       string  `json:"title"`
	ReleaseDate string  `json:"releaseDate"`
	Artist      *artist `json:"artist"`
}

// mbid is a MusicBrainz id as Lidarr stores it: a lowercase UUID. Lidarr has
// no title slug; its web route is /artist/:foreignArtistId.
var mbid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// artistLink opens the artist in Lidarr, or is "" when the id is not a
// MusicBrainz id: only the connection's address and a checked id make up a
// link.
func artistLink(base *url.URL, a *artist) string {
	if base == nil || a == nil || !mbid.MatchString(a.ForeignArtistID) {
		return ""
	}
	return base.String() + "/artist/" + a.ForeignArtistID
}

func artistName(a *artist) string {
	if a == nil {
		return ""
	}
	return strings.TrimSpace(a.ArtistName)
}

// describe maps a QueueResource with its embedded artist and album: the
// album title, the artist name below and a link to the artist (the record's
// artist, else the album's). Without an album the release title stays.
func describe(raw json.RawMessage, base *url.URL) arr.Description {
	var r struct {
		Artist *artist `json:"artist"`
		Album  *album  `json:"album"`
	}
	if json.Unmarshal(raw, &r) != nil || r.Album == nil || strings.TrimSpace(r.Album.Title) == "" {
		return arr.Description{}
	}
	a := r.Artist
	if a == nil {
		a = r.Album.Artist
	}
	return arr.Description{Title: strings.TrimSpace(r.Album.Title), Subtitle: artistName(a), URL: artistLink(base, a)}
}

// CalendarItems maps the AlbumResource array of /calendar to list items:
// title = album, source = artist, time = release date, link to the artist.
// An album without a release date or a title is skipped.
func CalendarItems(entries []json.RawMessage, base *url.URL) ([]arr.ListItem, error) {
	items := make([]arr.ListItem, 0, len(entries))
	for _, raw := range entries {
		var a album
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, arr.Invalid(err)
		}
		at := arr.Time(a.ReleaseDate)
		title := strings.TrimSpace(a.Title)
		if at == "" || title == "" {
			continue
		}
		items = append(items, arr.ListItem{Title: title, Source: artistName(a.Artist), Time: at, URL: artistLink(base, a.Artist)})
	}
	return items, nil
}
