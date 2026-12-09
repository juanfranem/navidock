package ical

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// expanded reads body and lists the events kept: an all-day one as its date in
// zone, any other as its UTC instant.
func expanded(t *testing.T, body string, zone *time.Location, from, to time.Time) []string {
	t.Helper()
	cal, err := Parse([]byte(body), Options{Zone: zone, From: from, To: to})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range cal.Events {
		s := e.Start.UTC().Format("2006-01-02T15:04Z")
		if e.AllDay {
			s = e.Start.In(zone).Format("2006-01-02")
		}
		if e.Summary != "" {
			s = e.Summary + "@" + s
		}
		if e.Cancelled {
			s += "!"
		}
		out = append(out, s)
	}
	return out
}

// TestRecurrenceRules covers AC15. Expected instances are written by hand
// (several follow the examples of RFC 5545 §3.8.5.3).
func TestRecurrenceRules(t *testing.T) {
	madrid := mustLoad(t, "Europe/Madrid")
	tests := []struct {
		name     string
		zone     *time.Location
		lines    []string
		from, to time.Time
		want     string
	}{
		{"daily count", nil, []string{"DTSTART:20260301T100000Z", "RRULE:FREQ=DAILY;COUNT=3"}, day(2026, 3, 1), day(2026, 3, 31),
			"2026-03-01T10:00Z 2026-03-02T10:00Z 2026-03-03T10:00Z"},
		{"daily interval 2", nil, []string{"DTSTART:20260301T100000Z", "RRULE:FREQ=DAILY;INTERVAL=2"}, day(2026, 3, 1), day(2026, 3, 8),
			"2026-03-01T10:00Z 2026-03-03T10:00Z 2026-03-05T10:00Z 2026-03-07T10:00Z"},
		{"until date-time is inclusive", nil, []string{"DTSTART:20260301T100000Z", "RRULE:FREQ=DAILY;UNTIL=20260304T100000Z"}, day(2026, 3, 1), day(2026, 3, 10),
			"2026-03-01T10:00Z 2026-03-02T10:00Z 2026-03-03T10:00Z 2026-03-04T10:00Z"},
		{"until date is inclusive", nil, []string{"DTSTART:20260301T100000Z", "RRULE:FREQ=DAILY;UNTIL=20260303"}, day(2026, 3, 1), day(2026, 3, 10),
			"2026-03-01T10:00Z 2026-03-02T10:00Z 2026-03-03T10:00Z"},
		{"daily by day", nil, []string{"DTSTART:20260302T100000Z", "RRULE:FREQ=DAILY;BYDAY=MO,TU"}, day(2026, 3, 2), day(2026, 3, 10),
			"2026-03-02T10:00Z 2026-03-03T10:00Z 2026-03-09T10:00Z"},
		{"weekly", nil, []string{"DTSTART:20260302T100000Z", "RRULE:FREQ=WEEKLY"}, day(2026, 3, 1), day(2026, 3, 24),
			"2026-03-02T10:00Z 2026-03-09T10:00Z 2026-03-16T10:00Z 2026-03-23T10:00Z"},
		{"weekly by day count", nil, []string{"DTSTART:20260302T100000Z", "RRULE:FREQ=WEEKLY;BYDAY=MO,WE;COUNT=5"}, day(2026, 3, 1), day(2026, 5, 1),
			"2026-03-02T10:00Z 2026-03-04T10:00Z 2026-03-09T10:00Z 2026-03-11T10:00Z 2026-03-16T10:00Z"},
		{"every other week, week starts Monday", nil, []string{"DTSTART:20260303T100000Z", "RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,SU;WKST=MO"}, day(2026, 3, 1), day(2026, 4, 1),
			"2026-03-03T10:00Z 2026-03-08T10:00Z 2026-03-17T10:00Z 2026-03-22T10:00Z 2026-03-31T10:00Z"},
		{"every other week, week starts Sunday", nil, []string{"DTSTART:20260303T100000Z", "RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,SU;WKST=SU"}, day(2026, 3, 1), day(2026, 4, 1),
			"2026-03-03T10:00Z 2026-03-15T10:00Z 2026-03-17T10:00Z 2026-03-29T10:00Z 2026-03-31T10:00Z"},
		{"monthly skips short months", nil, []string{"DTSTART:20260131T100000Z", "RRULE:FREQ=MONTHLY"}, day(2026, 1, 1), day(2026, 7, 1),
			"2026-01-31T10:00Z 2026-03-31T10:00Z 2026-05-31T10:00Z"},
		{"monthly last day", nil, []string{"DTSTART:20260131T100000Z", "RRULE:FREQ=MONTHLY;BYMONTHDAY=-1"}, day(2026, 1, 1), day(2026, 6, 1),
			"2026-01-31T10:00Z 2026-02-28T10:00Z 2026-03-31T10:00Z 2026-04-30T10:00Z 2026-05-31T10:00Z"},
		{"monthly 31st", nil, []string{"DTSTART:20260131T100000Z", "RRULE:FREQ=MONTHLY;BYMONTHDAY=31"}, day(2026, 1, 1), day(2026, 5, 1),
			"2026-01-31T10:00Z 2026-03-31T10:00Z"},
		{"monthly two days", nil, []string{"DTSTART:20260301T100000Z", "RRULE:FREQ=MONTHLY;BYMONTHDAY=1,15"}, day(2026, 3, 1), day(2026, 4, 20),
			"2026-03-01T10:00Z 2026-03-15T10:00Z 2026-04-01T10:00Z 2026-04-15T10:00Z"},
		{"monthly second Tuesday", nil, []string{"DTSTART:20260310T100000Z", "RRULE:FREQ=MONTHLY;BYDAY=2TU"}, day(2026, 3, 1), day(2026, 6, 1),
			"2026-03-10T10:00Z 2026-04-14T10:00Z 2026-05-12T10:00Z"},
		{"monthly last Friday", nil, []string{"DTSTART:20260327T100000Z", "RRULE:FREQ=MONTHLY;BYDAY=-1FR"}, day(2026, 3, 1), day(2026, 6, 1),
			"2026-03-27T10:00Z 2026-04-24T10:00Z 2026-05-29T10:00Z"},
		{"yearly 29 February", nil, []string{"DTSTART:20240229T100000Z", "RRULE:FREQ=YEARLY"}, day(2024, 1, 1), day(2029, 1, 1),
			"2024-02-29T10:00Z 2028-02-29T10:00Z"},
		{"yearly every 2 years", nil, []string{"DTSTART:20260315T100000Z", "RRULE:FREQ=YEARLY;INTERVAL=2"}, day(2026, 1, 1), day(2031, 1, 1),
			"2026-03-15T10:00Z 2028-03-15T10:00Z 2030-03-15T10:00Z"},
		{"yearly fourth Thursday of November", nil, []string{"DTSTART:20261126T100000Z", "RRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=4TH"}, day(2026, 11, 1), day(2028, 12, 1),
			"2026-11-26T10:00Z 2027-11-25T10:00Z 2028-11-23T10:00Z"},
		{"yearly month and day", nil, []string{"DTSTART:20260704T100000Z", "RRULE:FREQ=YEARLY;BYMONTH=7;BYMONTHDAY=4"}, day(2026, 1, 1), day(2028, 1, 1),
			"2026-07-04T10:00Z 2027-07-04T10:00Z"},
		{"spring forward keeps 09:00 local", madrid, []string{"DTSTART;TZID=Europe/Madrid:20260316T090000", "RRULE:FREQ=WEEKLY"}, day(2026, 3, 16), day(2026, 4, 7),
			"2026-03-16T08:00Z 2026-03-23T08:00Z 2026-03-30T07:00Z 2026-04-06T07:00Z"},
		{"fall back keeps 09:00 local", madrid, []string{"DTSTART;TZID=Europe/Madrid:20261019T090000", "RRULE:FREQ=WEEKLY"}, day(2026, 10, 19), day(2026, 11, 10),
			"2026-10-19T07:00Z 2026-10-26T08:00Z 2026-11-02T08:00Z 2026-11-09T08:00Z"},
		{"all-day weekly", madrid, []string{"DTSTART;VALUE=DATE:20260302", "RRULE:FREQ=WEEKLY;COUNT=3"}, day(2026, 3, 1), day(2026, 4, 1),
			"2026-03-02 2026-03-09 2026-03-16"},
		{"all-day monthly last day", madrid, []string{"DTSTART;VALUE=DATE:20260131", "RRULE:FREQ=MONTHLY;BYMONTHDAY=-1;UNTIL=20260331"}, day(2026, 1, 1), day(2026, 6, 1),
			"2026-01-31 2026-02-28 2026-03-31"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			zone := tc.zone
			if zone == nil {
				zone = time.UTC
			}
			endings(t, wrap(vevent(tc.lines...)), func(t *testing.T, b []byte) {
				got := strings.Join(expanded(t, string(b), zone, tc.from, tc.to), " ")
				if got != tc.want {
					t.Errorf("\n got %s\nwant %s", got, tc.want)
				}
			})
		})
	}
}

