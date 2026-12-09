package homeassistant

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// calendarServer answers /api/calendars/<entity> from fixtures (the answer of
// Home Assistant's REST API: a list of events with start and end as dateTime
// or date) and records what it was asked.
type calendarServer struct {
	srv    *httptest.Server
	mu     sync.Mutex
	seen   []request
	status map[string]int
	body   map[string][]byte
}

func newCalendarServer(t *testing.T) *calendarServer {
	s := &calendarServer{status: map[string]int{}, body: map[string][]byte{}}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.seen = append(s.seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept"), r.URL.RequestURI()})
		status, body := s.status[r.URL.Path], s.body[r.URL.Path]
		s.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if body == nil {
			body = fixture(t, "calendar-events.json")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func TestCalendars(t *testing.T) {
	madrid, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	to := from.Add(7 * 24 * time.Hour)

	t.Run("request and mapping", func(t *testing.T) {
		s := newCalendarServer(t)
		c := conn(t, s.srv.URL)
		got, err := Calendars(context.Background(), &c, env(), []string{"calendar.family"}, from, to, madrid)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.seen) != 1 {
			t.Fatalf("%d requests", len(s.seen))
		}
		r := s.seen[0]
		wantURI := "/api/calendars/calendar.family?end=2026-12-16T12%3A00%3A00Z&start=2026-12-09T12%3A00%3A00Z"
		if r.method != "GET" || r.rawURL != wantURI || r.auth != wantAuth || r.accept != "application/json" {
			t.Errorf("request = %+v, want GET %s with the token", r, wantURI)
		}
		want := []CalendarEvent{
			{Entity: "calendar.family", Summary: "Dentist", Location: "Clinic Norte", Start: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)},
			{Entity: "calendar.family", Summary: "Bin day", Start: time.Date(2026, 12, 12, 0, 0, 0, 0, madrid), AllDay: true},
		}
		if len(got) != len(want) {
			t.Fatalf("got %+v", got)
		}
		for i := range want {
			g := got[i]
			if g.Entity != want[i].Entity || g.Summary != want[i].Summary || g.Location != want[i].Location ||
				!g.Start.Equal(want[i].Start) || g.AllDay != want[i].AllDay {
				t.Errorf("event %d = %+v, want %+v", i, g, want[i])
			}
		}
	})

	t.Run("failures are codes only", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			status int
			body   string
			code   string
		}{
			{"unauthorized", 401, "", integration.CodeUpstreamUnauthorized},
			{"not found", 404, "", integration.CodeUpstreamStatus},
			{"server error", 500, "", integration.CodeUpstreamStatus},
			{"not json", 0, "<html>", integration.CodeInvalidResponse},
			{"not a list", 0, `{"message": "hi"}`, integration.CodeInvalidResponse},
		} {
			t.Run(tc.name, func(t *testing.T) {
				s := newCalendarServer(t)
				s.status["/api/calendars/calendar.family"] = tc.status
				if tc.body != "" {
					s.body["/api/calendars/calendar.family"] = []byte(tc.body)
				}
				c := conn(t, s.srv.URL)
				_, err := Calendars(context.Background(), &c, env(), []string{"calendar.family"}, from, to, madrid)
				if got, _ := code(err); got != tc.code {
					t.Errorf("code = %q (%v), want %q", got, err, tc.code)
				}
			})
		}
	})

	t.Run("one entity failing fails the read, a second entity is asked", func(t *testing.T) {
		s := newCalendarServer(t)
		s.status["/api/calendars/calendar.work"] = 500
		c := conn(t, s.srv.URL)
		_, err := Calendars(context.Background(), &c, env(), []string{"calendar.family", "calendar.work"}, from, to, madrid)
		if got, _ := code(err); got != integration.CodeUpstreamStatus {
			t.Errorf("code = %q", got)
		}
	})

	t.Run("an entity id that is not a calendar is refused before any request", func(t *testing.T) {
		s := newCalendarServer(t)
		c := conn(t, s.srv.URL)
		for _, id := range []string{"sensor.temp", "calendar.", "calendar.a/b", "calendar.a?x=1"} {
			_, err := Calendars(context.Background(), &c, env(), []string{id}, from, to, madrid)
			if got, _ := code(err); got != integration.CodeNotConfigured {
				t.Errorf("%q: code = %q", id, got)
			}
		}
		if len(s.seen) != 0 {
			t.Errorf("%d requests", len(s.seen))
		}
	})
}
