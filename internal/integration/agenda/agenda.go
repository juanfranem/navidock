// Package agenda is the built-in "agenda" integration (M18c): one Agenda card
// that merges the events of an iCal calendar, the releases of Sonarr, Radarr
// and Lidarr, and Home Assistant calendars. It has no connection of its own:
// each optional connection field names the integration whose connection it
// takes, and the host gives the card one client per connection (Env.ClientFor)
// or, for the iCal address, Env.ReadAddress (ADR 0060, ADR 0063). This
// package never sees a key, a token or an address.
//
// The sources are read with the exported functions of their own packages
// (calendar.Read, arrupcoming.Read, homeassistant.Calendars), so their own
// cards do not change.
package agenda

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arrupcoming"
	"github.com/juanfranem/navidock/internal/integration/calendar"
	"github.com/juanfranem/navidock/internal/integration/homeassistant"
	"github.com/juanfranem/navidock/internal/integration/ical"
)

const (
	defaultDays  = 7
	maxDays      = 30
	defaultLimit = 10
	maxLimit     = 50
	// maxItems is the longest `list` a value may have (integration.CheckValue).
	maxItems = 50
	// maxHACalendars bounds the Home Assistant calendar entities of one card.
	maxHACalendars = 10
	eventsType     = "agenda.events"
	acceptTimeFmt  = time.RFC3339
)

// Agenda implements integration.Integration and OptionsValidator.
type Agenda struct{}

// New returns the agenda integration.
func New() Agenda { return Agenda{} }

// source is one thing the card can read, in field order.
type source struct {
	key, name string
	// keyText is the English text of the warning row of a refused or missing
	// credential (or a bad address).
	keyText string
}

var sources = []source{
	{"calendar", "Calendar", "Calendar: check the address"},
	{"sonarr", "Sonarr", "Sonarr: check the API key"},
	{"radarr", "Radarr", "Radarr: check the API key"},
	{"lidarr", "Lidarr", "Lidarr: check the API key"},
	{"homeassistant", "Home Assistant", "Home Assistant: check the access token"},
}