// TestRecurrenceKeepsDurationAndFlag checks the end of each instance.
func TestRecurrenceKeepsDurationAndFlag(t *testing.T) {
	madrid := mustLoad(t, "Europe/Madrid")
	body := wrap(vevent("DTSTART;TZID=Europe/Madrid:20260316T090000", "DTEND;TZID=Europe/Madrid:20260316T103000", "RRULE:FREQ=WEEKLY;COUNT=2"),
		vevent("DTSTART;VALUE=DATE:20260302", "DTEND;VALUE=DATE:20260304", "RRULE:FREQ=WEEKLY;COUNT=2"))
	cal, err := Parse([]byte(body), Options{Zone: madrid, From: day(2026, 3, 1), To: day(2026, 4, 30)})
	if err != nil || len(cal.Events) != 4 {
		t.Fatalf("events %d, err %v", len(cal.Events), err)
	}
	for _, e := range cal.Events {
		if !e.Recurring {
			t.Error("instance not flagged Recurring")
		}
		want := 90 * time.Minute
		if e.AllDay {
			want = 48 * time.Hour
		}
		if e.End.Sub(e.Start) != want {
			t.Errorf("%v: length %v, want %v", e.Start, e.End.Sub(e.Start), want)
		}
	}
}

// TestRecurrenceWindowIncludesRunningInstance: an instance that began before
// From and has not ended is kept, like a single event.
func TestRecurrenceWindowIncludesRunningInstance(t *testing.T) {
	body := wrap(vevent("DTSTART:20260301T100000Z", "DTEND:20260301T130000Z", "RRULE:FREQ=DAILY"))
	from := time.Date(2026, 3, 5, 11, 0, 0, 0, time.UTC)
	got := strings.Join(expanded(t, body, time.UTC, from, from.AddDate(0, 0, 1)), " ")
	if want := "2026-03-05T10:00Z 2026-03-06T10:00Z"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// TestRecurrenceExceptions covers AC16.
func TestRecurrenceExceptions(t *testing.T) {
	madrid := mustLoad(t, "Europe/Madrid")
	master := func(extra ...string) string {
		return vevent(append([]string{"SUMMARY:m", "DTSTART;TZID=Europe/Madrid:20260302T090000", "RRULE:FREQ=DAILY;COUNT=5"}, extra...)...)
	}
	ev := func(lines ...string) string {
		return "BEGIN:VEVENT\nSUMMARY:o\n" + strings.Join(lines, "\n") + "\nEND:VEVENT"
	}
	tests := []struct {
		name string
		body string
		want string
	}{
		{"EXDATE UTC", wrap(master("EXDATE:20260303T080000Z")),
			"m@2026-03-02T08:00Z m@2026-03-04T08:00Z m@2026-03-05T08:00Z m@2026-03-06T08:00Z"},
		{"EXDATE TZID, comma list", wrap(master("EXDATE;TZID=Europe/Madrid:20260303T090000,20260305T090000")),
			"m@2026-03-02T08:00Z m@2026-03-04T08:00Z m@2026-03-06T08:00Z"},
		{"EXDATE date form", wrap(master("EXDATE;VALUE=DATE:20260304")),
			"m@2026-03-02T08:00Z m@2026-03-03T08:00Z m@2026-03-05T08:00Z m@2026-03-06T08:00Z"},
		{"EXDATE several lines", wrap(master("EXDATE:20260303T080000Z", "EXDATE:20260306T080000Z")),
			"m@2026-03-02T08:00Z m@2026-03-04T08:00Z m@2026-03-05T08:00Z"},
		{"EXDATE that is no instance changes nothing", wrap(master("EXDATE:20260303T090000Z")),
			"m@2026-03-02T08:00Z m@2026-03-03T08:00Z m@2026-03-04T08:00Z m@2026-03-05T08:00Z m@2026-03-06T08:00Z"},
		{"moved instance", wrap(master(), ev("UID:x", "RECURRENCE-ID;TZID=Europe/Madrid:20260304T090000", "DTSTART;TZID=Europe/Madrid:20260304T140000")),
			"o@2026-03-04T13:00Z m@2026-03-02T08:00Z m@2026-03-03T08:00Z m@2026-03-05T08:00Z m@2026-03-06T08:00Z"},
		{"override before the master in the file", wrap(ev("UID:x", "RECURRENCE-ID:20260304T080000Z", "DTSTART:20260304T150000Z"), master()),
			"o@2026-03-04T15:00Z m@2026-03-02T08:00Z m@2026-03-03T08:00Z m@2026-03-05T08:00Z m@2026-03-06T08:00Z"},
		{"cancelled instance", wrap(master(), ev("UID:x", "RECURRENCE-ID:20260304T080000Z", "DTSTART:20260304T080000Z", "STATUS:CANCELLED")),
			"o@2026-03-04T08:00Z! m@2026-03-02T08:00Z m@2026-03-03T08:00Z m@2026-03-05T08:00Z m@2026-03-06T08:00Z"},
		{"other UID is not an override", wrap(master(), ev("UID:other", "RECURRENCE-ID:20260304T080000Z", "DTSTART:20260304T150000Z")),
			"o@2026-03-04T15:00Z m@2026-03-02T08:00Z m@2026-03-03T08:00Z m@2026-03-04T08:00Z m@2026-03-05T08:00Z m@2026-03-06T08:00Z"},
		{"cancelled master", wrap(master("STATUS:CANCELLED")), "m@2026-03-02T08:00Z!"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			endings(t, tc.body, func(t *testing.T, b []byte) {
				got := strings.Join(expanded(t, string(b), madrid, day(2026, 3, 1), day(2026, 3, 20)), " ")
				if got != tc.want {
					t.Errorf("\n got %s\nwant %s", got, tc.want)
				}
			})
		})
	}
}

