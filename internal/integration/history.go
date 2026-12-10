package integration

import (
	"math"
	"regexp"
	"sync"
	"time"
)

// Limits of the history the host keeps for chart cards (ADR 0059).
const (
	// maxHistoryPoints is the chart view's own limit, so a recorded series is
	// never cut by the checker.
	maxHistoryPoints        = MaxChartPoints
	maxHistorySeriesPerCard = 4
	maxHistorySeries        = 200
	// A pause longer than max(holeGapTTLs × TTL, minHoleGap) leaves a hole.
	minHoleGap           = 2 * time.Minute
	holeGapTTLs          = 3
	maxRecordedAbsNumber = 1e15
)

var seriesName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)

// Record keeps v as the newest sample of the named series of the card being
// fetched and returns the series, oldest first, the new point last, ready to
// put in a `chart` series (ADR 0059). The host keeps the samples in memory
// only: at most 150 per series, 4 series per card and 200 in all; a longer
// pause between two samples leaves a hole (a nil V), and a restart empties
// everything. A name outside ^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$, a fifth
// series name of a card, or a v that is infinite or over 10^15 is not stored.
// A NaN v (no value: a gap) is stored as a hole in a series that already
// exists; a first NaN does not start a series. Where the host gives no recorder (connection tests, actions,
// image requests, an integration's own unit tests) Record returns just the
// new point.
func (e Env) Record(series string, v float64) []ChartPoint {
	if e.Recorder != nil {
		return e.Recorder(series, v)
	}
	now := time.Now
	if e.Now != nil {
		now = e.Now
	}
	return []ChartPoint{newPoint(now().Unix(), v)}
}

// newPoint is the chart point of a sample; a number the chart cannot show
// becomes a hole.
func newPoint(unix int64, v float64) ChartPoint {
	p := ChartPoint{T: time.Unix(unix, 0).UTC().Format(time.RFC3339)}
	if validSample(v) {
		p.V = &v
	}
	return p
}

func validSample(v float64) bool {
	return !math.IsNaN(v) && math.Abs(v) <= maxRecordedAbsNumber
}

// reading is one reading; a NaN v marks a hole.
type reading struct {
	unix int64
	v    float64
}

type recorded struct {
	pts []reading
	// seq orders series by their last write, for eviction.
	seq uint64
}

// history is the recorder's store: series by card key and name, under a
// mutex of its own that is never held while the fetcher's is taken.
type history struct {
	mu    sync.Mutex
	cards map[string]map[string]*recorded
	total int
	seq   uint64
	// keep is the last set given to Retain (nil: keep everything), so a card
	// removed while its fetch runs stores nothing more.
	keep map[string]bool
}

func newHistory() *history { return &history{cards: map[string]map[string]*recorded{}} }

// count is the number of series stored.
func (h *history) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.total
}

// retain drops the series of cards not in keep.
func (h *history) retain(keep map[string]bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for card, m := range h.cards {
		if !keep[card] {
			h.total -= len(m)
			delete(h.cards, card)
		}
	}
	h.keep = keep
}

// record stores v at now as the newest sample of card's series name and
// returns the series; ttl is the card's, which sets how long a pause is a hole.
func (h *history) record(card, name string, v float64, now time.Time, ttl time.Duration) []ChartPoint {
	unix := now.Unix()
	// A NaN is a sample too (no rate: a gap), kept in a series that exists.
	if !seriesName.MatchString(name) || !(validSample(v) || math.IsNaN(v)) {
		return []ChartPoint{newPoint(unix, v)}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.keep != nil && !h.keep[card] {
		return []ChartPoint{newPoint(unix, v)}
	}
	s := h.cards[card][name]
	if s == nil {
		if math.IsNaN(v) {
			return []ChartPoint{newPoint(unix, v)} // a gap does not start a series
		}
		if len(h.cards[card]) >= maxHistorySeriesPerCard {
			return []ChartPoint{newPoint(unix, v)}
		}
		if h.total >= maxHistorySeries {
			h.evictOldest()
		}
		if h.cards[card] == nil {
			h.cards[card] = map[string]*recorded{}
		}
		s = &recorded{}
		h.cards[card][name] = s
		h.total++
	}
	h.seq++
	s.seq = h.seq
	s.add(reading{unix, v}, int64(max(holeGapTTLs*ttl, minHoleGap)/time.Second))
	return s.points()
}

// evictOldest removes the series written longest ago.
func (h *history) evictOldest() {
	var card, name string
	var oldest *recorded
	for c, m := range h.cards {
		for n, s := range m {
			if oldest == nil || s.seq < oldest.seq {
				card, name, oldest = c, n, s
			}
		}
	}
	if oldest == nil {
		return
	}
	delete(h.cards[card], name)
	if len(h.cards[card]) == 0 {
		delete(h.cards, card)
	}
	h.total--
}

// add appends s to the series: it replaces the last sample when it is in the
// same second (or the clock went back), is preceded by a hole after a pause
// longer than holeSecs, and the oldest entry goes past the limit.
func (r *recorded) add(s reading, holeSecs int64) {
	if n := len(r.pts); n > 0 {
		last := r.pts[n-1]
		if s.unix <= last.unix {
			r.pts[n-1].v = s.v
			return
		}
		if s.unix-last.unix > holeSecs {
			r.pts = append(r.pts, reading{last.unix + holeSecs, math.NaN()})
		}
	}
	r.pts = append(r.pts, s)
	if over := len(r.pts) - maxHistoryPoints; over > 0 {
		r.pts = append(r.pts[:0], r.pts[over:]...)
	}
}

// points returns the series as chart points; leading holes are left out.
func (r *recorded) points() []ChartPoint {
	i := 0
	for i < len(r.pts) && math.IsNaN(r.pts[i].v) {
		i++
	}
	out := make([]ChartPoint, 0, len(r.pts)-i)
	for _, s := range r.pts[i:] {
		out = append(out, newPoint(s.unix, s.v))
	}
	return out
}

// recorder returns the Env.Recorder of a fetch of the card with cache key key.
func (f *Fetcher) recorder(key string, ttl time.Duration) func(string, float64) []ChartPoint {
	return func(series string, v float64) []ChartPoint {
		return f.hist.record(key, series, v, f.now(), ttl)
	}
}
