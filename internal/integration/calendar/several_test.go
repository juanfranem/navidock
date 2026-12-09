package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// cardOf is a card naming the connections ids by field (calendar, calendar2…),
// each named after its id in upper case ("cal1" is "CAL1").
func cardOf(options string, ids map[string]string) integration.Card {
	c := integration.Card{Type: eventsType, Options: json.RawMessage(options), Connections: map[string]integration.Connection{}}
	for field, id := range ids {
		c.Connections[field] = integration.Connection{ID: id, Integration: "calendar", Name: strings.ToUpper(id), Options: json.RawMessage(`{}`), SecretRev: "r1"}
	}
	return c
}

func fetchCard(t *testing.T, addrs map[string]string, c integration.Card) integration.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := newFetcherFor(t, addrs).Start(c).Wait(ctx)
	if !ok {
		t.Fatal("no result")
	}
	return r
}

type warnRow struct{ Title, TitleKey, Source, Level string }

func TestSeveralCalendars(t *testing.T) {
	const body = "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:%s\nSUMMARY:%s\nLOCATION:%s\nEND:VEVENT\nEND:VCALENDAR\n"
	one := serveBody(t, "text/calendar", fmt.Appendf(nil, body, "20260311T100000Z", "Dentist", "Clinic"))
	two := serveBody(t, "text/calendar", fmt.Appendf(nil, body, "20260310T150000Z", "Dinner", ""))
	gone := serve(t, func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) })
	junk := serveBody(t, "text/html", []byte("<html>Sign in</html>"))
	broken := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) })
	addrs := map[string]string{"cal1": one.addr, "cal2": two.addr, "cal3": gone.addr, "cal4": junk.addr, "cal6": broken.addr}
	zone := `"timeZone":"Europe/Madrid"`
	check := func(src string) warnRow {
		return warnRow{Title: "Check the calendar address", TitleKey: "calendarKey", Source: src, Level: "warning"}
	}
	down := func(src string) warnRow {
		return warnRow{Title: "Calendar did not answer", TitleKey: "calendarDown", Source: src, Level: "warning"}
	}
	dentist := warnRow{Title: "Dentist", Source: "CAL1 · Clinic"}

	tests := []struct {
		name, options string
		ids           map[string]string
		rows          []warnRow
		stat          string
	}{
		{"two calendars: merged, names shown by default", `{"calendar":"cal1","calendar2":"cal2",` + zone + `}`,
			map[string]string{"calendar": "cal1", "calendar2": "cal2"},
			[]warnRow{{Title: "Dinner", Source: "CAL2"}, dentist}, "1"},
		{"names off", `{"calendar":"cal1","calendar2":"cal2","hideName":true,` + zone + `}`,
			map[string]string{"calendar": "cal1", "calendar2": "cal2"},
			[]warnRow{{Title: "Dinner"}, {Title: "Dentist", Source: "Clinic"}}, "1"},
		{"one calendar: no names", `{"calendar":"cal2",` + zone + `}`,
			map[string]string{"calendar": "cal2"}, []warnRow{{Title: "Dinner"}}, "1"},
		{"hideName false keeps the names", `{"calendar":"cal1","calendar2":"cal2","hideName":false,` + zone + `}`,
			map[string]string{"calendar": "cal1", "calendar2": "cal2"},
			[]warnRow{{Title: "Dinner", Source: "CAL2"}, dentist}, "1"},
		{"a 404 is one warning row first, the other stays", `{"calendar":"cal1","calendar2":"cal3",` + zone + `}`,
			map[string]string{"calendar": "cal1", "calendar2": "cal3"}, []warnRow{check("CAL3"), dentist}, "0"},
		{"a server error says it did not answer", `{"calendar":"cal1","calendar2":"cal6",` + zone + `}`,
			map[string]string{"calendar": "cal1", "calendar2": "cal6"}, []warnRow{down("CAL6"), dentist}, "0"},
		{"not a calendar", `{"calendar":"cal1","calendar2":"cal4",` + zone + `}`,
			map[string]string{"calendar": "cal1", "calendar2": "cal4"}, []warnRow{check("CAL4"), dentist}, "0"},
		{"no address saved", `{"calendar":"cal1","calendar2":"cal5",` + zone + `}`,
			map[string]string{"calendar": "cal1", "calendar2": "cal5"}, []warnRow{check("CAL5"), dentist}, "0"},
		{"warnings do not count against the limit", `{"calendar":"cal1","calendar2":"cal3","calendar3":"cal2","limit":1,` + zone + `}`,
			map[string]string{"calendar": "cal1", "calendar2": "cal3", "calendar3": "cal2"},
			[]warnRow{check("CAL3"), {Title: "Dinner", Source: "CAL2"}}, "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fetchCard(t, addrs, cardOf(tt.options, tt.ids))
			if r.Error != nil || r.Value == nil {
				t.Fatalf("result: %v", r)
			}
			var d struct{ Items []warnRow }
			if err := json.Unmarshal(r.Value.Data, &d); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(d.Items, tt.rows) {
				t.Errorf("rows = %+v, want %+v", d.Items, tt.rows)
			}
			if r.Value.Stat == nil || r.Value.Stat.Value != tt.stat {
				t.Errorf("stat = %+v, want %s", r.Value.Stat, tt.stat)
			}
		})
	}

	t.Run("every calendar failing gives the first one's error", func(t *testing.T) {
		ids := map[string]string{"calendar": "cal3", "calendar2": "cal4"}
		r := fetchCard(t, addrs, cardOf(`{"calendar":"cal3","calendar2":"cal4",`+zone+`}`, ids))
		if r.Error == nil || r.Error.Code != "upstream_status" || r.Error.Status != 404 || r.Value != nil {
			t.Errorf("result = %v", r)
		}
	})
}