// TestRecurrenceFixture reads the handcrafted file with exceptions, a Windows
// zone and an unsupported rule, as a calendar service would export them.
func TestRecurrenceFixture(t *testing.T) {
	endings(t, fixture(t, "recurring.ics"), func(t *testing.T, b []byte) {
		got := strings.Join(expanded(t, string(b), mustLoad(t, "Europe/Madrid"), day(2026, 3, 2), day(2026, 3, 16)), " ")
		// 10 March is an EXDATE, 12 March is moved to 11 March; Review is in a
		// Windows zone, PST until PDT starts on 8 March.
		want := "Standup@2026-03-02T08:00Z Standup@2026-03-03T08:00Z Standup@2026-03-05T08:00Z " +
			"Standup@2026-03-09T08:00Z Standup@2026-03-11T08:00Z " +
			"Review@2026-03-04T17:00Z Review@2026-03-11T16:00Z " +
			"Odd@2026-03-05T10:00Z"
		// the file lists singles and overrides first, then each series
		if !sameSet(strings.Fields(got), strings.Fields(want)) {
			t.Errorf("\n got %s\nwant %s", got, want)
		}
	})
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, s := range a {
		m[s]++
	}
	for _, s := range b {
		m[s]--
	}
	for _, n := range m {
		if n != 0 {
			return false
		}
	}
	return true
}

