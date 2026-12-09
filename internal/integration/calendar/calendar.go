// Package calendar is the built-in "Calendar" integration (M11e2): one card
// that lists the upcoming events of a calendar published as a private iCal
// (.ics) address. The address is a secret of the connection (ADR 0063): the
// host fetches it with Env.ReadAddress and this package only ever sees the
// body, which it reads with internal/integration/ical. Nothing named in the
// file (URLs, attachments, alarms) is ever requested, and only the title and
// the place of an event reach the value, as plain text (ADR 0019 Q5 = A).
// Single events only: a repeating event shows its first occurrence.
package calendar

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/ical"
)

const (
	defaultDays  = 7
	maxDays      = 30
	defaultLimit = 8
	maxLimit     = 30
	// acceptHeader asks for a calendar and settles for anything.
	acceptHeader = "text/calendar, text/plain;q=0.5, */*;q=0.1"
)

// Calendar implements integration.Integration, OptionsValidator and
// ConnectionTester.
type Calendar struct{}

// New returns the calendar integration.
func New() Calendar { return Calendar{} }

const eventsType = "calendar.events"

// Manifest implements integration.Integration.
func (Calendar) Manifest() integration.Manifest {
	one, maxD, maxL := 1, maxDays, maxLimit
	return integration.Manifest{
		ID: "calendar", Version: "1.0.0", Contract: integration.ContractVersion, Category: integration.CategoryInfo,
		// Events are private: guests get sign_in_required and no fetch (ADR 0061 Q3 = B).
		Private: true,
		Connection: &integration.ConnectionSpec{
			LabelKey: "connection",
			// No fields: the name is enough. An empty list, not nil, so the
			// catalog says "fields": [] and not null.
			Fields: []integration.Field{},
			Secret: &integration.SecretSpec{LabelKey: "secret", HelpKey: "secretHelp", In: integration.SecretInAddress},
		},
		Cards: []integration.CardSpec{{
			// A calendar changes by the hour at most; the host's address is polled lightly.
			Type: eventsType, LabelKey: "card", View: "list", Stat: true,
			TTL: 15 * time.Minute, W: 2, H: 3,
			Fields: []integration.Field{
				{Key: "calendar", Type: integration.FieldConnection, LabelKey: "calendar", Required: true, Integration: "calendar"},
				{Key: "calendar2", Type: integration.FieldConnection, LabelKey: "calendar2", Integration: "calendar"},
				{Key: "calendar3", Type: integration.FieldConnection, LabelKey: "calendar3", Integration: "calendar"},
				{Key: "calendar4", Type: integration.FieldConnection, LabelKey: "calendar4", Integration: "calendar"},
				{Key: "calendar5", Type: integration.FieldConnection, LabelKey: "calendar5", Integration: "calendar"},
				{Key: "days", Type: integration.FieldNumber, LabelKey: "days", HelpKey: "daysHelp", Min: &one, Max: &maxD,
					Default: json.RawMessage(strconv.Itoa(defaultDays))},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &maxL,
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
				{Key: "timeZone", Type: integration.FieldText, LabelKey: "timeZone", HelpKey: "timeZoneHelp", MaxLength: 64},
				{Key: "hideName", Type: integration.FieldBoolean, LabelKey: "hideName", HelpKey: "hideNameHelp", Default: json.RawMessage("false")},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"card":         "Upcoming events",
				"connection":   "Calendar (iCal address)",
				"secret":       "Calendar address",
				"secretHelp":   "The private .ics address from your calendar's sharing settings. Anyone who has it can read the calendar, so it is kept as a secret and not shown again.",
				"calendar":     "Calendar",
				"calendar2":    "Calendar 2",
				"calendar3":    "Calendar 3",
				"calendar4":    "Calendar 4",
				"calendar5":    "Calendar 5",
				"hideName":     "Hide the calendar name",
				"hideNameHelp": "With more than one calendar, the name of the connection is put before the place of each event. Turn this on to leave it out.",
				"calendarKey":  "Check the calendar address",
				"calendarDown": "Calendar did not answer",
				"days":         "Days ahead",
				"daysHelp":     "Events that start in the next days are listed, and the ones going on now.",
				"limit":        "Events shown",
				"timeZone":     "Time zone",
				"timeZoneHelp": "A name such as Europe/Madrid. Empty uses the server's time zone (the TZ setting of its container). It decides when all-day events start and where today ends.",
				"untitled":     "Untitled",
			},
			"es": { //nolint:gosec // G101: texts that say "secreto", not a credential
				"card":         "Próximos eventos",
				"connection":   "Calendario (dirección iCal)",
				"secret":       "Dirección del calendario",
				"secretHelp":   "La dirección privada .ics de los ajustes para compartir de tu calendario. Quien la tenga puede leer el calendario, así que se guarda como secreto y no se vuelve a mostrar.",
				"calendar":     "Calendario",
				"calendar2":    "Calendario 2",
				"calendar3":    "Calendario 3",
				"calendar4":    "Calendario 4",
				"calendar5":    "Calendario 5",
				"hideName":     "Ocultar el nombre del calendario",
				"hideNameHelp": "Con varios calendarios, el nombre de la conexión va antes del lugar de cada evento. Actívalo para quitarlo.",
				"calendarKey":  "Revisa la dirección del calendario",
				"calendarDown": "El calendario no responde",
				"days":         "Días por delante",
				"daysHelp":     "Se listan los eventos que empiezan en los próximos días y los que están en curso.",
				"limit":        "Eventos mostrados",
				"timeZone":     "Zona horaria",
				"timeZoneHelp": "Un nombre como Europe/Madrid. Vacío usa la zona horaria del servidor (el ajuste TZ de su contenedor). Decide cuándo empiezan los eventos de todo el día y dónde acaba hoy.",
				"untitled":     "Sin título",
			},
		},
	}
}

// calendarFields are the connection fields, in the order the rows are merged.
var calendarFields = []string{"calendar", "calendar2", "calendar3", "calendar4", "calendar5"}

// readParallel is how many calendars of one card are read at the same time.
const readParallel = 2

type options struct {
	Calendar  string `json:"calendar"`
	Calendar2 string `json:"calendar2"`
	Calendar3 string `json:"calendar3"`
	Calendar4 string `json:"calendar4"`
	Calendar5 string `json:"calendar5"`
	Days      int    `json:"days"`
	Limit     int    `json:"limit"`
	TimeZone  string `json:"timeZone"`
	HideName  bool   `json:"hideName"`
}

// chosen returns the field keys that name a connection, in order.
func (o options) chosen() []string {
	ids := []string{o.Calendar, o.Calendar2, o.Calendar3, o.Calendar4, o.Calendar5}
	var keys []string
	for i, id := range ids {
		if id != "" {
			keys = append(keys, calendarFields[i])
		}
	}
	return keys
}

// zone is the card's time zone: its timeZone option, else the server's.
func (o options) zone() (*time.Location, error) {
	if o.TimeZone == "" {
		return time.Local, nil
	}
	return time.LoadLocation(o.TimeZone)
}

// ValidateOptions implements integration.OptionsValidator: the time zone must
// be one the host knows, and a connection may be chosen once.
func (Calendar) ValidateOptions(_ string, raw json.RawMessage, path string) []integration.Problem {
	var o options
	if json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	var out []integration.Problem
	if _, err := o.zone(); err != nil {
		out = append(out, integration.Problem{Path: path + ".timeZone", Code: "invalid_format"})
	}
	ids := map[string]string{
		"calendar": o.Calendar, "calendar2": o.Calendar2, "calendar3": o.Calendar3, "calendar4": o.Calendar4, "calendar5": o.Calendar5,
	}
	seen := map[string]bool{}
	for _, key := range calendarFields {
		id := ids[key]
		if id == "" {
			continue
		}
		if seen[id] {
			out = append(out, integration.Problem{Path: path + "." + key, Code: "duplicate"})
		}
		seen[id] = true
	}
	return out
}

// result is what reading one calendar gave.
type result struct {
	events []ical.Event
	err    error
}

// Fetch implements integration.Integration: each chosen calendar is read by
// the host (two at a time), the events that have not ended and start within
// the next days are merged, soonest first, and cut to the limit. A calendar
// that fails is one warning row; only when every one fails is the card an error.
func (Calendar) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	if err := json.Unmarshal(card.Options, &o); err != nil || env.ReadAddress == nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured}
	}
	keys := o.chosen()
	if len(keys) == 0 {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured}
	}
	for _, key := range keys {
		if _, ok := card.Connections[key]; !ok {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured}
		}
	}
	if o.Days < 1 || o.Days > maxDays {
		o.Days = defaultDays
	}
	if o.Limit < 1 || o.Limit > maxLimit {
		o.Limit = defaultLimit
	}
	zone, err := o.zone()
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured}
	}
	showName := len(keys) > 1 && !o.HideName
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	from := now()
	window := ical.Options{Zone: zone, From: from, To: from.Add(time.Duration(o.Days) * 24 * time.Hour)}

	results := readAll(ctx, keys, card, env, window)

	warnings := []item{}
	var events []taggedEvent
	var firstErr error
	failed := 0
	for i, r := range results {
		name := card.Connections[keys[i]].Name
		if r.err != nil {
			failed++
			if firstErr == nil {
				firstErr = r.err
			}
			warnings = append(warnings, warning(name, r.err))
			continue
		}
		for _, e := range r.events {
			events = append(events, taggedEvent{e, name})
		}
	}
	if failed == len(keys) {
		return integration.Value{}, firstErr
	}
	order := Compare(zone)
	slices.SortStableFunc(events, func(a, b taggedEvent) int { return order(a.Event, b.Event) })

	y, m, d := from.In(zone).Date()
	endOfToday := time.Date(y, m, d+1, 0, 0, 0, 0, zone)
	today := 0
	for _, e := range events {
		if e.Start.Before(endOfToday) {
			today++
		}
	}
	rows := items(events[:min(len(events), o.Limit)], showName)
	data, err := json.Marshal(struct {
		Items []item `json:"items"`
	}{append(warnings, rows...)})
	if err != nil {
		return integration.Value{}, fmt.Errorf("encode events: %w", err)
	}
	return integration.Value{Stat: &integration.Stat{Value: strconv.Itoa(today)}, Data: data}, nil
}

