// Package sonarr is the built-in "Sonarr" integration (M5d, ADR 0027): the
// download queue, the calendar of upcoming episodes and the health checks
// of a Sonarr server, read through its v3 API with the shared
// internal/integration/arr helper. The API key is a connection secret the
// host injects as `X-Api-Key` (ADR 0023); this package never sees it.
package sonarr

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

// Sonarr implements integration.Integration and ConnectionTester.
type Sonarr struct{}

// New returns the Sonarr integration.
func New() Sonarr { return Sonarr{} }

// Manifest implements integration.Integration.
func (Sonarr) Manifest() integration.Manifest {
	one, most, mostDays := 1, maxLimit, maxDays
	server := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true}
	limit := integration.Field{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
		Default: json.RawMessage(strconv.Itoa(defaultLimit))}
	withHelp := func(f integration.Field, help string) integration.Field { f.HelpKey = help; return f }
	// Posters from Sonarr's own MediaCover files, on unless turned off (ADR 0064).
	covers := integration.Field{Key: "covers", Type: integration.FieldBoolean, LabelKey: "covers", HelpKey: "coversHelp",
		Default: json.RawMessage("true")}

	i18n := arr.ConnectionI18n("Sonarr", "http://192.168.1.10:8989")
	maps.Copy(i18n["en"], map[string]string{
		"queue":        "Sonarr: queue",
		"queueHelp":    "Shows the episodes being downloaded with their progress and state; the stat is the number of items in the queue.",
		"calendar":     "Sonarr: calendar",
		"calendarHelp": "Shows the monitored episodes that air in the next days, soonest first.",
		"health":       "Sonarr: health",
		"healthHelp":   "Shows the problems Sonarr reports (System → Status → Health); the stat is the number of warnings and errors.",
		"limit":        "Items shown",
		"days":         "Days ahead",
		"covers":       "Show posters",
		"coversHelp":   "Shows the series poster next to each item. Only signed-in users see posters (everyone, if login is off).",
		"wanted":       "Sonarr: wanted",
		"wantedHelp":   "Shows how many monitored episodes are missing and how many have a file below the quality cutoff; the stat is the number missing.",
		"disk":         "Sonarr: disk space",
		"diskHelp":     "Shows how full each root folder is (Settings → Media Management → Root Folders); a folder with less than 10 % free is a warning.",
		"missing":      "Missing",
		"cutoffUnmet":  "Cutoff unmet",
	})
	maps.Copy(i18n["es"], map[string]string{
		"queue":        "Sonarr: cola",
		"queueHelp":    "Muestra los episodios que se están descargando con su progreso y estado; la estadística es el número de elementos en la cola.",
		"calendar":     "Sonarr: calendario",
		"calendarHelp": "Muestra los episodios vigilados que se emiten en los próximos días, los más cercanos primero.",
		"health":       "Sonarr: estado",
		"healthHelp":   "Muestra las incidencias de las que avisa Sonarr (System → Status → Health); la estadística es el número de avisos y errores.",
		"limit":        "Elementos mostrados",
		"days":         "Días por delante",
		"covers":       "Mostrar pósters",
		"coversHelp":   "Muestra el póster de la serie junto a cada elemento. Solo los usuarios con sesión iniciada ven los pósters (todos, si el inicio de sesión está desactivado).",
		"wanted":       "Sonarr: pendientes",
		"wantedHelp":   "Muestra cuántos episodios vigilados faltan y cuántos tienen un archivo por debajo de la calidad mínima; la estadística es el número de los que faltan.",
		"disk":         "Sonarr: espacio en disco",
		"diskHelp":     "Muestra lo lleno que está cada carpeta raíz (Settings → Media Management → Root Folders); una carpeta con menos del 10 % libre es un aviso.",
		"missing":      "Faltan",
		"cutoffUnmet":  "Calidad por mejorar",
	})

	return integration.Manifest{
		ID: "sonarr", Version: "1.1.0", Contract: integration.ContractVersion, Category: integration.CategoryArr,
		Connection: arr.Connection(),
		Cards: []integration.CardSpec{{
			// Live (ADR 0026, ADR 0027): downloads move within seconds.
			Type: "sonarr.queue", LabelKey: "queue", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "queueHelp"), limit, covers},
		}, {
			Type: "sonarr.calendar", LabelKey: "calendar", View: "list", Stat: false,
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "calendarHelp"),
				{Key: "days", Type: integration.FieldNumber, LabelKey: "days", Min: &one, Max: &mostDays,
					Default: json.RawMessage(strconv.Itoa(defaultDays))},
				limit, covers},
		}, {
			Type: "sonarr.health", LabelKey: "health", View: "list", Stat: true,
			TTL: 5 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "healthHelp")},
		}, {
			Type: "sonarr.wanted", LabelKey: "wanted", View: "counts", Stat: true,
			TTL: 10 * time.Minute, W: 2, H: 1,
			Fields: []integration.Field{withHelp(server, "wantedHelp")},
		}, {
			Type: "sonarr.disk", LabelKey: "disk", View: "status", Stat: false,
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
	// option existed show posters (ADR 0064 Decision 4).
	Covers *bool `json:"covers"`
}