// TestRecurrenceUnsupportedGivesFirstOccurrence covers the first half of AC17.
func TestRecurrenceUnsupportedGivesFirstOccurrence(t *testing.T) {
	tests := []struct{ name, rule string }{
		{"hourly", "RRULE:FREQ=HOURLY"},
		{"minutely", "RRULE:FREQ=MINUTELY;COUNT=5"},
		{"secondly", "RRULE:FREQ=SECONDLY"},
		{"bysetpos", "RRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1"},
		{"byweekno", "RRULE:FREQ=YEARLY;BYWEEKNO=20;BYDAY=MO"},
		{"byyearday", "RRULE:FREQ=YEARLY;BYYEARDAY=1,100"},
		{"byhour", "RRULE:FREQ=DAILY;BYHOUR=9,17"},
		{"monthly by day without position", "RRULE:FREQ=MONTHLY;BYDAY=MO"},
		{"unknown part", "RRULE:FREQ=DAILY;X-FOO=1"},
		{"unknown frequency", "RRULE:FREQ=FORTNIGHTLY"},
		{"no frequency", "RRULE:COUNT=3"},
		{"bad interval", "RRULE:FREQ=DAILY;INTERVAL=0"},
		{"bad count", "RRULE:FREQ=DAILY;COUNT=x"},
		{"bad until", "RRULE:FREQ=DAILY;UNTIL=soon"},
		{"bad day", "RRULE:FREQ=WEEKLY;BYDAY=XX"},
		{"position on a weekly day", "RRULE:FREQ=WEEKLY;BYDAY=2MO"},
		{"repeated part", "RRULE:FREQ=DAILY;FREQ=WEEKLY"},
		{"second RRULE", "RRULE:FREQ=DAILY\nRRULE:FREQ=WEEKLY"},
		{"RDATE", "RRULE:FREQ=DAILY\nRDATE:20260305T100000Z"},
		{"RDATE alone", "RDATE:20260305T100000Z"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := wrap(vevent("DTSTART:20260302T100000Z", tc.rule))
			got := strings.Join(expanded(t, body, time.UTC, day(2026, 3, 1), day(2026, 4, 1)), " ")
			if want := "2026-03-02T10:00Z"; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

// TestRecurrenceBounds covers the second half of AC17.
func TestRecurrenceBounds(t *testing.T) {
	t.Run("old series without count jumps to the window", func(t *testing.T) {
		body := wrap(vevent("DTSTART:19900101T100000Z", "RRULE:FREQ=DAILY"))
		got := expanded(t, body, time.UTC, time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC), time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC))
		if want := "2026-03-05T10:00Z 2026-03-06T10:00Z 2026-03-07T10:00Z 2026-03-08T10:00Z"; strings.Join(got, " ") != want {
			t.Errorf("got %v, want %s", got, want)
		}
	})
	t.Run("old yearly and monthly series without count", func(t *testing.T) {
		for rule, want := range map[string]string{
			"FREQ=MONTHLY;BYDAY=2TU":             "2026-03-10T10:00Z",
			"FREQ=YEARLY;BYMONTH=3;BYMONTHDAY=9": "2026-03-09T10:00Z",
			"FREQ=WEEKLY;INTERVAL=3":             "2026-03-10T10:00Z", // 13209 days after the start, 629 periods
		} {
			body := wrap(vevent("DTSTART:19900109T100000Z", "RRULE:"+rule))
			got := strings.Join(expanded(t, body, time.UTC, day(2026, 3, 1), day(2026, 3, 20)), " ")
			if got != want {
				t.Errorf("%s: got %q, want %q", rule, got, want)
			}
		}
	})
	t.Run("huge count stays inside the step cap", func(t *testing.T) {
		body := wrap(vevent("DTSTART:20260301T100000Z", "RRULE:FREQ=DAILY;COUNT=999999999"))
		start := time.Now()
		got := expanded(t, body, time.UTC, day(2026, 3, 1), day(2026, 3, 4))
		if len(got) != 3 {
			t.Errorf("got %v", got)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("took %v", d)
		}
	})
	t.Run("count series far from the window is jumped to it", func(t *testing.T) {
		body := wrap(vevent("DTSTART:19000101T100000Z", "RRULE:FREQ=DAILY;COUNT=999999999"))
		start := time.Now()
		got := expanded(t, body, time.UTC, day(2026, 3, 1), day(2026, 3, 4))
		if len(got) != 3 {
			t.Errorf("got %v", got)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("took %v", d)
		}
	})
	t.Run("never ends and never matches", func(t *testing.T) {
		body := wrap(vevent("DTSTART:20260201T100000Z", "RRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;INTERVAL=1000"))
		got := expanded(t, body, time.UTC, day(2026, 3, 1), day(2026, 4, 1))
		if len(got) != 0 {
			t.Errorf("got %v", got)
		}
	})
	t.Run("2000 EXDATEs", func(t *testing.T) {
		lines := []string{"DTSTART:20250101T100000Z", "RRULE:FREQ=DAILY"}
		for l := range 20 { // lines stay under the 8 KiB line limit
			var ex []string
			for i := l * 100; i < l*100+100; i++ {
				ex = append(ex, time.Date(2025, 1, 1+i, 10, 0, 0, 0, time.UTC).Format("20060102T150405Z"))
			}
			lines = append(lines, "EXDATE:"+strings.Join(ex, ","))
		}
		body := wrap(vevent(lines...))
		start := time.Now()
		got := expanded(t, body, time.UTC, day(2025, 1, 1), day(2025, 1, 3))
		// 1000 values are read, so the first days are left out and the cap is no crash
		if len(got) != 0 {
			t.Errorf("got %v", got)
		}
		// the 1001st value onwards is ignored: day 1000 (28 September 2027) shows
		got = expanded(t, body, time.UTC, day(2027, 9, 27), day(2027, 9, 29))
		if len(got) != 1 || got[0] != "2027-09-28T10:00Z" {
			t.Errorf("got %v", got)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("took %v", d)
		}
	})
	t.Run("5000 recurring events in 2 MiB", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("BEGIN:VCALENDAR\n")
		for i := range 5000 {
			fmt.Fprintf(&b, "BEGIN:VEVENT\nUID:u%d\nDTSTART:20200101T100000Z\nRRULE:FREQ=DAILY\nSUMMARY:e%d\nEND:VEVENT\n", i, i)
		}
		b.WriteString("END:VCALENDAR\n")
		if b.Len() > 2<<20 {
			t.Fatalf("fixture is %d bytes", b.Len())
		}
		start := time.Now()
		cal, err := Parse([]byte(b.String()), Options{Zone: time.UTC, From: day(2026, 3, 1), To: day(2026, 3, 8)})
		if err != nil {
			t.Fatal(err)
		}
		if len(cal.Events) != MaxInstances {
			t.Errorf("%d events, want %d", len(cal.Events), MaxInstances)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("took %v", d)
		}
	})
	t.Run("5000 recurring events that began long ago", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("BEGIN:VCALENDAR\n")
		for range 5000 {
			b.WriteString("BEGIN:VEVENT\nDTSTART:19000101T100000Z\nRRULE:FREQ=DAILY;COUNT=999999\nEND:VEVENT\n")
		}
		b.WriteString("END:VCALENDAR\n")
		start := time.Now()
		cal, err := Parse([]byte(b.String()), Options{Zone: time.UTC, From: day(2026, 3, 1), To: day(2026, 3, 8)})
		if err != nil || len(cal.Events) != MaxInstances {
			t.Errorf("%d events, err %v", len(cal.Events), err)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("took %v", d)
		}
	})
}