// readAll reads the calendars readParallel at a time, in field order. Each
// read gets its own share of what is left of the shared deadline (the time
// left divided by the reads still to start, per slot), so slow calendars
// cannot use it all up before a later one starts.
func readAll(ctx context.Context, keys []string, card integration.Card, env integration.Env, window ical.Options) []result {
	results := make([]result, len(keys))
	var mu sync.Mutex
	next := 0
	var wg sync.WaitGroup
	for range min(readParallel, len(keys)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				i := next
				next++
				left := len(keys) - i
				mu.Unlock()
				if i >= len(keys) {
					return
				}
				results[i] = readOne(ctx, card.Connections[keys[i]].ID, env, window, (left+readParallel-1)/readParallel)
			}
		}()
	}
	wg.Wait()
	return results
}

// Read reads one address connection through env.ReadAddress and returns its
// events inside window, cancelled ones left out. It is what the merged Agenda
// card (M18c) calls for its iCal source. The error is the host's own, with no
// upstream text.
func Read(ctx context.Context, connID string, env integration.Env, window ical.Options) ([]ical.Event, error) {
	if env.ReadAddress == nil {
		return nil, &integration.Error{Code: integration.CodeNotConfigured}
	}
	r := readOne(ctx, connID, env, window, 1)
	return r.events, r.err
}

