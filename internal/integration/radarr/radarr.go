// Package radarr is the built-in "Radarr" integration (M5e, ADR 0027): the
// download queue, the calendar of upcoming movies and the health checks of a
// Radarr server, read through its v3 API with the shared
// internal/integration/arr helper. The API key is a connection secret the
// host injects as `X-Api-Key` (ADR 0023); this package never sees it.
package radarr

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
	defaultLimit   = 10
	maxLimit       = 50
	defaultDays    = 7
	maxDays        = 30
	defaultRelease = "any"
)

// releases are the values of the calendar's `release` option.
var releases = []string{"any", "cinemas", "digital", "physical"}

// Radarr implements integration.Integration and ConnectionTester.
type Radarr struct{}

// New returns the Radarr integration.
func New() Radarr { return Radarr{} }

// Manifest implements integration.Integration.
func (Radarr) Manifest() integration.Manifest {
	one, most, mostDays := 1, maxLimit, maxDays
	server := integration.Field{Key: "connection", Type: integration.FieldConnection, LabelKey: "server", Required: true}
	limit := integration.Field{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &most,
		Default: json.RawMessage(strconv.Itoa(defaultLimit))}
	withHelp := func(f integration.Field, help string) integration.Field { f.HelpKey = help; return f }
	// Posters from Radarr's own MediaCover files, on unless turned off (ADR 0064).
	covers := integration.Field{Key: "covers", Type: integration.FieldBoolean, LabelKey: "covers", HelpKey: "coversHelp",
		Default: json.RawMessage("true")}
	release := integration.Field{Key: "release", Type: integration.FieldSelect, LabelKey: "release", HelpKey: "releaseHelp",
		Default: json.RawMessage(strconv.Quote(defaultRelease))}
	for _, r := range releases {
		release.Choices = append(release.Choices, integration.Choice{Value: r, LabelKey: "release." + r})
	}

	i18n := arr.ConnectionI18n("Radarr", "http://192.168.1.10:7878")
	maps.Copy(i18n["en"], map[string]string{
		"queue":            "Radarr: queue",
		"queueHelp":        "Shows the movies being downloaded with their progress and state; the stat is the number of items in the queue.",
		"calendar":         "Radarr: calendar",
		"calendarHelp":     "Shows the monitored movies that come out in the next days, soonest first.",
		"health":           "Radarr: health",
		"healthHelp":       "Shows the problems Radarr reports (System → Status → Health); the stat is the number of warnings and errors.",
		"limit":            "Items shown",
		"days":             "Days ahead",
		"release":          "Release",
		"releaseHelp":      "Which release dates count. Each movie is shown once, at its first one in the days ahead.",
		"release.any":      "Any release",
		"release.cinemas":  "In cinemas",
		"release.digital":  "Digital release",
		"release.physical": "Physical release",
		"covers":           "Show posters",
		"coversHelp":       "Shows the movie poster next to each item. Only signed-in users see posters (everyone, if login is off).",
		"wanted":           "Radarr: wanted",
		"wantedHelp":       "Shows how many monitored movies are missing and how many have a file below the quality cutoff; the stat is the number missing.",
		"disk":             "Radarr: disk space",
		"diskHelp":         "Shows how full each root folder is (Settings → Media Management → Root Folders); a folder with less than 10 % free is a warning.",
		"missing":          "Missing",
		"cutoffUnmet":      "Cutoff unmet",
	})
	maps.Copy(i18n["es"], map[string]string{
		"queue":            "Radarr: cola",
		"queueHelp":        "Muestra las películas que se están descargando con su progreso y estado; la estadística es el número de elementos en la cola.",
		"calendar":         "Radarr: calendario",
		"calendarHelp":     "Muestra las películas vigiladas que se estrenan en los próximos días, las más cercanas primero.",
		"health":           "Radarr: estado",
		"healthHelp":       "Muestra las incidencias de las que avisa Radarr (System → Status → Health); la estadística es el número de avisos y errores.",
		"limit":            "Elementos mostrados",
		"days":             "Días por delante",
		"release":          "Estreno",
		"releaseHelp":      "Qué fechas de estreno cuentan. Cada película sale una vez, en la primera de ellas de los próximos días.",
		"release.any":      "Cualquier estreno",
		"release.cinemas":  "En cines",
		"release.digital":  "Estreno digital",
		"release.physical": "Estreno en formato físico",
		"covers":           "Mostrar pósters",
		"coversHelp":       "Muestra el póster de la película junto a cada elemento. Solo los usuarios con sesión iniciada ven los pósters (todos, si el inicio de sesión está desactivado).",
		"wanted":           "Radarr: pendientes",
		"wantedHelp":       "Muestra cuántas películas vigiladas faltan y cuántas tienen un archivo por debajo de la calidad mínima; la estadística es el número de las que faltan.",
		"disk":             "Radarr: espacio en disco",
		"diskHelp":         "Muestra lo lleno que está cada carpeta raíz (Settings → Media Management → Root Folders); una carpeta con menos del 10 % libre es un aviso.",
		"missing":          "Faltan",
		"cutoffUnmet":      "Calidad por mejorar",
	})

	return integration.Manifest{
		ID: "radarr", Version: "1.1.0", Contract: integration.ContractVersion, Category: integration.CategoryArr,
		Connection: arr.Connection(),
		Cards: []integration.CardSpec{{
			// Live (ADR 0026, ADR 0027): downloads move within seconds.
			Type: "radarr.queue", LabelKey: "queue", View: "progress", Stat: true,
			TTL: 30 * time.Second, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "queueHelp"), limit, covers},
		}, {
			Type: "radarr.calendar", LabelKey: "calendar", View: "list", Stat: false,
			TTL: 30 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "calendarHelp"),
				{Key: "days", Type: integration.FieldNumber, LabelKey: "days", Min: &one, Max: &mostDays,
					Default: json.RawMessage(strconv.Itoa(defaultDays))},
				limit, release, covers},
		}, {
			Type: "radarr.health", LabelKey: "health", View: "list", Stat: true,
			TTL: 5 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "healthHelp")},
		}, {
			Type: "radarr.wanted", LabelKey: "wanted", View: "counts", Stat: true,
			TTL: 10 * time.Minute, W: 2, H: 1,
			Fields: []integration.Field{withHelp(server, "wantedHelp")},
		}, {
			Type: "radarr.disk", LabelKey: "disk", View: "status", Stat: false,
			TTL: 10 * time.Minute, W: 2, H: 2,
			Fields: []integration.Field{withHelp(server, "diskHelp")},
		}},
		I18n: i18n,
	}
}

