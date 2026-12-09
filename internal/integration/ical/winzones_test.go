package ical

import (
	"testing"
	"time"
)

// TestWindowsZoneNames covers AC18: a TZID that is a Windows zone name is read
// as its IANA zone; a name in neither list falls back to the card's zone.
func TestWindowsZoneNames(t *testing.T) {
	card := mustLoad(t, "Asia/Tokyo")
	tests := []struct {
		name string
		tzid string
		time string // local DTSTART
		want string // UTC instant
	}{
		{"Romance", "Romance Standard Time", "20260115T090000", "2026-01-15T08:00Z"},
		{"Pacific, daylight time", "Pacific Standard Time", "20260310T090000", "2026-03-10T16:00Z"},
		{"Pacific, winter", "Pacific Standard Time", "20260115T090000", "2026-01-15T17:00Z"},
		{"W. Europe, summer", "W. Europe Standard Time", "20260715T090000", "2026-07-15T07:00Z"},
		{"quoted with a dot and spaces", "\"E. South America Standard Time\"", "20260115T090000", "2026-01-15T12:00Z"},
		{"IANA still works", "Europe/Madrid", "20260115T090000", "2026-01-15T08:00Z"},
		{"unknown name uses the card's zone", "Mars Standard Time", "20260115T090000", "2026-01-15T00:00Z"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := wrap(vevent("DTSTART;TZID=" + tc.tzid + ":" + tc.time))
			cal, err := Parse([]byte(body), Options{Zone: card})
			if err != nil || len(cal.Events) != 1 {
				t.Fatalf("events %d, err %v", len(cal.Events), err)
			}
			if got := cal.Events[0].Start.UTC().Format("2006-01-02T15:04Z"); got != tc.want {
				t.Errorf("start = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestWindowsZonesAreIANA checks the whole table against the zone database.
func TestWindowsZonesAreIANA(t *testing.T) {
	if len(windowsZones) < 100 {
		t.Fatalf("table has %d names", len(windowsZones))
	}
	for name, iana := range windowsZones {
		if _, err := time.LoadLocation(iana); err != nil {
			t.Errorf("%q -> %q: %v", name, iana, err)
		}
	}
}
