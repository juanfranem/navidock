package ical

import (
	"slices"
	"strings"
	"time"
)

// Recurrence (RFC 5545 §3.3.10) for the subset the calendar card supports:
// FREQ DAILY, WEEKLY, MONTHLY and YEARLY with INTERVAL, COUNT, UNTIL, WKST,
// BYDAY, BYMONTHDAY and BYMONTH in the combinations of parseRule. Anything else
// is "unsupported" and the event shows its first occurrence only.
//
// Instances are worked out as calendar dates and a wall-clock time in the
// event's own zone, then turned into instants, so a 09:00 event stays at 09:00
// across a clock change. Work is bounded by maxEventSteps and maxFetchSteps.

const (
	freqDaily = iota + 1
	freqWeekly
	freqMonthly
	freqYearly
)

// A list longer than the distinct values it can hold (7 weekdays and 70
// positioned ones, 62 month days counting negatives, 12 months) is not a real
// schedule: the rule is unsupported. Repeats inside the limit are dropped.
const (
	maxByDay      = 77
	maxByMonthDay = 62
	maxByMonth    = 12
)

type byDay struct {
	pos int // 0 for every such weekday, else 1..5 or -1..-5
	wd  time.Weekday
}

type rrule struct {
	freq       int
	interval   int
	count      int // 0 = no COUNT
	until      time.Time
	hasUntil   bool
	untilExcl  bool // UNTIL was a date: the instance must start before this midnight
	byDay      []byDay
	byMonthDay []int
	byMonth    []time.Month
	wkst       time.Weekday
	months     []time.Month // byMonth, ascending, set by parseRule
	wdOffsets  []int        // BYDAY weekdays as days after WKST, ascending, distinct
}

var weekdays = map[string]time.Weekday{
	"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday,
	"TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday,
}

// parseRule reads the value of an RRULE; ok is false for any rule outside the
// supported subset.
func parseRule(s string, loc *time.Location) (r rrule, ok bool) {
	r.interval = 1
	r.wkst = time.Monday
	seen := map[string]bool{}
	for part := range strings.SplitSeq(strings.TrimSpace(s), ";") {
		k, v, found := strings.Cut(part, "=")
		k = strings.ToUpper(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if !found || v == "" || seen[k] {
			return r, false
		}
		seen[k] = true
		switch k {
		case "FREQ":
			switch strings.ToUpper(v) {
			case "DAILY":
				r.freq = freqDaily
			case "WEEKLY":
				r.freq = freqWeekly
			case "MONTHLY":
				r.freq = freqMonthly
			case "YEARLY":
				r.freq = freqYearly
			default:
				return r, false
			}
		case "INTERVAL":
			if r.interval = atoi(v, 1, 1000); r.interval == 0 {
				return r, false
			}
		case "COUNT":
			if r.count = atoi(v, 1, 1<<30); r.count == 0 {
				return r, false
			}
		case "UNTIL":
			var okU bool
			if r.until, r.untilExcl, okU = parseUntil(v, loc); !okU {
				return r, false
			}
			r.hasUntil = true
		case "WKST":
			wd, found := weekdays[strings.ToUpper(v)]
			if !found {
				return r, false
			}
			r.wkst = wd
		case "BYDAY":
			for i, tok := range slices.Collect(strings.SplitSeq(v, ",")) {
				bd, okD := parseByDay(strings.ToUpper(strings.TrimSpace(tok)))
				if !okD || i >= maxByDay {
					return r, false
				}
				if !slices.Contains(r.byDay, bd) {
					r.byDay = append(r.byDay, bd)
				}
			}
		case "BYMONTHDAY":
			for i, tok := range slices.Collect(strings.SplitSeq(v, ",")) {
				n, okN := atosigned(strings.TrimSpace(tok), 31)
				if !okN || i >= maxByMonthDay {
					return r, false
				}
				if !slices.Contains(r.byMonthDay, n) {
					r.byMonthDay = append(r.byMonthDay, n)
				}
			}
		case "BYMONTH":
			for i, tok := range slices.Collect(strings.SplitSeq(v, ",")) {
				n := atoi(strings.TrimSpace(tok), 1, 12)
				if n == 0 || i >= maxByMonth {
					return r, false
				}
				if !slices.Contains(r.byMonth, time.Month(n)) {
					r.byMonth = append(r.byMonth, time.Month(n))
				}
			}
		default: // BYSETPOS, BYWEEKNO, BYYEARDAY, BYHOUR, BYMINUTE, BYSECOND, unknown parts
			return r, false
		}
	}
	if r.freq == 0 {
		return r, false
	}
	hasPos := false
	for _, b := range r.byDay {
		hasPos = hasPos || b.pos != 0
	}
	allPos := len(r.byDay) > 0
	for _, b := range r.byDay {
		allPos = allPos && b.pos != 0
	}
	switch r.freq {
	case freqDaily, freqWeekly:
		ok = !hasPos && len(r.byMonthDay) == 0 && len(r.byMonth) == 0
	case freqMonthly:
		ok = len(r.byMonth) == 0 && (len(r.byDay) == 0 || allPos && len(r.byMonthDay) == 0)
	case freqYearly:
		if len(r.byDay) > 0 {
			ok = len(r.byDay) == 1 && allPos && len(r.byMonth) > 0 && len(r.byMonthDay) == 0
		} else {
			ok = len(r.byMonthDay) <= 1 && (len(r.byMonthDay) == 0 || len(r.byMonth) > 0)
		}
	}
	if ok {
		r.months = slices.Clone(r.byMonth)
		slices.Sort(r.months)
		for _, b := range r.byDay {
			r.wdOffsets = append(r.wdOffsets, (int(b.wd)-int(r.wkst)+7)%7)
		}
		slices.Sort(r.wdOffsets)
		r.wdOffsets = slices.Compact(r.wdOffsets)
	}
	return r, ok
}

// atoi reads a decimal number in lo..hi, or 0.
func atoi(s string, lo, hi int) int {
	if s == "" || len(s) > 9 || !allDigits(s) {
		return 0
	}
	if n := num(s); n >= lo && n <= hi {
		return n
	}
	return 0
}

// atosigned reads a non-zero number with an optional sign, up to limit in size.
func atosigned(s string, limit int) (int, bool) {
	neg := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		neg, s = s[0] == '-', s[1:]
	}
	n := atoi(s, 1, limit)
	if n == 0 {
		return 0, false
	}
	if neg {
		n = -n
	}
	return n, true
}