// Manifest implements integration.Integration.
func (Agenda) Manifest() integration.Manifest {
	one, mostDays, mostLimit := 1, maxDays, maxLimit
	fields := []integration.Field{}
	for _, s := range sources {
		fields = append(fields, integration.Field{Key: s.key, Type: integration.FieldConnection, LabelKey: s.key,
			HelpKey: "sourceHelp", Integration: s.key})
	}
	fields = append(fields,
		integration.Field{Key: "haCalendars", Type: integration.FieldList, Items: integration.FieldText, MaxItems: maxHACalendars,
			MaxLength: 255, LabelKey: "haCalendars", HelpKey: "haCalendarsHelp"},
		integration.Field{Key: "days", Type: integration.FieldNumber, LabelKey: "days", Min: &one, Max: &mostDays,
			Default: json.RawMessage(strconv.Itoa(defaultDays))},
		integration.Field{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &mostLimit,
			Default: json.RawMessage(strconv.Itoa(defaultLimit))},
		integration.Field{Key: "timeZone", Type: integration.FieldText, LabelKey: "timeZone", HelpKey: "timeZoneHelp", MaxLength: 64})

	en := map[string]string{
		"agenda":          "Agenda (calendar, Sonarr, Radarr, Lidarr, Home Assistant)",
		"calendar":        "Calendar (iCal address)",
		"sonarr":          "Sonarr server",
		"radarr":          "Radarr server",
		"lidarr":          "Lidarr server",
		"homeassistant":   "Home Assistant",
		"sourceHelp":      "Optional. Leave it as “Not used” to skip this source; choose at least one. The server and its credential are the ones saved in Connections.",
		"haCalendars":     "Home Assistant calendars",
		"haCalendarsHelp": "Calendar entity ids, e.g. calendar.family (Settings → Entities in Home Assistant). Needed when a Home Assistant connection is chosen.",
		"days":            "Days ahead",
		"limit":           "Items shown",
		"timeZone":        "Time zone",
		"timeZoneHelp":    "A name such as Europe/Madrid. Empty uses the server's time zone. It decides when all-day events start.",
		"untitled":        "Untitled",
	}
	es := map[string]string{
		"agenda":          "Agenda (calendario, Sonarr, Radarr, Lidarr, Home Assistant)",
		"calendar":        "Calendario (dirección iCal)",
		"sonarr":          "Servidor Sonarr",
		"radarr":          "Servidor Radarr",
		"lidarr":          "Servidor Lidarr",
		"homeassistant":   "Home Assistant",
		"sourceHelp":      "Opcional. Déjalo en «No usar» para omitir esta fuente; elige al menos una. El servidor y su credencial son los guardados en Conexiones.",
		"haCalendars":     "Calendarios de Home Assistant",
		"haCalendarsHelp": "Ids de entidades de calendario, p. ej. calendar.family (Ajustes → Entidades en Home Assistant). Hace falta si eliges una conexión de Home Assistant.",
		"days":            "Días por delante",
		"limit":           "Elementos mostrados",
		"timeZone":        "Zona horaria",
		"timeZoneHelp":    "Un nombre como Europe/Madrid. Vacío usa la zona horaria del servidor. Decide cuándo empiezan los eventos de todo el día.",
		"untitled":        "Sin título",
	}
	for _, s := range sources {
		en[s.key+"Down"], es[s.key+"Down"] = s.name+" did not answer", s.name+" no responde"
		en[s.key+"Key"] = s.keyText
	}
	es["calendarKey"] = "Calendario: revisa la dirección"
	es["sonarrKey"] = "Sonarr: revisa la clave de la API"
	es["radarrKey"] = "Radarr: revisa la clave de la API"
	es["lidarrKey"] = "Lidarr: revisa la clave de la API"
	es["homeassistantKey"] = "Home Assistant: revisa el token de acceso"
	es["calendarDown"] = "El calendario no responde"
	return integration.Manifest{
		ID: "agenda", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryInfo,
		// Event titles are private, as in the calendar card (ADR 0061 Q3 = B): the
		// strictest of the sources.
		Private: true,
		Cards: []integration.CardSpec{{
			// A partial result is a success for the cache, so the TTL is also how
			// soon a source that recovered shows up again.
			Type: eventsType, LabelKey: "agenda", View: "list", Stat: true,
			TTL: 10 * time.Minute, W: 2, H: 3, Fields: fields,
		}},
		I18n: map[string]map[string]string{"en": en, "es": es},
	}
}

type options struct {
	HACalendars []string `json:"haCalendars"`
	Days        int      `json:"days"`
	Limit       int      `json:"limit"`
	TimeZone    string   `json:"timeZone"`
}

func (o options) zone() (*time.Location, error) {
	if o.TimeZone == "" {
		return time.Local, nil
	}
	return time.LoadLocation(o.TimeZone)
}

// chosen returns the sources whose field is filled.
func chosen(values map[string]json.RawMessage) []source {
	var out []source
	for _, s := range sources {
		var id string
		if json.Unmarshal(values[s.key], &id) == nil && strings.TrimSpace(id) != "" {
			out = append(out, s)
		}
	}
	return out
}

