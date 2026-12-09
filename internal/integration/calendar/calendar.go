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
	"fmt"
	"slices"
	"strconv"
	"strings"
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
		ID: "calendar", Version: "1.0.0", Contract: integration.ContractVersion,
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
				{Key: "calendar", Type: integration.FieldConnection, LabelKey: "calendar", Required: true},
				{Key: "days", Type: integration.FieldNumber, LabelKey: "days", HelpKey: "daysHelp", Min: &one, Max: &maxD,
					Default: json.RawMessage(strconv.Itoa(defaultDays))},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &maxL,
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
				{Key: "timeZone", Type: integration.FieldText, LabelKey: "timeZone", HelpKey: "timeZoneHelp", MaxLength: 64},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"card":         "Upcoming events",
				"connection":   "Calendar (iCal address)",
				"secret":       "Calendar address",
				"secretHelp":   "The private .ics address from your calendar's sharing settings. Anyone who has it can read the calendar, so it is kept as a secret and not shown again.",
				"calendar":     "Calendar",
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

type options struct {
	Calendar string `json:"calendar"`
	Days     int    `json:"days"`
	Limit    int    `json:"limit"`
	TimeZone string `json:"timeZone"`
}

// zone is the card's time zone: its timeZone option, else the server's.
func (o options) zone() (*time.Location, error) {
	if o.TimeZone == "" {
		return time.Local, nil
	}
	return time.LoadLocation(o.TimeZone)
}

// ValidateOptions implements integration.OptionsValidator: the time zone must
// be one the host knows.
func (Calendar) ValidateOptions(_ string, raw json.RawMessage, path string) []integration.Problem {
	var o options
	if json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	if _, err := o.zone(); err != nil {
		return []integration.Problem{{Path: path + ".timeZone", Code: "invalid_format"}}
	}
	return nil
}

// Fetch implements integration.Integration: the address is read by the host,
// the events that have not ended and start within the next days are listed
// soonest first, cut to the limit.
func (Calendar) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	if err := json.Unmarshal(card.Options, &o); err != nil || card.Connection == nil || env.ReadAddress == nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured}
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
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	body, err := env.ReadAddress(ctx, card.Connection.ID, integration.AddressRequest{Accept: acceptHeader, MaxBytes: integration.MaxAddressBody})
	if err != nil {
		return integration.Value{}, err
	}
	from := now()
	cal, err := ical.Parse(body, ical.Options{Zone: zone, From: from, To: from.Add(time.Duration(o.Days) * 24 * time.Hour)})
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeInvalidResponse}
	}
	events := cal.Events[:0]
	for _, e := range cal.Events {
		if !e.Cancelled {
			events = append(events, e)
		}
	}
	slices.SortStableFunc(events, compare(zone))

	y, m, d := from.In(zone).Date()
	endOfToday := time.Date(y, m, d+1, 0, 0, 0, 0, zone)
	today := 0
	for _, e := range events {
		if e.Start.Before(endOfToday) {
			today++
		}
	}
	data, err := json.Marshal(struct {
		Items []item `json:"items"`
	}{items(events[:min(len(events), o.Limit)])})
	if err != nil {
		return integration.Value{}, fmt.Errorf("encode events: %w", err)
	}
	return integration.Value{Stat: &integration.Stat{Value: strconv.Itoa(today)}, Data: data}, nil
}

// compare orders events by their start day, all-day ones first on that day,
// then by start time and title.
func compare(zone *time.Location) func(a, b ical.Event) int {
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
	Time      string `json:"time"`
	TimeStyle string `json:"timeStyle"`
}

// oneLine puts line breaks as spaces.
func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
}

// items maps events onto list rows: the start in UTC with the "dayTime" style,
// or, for an all-day event, its own date at 00:00:00Z with "day", so it is the
// same day for every viewer.
func items(events []ical.Event) []item {
	out := make([]item, len(events))
	for i, e := range events {
		it := item{Title: oneLine(e.Summary), Source: oneLine(e.Location)}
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