func parseByDay(tok string) (byDay, bool) {
	if len(tok) < 2 {
		return byDay{}, false
	}
	wd, ok := weekdays[tok[len(tok)-2:]]
	if !ok {
		return byDay{}, false
	}
	pre := tok[:len(tok)-2]
	if pre == "" {
		return byDay{wd: wd}, true
	}
	n, ok := atosigned(pre, 5)
	return byDay{pos: n, wd: wd}, ok
}

// parseUntil reads a date (inclusive: the instant is the next midnight and
// excl is set) or a date-time, UTC with Z or otherwise in loc.
func parseUntil(v string, loc *time.Location) (t time.Time, excl, ok bool) {
	if len(v) == 8 && allDigits(v) {
		y, m, d, ok := splitDate(v)
		if !ok {
			return time.Time{}, false, false
		}
		return time.Date(y, time.Month(m), d+1, 0, 0, 0, 0, loc), true, true
	}
	if n := len(v); n > 0 && (v[n-1] == 'Z' || v[n-1] == 'z') {
		loc, v = time.UTC, v[:n-1]
	}
	if len(v) != 15 || v[8] != 'T' && v[8] != 't' || !allDigits(v[:8]) || !allDigits(v[9:]) {
		return time.Time{}, false, false
	}
	y, m, d, ok := splitDate(v[:8])
	h, mi, s := num(v[9:11]), num(v[11:13]), num(v[13:15])
	if !ok || h > 23 || mi > 59 || s > 60 {
		return time.Time{}, false, false
	}
	return time.Date(y, time.Month(m), d, h, mi, min(s, 59), 0, loc), false, true
}

// series is a recurring event ready to expand.
type series struct {
	raw     rawEvent
	r       rrule
	start   time.Time
	dur     time.Duration // timed events
	daySpan int           // all-day events: days covered
	allDay  bool
	loc     *time.Location // where the wall-clock times are worked out
}