// readOne is read with a timeout of the time left divided by rounds, and a
// panic turned into an invalid-response error (its value is never kept).
func readOne(ctx context.Context, connID string, env integration.Env, window ical.Options, rounds int) (res result) {
	defer func() {
		if recover() != nil {
			res = result{err: &integration.Error{Code: integration.CodeInvalidResponse}}
		}
	}()
	if dl, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Until(dl)/time.Duration(max(rounds, 1)))
		defer cancel()
	}
	return read(ctx, connID, env, window)
}

// read reads and parses one calendar; its events exclude cancelled ones.
func read(ctx context.Context, connID string, env integration.Env, window ical.Options) result {
	body, err := env.ReadAddress(ctx, connID, integration.AddressRequest{Accept: acceptHeader, MaxBytes: integration.MaxAddressBody})
	if err != nil {
		return result{err: err}
	}
	cal, err := ical.Parse(body, window)
	if err != nil {
		return result{err: &integration.Error{Code: integration.CodeInvalidResponse}}
	}
	events := cal.Events[:0]
	for _, e := range cal.Events {
		if !e.Cancelled {
			events = append(events, e)
		}
	}
	return result{events: events}
}

// taggedEvent is an event with the name of the connection it came from.
type taggedEvent struct {
	ical.Event
	calendar string
}