// ValidateOptions implements integration.OptionsValidator: at least one
// source, calendar entities exactly when Home Assistant is chosen, and a time
// zone the host knows.
func (Agenda) ValidateOptions(_ string, raw json.RawMessage, path string) []integration.Problem {
	var values map[string]json.RawMessage
	var o options
	if json.Unmarshal(raw, &values) != nil || json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	var out []integration.Problem
	picked := chosen(values)
	if len(picked) == 0 {
		for _, s := range sources {
			out = append(out, integration.Problem{Path: path + "." + s.key, Code: "required"})
		}
	}
	hasHA := slices.ContainsFunc(picked, func(s source) bool { return s.key == "homeassistant" })
	switch {
	case hasHA && len(o.HACalendars) == 0:
		out = append(out, integration.Problem{Path: path + ".haCalendars", Code: "required"})
	case !hasHA && len(o.HACalendars) > 0:
		out = append(out, integration.Problem{Path: path + ".homeassistant", Code: "required"})
	}
	for i, id := range o.HACalendars {
		if !homeassistant.IsCalendarEntity(id) {
			out = append(out, integration.Problem{Path: path + ".haCalendars[" + strconv.Itoa(i) + "]", Code: "invalid_format"})
		}
	}
	if _, err := o.zone(); err != nil {
		out = append(out, integration.Problem{Path: path + ".timeZone", Code: "invalid_format"})
	}
	return out
}

// item is one row of the `list` view.
type item struct {
	Title     string `json:"title"`
	TitleKey  string `json:"titleKey,omitempty"`
	URL       string `json:"url,omitempty"`
	Source    string `json:"source,omitempty"`
	Time      string `json:"time,omitempty"`
	TimeStyle string `json:"timeStyle,omitempty"`
	Level     string `json:"level,omitempty"`
}

// entry is a row with what the merged order needs: the real start and
// whether the event lasts all day.
type entry struct {
	item
	start  time.Time
	allDay bool
}

// outcome is what one source gave.
type outcome struct {
	items []entry
	err   error
}

// Fetch implements integration.Integration: one read per chosen source, each
// through its own client, merged and sorted by time. A source that fails
// shows as one warning row; only when every chosen source fails is the card
// an error.
func (Agenda) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	var values map[string]json.RawMessage
	if err := json.Unmarshal(card.Options, &o); err != nil || json.Unmarshal(card.Options, &values) != nil || card.Type != eventsType {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("bad options")}
	}
	if o.Days == 0 {
		o.Days = defaultDays
	}
	if o.Limit == 0 {
		o.Limit = defaultLimit
	}
	zone, zerr := o.zone()
	if zerr != nil || o.Limit < 1 || o.Limit > maxLimit || o.Days < 1 || o.Days > maxDays {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("options out of range")}
	}
	picked := chosen(values)
	if len(picked) == 0 {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("no source chosen")}
	}
	for _, s := range picked {
		if _, ok := card.Connections[s.key]; !ok {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("no connection for " + s.key)}
		}
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	from := now()
	to := from.Add(time.Duration(o.Days) * 24 * time.Hour)

	results := make([]outcome, len(picked))
	var wg sync.WaitGroup
	for i, s := range picked {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = read(ctx, s, card.Connections[s.key], env, o, zone, from, to)
		}()
	}
	wg.Wait()

	var warnings []item
	var merged []entry
	var firstErr error
	failed := 0
	for i, s := range picked {
		r := results[i]
		if r.err != nil {
			failed++
			if firstErr == nil {
				firstErr = r.err
			}
			warnings = append(warnings, warning(s, r.err))
			continue
		}
		merged = append(merged, r.items...)
	}
	if failed == len(picked) {
		return integration.Value{}, firstErr
	}
	order := calendar.Compare(zone)
	slices.SortStableFunc(merged, func(x, y entry) int {
		return order(ical.Event{Summary: x.Title, Start: x.start, AllDay: x.allDay},
			ical.Event{Summary: y.Title, Start: y.start, AllDay: y.allDay})
	})
	total := len(merged)
	// Warning rows come first and do not count against the limit, but the
	// whole list stays within what the view allows.
	if keep := min(o.Limit, maxItems-len(warnings)); len(merged) > keep {
		merged = merged[:keep]
	}
	rows := warnings
	for _, m := range merged {
		rows = append(rows, m.item)
	}
	data, err := json.Marshal(struct {
		Items []item `json:"items"`
	}{rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(total)}}, nil
}

