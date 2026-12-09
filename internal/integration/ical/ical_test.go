package ical

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // zones come from the embedded data, as in the binary
)

// endings runs fn with the text as given (LF) and with CRLF ends, so Git's
// line-end handling cannot change what is tested.
func endings(t *testing.T, text string, fn func(t *testing.T, body []byte)) {
	t.Helper()
	text = strings.ReplaceAll(text, "\r\n", "\n")
	t.Run("LF", func(t *testing.T) { fn(t, []byte(text)) })
	t.Run("CRLF", func(t *testing.T) { fn(t, []byte(strings.ReplaceAll(text, "\n", "\r\n"))) })
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wrap(events ...string) string {
	return "BEGIN:VCALENDAR\nVERSION:2.0\n" + strings.Join(events, "\n") + "\nEND:VCALENDAR\n"
}

func vevent(lines ...string) string {
	return "BEGIN:VEVENT\nUID:x\n" + strings.Join(lines, "\n") + "\nEND:VEVENT"
}

func mustLoad(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// TestParseLinesAndText covers AC9: folding, BOM, letter case, quoted
// parameter values, escapes, what is and is not an event, and the limits.
func TestParseLinesAndText(t *testing.T) {
	long := strings.Repeat("x", MaxLine)
	tests := []struct {
		name     string
		body     string
		summary  []string // the summaries of the events read, in order
		location string   // of the first event, when set
	}{
		{"fold with a space", wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:Hello", " , world")), []string{"Hello, world"}, ""},
		{"fold with a tab", wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:Hello", "\t world")), []string{"Hello world"}, ""},
		{"fold cuts a UTF-8 character", wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:caf\xc3", " \xa9 ok")), []string{"café ok"}, ""},
		{"many folds", wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:a", " b", " c", " d")), []string{"abcd"}, ""},
		{"BOM", "\xef\xbb\xbf" + wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:Bom")), []string{"Bom"}, ""},
		{"blank lines first", "\n\n" + wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:Blank")), []string{"Blank"}, ""},
		{"any letter case", "begin:vcalendar\nBegin:Vevent\nDtStart:20260301T100000Z\nSuMmArY:Mixed\nEnd:vEvent\nend:VCALENDAR\n", []string{"Mixed"}, ""},
		{"quoted parameter holds : ; ,", wrap(vevent("DTSTART;TZID=\"Odd:Zone;A,B\":20260301T100000", `SUMMARY;LANGUAGE="en;x:y,z":Quoted`)), []string{"Quoted"}, ""},
		{"escapes", wrap(vevent("DTSTART:20260301T100000Z", `SUMMARY:a\\b\;c\,d\ne\Nf`)), []string{"a\\b;c,d\ne\nf"}, ""},
		{"location text", wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:A", `LOCATION:Main St\, 4`)), []string{"A"}, "Main St, 4"},
		{"alarm and todo never reach an event", wrap(
			"BEGIN:VTODO\nSUMMARY:todo\nDTSTART:20260301T100000Z\nEND:VTODO",
			"BEGIN:VEVENT\nUID:x\nDTSTART:20260301T100000Z\nSUMMARY:real\nBEGIN:VALARM\nSUMMARY:alarm\nDESCRIPTION:alarm text\nEND:VALARM\nEND:VEVENT"), []string{"real"}, ""},
		{"event inside another block is not read", wrap("BEGIN:VFREEBUSY\nBEGIN:VEVENT\nDTSTART:20260301T100000Z\nSUMMARY:deep\nEND:VEVENT\nEND:VFREEBUSY"), nil, ""},
		{"line over 8 KiB is skipped", wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:kept", "X-BIG:"+long, "LOCATION:after")), []string{"kept"}, "after"},
		{"folded line over 8 KiB is skipped", wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:kept", "LOCATION:"+long[:5000], " "+long[:5000])), []string{"kept"}, ""},
		{"summary is cut", wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:"+strings.Repeat("é", 400))), []string{strings.Repeat("é", MaxSummary)}, ""},
		{"event without a start", wrap(vevent("SUMMARY:none"), vevent("DTSTART:20260301T100000Z", "SUMMARY:some")), []string{"some"}, ""},
		{"control characters are dropped", wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:a\x00b\x07c\x1bd")), []string{"abcd"}, ""},
		{"no events", wrap(), nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			endings(t, tt.body, func(t *testing.T, body []byte) {
				cal, err := Parse(body, Options{Zone: time.UTC})
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, e := range cal.Events {
					got = append(got, e.Summary)
				}
				if strings.Join(got, "|") != strings.Join(tt.summary, "|") {
					t.Errorf("summaries = %q, want %q", got, tt.summary)
				}
				if tt.location != "" && (len(cal.Events) == 0 || cal.Events[0].Location != tt.location) {
					t.Errorf("location = %+v, want %q", cal.Events, tt.location)
				}
			})
		})
	}
}

func TestParseMixedFixture(t *testing.T) {
	endings(t, fixture(t, "mixed.ics"), func(t *testing.T, body []byte) {
		cal, err := Parse(body, Options{Zone: mustLoad(t, "Europe/Madrid")})
		if err != nil {
			t.Fatal(err)
		}
		if len(cal.Events) != 3 {
			t.Fatalf("%d events, want 3: %+v", len(cal.Events), cal.Events)
		}
		a, b, c := cal.Events[0], cal.Events[1], cal.Events[2]
		if a.Summary != "Dentist <b>bold</b> & co" || a.Location != "Main St, 4\nSecond floor" || a.UID != "ev-1@example.test" {
			t.Errorf("first event: %+v", a)
		}
		if b.Summary != "Lower case names" || !b.Start.Equal(time.Date(2026, 7, 2, 7, 0, 0, 0, time.UTC)) {
			t.Errorf("second event: %+v", b)
		}
		if !c.Cancelled || !c.AllDay {
			t.Errorf("third event: %+v", c)
		}
		for _, e := range cal.Events {
			for _, s := range []string{e.Summary, e.Location, e.UID} {
				if strings.Contains(s, "Alarm") || strings.Contains(s, "to-do") || strings.Contains(s, "papers") {
					t.Errorf("text from outside the event's own properties: %q", s)
				}
			}
		}
	})
}

func TestParseErrors(t *testing.T) {
	deep := "BEGIN:VCALENDAR\nBEGIN:A\nBEGIN:B\nBEGIN:C\nBEGIN:D\nEND:D\nEND:C\nEND:B\nEND:A\nEND:VCALENDAR\n"
	ok4 := "BEGIN:VCALENDAR\nBEGIN:A\nBEGIN:B\nBEGIN:C\nEND:C\nEND:B\nEND:A\nEND:VCALENDAR\n"
	tests := []struct {
		name, body string
		want       error
	}{
		{"web page", "<!DOCTYPE html><html>BEGIN:VCALENDAR</html>", ErrNotCalendar},
		{"empty", "", ErrNotCalendar},
		{"only blanks", "\n\r\n\n", ErrNotCalendar},
		{"begins with something else", "BEGIN:VEVENT\nEND:VEVENT\n", ErrNotCalendar},
		{"5 levels", deep, ErrTooDeep},
		{"4 levels are fine", ok4, nil},
		{"many unclosed BEGINs", strings.Repeat("BEGIN:X\n", 100000), ErrNotCalendar},
		{"many nested BEGINs", "BEGIN:VCALENDAR\n" + strings.Repeat("BEGIN:X\n", 100000), ErrTooDeep},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			endings(t, tt.body, func(t *testing.T, body []byte) {
				_, err := Parse(body, Options{})
				if !errors.Is(err, tt.want) {
					t.Errorf("err = %v, want %v", err, tt.want)
				}
			})
		})
	}
}

// TestParseTimes covers AC10. ZONEINFO points nowhere so a host zone directory
// cannot answer; it does not prove the embedded database is the one used, only
// that these names resolve without any file on disk.
func TestParseTimes(t *testing.T) {
	t.Setenv("ZONEINFO", t.TempDir()+"/nowhere")
	utc := func(y int, m time.Month, d, h, mi int) time.Time { return time.Date(y, m, d, h, mi, 0, 0, time.UTC) }
	tokyo, madrid := "Asia/Tokyo", "Europe/Madrid"
	tests := []struct {
		name       string
		zone       string
		props      []string
		start, end time.Time
		allDay     bool
	}{
		{"UTC", madrid, []string{"DTSTART:20260301T100000Z", "DTEND:20260301T113000Z"}, utc(2026, 3, 1, 10, 0), utc(2026, 3, 1, 11, 30), false},
		{"Madrid in summer", madrid, []string{"DTSTART;TZID=Europe/Madrid:20260702T090000", "DTEND;TZID=Europe/Madrid:20260702T100000"}, utc(2026, 7, 2, 7, 0), utc(2026, 7, 2, 8, 0), false},
		{"Madrid in winter", tokyo, []string{"DTSTART;TZID=Europe/Madrid:20260115T090000"}, utc(2026, 1, 15, 8, 0), utc(2026, 1, 15, 8, 0), false},
		{"New York in summer", madrid, []string{"DTSTART;TZID=America/New_York:20260702T090000"}, utc(2026, 7, 2, 13, 0), utc(2026, 7, 2, 13, 0), false},
		{"New York in winter", madrid, []string{"DTSTART;TZID=America/New_York:20260115T090000"}, utc(2026, 1, 15, 14, 0), utc(2026, 1, 15, 14, 0), false},
		{"quoted TZID", madrid, []string{`DTSTART;TZID="America/New_York":20260115T090000`}, utc(2026, 1, 15, 14, 0), utc(2026, 1, 15, 14, 0), false},
		{"floating is read in the card's zone", tokyo, []string{"DTSTART:20260301T100000"}, utc(2026, 3, 1, 1, 0), utc(2026, 3, 1, 1, 0), false},
		{"unknown TZID is read in the card's zone", tokyo, []string{"DTSTART;TZID=Nowhere/Land:20260301T100000"}, utc(2026, 3, 1, 1, 0), utc(2026, 3, 1, 1, 0), false},
		{"hostile TZID is read in the card's zone", tokyo, []string{"DTSTART;TZID=../../etc/passwd:20260301T100000"}, utc(2026, 3, 1, 1, 0), utc(2026, 3, 1, 1, 0), false},
		{"VALUE=DATE", madrid, []string{"DTSTART;VALUE=DATE:20260305"}, utc(2026, 3, 4, 23, 0), utc(2026, 3, 5, 23, 0), true},
		{"bare 8 digits", tokyo, []string{"DTSTART:20260305"}, utc(2026, 3, 4, 15, 0), utc(2026, 3, 5, 15, 0), true},
		{"all-day with DTEND", madrid, []string{"DTSTART;VALUE=DATE:20260305", "DTEND;VALUE=DATE:20260308"}, utc(2026, 3, 4, 23, 0), utc(2026, 3, 7, 23, 0), true},
		{"DURATION P1W", madrid, []string{"DTSTART:20260301T100000Z", "DURATION:P1W"}, utc(2026, 3, 1, 10, 0), utc(2026, 3, 8, 10, 0), false},
		{"DURATION P1DT2H", madrid, []string{"DTSTART:20260301T100000Z", "DURATION:P1DT2H"}, utc(2026, 3, 1, 10, 0), utc(2026, 3, 2, 12, 0), false},
		{"DURATION PT45M", madrid, []string{"DTSTART:20260301T100000Z", "DURATION:PT45M"}, utc(2026, 3, 1, 10, 0), utc(2026, 3, 1, 10, 45), false},
		{"DTEND wins over DURATION", madrid, []string{"DTSTART:20260301T100000Z", "DURATION:PT45M", "DTEND:20260301T120000Z"}, utc(2026, 3, 1, 10, 0), utc(2026, 3, 1, 12, 0), false},
		{"all-day with DURATION", madrid, []string{"DTSTART;VALUE=DATE:20260305", "DURATION:P2D"}, utc(2026, 3, 4, 23, 0), utc(2026, 3, 6, 23, 0), true},
		{"end before start is the start", madrid, []string{"DTSTART:20260301T100000Z", "DTEND:20260301T090000Z"}, utc(2026, 3, 1, 10, 0), utc(2026, 3, 1, 10, 0), false},
		{"a day in a TZID keeps the local time across the clock change", madrid, []string{"DTSTART;TZID=Europe/Madrid:20260328T090000", "DURATION:P1D"}, utc(2026, 3, 28, 8, 0), utc(2026, 3, 29, 7, 0), false},
		{"bad DURATION falls back to the start", madrid, []string{"DTSTART:20260301T100000Z", "DURATION:nonsense"}, utc(2026, 3, 1, 10, 0), utc(2026, 3, 1, 10, 0), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			endings(t, wrap(vevent(append([]string{"SUMMARY:e"}, tt.props...)...)), func(t *testing.T, body []byte) {
				cal, err := Parse(body, Options{Zone: mustLoad(t, tt.zone)})
				if err != nil || len(cal.Events) != 1 {
					t.Fatalf("events = %+v, err = %v", cal.Events, err)
				}
				e := cal.Events[0]
				if !e.Start.Equal(tt.start) || !e.End.Equal(tt.end) || e.AllDay != tt.allDay {
					t.Errorf("start %v end %v allDay %v; want %v %v %v", e.Start.UTC(), e.End.UTC(), e.AllDay, tt.start, tt.end, tt.allDay)
				}
			})
		})
	}
}

func TestParseBadTimesAreSkipped(t *testing.T) {
	for _, v := range []string{
		"DTSTART:", "DTSTART:garbage", "DTSTART:20260230T100000Z", "DTSTART:20261301T100000Z",
		"DTSTART:20260301T250000Z", "DTSTART:20260301T106000Z", "DTSTART;VALUE=DATE:20260301T100000",
		"DTSTART;VALUE=DATE:2026030", "DTSTART:20260301T10000", "DTSTART:00000101T000000Z", "DTSTART:20260231",
		"DTSTART:2026-03-01T10:00:00Z",
	} {
		cal, err := Parse([]byte(wrap(vevent(v, "SUMMARY:x"))), Options{})
		if err != nil || len(cal.Events) != 0 {
			t.Errorf("%q: events %+v, err %v; want none", v, cal.Events, err)
		}
	}
}

func TestParseWindowAndFlags(t *testing.T) {
	from := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 7)
	ev := func(uid string, lines ...string) string {
		return "BEGIN:VEVENT\nUID:" + uid + "\nSUMMARY:" + uid + "\n" + strings.Join(lines, "\n") + "\nEND:VEVENT"
	}
	body := wrap(
		ev("past", "DTSTART:20260310T100000Z", "DTEND:20260310T110000Z"),
		ev("ends-now", "DTSTART:20260310T110000Z", "DTEND:20260310T120000Z"),
		ev("going-on", "DTSTART:20260310T110000Z", "DTEND:20260310T130000Z"),
		ev("point-now", "DTSTART:20260310T120000Z"),
		ev("point-before", "DTSTART:20260310T115900Z"),
		ev("inside", "DTSTART:20260315T100000Z"),
		ev("starts-at-to", "DTSTART:20260317T120000Z"),
		ev("after", "DTSTART:20260401T100000Z"),
		ev("repeating", "DTSTART:20260311T100000Z", "RRULE:FREQ=DAILY"),
		ev("cancelled", "DTSTART:20260312T100000Z", "STATUS:cancelled"),
	)
	endings(t, body, func(t *testing.T, b []byte) {
		cal, err := Parse(b, Options{From: from, To: to})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range cal.Events {
			s := e.Summary
			if e.Recurring {
				s += "+rrule"
			}
			if e.Cancelled {
				s += "+cancelled"
			}
			got = append(got, s)
		}
		// single events come in file order, then the instances of each series
		want := "going-on point-now inside cancelled+cancelled" + strings.Repeat(" repeating+rrule", 7)
		if strings.Join(got, " ") != want {
			t.Errorf("events = %q, want %q", strings.Join(got, " "), want)
		}
	})
}

func TestParseKeepsAtMostMaxInstances(t *testing.T) {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\n")
	for range MaxInstances + 50 {
		b.WriteString("BEGIN:VEVENT\nDTSTART:20260301T100000Z\nSUMMARY:e\nEND:VEVENT\n")
	}
	b.WriteString("END:VCALENDAR\n")
	cal, err := Parse([]byte(b.String()), Options{})
	if err != nil || len(cal.Events) != MaxInstances {
		t.Errorf("%d events, err %v; want %d", len(cal.Events), err, MaxInstances)
	}
}

func TestParseDuration(t *testing.T) {
	for _, s := range []string{"", "P", "PT", "1D", "P1", "P1H", "PT1D", "P1DT", "PTT1H", "P99999999999W", "P-1D", "P1.5D", "PW"} {
		if _, ok := parseDuration(s); ok {
			t.Errorf("parseDuration(%q) accepted", s)
		}
	}
	if d, ok := parseDuration("-P1DT30M"); !ok || !d.neg || d.days != 1 || d.exact != 30*time.Minute {
		t.Errorf("-P1DT30M = %+v, %v", d, ok)
	}
}

// hostile bodies must be read in bounded time, without panics or errors that
// are anything but ErrNotCalendar / ErrTooDeep.
func TestParseHostileInput(t *testing.T) {
	bodies := map[string]string{
		"nul bytes":             "BEGIN:VCALENDAR\n\x00\x00\x00\nEND:VCALENDAR",
		"no newline at all":     "BEGIN:VCALENDAR",
		"cr only ends":          "BEGIN:VCALENDAR\rBEGIN:VEVENT\rDTSTART:20260301T100000Z\rEND:VEVENT\rEND:VCALENDAR",
		"colon only":            "BEGIN:VCALENDAR\n:\n::\n;\n;;;:\nEND:VCALENDAR",
		"unbalanced quotes":     "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART;TZID=\"x:20260301T100000Z\nSUMMARY:\"\"\"\nEND:VEVENT\nEND:VCALENDAR",
		"lone backslash":        "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:20260301T100000Z\nSUMMARY:\\\nEND:VEVENT\nEND:VCALENDAR",
		"end without begin":     "BEGIN:VCALENDAR\nEND:VEVENT\nEND:VEVENT\nEND:VCALENDAR\nEND:VCALENDAR",
		"fold first line":       " BEGIN:VCALENDAR\nEND:VCALENDAR",
		"fold with nothing":     "BEGIN:VCALENDAR\n \n \n\t\nEND:VCALENDAR",
		"invalid UTF-8":         "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:20260301T100000Z\nSUMMARY:\xff\xfe\xc3\nEND:VEVENT\nEND:VCALENDAR",
		"event never closed":    "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:20260301T100000Z\nSUMMARY:x\n",
		"events nested in self": "BEGIN:VCALENDAR\nBEGIN:VEVENT\nBEGIN:VEVENT\nDTSTART:20260301T100000Z\nEND:VEVENT\nEND:VEVENT\nEND:VCALENDAR",
		"huge duration":         wrap(vevent("DTSTART:20260301T100000Z", "DURATION:P100000W")),
		"year 9999 and 0001":    wrap(vevent("DTSTART:99991231T235959Z", "DURATION:P100000W"), vevent("DTSTART:00010101T000000Z", "DURATION:-P100000W")),
		"many TZIDs":            wrap(manyZones()...),
		"many empty lines":      "BEGIN:VCALENDAR\n" + strings.Repeat("\n", 500000) + "END:VCALENDAR",
		"many folds":            "BEGIN:VCALENDAR\nX:a\n" + strings.Repeat(" b\n", 300000) + "END:VCALENDAR",
		"many long lines":       "BEGIN:VCALENDAR\n" + strings.Repeat("X:"+strings.Repeat("a", 8000)+"\n", 200) + "END:VCALENDAR",
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_, err := Parse([]byte(body), Options{Zone: time.UTC, From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)})
			if err != nil && !errors.Is(err, ErrNotCalendar) && !errors.Is(err, ErrTooDeep) {
				t.Errorf("unexpected error %v", err)
			}
			if d := time.Since(start); d > 2*time.Second {
				t.Errorf("took %v", d)
			}
		})
	}
}

func manyZones() []string {
	var evs []string
	for i := range 3000 {
		evs = append(evs, vevent("DTSTART;TZID=Fake/Zone"+strings.Repeat("a", i%20)+string(rune('A'+i%26))+":20260301T100000", "SUMMARY:z"))
	}
	return evs
}

// FuzzParse runs its seeds with `go test`: the fixtures and the hostile
// shapes above. `go test -fuzz=FuzzParse` explores further.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		wrap(vevent("DTSTART:20260301T100000Z", "SUMMARY:a")),
		"BEGIN:VCALENDAR\n\x00\n END:VCALENDAR",
		wrap(vevent("DTSTART;TZID=\"a:b\":20260301T100000", "DURATION:P1DT2H")),
		"\xef\xbb\xbfBEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nDTSTART;VALUE=DATE:20260301\r\n\r\n",
	} {
		f.Add([]byte(s))
	}
	if b, err := os.ReadFile("testdata/mixed.ics"); err == nil {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		cal, err := Parse(body, Options{Zone: time.UTC})
		if err == nil && len(cal.Events) > MaxInstances {
			t.Fatal("too many events")
		}
	})
}

func TestParseAllDayWithEqualEndKeepsTheDay(t *testing.T) {
	zone := mustLoad(t, "Europe/Madrid")
	body := wrap(vevent("DTSTART;VALUE=DATE:20260301", "DTEND;VALUE=DATE:20260301", "SUMMARY:x"))
	from := time.Date(2026, 3, 1, 12, 0, 0, 0, zone)
	cal, err := Parse([]byte(body), Options{Zone: zone, From: from})
	if err != nil || len(cal.Events) != 1 {
		t.Fatalf("events %+v, err %v; want the day kept", cal.Events, err)
	}
	if e := cal.Events[0]; !e.End.Equal(e.Start.AddDate(0, 0, 1)) {
		t.Errorf("end = %v, want a day after %v", e.End, e.Start)
	}
}

func TestCleanTextDropsFormatCharacters(t *testing.T) {
	in := "a" + string([]rune{0x202e}) + "b" + string([]rune{0x200b}) + "c" + string([]rune{0x2066}) + "d" + string([]rune{0x2069}) + "e" + string([]rune{0x200f}) + "f" + string([]rune{0x202a}) + "g"
	if got := cleanText(in, 50); got != "abcdefg" {
		t.Errorf("cleanText = %q, want abcdefg", got)
	}
}

func TestParseCancelledDoNotUseTheCap(t *testing.T) {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\n")
	for range MaxInstances {
		b.WriteString("BEGIN:VEVENT\nDTSTART:20260301T100000Z\nSTATUS:CANCELLED\nSUMMARY:c\nEND:VEVENT\n")
	}
	b.WriteString("BEGIN:VEVENT\nDTSTART:20260301T100000Z\nSUMMARY:live\nEND:VEVENT\nEND:VCALENDAR\n")
	cal, err := Parse([]byte(b.String()), Options{})
	if err != nil {
		t.Fatal(err)
	}
	live := 0
	for _, e := range cal.Events {
		if !e.Cancelled {
			live++
		}
	}
	if live != 1 {
		t.Errorf("%d live events, want 1", live)
	}
}

func TestParseUnknownZonesDoNotUseValidSlots(t *testing.T) {
	var events []string
	for i := range maxZones + 5 {
		events = append(events, vevent("DTSTART;TZID=Nowhere/Z"+strings.Repeat("x", i+1)+":20260301T100000", "SUMMARY:u"))
	}
	events = append(events, vevent("DTSTART;TZID=Asia/Tokyo:20260301T090000", "SUMMARY:tokyo"))
	cal, err := Parse([]byte(wrap(events...)), Options{Zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	last := cal.Events[len(cal.Events)-1]
	if want := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC); !last.Start.Equal(want) {
		t.Errorf("tokyo start = %v, want %v", last.Start, want)
	}
}