// warning is the row of a calendar that failed: fixed texts, never an upstream
// message. A missing, refused or unusable address points at the address;
// anything else says the calendar did not answer.
func warning(name string, err error) item {
	key, title := "calendarDown", "Calendar did not answer"
	var e *integration.Error
	if errors.As(err, &e) {
		switch {
		case e.Code == integration.CodeMissingSecret, e.Code == integration.CodeUpstreamUnauthorized,
			e.Code == integration.CodeInvalidResponse, e.Code == integration.CodeUpstreamStatus && (e.Status == 404 || e.Status == 410):
			key, title = "calendarKey", "Check the calendar address"
		}
	}
	return item{Title: title, TitleKey: key, Source: oneLine(name), Level: "warning"}
}

// Compare orders events by their start day, all-day ones first on that day,
// then by start time and title.
func Compare(zone *time.Location) func(a, b ical.Event) int {
	day := func(e ical.Event) int {
		y, m, d := e.Start.In(zone).Date()
		return (y*100+int(m))*100 + d
	}
	return func(a, b ical.Event) int {
		if c := cmp.Compare(day(a), day(b)); c != 0 {
			return c
		}
		if a.AllDay != b.AllDay {
			if a.AllDay {
				return -1
			}
			return 1
		}
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		return strings.Compare(a.Summary, b.Summary)
	}
}

type item struct {
	Title     string `json:"title"`
	TitleKey  string `json:"titleKey,omitempty"`
	Source    string `json:"source,omitempty"`
	Time      string `json:"time,omitempty"`
	TimeStyle string `json:"timeStyle,omitempty"`
	Level     string `json:"level,omitempty"`
}

// oneLine puts line breaks as spaces.
func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
}

// items maps events onto list rows: the start in UTC with the "dayTime" style,
// or, for an all-day event, its own date at 00:00:00Z with "day", so it is the
// same day for every viewer.
func items(events []taggedEvent, showName bool) []item {
	out := make([]item, len(events))
	for i, e := range events {
		it := item{Title: oneLine(e.Summary), Source: oneLine(e.Location)}
		if showName {
			it.Source = strings.Join(slices.DeleteFunc([]string{oneLine(e.calendar), it.Source}, func(p string) bool { return p == "" }), " · ")
		}
		if it.Title == "" {
			it.Title, it.TitleKey = "Untitled", "untitled"
		}
		if e.AllDay {
			y, m, d := e.Start.Date() // the card's zone: Start is a midnight there
			it.Time = time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
			it.TimeStyle = "day"
		} else {
			it.Time = e.Start.UTC().Format(time.RFC3339)
			it.TimeStyle = "dayTime"
		}
		out[i] = it
	}
	return out
}

// TestConnection implements integration.ConnectionTester: the address is read
// and must be a calendar.
func (Calendar) TestConnection(ctx context.Context, conn integration.Connection, env integration.Env) error {
	if env.ReadAddress == nil {
		return &integration.Error{Code: integration.CodeNotConfigured}
	}
	body, err := env.ReadAddress(ctx, conn.ID, integration.AddressRequest{Accept: acceptHeader, MaxBytes: integration.MaxAddressBody})
	if err != nil {
		return err
	}
	if _, err := ical.Parse(body, ical.Options{}); err != nil {
		return &integration.Error{Code: integration.CodeInvalidResponse}
	}
	return nil
}
