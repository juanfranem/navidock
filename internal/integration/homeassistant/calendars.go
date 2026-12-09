package homeassistant

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// calendarEntity is what Home Assistant names a calendar entity.
var calendarEntity = regexp.MustCompile(`^calendar\.[a-z0-9_]+$`)

// IsCalendarEntity reports whether id is a calendar entity id.
func IsCalendarEntity(id string) bool { return calendarEntity.MatchString(id) }

// CalendarEvent is one event of a Home Assistant calendar entity.
type CalendarEvent struct {
	Entity, Summary, Location string
	// Start is an instant; for an all-day event it is midnight of its date in the
	// zone given to Calendars.
	Start  time.Time
	AllDay bool
}

type calendarTime struct {
	DateTime string `json:"dateTime"`
	Date     string `json:"date"`
}

type calendarEntry struct {
	Summary  string       `json:"summary"`
	Location string       `json:"location"`
	Start    calendarTime `json:"start"`
}

// Calendars reads the events of calendar entities between from and to, with
// GET /api/calendars/<entity>?start=…&end=… (Home Assistant REST API), one
// request per entity in order, through the connection's own client. Events keep
// the order of the answer, entity after entity. Any failing entity fails the
// read: the error carries a code and never the upstream's text. It is what the
// merged Agenda card (M18c) calls.
func Calendars(ctx context.Context, conn *integration.Connection, env integration.Env, entities []string, from, to time.Time, zone *time.Location) ([]CalendarEvent, error) {
	base, err := baseURL(conn)
	if err != nil || len(entities) == 0 || env.HTTP == nil {
		return nil, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(err, errors.New("calendar read"))}
	}
	for _, id := range entities {
		if !calendarEntity.MatchString(id) {
			return nil, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("not a calendar entity id")}
		}
	}
	if zone == nil {
		zone = time.UTC
	}
	var out []CalendarEvent
	for _, id := range entities {
		u := base.JoinPath("api", "calendars", url.PathEscape(id))
		q := url.Values{"start": {from.UTC().Format(time.RFC3339)}, "end": {to.UTC().Format(time.RFC3339)}}
		u.RawQuery = q.Encode()
		status, body, err := get(ctx, env, u.String())
		if err != nil {
			return nil, err
		}
		if serr := integration.StatusError(status); serr != nil {
			return nil, serr
		}
		var entries []calendarEntry
		if err := json.Unmarshal(body, &entries); err != nil || entries == nil {
			return nil, invalid(errors.Join(err, errors.New("not a list of events")))
		}
		for _, e := range entries {
			ev := CalendarEvent{Entity: id, Summary: e.Summary, Location: e.Location}
			switch {
			case e.Start.DateTime != "":
				t, err := time.Parse(time.RFC3339, e.Start.DateTime)
				if err != nil {
					continue // one event NaviDock cannot read: only it is left out
				}
				ev.Start = t
			case e.Start.Date != "":
				d, err := time.ParseInLocation(time.DateOnly, e.Start.Date, zone)
				if err != nil {
					continue
				}
				ev.Start, ev.AllDay = d, true
			default:
				continue
			}
			out = append(out, ev)
		}
	}
	return out, nil
}