func BenchmarkParseManyRecurring(b *testing.B) {
	var s strings.Builder
	s.WriteString("BEGIN:VCALENDAR\n")
	for range 5000 {
		s.WriteString("BEGIN:VEVENT\nDTSTART:20200101T100000Z\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE\nEND:VEVENT\n")
	}
	s.WriteString("END:VCALENDAR\n")
	body := []byte(s.String())
	o := Options{Zone: time.UTC, From: day(2026, 3, 1), To: day(2026, 3, 8)}
	for b.Loop() {
		if _, err := Parse(body, o); err != nil {
			b.Fatal(err)
		}
	}
}

// TestRecurrenceFairness: the cap and the step budget do not favour what comes
// first in the file; the 500 earliest instances of the window are kept.
func TestRecurrenceFairness(t *testing.T) {
	t.Run("500 single events then a daily series", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("BEGIN:VCALENDAR\n")
		for i := range 500 {
			fmt.Fprintf(&b, "BEGIN:VEVENT\nUID:s%d\nSUMMARY:single\nDTSTART:20260329T100000Z\nEND:VEVENT\n", i)
		}
		b.WriteString("BEGIN:VEVENT\nUID:d\nSUMMARY:standup\nDTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nEND:VEVENT\nEND:VCALENDAR\n")
		cal, err := Parse([]byte(b.String()), Options{Zone: time.UTC, From: day(2026, 3, 1), To: day(2026, 4, 1)})
		if err != nil {
			t.Fatal(err)
		}
		standups, singles := 0, 0
		for _, e := range cal.Events {
			if e.Summary == "standup" {
				standups++
			} else {
				singles++
			}
		}
		if len(cal.Events) != MaxInstances || standups != 29 || singles != 471 {
			t.Errorf("%d events: %d standups, %d singles", len(cal.Events), standups, singles)
		}
	})
	t.Run("2000 finished count series then a daily series", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("BEGIN:VCALENDAR\n")
		for i := range 2000 {
			fmt.Fprintf(&b, "BEGIN:VEVENT\nUID:w%d\nSUMMARY:old\nDTSTART:20150105T100000Z\nRRULE:FREQ=WEEKLY;COUNT=30\nEND:VEVENT\n", i)
		}
		b.WriteString("BEGIN:VEVENT\nUID:d\nSUMMARY:standup\nDTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nEND:VEVENT\nEND:VCALENDAR\n")
		cal, err := Parse([]byte(b.String()), Options{Zone: time.UTC, From: day(2026, 3, 1), To: day(2026, 3, 8)})
		if err != nil {
			t.Fatal(err)
		}
		if len(cal.Events) != 7 {
			t.Errorf("%d events, want 7", len(cal.Events))
		}
	})
	t.Run("old count series are skipped arithmetically", func(t *testing.T) {
		body := wrap(vevent("DTSTART:20150105T100000Z", "RRULE:FREQ=WEEKLY;BYDAY=MO,WE;COUNT=999"))
		// 2 per week: instance 999 is 499 weeks after the start (2024-Aug), so none in 2026
		if got := expanded(t, body, time.UTC, day(2026, 3, 1), day(2026, 4, 1)); len(got) != 0 {
			t.Errorf("got %v", got)
		}
		body = wrap(vevent("DTSTART:20250105T100000Z", "RRULE:FREQ=DAILY;COUNT=500"))
		got := expanded(t, body, time.UTC, day(2026, 5, 1), day(2026, 5, 3))
		// day index 481 on 2026-05-01 counting from 2025-01-05 is 481 -> within 500
		if want := "2026-05-01T10:00Z 2026-05-02T10:00Z"; strings.Join(got, " ") != want {
			t.Errorf("got %v, want %s", got, want)
		}
	})
}