type options struct {
	Limit   int    `json:"limit"`
	Days    int    `json:"days"`
	Release string `json:"release"`
	// Covers is on unless the card says otherwise, so cards saved before the
	// option existed show posters (ADR 0064 Decision 4).
	Covers *bool `json:"covers"`
}

func (o options) covers() bool { return o.Covers == nil || *o.Covers }

// Fetch implements integration.Integration.
func (Radarr) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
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
	if o.Release == "" {
		o.Release = defaultRelease
	}
	if o.Limit < 1 || o.Limit > maxLimit || o.Days < 1 || o.Days > maxDays || !known(o.Release) {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("options out of range")}
	}
	c, err := arr.NewClient(card.Connection, env, arr.APIv3)
	if err != nil {
		return integration.Value{}, err
	}
	switch card.Type {
	case "radarr.queue":
		d := arr.Describe(describe)
		if !o.covers() {
			d = arr.WithoutCovers(d)
		}
		return c.Queue(ctx, o.Limit, url.Values{"includeMovie": {"true"}}, d)
	case "radarr.calendar":
		now := time.Now
		if env.Now != nil {
			now = env.Now
		}
		at := now()
		entries, err := c.Calendar(ctx, at, o.Days, nil)
		if err != nil {
			return integration.Value{}, err
		}
		start, end := arr.Window(at, o.Days)
		items, err := CalendarItems(entries, c.Base, o.Release, start, end)
		if err != nil {
			return integration.Value{}, err
		}
		if !o.covers() {
			items = arr.StripListCovers(items)
		}
		return arr.ListValue(items, o.Limit)
	case "radarr.health":
		return c.Health(ctx)
	case "radarr.wanted":
		return c.WantedValue(ctx)
	case "radarr.disk":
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
func (Radarr) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	return arr.TestStatus(ctx, conn, env, arr.APIv3)
}