func utcDate(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func weekStart(t time.Time, wkst time.Weekday) time.Time {
	return t.AddDate(0, 0, -((int(t.Weekday()) - int(wkst) + 7) % 7))
}

func daysIn(y int, m time.Month) int { return utcDate(y, m+1, 0).Day() }

// monthDays lists the dates of a month the rule selects, ascending; def is the
// day to use when the rule names none.
func (r *rrule) monthDays(y int, m time.Month, def int) []time.Time {
	dim := daysIn(y, m)
	var days []int
	switch {
	case len(r.byDay) > 0:
		first := int(utcDate(y, m, 1).Weekday())
		last := int(utcDate(y, m, dim).Weekday())
		for _, b := range r.byDay {
			d := 0
			if b.pos > 0 {
				d = 1 + (int(b.wd)-first+7)%7 + 7*(b.pos-1)
			} else {
				d = dim - (last-int(b.wd)+7)%7 - 7*(-b.pos-1)
			}
			days = append(days, d)
		}
	case len(r.byMonthDay) > 0:
		for _, v := range r.byMonthDay {
			if v < 0 {
				v = dim + v + 1
			}
			days = append(days, v)
		}
	default:
		days = []int{def}
	}
	slices.Sort(days)
	var out []time.Time
	for i, d := range days {
		if d >= 1 && d <= dim && (i == 0 || d != days[i-1]) {
			out = append(out, utcDate(y, m, d))
		}
	}
	return out
}

// period gives the first day of period k (counted from DTSTART's) and the
// dates it selects.
func (r *rrule) period(d0 time.Time, k int) (first time.Time, dates []time.Time) {
	n := k * r.interval
	switch r.freq {
	case freqDaily:
		day := d0.AddDate(0, 0, n)
		if len(r.byDay) == 0 || slices.ContainsFunc(r.byDay, func(b byDay) bool { return b.wd == day.Weekday() }) {
			dates = []time.Time{day}
		}
		return day, dates
	case freqWeekly:
		ws := weekStart(d0, r.wkst).AddDate(0, 0, 7*n)
		offs := r.wdOffsets
		if len(offs) == 0 {
			offs = []int{(int(d0.Weekday()) - int(r.wkst) + 7) % 7}
		}
		for _, o := range offs {
			dates = append(dates, ws.AddDate(0, 0, o))
		}
		return ws, dates
	case freqMonthly:
		first = utcDate(d0.Year(), d0.Month()+time.Month(n), 1)
		return first, r.monthDays(first.Year(), first.Month(), d0.Day())
	default: // yearly
		y := d0.Year() + n
		months := r.months
		if len(months) == 0 {
			months = []time.Month{d0.Month()}
		}
		for _, m := range months {
			dates = append(dates, r.monthDays(y, m, d0.Day())...)
		}
		return utcDate(y, 1, 1), dates
	}
}

// skipTo is the number of whole periods that can be jumped over so the next
// one still reaches lb; a margin of one period is kept.
func (r *rrule) skipTo(d0, lb time.Time) int {
	if !lb.After(d0) {
		return 0
	}
	var diff int
	switch r.freq {
	case freqDaily:
		diff = int(lb.Sub(d0).Hours() / 24)
	case freqWeekly:
		diff = int(weekStart(lb, r.wkst).Sub(weekStart(d0, r.wkst)).Hours() / (24 * 7))
	case freqMonthly:
		diff = (lb.Year()-d0.Year())*12 + int(lb.Month()-d0.Month())
	default:
		diff = lb.Year() - d0.Year()
	}
	return max(diff/r.interval-1, 0)
}

// datesPerPeriod is how many dates every period gives (the first may give
// fewer), or 0 when it varies.
func (r *rrule) datesPerPeriod() int {
	switch {
	case r.freq == freqDaily && len(r.byDay) == 0:
		return 1
	case r.freq == freqWeekly:
		return max(len(r.wdOffsets), 1)
	}
	return 0
}

// step counts one unit of work against the event's and the file's budgets.
func (p *parser) step(n *int) bool {
	*n++
	p.steps++
	return *n <= maxEventSteps && p.steps <= maxFetchSteps
}

// expand walks the instances of a series in order and hands each one that is
// inside the window and not removed by an EXDATE or an override to emit.
func (p *parser) expand(s *series, emit func(start, end time.Time)) {
	r := &s.r
	ws := s.start.In(s.loc)
	h, mi, sec := ws.Clock()
	d0 := utcDate(ws.Year(), ws.Month(), ws.Day())
	k, skip := 0, 0
	if !p.o.From.IsZero() {
		lb := p.o.From.Add(-s.dur - 48*time.Hour - time.Duration(s.daySpan)*24*time.Hour).In(s.loc)
		skip = r.skipTo(d0, utcDate(lb.Year(), lb.Month(), lb.Day()))
	}
	if r.count == 0 {
		k = skip
	}
	per := r.datesPerPeriod()
	var last time.Time // first day too late to matter
	if !p.o.To.IsZero() {
		y, m, d := p.o.To.In(s.loc).Date()
		last = utcDate(y, m, d+2)
	}
	overridden := p.overrides[s.raw.uid]
	steps, n := 0, 0
	for ; ; k++ {
		if k == 1 && skip > 1 && per > 0 && r.count > 0 {
			// every period gives per dates, so whole periods before the window
			// are counted off without walking them
			j := min(skip-1, (r.count-n)/per)
			n += j * per
			k += j
		}
		if !p.step(&steps) {
			return
		}
		first, dates := r.period(d0, k)
		if first.Year() > 9999 || !last.IsZero() && first.After(last) {
			return
		}
		if k == 0 {
			i := 0
			for i < len(dates) && dates[i].Before(d0) {
				i++
			}
			dates = dates[i:]
			if len(dates) == 0 || !dates[0].Equal(d0) {
				dates = append([]time.Time{d0}, dates...) // DTSTART is always the first instance
			}
		}
		for _, c := range dates {
			if !p.step(&steps) {
				return
			}
			if n++; r.count > 0 && n > r.count {
				return
			}
			start := wallTime(c.Year(), c.Month(), c.Day(), h, mi, sec, s.loc)
			if r.hasUntil && (r.untilExcl && !start.Before(r.until) || !r.untilExcl && start.After(r.until)) {
				return
			}
			if !p.o.To.IsZero() && !start.Before(p.o.To) {
				return
			}
			if _, gone := s.raw.exTimes[start.Unix()]; gone {
				continue
			}
			if _, gone := s.raw.exDays[(c.Year()*100+int(c.Month()))*100+c.Day()]; gone {
				continue
			}
			if _, gone := overridden[start.Unix()]; gone {
				continue
			}
			end := start.Add(s.dur)
			if s.allDay {
				end = time.Date(c.Year(), c.Month(), c.Day()+s.daySpan, 0, 0, 0, 0, s.loc)
			}
			if !p.inWindow(start, end) {
				continue
			}
			emit(start, end)
		}
	}
}
