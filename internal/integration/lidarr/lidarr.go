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
	// Album covers from Lidarr's own MediaCover files, on unless turned off (ADR 0064).
	covers := integration.Field{Key: "covers", Type: integration.FieldBoolean, LabelKey: "covers", HelpKey: "coversHelp",
		Default: json.RawMessage("true")}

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
		"covers":       "Show covers",
		"coversHelp":   "Shows the album cover next to each item. Only signed-in users see covers (everyone, if login is off).",
		"wanted":       "Lidarr: wanted",
		"wantedHelp":   "Shows how many monitored albums are missing and how many have files below the quality cutoff; the stat is the number missing.",
		"disk":         "Lidarr: disk space",
		"diskHelp":     "Shows how full each root folder is (Settings → Media Management → Root Folders); a folder with less than 10 % free is a warning.",
		"missing":      "Missing",
		"cutoffUnmet":  "Cutoff unmet",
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
		"covers":       "Mostrar carátulas",
		"coversHelp":   "Muestra la carátula del álbum junto a cada elemento. Solo los usuarios con sesión iniciada ven las carátulas (todos, si el inicio de sesión está desactivado).",
		"wanted":       "Lidarr: pendientes",
		"wantedHelp":   "Muestra cuántos álbumes vigilados faltan y cuántos tienen archivos por debajo de la calidad mínima; la estadística es el número de los que faltan.",
		"disk":         "Lidarr: espacio en disco",
		"diskHelp":     "Muestra lo lleno que está cada carpeta raíz (Settings → Media Management → Root Folders); una carpeta con menos del 10 % libre es un aviso.",
		"missing":      "Faltan",
		"cutoffUnmet":  "Calidad por mejorar",
	})

	return integration.Manifest{
		ID: "lidarr", Version: "1.1.0", Contract: integration.ContractVersion, Category: integration.CategoryArr,
		Connection: arr.Connection(),
		Cards: []integration.CardSpec{{
			// Live (ADR 0026, ADR 0027): downloads move within seconds.
			Type: "lidarr.queue", LabelKey: "queue", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "queueHelp"), limit, covers},
		}, {
			Type: "lidarr.calendar", LabelKey: "calendar", View: "list", Stat: false,
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "calendarHelp"),
				{Key: "days", Type: integration.FieldNumber, LabelKey: "days", Min: &one, Max: &mostDays,
					Default: json.RawMessage(strconv.Itoa(defaultDays))},
				limit, covers},
		}, {
			Type: "lidarr.health", LabelKey: "health", View: "list", Stat: true,
			TTL: 5 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "healthHelp")},
		}, {
			Type: "lidarr.wanted", LabelKey: "wanted", View: "counts", Stat: true,
			TTL: 10 * time.Minute, W: 2, H: 1,
			Fields: []integration.Field{withHelp(server, "wantedHelp")},
		}, {
			Type: "lidarr.disk", LabelKey: "disk", View: "status", Stat: false,
			TTL: 10 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "diskHelp")},
		}},
		I18n: i18n,
	}
}

type options struct {
	Limit int `json:"limit"`
	Days  int `json:"days"`
	// Covers is on unless the card says otherwise, so cards saved before the
	// option existed show covers (ADR 0064 Decision 4).
	Covers *bool `json:"covers"`
}

func (o options) covers() bool { return o.Covers == nil || *o.Covers }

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
		d := arr.Describe(describe)
		if !o.covers() {
			d = arr.WithoutCovers(d)
		}
		return c.Queue(ctx, o.Limit, q, d)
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
		if !o.covers() {
			items = arr.StripListCovers(items)
		}
		return arr.ListValue(items, o.Limit)
	case "lidarr.health":
		return c.Health(ctx)
	case "lidarr.wanted":
		return c.WantedValue(ctx)
	case "lidarr.disk":
		d, err := c.DiskSpace(ctx)
		if err != nil {
			return integration.Value{}, err
		}
		return arr.Value(d, nil)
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
	ID          json.RawMessage `json:"id"`
	Title       string          `json:"title"`
	ReleaseDate string          `json:"releaseDate"`
	Artist      *artist         `json:"artist"`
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

// cover is the cover reference of an album id and its shape (square), or
// nothing when the id is not one.
func cover(id json.RawMessage) (image, shape string) {
	if image = arr.CardImage("album", id); image == "" {
		return "", ""
	}
	return image, "square"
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
		AlbumID json.RawMessage `json:"albumId"`
		Artist  *artist         `json:"artist"`
		Album   *album          `json:"album"`
	}
	if json.Unmarshal(raw, &r) != nil || r.Album == nil || strings.TrimSpace(r.Album.Title) == "" {
		return arr.Description{}
	}
	a := r.Artist
	if a == nil {
		a = r.Album.Artist
	}
	d := arr.Description{Title: strings.TrimSpace(r.Album.Title), Subtitle: artistName(a), URL: artistLink(base, a)}
	d.Image, d.Shape = cover(r.AlbumID)
	return d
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
		it := arr.ListItem{Title: title, Source: artistName(a.Artist), Time: at, URL: artistLink(base, a.Artist)}
		it.Image, it.Shape = cover(a.ID)
		items = append(items, it)
	}
	return items, nil
}
