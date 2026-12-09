package ical

import "time"

// instant reads a DTSTART or DTEND: a UTC time ("…Z"), a local time with a
// TZID, a floating time or a date. Floating times and unknown zones are read
// in the options' zone, which is also where an all-day event starts. ok is
// false for anything that is not a well-formed date or date-time.
func (p *parser) instant(tp timeProp) (t time.Time, allDay, ok bool) {
	v := tp.value
	switch {
	case len(v) == 8 && allDigits(v):
		y, mo, d, ok := splitDate(v)
		if !ok {
			return time.Time{}, false, false
		}
		return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, p.o.Zone), true, true
	case tp.dateOnly:
		return time.Time{}, false, false
	}
	utc := false
	if n := len(v); n > 0 && (v[n-1] == 'Z' || v[n-1] == 'z') {
		utc, v = true, v[:n-1]
	}
	if len(v) != 15 || v[8] != 'T' && v[8] != 't' || !allDigits(v[:8]) || !allDigits(v[9:]) {
		return time.Time{}, false, false
	}
	y, mo, d, ok := splitDate(v[:8])
	if !ok {
		return time.Time{}, false, false
	}
	h, mi, s := num(v[9:11]), num(v[11:13]), num(v[13:15])
	if h > 23 || mi > 59 || s > 60 {
		return time.Time{}, false, false
	}
	s = min(s, 59) // a leap second is read as the second before
	loc := p.o.Zone
	if utc {
		loc = time.UTC
	} else if tp.tzid != "" {
		loc = p.zone(tp.tzid)
	}
	t = wallTime(y, time.Month(mo), d, h, mi, s, loc)
	if utc {
		t = t.In(p.o.Zone)
	}
	return t, false, true
}

// locOf is the zone a DTSTART is written in: UTC for a "…Z" time, its TZID
// when it has one, else the options' zone (also for dates).
func (p *parser) locOf(tp timeProp) *time.Location {
	v := tp.value
	if n := len(v); n > 0 && len(v) != 8 && (v[n-1] == 'Z' || v[n-1] == 'z') {
		return time.UTC
	}
	if tp.tzid != "" && len(v) != 8 && !tp.dateOnly {
		return p.zone(tp.tzid)
	}
	return p.o.Zone
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func num(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}

// splitDate reads YYYYMMDD and refuses a day that does not exist.
func splitDate(s string) (y, m, d int, ok bool) {
	y, m, d = num(s[:4]), num(s[4:6]), num(s[6:8])
	if y < 1 || m < 1 || m > 12 || d < 1 || d > 31 {
		return 0, 0, 0, false
	}
	if t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC); t.Day() != d {
		return 0, 0, 0, false
	}
	return y, m, d, true
}

// duration is an RFC 5545 DURATION: whole days (weeks count as 7) are added as
// calendar days, so "P1D" across a clock change keeps the local time; the rest
// is exact time.
type duration struct {
	neg   bool
	days  int
	exact time.Duration
}

func (d duration) addTo(t time.Time) time.Time {
	if d.neg {
		return t.AddDate(0, 0, -d.days).Add(-d.exact)
	}
	return t.AddDate(0, 0, d.days).Add(d.exact)
}

// maxDurationUnits keeps a hostile "P99999999999W" from overflowing.
const maxDurationUnits = 100_000

// parseDuration reads [+-]P[nW][nD][T[nH][nM][nS]].
func parseDuration(s string) (duration, bool) {
	var d duration
	if s != "" && (s[0] == '+' || s[0] == '-') {
		d.neg = s[0] == '-'
		s = s[1:]
	}
	if s == "" || s[0] != 'P' && s[0] != 'p' {
		return d, false
	}
	s = s[1:]
	inTime, seen := false, false
	for s != "" {
		if s[0] == 'T' || s[0] == 't' {
			if inTime || len(s) == 1 { // a second T, or a T with nothing after it
				return d, false
			}
			inTime, s = true, s[1:]
			continue
		}
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == 0 || i > 6 || i == len(s) {
			return d, false
		}
		n := num(s[:i])
		if n > maxDurationUnits {
			return d, false
		}
		unit := s[i]
		s = s[i+1:]
		seen = true
		switch {
		case !inTime && (unit == 'W' || unit == 'w'):
			d.days += 7 * n
		case !inTime && (unit == 'D' || unit == 'd'):
			d.days += n
		case inTime && (unit == 'H' || unit == 'h'):
			d.exact += time.Duration(n) * time.Hour
		case inTime && (unit == 'M' || unit == 'm'):
			d.exact += time.Duration(n) * time.Minute
		case inTime && (unit == 'S' || unit == 's'):
			d.exact += time.Duration(n) * time.Second
		default:
			return d, false
		}
	}
	return d, seen
}

// wallTime is the instant of a wall-clock time in loc. When the clock shows it
// twice (the hour that goes back in autumn) it is the first time, as RFC 5545
// §3.3.5 says.
func wallTime(y int, mo time.Month, d, h, mi, s int, loc *time.Location) time.Time {
	t := time.Date(y, mo, d, h, mi, s, 0, loc)
	e := t.Add(-time.Hour)
	if ey, em, ed := e.Date(); ey == y && em == mo && ed == d {
		if eh, emi, es := e.Clock(); eh == h && emi == mi && es == s {
			return e
		}
	}
	return t
}