// Five calendars are read two at a time, each with its own ReadAddress call.
func TestCalendarsAreReadTwoAtATime(t *testing.T) {
	var cur, peak atomic.Int32
	srv := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		n := cur.Add(1)
		defer cur.Add(-1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(60 * time.Millisecond)
		_, _ = w.Write([]byte("BEGIN:VCALENDAR\nEND:VCALENDAR\n"))
	})
	addrs := map[string]string{}
	ids := map[string]string{}
	for i, f := range []string{"calendar", "calendar2", "calendar3", "calendar4", "calendar5"} {
		id := fmt.Sprintf("cal%d", i+1)
		addrs[id], ids[f] = srv.addr+"?"+id, id
	}
	opts := `{"calendar":"cal1","calendar2":"cal2","calendar3":"cal3","calendar4":"cal4","calendar5":"cal5"}`
	if r := fetchCard(t, addrs, cardOf(opts, ids)); r.Error != nil {
		t.Fatal(r)
	}
	if srv.hits.Load() != 5 || peak.Load() != 2 {
		t.Errorf("%d requests, peak %d in flight; want 5 and 2", srv.hits.Load(), peak.Load())
	}
}

func fakeEnv(read func(ctx context.Context, id string) ([]byte, error)) integration.Env {
	return integration.Env{
		Now: func() time.Time { return now },
		ReadAddress: func(ctx context.Context, id string, _ integration.AddressRequest) ([]byte, error) {
			return read(ctx, id)
		},
	}
}

func fetchRows(ctx context.Context, t *testing.T, opts string, ids map[string]string, env integration.Env) ([]warnRow, error) {
	t.Helper()
	v, err := New().Fetch(ctx, cardOf(opts, ids), env)
	if err != nil {
		return nil, err
	}
	var d struct{ Items []warnRow }
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items, nil
}

// Slow calendars each get a slice of the deadline, so a healthy one behind
// them is still read.
func TestSlowCalendarsDoNotStarveAHealthyOne(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	env := fakeEnv(func(ctx context.Context, id string) ([]byte, error) {
		if id == "cal5" {
			return []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:20260311T100000Z\nSUMMARY:Dentist\nEND:VEVENT\nEND:VCALENDAR\n"), nil
		}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	ids := map[string]string{"calendar": "cal1", "calendar2": "cal2", "calendar3": "cal3", "calendar4": "cal4", "calendar5": "cal5"}
	opts := `{"calendar":"cal1","calendar2":"cal2","calendar3":"cal3","calendar4":"cal4","calendar5":"cal5","timeZone":"Europe/Madrid"}`
	rows, err := fetchRows(ctx, t, opts, ids, env)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("rows = %+v", rows)
	}
	for i, n := range []string{"CAL1", "CAL2", "CAL3", "CAL4"} {
		if rows[i].TitleKey != "calendarDown" || rows[i].Source != n {
			t.Errorf("row %d = %+v", i, rows[i])
		}
	}
	if rows[4].Title != "Dentist" {
		t.Errorf("last row = %+v", rows[4])
	}
}

func TestCalendarTimeoutIsCalendarDown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	env := fakeEnv(func(ctx context.Context, id string) ([]byte, error) {
		if id == "cal2" {
			<-ctx.Done()
			return nil, &integration.Error{Code: integration.CodeUpstreamTimeout}
		}
		return []byte("BEGIN:VCALENDAR\nEND:VCALENDAR\n"), nil
	})
	rows, err := fetchRows(ctx, t, `{"calendar":"cal1","calendar2":"cal2"}`, map[string]string{"calendar": "cal1", "calendar2": "cal2"}, env)
	if err != nil || len(rows) != 1 || rows[0].TitleKey != "calendarDown" || rows[0].Source != "CAL2" {
		t.Errorf("rows = %+v, err = %v", rows, err)
	}
}

func TestCalendarReadPanicIsInvalidResponse(t *testing.T) {
	env := fakeEnv(func(_ context.Context, id string) ([]byte, error) {
		if id == "cal2" {
			panic("boom secret-token")
		}
		return []byte("BEGIN:VCALENDAR\nEND:VCALENDAR\n"), nil
	})
	rows, err := fetchRows(context.Background(), t, `{"calendar":"cal1","calendar2":"cal2"}`, map[string]string{"calendar": "cal1", "calendar2": "cal2"}, env)
	if err != nil || len(rows) != 1 || rows[0].TitleKey != "calendarKey" {
		t.Errorf("rows = %+v, err = %v", rows, err)
	}
	_, err = New().Fetch(context.Background(), cardOf(`{"calendar":"cal2"}`, map[string]string{"calendar": "cal2"}), env)
	var e *integration.Error
	if !errors.As(err, &e) || e.Code != integration.CodeInvalidResponse || strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v", err)
	}
}