// TestRecurrenceLongLists: huge BY* lists cost no more than short ones.
func TestRecurrenceLongLists(t *testing.T) {
	list := func(tok string, n int) string { return strings.TrimSuffix(strings.Repeat(tok+",", n), ",") }
	for name, rule := range map[string]string{
		"BYDAY":      "FREQ=MONTHLY;COUNT=999999;BYDAY=" + list("5SU", 700),
		"BYMONTHDAY": "FREQ=MONTHLY;COUNT=999999;BYMONTHDAY=" + list("-31", 1000),
		"BYMONTH":    "FREQ=YEARLY;COUNT=999999;BYMONTH=" + list("12", 1500) + ";BYMONTHDAY=31",
	} {
		t.Run(name, func(t *testing.T) {
			var b strings.Builder
			b.WriteString("BEGIN:VCALENDAR\n")
			for i := 0; b.Len() < 2<<20-3000; i++ {
				fmt.Fprintf(&b, "BEGIN:VEVENT\nUID:u%d\nDTSTART:00010101T100000Z\nRRULE:%s\nEND:VEVENT\n", i, rule)
			}
			b.WriteString("END:VCALENDAR\n")
			start := time.Now()
			if _, err := Parse([]byte(b.String()), Options{Zone: time.UTC, From: day(2026, 3, 1), To: day(2026, 4, 1)}); err != nil {
				t.Fatal(err)
			}
			if d := time.Since(start); d > 200*time.Millisecond {
				t.Errorf("took %v", d)
			}
		})
	}
	t.Run("too long a list is unsupported", func(t *testing.T) {
		body := wrap(vevent("DTSTART:20260302T100000Z", "RRULE:FREQ=MONTHLY;BYDAY="+list("1MO", 100)))
		got := expanded(t, body, time.UTC, day(2026, 3, 1), day(2026, 6, 1))
		if want := "2026-03-02T10:00Z"; strings.Join(got, " ") != want {
			t.Errorf("got %v", got)
		}
	})
}

func TestRecurrenceAmbiguousWallClock(t *testing.T) {
	madrid := mustLoad(t, "Europe/Madrid")
	body := wrap(vevent("DTSTART;TZID=Europe/Madrid:20261018T023000", "RRULE:FREQ=WEEKLY;COUNT=3"))
	got := strings.Join(expanded(t, body, madrid, day(2026, 10, 1), day(2026, 11, 30)), " ")
	if want := "2026-10-18T00:30Z 2026-10-25T00:30Z 2026-11-01T01:30Z"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