func known(release string) bool {
	for _, r := range releases {
		if r == release {
			return true
		}
	}
	return false
}

// movie holds the MovieResource fields the cards use (Radarr v3 OpenAPI);
// other fields are ignored.
type movie struct {
	ID              json.RawMessage `json:"id"`
	Title           string          `json:"title"`
	Year            int             `json:"year"`
	TitleSlug       string          `json:"titleSlug"`
	InCinemas       string          `json:"inCinemas"`
	DigitalRelease  string          `json:"digitalRelease"`
	PhysicalRelease string          `json:"physicalRelease"`
}

// cover is the poster reference of a movie id and its shape, or nothing when
// the id is not one.
func cover(id json.RawMessage) (image, shape string) {
	if image = arr.CardImage("movie", id); image == "" {
		return "", ""
	}
	return image, "poster"
}

// name is "Title (2026)", or the bare title without a year.
func (m movie) name() string {
	t := strings.TrimSpace(m.Title)
	if t == "" || m.Year <= 0 {
		return t
	}
	return fmt.Sprintf("%s (%d)", t, m.Year)
}

// slug is a Radarr title slug: the TMDb id since Radarr v4 ("603"), or
// "title-tmdbid" before; both are lowercase words joined by hyphens.
var slug = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// movieLink opens the movie in Radarr (web route /movie/:titleSlug), or is
// "" when the slug is not one: only the connection's address and a checked
// slug make up a link.
func movieLink(base *url.URL, m *movie) string {
	if base == nil || m == nil || !slug.MatchString(m.TitleSlug) {
		return ""
	}
	return base.String() + "/movie/" + m.TitleSlug
}

// describe maps a QueueResource with its embedded movie: "Title (2026)",
// the quality name below and a link to the movie. Without a movie the
// release title stays.
func describe(raw json.RawMessage, base *url.URL) arr.Description {
	var r struct {
		MovieID json.RawMessage `json:"movieId"`
		Movie   *movie          `json:"movie"`
		Quality *struct {
			Quality *struct {
				Name string `json:"name"`
			} `json:"quality"`
		} `json:"quality"`
	}
	if json.Unmarshal(raw, &r) != nil || r.Movie == nil || r.Movie.name() == "" {
		return arr.Description{}
	}
	d := arr.Description{Title: r.Movie.name(), URL: movieLink(base, r.Movie)}
	d.Image, d.Shape = cover(r.MovieID)
	if r.Quality != nil && r.Quality.Quality != nil {
		d.Subtitle = strings.TrimSpace(r.Quality.Quality.Name)
	}
	return d
}

// inWindow reads an API time and says whether it falls in [start, end).
func inWindow(s string, start, end time.Time) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, false
	}
	return t, !t.Before(start) && t.Before(end)
}

// CalendarItems maps the MovieResource array of /calendar to list items:
// one per movie, at its earliest date of the chosen release kinds inside
// [start, end); movies with none, or without a title, are left out. Radarr
// returns a movie when any of its dates is in the window, so it is checked
// again here.
func CalendarItems(entries []json.RawMessage, base *url.URL, release string, start, end time.Time) ([]arr.ListItem, error) {
	items := make([]arr.ListItem, 0, len(entries))
	for _, raw := range entries {
		var m movie
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, arr.Invalid(err)
		}
		var dates []string
		switch release {
		case "cinemas":
			dates = []string{m.InCinemas}
		case "digital":
			dates = []string{m.DigitalRelease}
		case "physical":
			dates = []string{m.PhysicalRelease}
		default:
			dates = []string{m.InCinemas, m.DigitalRelease, m.PhysicalRelease}
		}
		var first time.Time
		for _, d := range dates {
			if t, ok := inWindow(d, start, end); ok && (first.IsZero() || t.Before(first)) {
				first = t
			}
		}
		if first.IsZero() || m.name() == "" {
			continue
		}
		it := arr.ListItem{Title: m.name(), Time: first.UTC().Format(time.RFC3339), URL: movieLink(base, &m)}
		it.Image, it.Shape = cover(m.ID)
		items = append(items, it)
	}
	return items, nil
}
