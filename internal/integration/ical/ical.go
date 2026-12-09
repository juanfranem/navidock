// Package ical reads the single events of an iCalendar file (RFC 5545) for the
// calendar integration (M11e2). It is a small, bounded parser for what a card
// that lists upcoming events needs, written with the standard library only. It
// does no I/O: nothing in the file (URLs, attachments, alarms) is ever
// fetched, and only a few properties of a VEVENT are read; everything else is
// skipped unread. Text comes out cleaned and cut.
//
// Recurring events are expanded inside the window for a subset of RRULE (see
// recur.go); EXDATE and RECURRENCE-ID overrides apply. Not read: VTIMEZONE
// blocks (a TZID is an IANA name, a Windows name or the card's zone) and
// anything that is not a VEVENT directly inside the VCALENDAR.
package ical

import (
	"bytes"
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits that keep hostile files cheap to read.
const (
	// MaxLine is the longest unfolded line read; longer ones are skipped.
	MaxLine = 8 << 10
	// MaxDepth is the deepest nesting of BEGIN/END blocks accepted.
	MaxDepth = 4
	// MaxInstances is how many events one calendar keeps, counting the
	// instances of recurring ones; cancelled events have a cap of their own.
	MaxInstances = 500
	// maxEventSteps and maxFetchSteps bound the work of expanding recurrence,
	// per event and per file.
	maxEventSteps = 20_000
	maxFetchSteps = 100_000
	// MaxExdates is how many EXDATE values of one event are read.
	MaxExdates = 1000
	// maxMasters and maxOverrides bound what is kept until the end of the file.
	maxMasters   = 5000
	maxOverrides = 5000
	// maxZones is how many distinct TZID names are looked up in one file.
	maxZones = 16
	// maxLookups is how many names are tried, found or not.
	maxLookups = 64
	// MaxSummary and MaxLocation cut the text of an event, in characters.
	MaxSummary  = 300
	MaxLocation = 100
)

// Errors of Parse.
var (
	// ErrNotCalendar is a body that does not start with BEGIN:VCALENDAR.
	ErrNotCalendar = errors.New("ical: not a calendar")
	// ErrTooDeep is a file with more than MaxDepth levels of BEGIN.
	ErrTooDeep = errors.New("ical: nested too deep")
)

// Options say how to read a file.
type Options struct {
	// Zone is where floating times, unknown TZIDs and all-day events are read;
	// nil means UTC.
	Zone *time.Location
	// From and To bound the events kept: those that have not ended by From
	// and start before To. A zero value leaves that side open.
	From, To time.Time
}

// Event is one VEVENT.
type Event struct {
	UID      string
	Summary  string
	Location string
	// Start and End are instants in the zone of the options; for an all-day
	// event they are midnights there and End is exclusive.
	Start, End time.Time
	AllDay     bool
	Cancelled  bool
	// Recurring is set for an instance of a repeating event. For a rule that is
	// not supported only the first occurrence is given, also flagged.
	Recurring bool
}

// Calendar is what Parse read: the events inside the window, single ones in
// file order, then the instances of each recurring one.
type Calendar struct {
	Events []Event
}

// Parse reads the events of an iCalendar body. It never panics and its work
// is linear in len(body).
func Parse(body []byte, o Options) (Calendar, error) {
	if o.Zone == nil {
		o.Zone = time.UTC
	}
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	p := &parser{o: o, zones: map[string]*time.Location{}, overrides: map[string]map[int64]struct{}{}}
	var line []byte
	var skipping, have bool
	for len(body) > 0 {
		var raw []byte
		if i := bytes.IndexByte(body, '\n'); i >= 0 {
			raw, body = body[:i], body[i+1:]
		} else {
			raw, body = body, nil
		}
		raw = bytes.TrimSuffix(raw, []byte("\r"))
		if len(raw) > 0 && (raw[0] == ' ' || raw[0] == '\t') {
			if !have || skipping {
				continue
			}
			line = append(line, raw[1:]...)
			if len(line) > MaxLine {
				skipping, line = true, line[:0]
			}
			continue
		}
		if have && !skipping {
			if err := p.line(line); err != nil {
				return Calendar{}, err
			}
		}
		have, skipping = true, false
		if len(raw) > MaxLine {
			skipping, line = true, line[:0]
			continue
		}
		line = append(line[:0], raw...)
	}
	if have && !skipping {
		if err := p.line(line); err != nil {
			return Calendar{}, err
		}
	}
	if !p.started {
		return Calendar{}, ErrNotCalendar
	}
	p.expandAll()
	return Calendar{Events: p.events}, nil
}

type parser struct {
	o       Options
	started bool
	stack   []string
	events  []Event
	ev      rawEvent
	zones   map[string]*time.Location
	// live and cancelled count the events kept; loaded and lookups the zones.
	live, cancelled, loaded, lookups int
	// masters wait for the end of the file, when every override is known;
	// overrides maps a UID to the instants (Unix seconds) its RECURRENCE-IDs
	// name; steps is the recurrence work done so far.
	masters   []*series
	overrides map[string]map[int64]struct{}
	overrideN int
	steps     int
}

// rawEvent holds the properties of the VEVENT being read, still as text.
type rawEvent struct {
	uid, summary, location, status string
	start, end, recurID            timeProp
	duration                       string
	// rrules counts RRULE lines (rule is the first), rdate is set by any RDATE.
	rrules int
	rule   string
	rdate  bool
	// EXDATE: instants (Unix seconds) and dates (yyyymmdd) left out.
	exTimes map[int64]struct{}
	exDays  map[int]struct{}
	exCount int
}

// timeProp is a DTSTART or DTEND: the value and the parameters that matter.
type timeProp struct {
	set      bool
	value    string
	tzid     string
	dateOnly bool
}

func (p *parser) line(line []byte) error {
	if len(line) == 0 {
		return nil
	}
	if !p.started {
		name, _, value := splitLine(line)
		if !strings.EqualFold(name, "BEGIN") || !strings.EqualFold(strings.TrimSpace(string(value)), "VCALENDAR") {
			return ErrNotCalendar
		}
		p.started = true
		p.stack = append(p.stack, "VCALENDAR")
		return nil
	}
	name, params, value := splitLine(line)
	switch {
	case strings.EqualFold(name, "BEGIN"):
		if len(p.stack) >= MaxDepth {
			return ErrTooDeep
		}
		block := strings.ToUpper(strings.TrimSpace(string(value)))
		p.stack = append(p.stack, block)
		if len(p.stack) == 2 && block == "VEVENT" {
			p.ev = rawEvent{}
		}
		return nil
	case strings.EqualFold(name, "END"):
		block := strings.ToUpper(strings.TrimSpace(string(value)))
		i := slices.Index(p.stack, block)
		if i <= 0 { // unknown, or the VCALENDAR itself closing early: keep it open
			return nil
		}
		wasEvent := len(p.stack) == 2 && p.stack[1] == "VEVENT" && i == 1
		p.stack = p.stack[:i]
		if wasEvent {
			p.finish()
		}
		return nil
	}
	if len(p.stack) != 2 || p.stack[1] != "VEVENT" {
		return nil
	}
	e := &p.ev
	switch strings.ToUpper(name) {
	case "UID":
		if e.uid == "" {
			e.uid = cleanText(unescape(value), 200)
		}
	case "SUMMARY":
		if e.summary == "" {
			e.summary = cleanText(unescape(value), MaxSummary)
		}
	case "LOCATION":
		if e.location == "" {
			e.location = cleanText(unescape(value), MaxLocation)
		}
	case "STATUS":
		e.status = strings.ToUpper(strings.TrimSpace(string(value)))
	case "DTSTART":
		if !e.start.set {
			e.start = readTimeProp(params, value)
		}
	case "DTEND":
		if !e.end.set {
			e.end = readTimeProp(params, value)
		}
	case "DURATION":
		if e.duration == "" {
			e.duration = strings.TrimSpace(string(value))
		}
	case "RRULE":
		if e.rrules++; e.rrules == 1 {
			e.rule = string(value)
		}
	case "RDATE":
		e.rdate = true
	case "RECURRENCE-ID":
		if !e.recurID.set {
			e.recurID = readTimeProp(params, value)
		}
	case "EXDATE":
		p.addExdates(params, value)
	}
	return nil
}

// finish turns the event just read into an Event, if it has a readable start
// and can fall inside the window.
func (p *parser) finish() {
	e := p.ev
	if e.recurID.set && e.uid != "" && p.overrideN < maxOverrides {
		if id, _, ok := p.instant(e.recurID); ok {
			p.overrideN++
			if p.overrides[e.uid] == nil {
				p.overrides[e.uid] = map[int64]struct{}{}
			}
			p.overrides[e.uid][id.Unix()] = struct{}{}
		}
	}
	start, allDay, ok := p.instant(e.start)
	if !ok {
		return
	}
	var end time.Time
	switch {
	case e.end.set:
		if t, _, ok := p.instant(e.end); ok {
			end = t
		}
	case e.duration != "":
		if d, ok := parseDuration(e.duration); ok {
			end = d.addTo(start)
		}
	}
	if end.IsZero() {
		end = start
		if allDay {
			end = start.AddDate(0, 0, 1)
		}
	}
	if end.Before(start) {
		end = start
	}
	if allDay && !end.After(start) { // DTEND equal to DTSTART: still the whole day
		end = start.AddDate(0, 0, 1)
	}
	cancelled := e.status == "CANCELLED"
	overrideOf := e.recurID.set && e.uid != ""
	// A series (not cancelled, one supported rule, no RDATE) waits for the end
	// of the file, when every override is known. An override never repeats.
	repeats := !overrideOf && (e.rrules > 0 || e.rdate)
	if repeats && !cancelled && e.rrules == 1 && !e.rdate && len(p.masters) < maxMasters {
		loc := p.locOf(e.start)
		if r, ok := parseRule(e.rule, loc); ok {
			s := &series{raw: e, r: r, start: start, allDay: allDay, loc: loc}
			if allDay {
				s.daySpan = max(int((end.Sub(start)+12*time.Hour)/(24*time.Hour)), 1)
			} else {
				s.dur = end.Sub(start)
			}
			p.masters = append(p.masters, s)
			return
		}
	}
	if !p.inWindow(start, end) {
		return
	}
	p.add(Event{
		UID: e.uid, Summary: e.summary, Location: e.location,
		Start: start, End: end, AllDay: allDay,
		Cancelled: cancelled, Recurring: repeats,
	})
}

// inWindow tells whether an event can be listed: it starts before To and has
// not ended by From (an event ending at From is over, unless it is a point in
// time).
func (p *parser) inWindow(start, end time.Time) bool {
	if !p.o.To.IsZero() && !start.Before(p.o.To) {
		return false
	}
	if f := p.o.From; !f.IsZero() && (end.Before(f) || end.Equal(f) && !end.Equal(start)) {
		return false
	}
	return true
}

// add keeps an event. Cancelled events are kept for the caller but have a cap
// of their own, so a flood of them cannot push live ones out. Live events are
// all kept until the end of the file, when trim picks the earliest
// MaxInstances; they are bounded by the file size and the step budget.
func (p *parser) add(ev Event) {
	if ev.Cancelled {
		if p.cancelled < MaxInstances {
			p.cancelled++
			p.events = append(p.events, ev)
		}
		return
	}
	p.live++
	p.events = append(p.events, ev)
}

// trim keeps the MaxInstances earliest live events (ties in the order found),
// leaving the order of the list as it was.
func (p *parser) trim() {
	if p.live <= MaxInstances {
		return
	}
	idx := make([]int, 0, p.live)
	for i, ev := range p.events {
		if !ev.Cancelled {
			idx = append(idx, i)
		}
	}
	slices.SortStableFunc(idx, func(a, b int) int { return p.events[a].Start.Compare(p.events[b].Start) })
	drop := map[int]struct{}{}
	for _, i := range idx[MaxInstances:] {
		drop[i] = struct{}{}
	}
	kept := p.events[:0]
	for i, ev := range p.events {
		if _, gone := drop[i]; !gone {
			kept = append(kept, ev)
		}
	}
	p.events, p.live = kept, MaxInstances
}

// expandAll expands the series collected, now that every override is known.
// Series without COUNT go first: they can be jumped to the window, while one
// with COUNT may have to be walked.
func (p *parser) expandAll() {
	slices.SortStableFunc(p.masters, func(a, b *series) int { return cmp.Compare(min(a.r.count, 1), min(b.r.count, 1)) })
	for _, s := range p.masters {
		if p.steps >= maxFetchSteps {
			break
		}
		p.expand(s, func(start, end time.Time) {
			p.add(Event{
				UID: s.raw.uid, Summary: s.raw.summary, Location: s.raw.location,
				Start: start, End: end, AllDay: s.allDay, Recurring: true,
			})
		})
	}
	p.masters = nil
	p.trim()
}

// addExdates records the instants and dates of an EXDATE line, up to
// MaxExdates per event.
func (p *parser) addExdates(params string, value []byte) {
	e := &p.ev
	tp := readTimeProp(params, value)
	for v := range strings.SplitSeq(tp.value, ",") {
		if e.exCount >= MaxExdates {
			return
		}
		e.exCount++
		one := tp
		one.value = strings.TrimSpace(v)
		t, allDay, ok := p.instant(one)
		if !ok {
			continue
		}
		if allDay {
			y, m, d := t.Date()
			if e.exDays == nil {
				e.exDays = map[int]struct{}{}
			}
			e.exDays[(y*100+int(m))*100+d] = struct{}{}
			continue
		}
		if e.exTimes == nil {
			e.exTimes = map[int64]struct{}{}
		}
		e.exTimes[t.Unix()] = struct{}{}
	}
}

// zone returns the location of a TZID, or the options' zone for one that is
// unknown, malformed or one too many for this file.
func (p *parser) zone(tzid string) *time.Location {
	if tzid == "" {
		return p.o.Zone
	}
	if loc, seen := p.zones[tzid]; seen {
		if loc == nil {
			return p.o.Zone
		}
		return loc
	}
	// Lookups are capped apart from the zones kept, so a run of unknown names
	// cannot cost many database lookups nor keep a valid zone later in the
	// file from being found.
	var loc *time.Location
	if p.loaded < maxZones && p.lookups < maxLookups && len(tzid) <= 64 && tzid != "Local" {
		p.lookups++
		l, err := time.LoadLocation(tzid)
		if err != nil {
			// Not an IANA name: Outlook writes Windows names.
			if iana, ok := windowsZones[tzid]; ok {
				l, err = time.LoadLocation(iana)
			}
		}
		if err == nil {
			loc = l
			p.loaded++
		}
	}
	p.zones[tzid] = loc
	if loc == nil {
		return p.o.Zone
	}
	return loc
}

// splitLine cuts "NAME;PARAM=x:value" at the first ':' outside double quotes.
// params is the text between the name and that colon, without the first ';'.
func splitLine(line []byte) (name, params string, value []byte) {
	quoted := false
	colon := -1
	semi := -1
	for i, c := range line {
		switch {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == ';' && semi < 0:
			semi = i
		case c == ':':
			colon = i
		}
		if colon >= 0 {
			break
		}
	}
	if colon < 0 {
		return string(line), "", nil
	}
	if semi < 0 {
		return string(line[:colon]), "", line[colon+1:]
	}
	return string(line[:semi]), string(line[semi+1 : colon]), line[colon+1:]
}

// readTimeProp reads the TZID and VALUE parameters of a DTSTART or DTEND.
func readTimeProp(params string, value []byte) timeProp {
	tp := timeProp{set: true, value: strings.TrimSpace(string(value))}
	for params != "" {
		var part string
		part, params = cutOutsideQuotes(params, ';')
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		switch strings.ToUpper(k) {
		case "TZID":
			tp.tzid = v
		case "VALUE":
			tp.dateOnly = strings.EqualFold(v, "DATE")
		}
	}
	return tp
}

// cutOutsideQuotes splits s at the first sep that is not inside double quotes.
func cutOutsideQuotes(s string, sep byte) (before, after string) {
	quoted := false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '"':
			quoted = !quoted
		case s[i] == sep && !quoted:
			return s[:i], s[i+1:]
		}
	}
	return s, ""
}

// unescape reads TEXT (RFC 5545 §3.3.11): \\ \; \, \n \N. Any other escaped
// character stands for itself.
func unescape(v []byte) string {
	if bytes.IndexByte(v, '\\') < 0 {
		return string(v)
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] != '\\' || i == len(v)-1 {
			b.WriteByte(v[i])
			continue
		}
		i++
		switch v[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			b.WriteByte(v[i])
		}
	}
	return b.String()
}

// cleanText makes text plain: invalid UTF-8 and control characters other than
// a line break, zero-width and bidi format characters are dropped, a line break stays one, the result is trimmed and
// cut to n characters. HTML is left as the characters it is: the UI shows text.
func cleanText(s string, n int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= n {
			break
		}
		if r == '\n' || r == '\r' {
			r = '\n'
		} else if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == 0xfeff || r == 0x2028 || r == 0x2029 ||
			(r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			continue
		}
		b.WriteRune(r)
		count++
	}
	return strings.TrimSpace(b.String())
}