func (o options) covers() bool { return o.Covers == nil || *o.Covers }

// Fetch implements integration.Integration.
func (Sonarr) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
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
	c, err := arr.NewClient(card.Connection, env, arr.APIv3)
	if err != nil {
		return integration.Value{}, err
	}
	switch card.Type {
	case "sonarr.queue":
		q := url.Values{"includeSeries": {"true"}, "includeEpisode": {"true"}}
		d := arr.Describe(describe)
		if !o.covers() {
			d = arr.WithoutCovers(d)
		}
		return c.Queue(ctx, o.Limit, q, d)
	case "sonarr.calendar":
		now := time.Now
		if env.Now != nil {
			now = env.Now
		}
		entries, err := c.Calendar(ctx, now(), o.Days, url.Values{"includeSeries": {"true"}})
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
	case "sonarr.health":
		return c.Health(ctx)
	case "sonarr.wanted":
		return c.WantedValue(ctx)
	case "sonarr.disk":
		d, err := c.DiskSpace(ctx)
		if err != nil {
			return integration.Value{}, err
		}
		return arr.Value(d, nil)
	}
	return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("unknown card type %q", card.Type)}
}

// TestConnection implements integration.ConnectionTester: GET
// /api/v3/system/status.
func (Sonarr) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	return arr.TestStatus(ctx, conn, env, arr.APIv3)
}

// series and episode hold the SeriesResource and EpisodeResource fields the
// cards use (Sonarr v3 OpenAPI); other fields are ignored.
type series struct {
	Title     string `json:"title"`
	TitleSlug string `json:"titleSlug"`
}

type episode struct {
	SeriesID      json.RawMessage `json:"seriesId"`
	SeasonNumber  *int            `json:"seasonNumber"`
	EpisodeNumber *int            `json:"episodeNumber"`
	Title         string          `json:"title"`
	AirDateUtc    string          `json:"airDateUtc"`
	Series        *series         `json:"series"`
}

// slug is a Sonarr title slug: lowercase words joined by hyphens.
var slug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// seriesLink opens the series in Sonarr, or is "" when the slug is not one:
// only the connection's address and a checked slug make up a link.
func seriesLink(base *url.URL, s *series) string {
	if base == nil || s == nil || !slug.MatchString(s.TitleSlug) {
		return ""
	}
	return base.String() + "/series/" + s.TitleSlug
}

// number is "S02E05", or "" without both numbers.
func number(e episode) string {
	if e.SeasonNumber == nil || e.EpisodeNumber == nil {
		return ""
	}
	return fmt.Sprintf("S%02dE%02d", *e.SeasonNumber, *e.EpisodeNumber)
}

// describe maps a QueueResource with its embedded series and episode:
// "Series · S02E05", the episode title below and a link to the series.
// Without a series the release title stays.
func describe(raw json.RawMessage, base *url.URL) arr.Description {
	var r struct {
		SeriesID json.RawMessage `json:"seriesId"`
		Series   *series         `json:"series"`
		Episode  *episode        `json:"episode"`
	}
	if json.Unmarshal(raw, &r) != nil || r.Series == nil || strings.TrimSpace(r.Series.Title) == "" {
		return arr.Description{}
	}
	d := arr.Description{Title: r.Series.Title, URL: seriesLink(base, r.Series)}
	d.Image, d.Shape = cover(r.SeriesID)
	if r.Episode != nil {
		if n := number(*r.Episode); n != "" {
			d.Title += " · " + n
		}
		d.Subtitle = r.Episode.Title
	}
	return d
}

// CalendarItems maps the EpisodeResource array of /calendar to list items:
// title = series, source = "S02E06 · Episode title", time = air time. An
// episode without an air time or any title is skipped.
func CalendarItems(entries []json.RawMessage, base *url.URL) ([]arr.ListItem, error) {
	items := make([]arr.ListItem, 0, len(entries))
	for _, raw := range entries {
		var e episode
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, arr.Invalid(err)
		}
		at := arr.Time(e.AirDateUtc)
		if at == "" {
			continue
		}
		it := arr.ListItem{Time: at}
		it.Image, it.Shape = cover(e.SeriesID)
		if e.Series != nil && strings.TrimSpace(e.Series.Title) != "" {
			it.Title = e.Series.Title
			it.URL = seriesLink(base, e.Series)
			it.Source = joinNonEmpty(" · ", number(e), e.Title)
		} else {
			it.Title = e.Title
			it.Source = number(e)
		}
		if strings.TrimSpace(it.Title) == "" {
			continue
		}
		items = append(items, it)
	}
	return items, nil
}

// cover is the poster reference of a series id and its shape, or nothing when
// the id is not one.
func cover(id json.RawMessage) (image, shape string) {
	if image = arr.CardImage("series", id); image == "" {
		return "", ""
	}
	return image, "poster"
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}