// read reads one source and maps it onto rows. A panic is an error, never
// a crash of the whole card.
func read(ctx context.Context, s source, conn integration.Connection, env integration.Env, o options, zone *time.Location, from, to time.Time) (res outcome) {
	defer func() {
		if recover() != nil {
			res = outcome{err: &integration.Error{Code: integration.CodeInvalidResponse}}
		}
	}()
	if env.ClientFor == nil {
		return outcome{err: &integration.Error{Code: integration.CodeNotConfigured}}
	}
	switch s.key {
	case "calendar":
		events, err := calendar.Read(ctx, conn.ID, env, ical.Options{Zone: zone, From: from, To: to})
		if err != nil {
			return outcome{err: err}
		}
		out := make([]entry, len(events))
		for i, e := range events {
			out[i] = eventEntry(e.Summary, joinSource(conn.Name, e.Location), e.Start, e.AllDay)
		}
		return outcome{items: out}
	case "homeassistant":
		client, err := env.ClientFor(s.key)
		if err != nil {
			return outcome{err: err}
		}
		e := env
		e.HTTP, e.NewHTTP, e.ClientFor = client, nil, nil
		events, err := homeassistant.Calendars(ctx, &conn, e, o.HACalendars, from, to, zone)
		if err != nil {
			return outcome{err: err}
		}
		out := make([]entry, len(events))
		for i, ev := range events {
			out[i] = eventEntry(ev.Summary, joinSource(s.name, ev.Location), ev.Start, ev.AllDay)
		}
		return outcome{items: out}
	}
	rows, err := arrupcoming.Read(ctx, s.key, conn, env, from, o.Days)
	if err != nil {
		return outcome{err: err}
	}
	out := make([]entry, len(rows))
	for i, r := range rows {
		t, _ := time.Parse(acceptTimeFmt, r.Time) // unreadable sorts first
		out[i] = entry{item: item{Title: r.Title, URL: r.URL, Source: r.Source, Time: r.Time}, start: t}
	}
	return outcome{items: out}
}

// eventItem maps an event onto a row: the start in UTC with the "dayTime"
// style, or, for an all-day event, its own date at 00:00:00Z with "day", so it
// is the same day for every viewer (as the calendar card does).
func eventEntry(title, source string, start time.Time, allDay bool) entry {
	it := item{Title: oneLine(title), Source: source}
	if it.Title == "" {
		it.Title, it.TitleKey = "Untitled", "untitled"
	}
	if allDay {
		y, m, d := start.Date()
		it.Time = time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
		it.TimeStyle = "day"
	} else {
		it.Time = start.UTC().Format(time.RFC3339)
		it.TimeStyle = "dayTime"
	}
	return entry{item: it, start: start, allDay: allDay}
}

// joinSource is the name of a source and, when there is one, the place.
func joinSource(name, place string) string {
	return strings.Join(slices.DeleteFunc([]string{oneLine(name), oneLine(place)}, func(p string) bool { return p == "" }), " · ")
}

// oneLine puts line breaks as spaces.
func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
}

// warning is the row of a source that failed: fixed texts, never an upstream
// message. A missing or refused credential (or an address that is wrong)
// points at it; anything else says the source did not answer.
func warning(s source, err error) item {
	key, title := s.key+"Down", s.name+" did not answer"
	var e *integration.Error
	if errors.As(err, &e) {
		switch {
		case e.Code == integration.CodeMissingSecret, e.Code == integration.CodeUpstreamUnauthorized:
			key, title = s.key+"Key", s.keyText
		case s.key == "calendar" && (e.Code == integration.CodeInvalidResponse ||
			e.Code == integration.CodeUpstreamStatus && (e.Status == 404 || e.Status == 410)):
			key, title = s.key+"Key", s.keyText
		}
	}
	return item{Title: title, TitleKey: key, Level: "warning"}
}
