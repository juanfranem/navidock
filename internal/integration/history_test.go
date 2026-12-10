package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// recorderFake is a chart integration that records n under series and shows
// the points it gets back.
type recorderFake struct {
	mu     sync.Mutex
	series string
	n      float64
}

func (r *recorderFake) set(n float64) { r.mu.Lock(); r.n = n; r.mu.Unlock() }

func (r *recorderFake) fetch(_ context.Context, _ Card, env Env) (Value, error) {
	r.mu.Lock()
	series, n := r.series, r.n
	r.mu.Unlock()
	pts := env.Record(series, n)
	b, err := json.Marshal(ChartData{Series: []ChartSeries{{Label: "Load", Points: pts}}})
	return Value{Data: b}, err
}

func newRecorder(t *testing.T, ttl time.Duration) (*Fetcher, *clock, *recorderFake) {
	t.Helper()
	rec := &recorderFake{series: "load"}
	fr, clk := newTestFetcher(t, &fake{view: "chart", ttl: ttl, fetch: rec.fetch})
	return fr, clk, rec
}

// sample runs a fresh fetch of c recording n and returns the chart points.
func sample(t *testing.T, fr *Fetcher, rec *recorderFake, c Card, n float64) []ChartPoint {
	t.Helper()
	rec.set(n)
	res := wait(t, fr.Refresh(fr.cat.Current(), c))
	if res.Value == nil {
		t.Fatalf("no value: %+v", res.Error)
	}
	var d ChartData
	if err := json.Unmarshal(res.Value.Data, &d); err != nil || len(d.Series) != 1 {
		t.Fatalf("data %s: %v", res.Value.Data, err)
	}
	return d.Series[0].Points
}

// vals renders points as "21.5 - 22" ("-" is a hole).
func vals(pts []ChartPoint) string {
	var s []string
	for _, p := range pts {
		if p.V == nil {
			s = append(s, "-")
		} else {
			s = append(s, fmt.Sprint(*p.V))
		}
	}
	return strings.Join(s, " ")
}

func TestRecordGrowsOldestFirstWithFetchTimes(t *testing.T) {
	fr, clk, rec := newRecorder(t, time.Minute)
	start := clk.now()
	var pts []ChartPoint
	for i := range 3 {
		pts = sample(t, fr, rec, card, float64(10+i))
		if i < 2 {
			clk.add(time.Minute)
		}
	}
	if got := vals(pts); got != "10 11 12" {
		t.Fatalf("values %q", got)
	}
	for i, p := range pts {
		if want := start.Add(time.Duration(i) * time.Minute).UTC().Format(time.RFC3339); p.T != want {
			t.Errorf("point %d at %s, want %s", i, p.T, want)
		}
	}
}

func TestRecordSameSecondReplaces(t *testing.T) {
	fr, clk, rec := newRecorder(t, time.Minute)
	sample(t, fr, rec, card, 1)
	clk.add(500 * time.Millisecond)
	if got := vals(sample(t, fr, rec, card, 2)); got != "2" {
		t.Fatalf("same second: %q", got)
	}
	clk.add(time.Minute)
	if got := vals(sample(t, fr, rec, card, 3)); got != "2 3" {
		t.Fatalf("next: %q", got)
	}
}

func TestRecordKeysFollowTheCacheKey(t *testing.T) {
	fr, clk, rec := newRecorder(t, time.Minute)
	other := Card{Type: "fake.card", Options: json.RawMessage(`{"x":1}`)}
	same := Card{Type: "fake.card", Options: json.RawMessage("{ }")}
	sample(t, fr, rec, card, 1)
	clk.add(time.Minute)
	if got := vals(sample(t, fr, rec, same, 2)); got != "1 2" {
		t.Errorf("identical card shares the series: %q", got)
	}
	if got := vals(sample(t, fr, rec, other, 9)); got != "9" {
		t.Errorf("other options have their own: %q", got)
	}
	conn := card
	conn.Connection = &Connection{ID: "c1", SecretRev: "r1"}
	sample(t, fr, rec, conn, 5)
	clk.add(time.Minute)
	if got := vals(sample(t, fr, rec, conn, 6)); got != "5 6" {
		t.Errorf("connection card: %q", got)
	}
	conn.Connection = &Connection{ID: "c1", SecretRev: "r2"}
	if got := vals(sample(t, fr, rec, conn, 7)); got != "7" {
		t.Errorf("a re-saved secret starts again: %q", got)
	}
}

func TestRecordRestartStartsAgain(t *testing.T) {
	fr, clk, rec := newRecorder(t, time.Minute)
	sample(t, fr, rec, card, 1)
	clk.add(time.Minute)
	sample(t, fr, rec, card, 2)
	fr2, _, rec2 := newRecorder(t, time.Minute)
	if got := vals(sample(t, fr2, rec2, card, 3)); got != "3" {
		t.Fatalf("new fetcher: %q", got)
	}
}

func TestRecordHoleAfterALongPause(t *testing.T) {
	tests := []struct {
		name string
		ttl  time.Duration
		gap  time.Duration
		want string
	}{
		{"short ttl uses 2 min floor, exactly at it", 10 * time.Second, 2 * time.Minute, "1 2"},
		{"short ttl, just over the floor", 10 * time.Second, 2*time.Minute + time.Second, "1 - 2"},
		{"3 ttl above floor, exactly at it", 5 * time.Minute, 15 * time.Minute, "1 2"},
		{"3 ttl above floor, over", 5 * time.Minute, 15*time.Minute + time.Second, "1 - 2"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fr, clk, rec := newRecorder(t, tc.ttl)
			sample(t, fr, rec, card, 1)
			first := clk.now()
			clk.add(tc.gap)
			pts := sample(t, fr, rec, card, 2)
			if got := vals(pts); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if len(pts) == 3 {
				hole, _ := time.Parse(time.RFC3339, pts[1].T)
				if !hole.After(first) || !hole.Before(clk.now()) {
					t.Errorf("hole at %s, want between %s and %s", pts[1].T, first, clk.now())
				}
			}
			// The chart checker accepts what the recorder returns.
			b, _ := json.Marshal(ChartData{Series: []ChartSeries{{Points: pts}}})
			out, err := CheckValueWith("chart", false, Value{Data: b}, nil)
			if err != nil || string(out.Data) != string(b) {
				t.Errorf("checker: %v\n%s\n%s", err, out.Data, b)
			}
		})
	}
}

func TestRecordKeepsAtMostMaxChartPoints(t *testing.T) {
	if maxHistoryPoints != MaxChartPoints {
		t.Fatalf("recorder keeps %d points, the chart %d", maxHistoryPoints, MaxChartPoints)
	}
	fr, clk, rec := newRecorder(t, time.Minute)
	var pts []ChartPoint
	for i := range MaxChartPoints + 20 {
		pts = sample(t, fr, rec, card, float64(i))
		clk.add(time.Minute)
	}
	if len(pts) != MaxChartPoints {
		t.Fatalf("%d points", len(pts))
	}
	if *pts[0].V != 20 || *pts[len(pts)-1].V != float64(MaxChartPoints+19) {
		t.Fatalf("kept %v … %v", *pts[0].V, *pts[len(pts)-1].V)
	}
}

func TestRecordRefusesWhatItCannotStore(t *testing.T) {
	long := "a" + strings.Repeat("b", 63)
	tests := []struct {
		name   string
		series string
		v      float64
		stored bool
	}{
		{"plain", "load", 1, true},
		{"allowed punctuation", "a.b_c:d-e", 1, true},
		{"64 characters", long, 1, true},
		{"65 characters", long + "c", 1, false},
		{"empty", "", 1, false},
		{"leading dot", ".x", 1, false},
		{"space", "a b", 1, false},
		{"slash", "a/b", 1, false},
		{"NaN", "load", math.NaN(), false},
		{"+Inf", "load", math.Inf(1), false},
		{"over 1e15", "load", 1e15 + 1, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fr, clk, rec := newRecorder(t, time.Minute)
			rec.series = tc.series
			sample(t, fr, rec, card, tc.v)
			clk.add(time.Minute)
			got := sample(t, fr, rec, card, 5)
			if tc.stored != (len(got) == 2) {
				t.Fatalf("stored=%v but second call returned %q", tc.stored, vals(got))
			}
			if len(got) == 0 || *got[len(got)-1].V != 5 {
				t.Fatalf("the new point must always come back: %q", vals(got))
			}
		})
	}
}

func TestRecordCapsSeriesPerCard(t *testing.T) {
	fr, clk, _ := newRecorder(t, time.Minute)
	reg := fr.cat.Current()
	// One card records five series by calling Record directly.
	key := Key(card, reg.Version(card.Type))
	r := fr.recorder(key, time.Minute)
	for i := range 5 {
		r(fmt.Sprintf("s%d", i), 1)
	}
	clk.add(time.Minute)
	for i := range 5 {
		got := r(fmt.Sprintf("s%d", i), 2)
		if want := i < maxHistorySeriesPerCard; want != (len(got) == 2) {
			t.Errorf("series %d: %d points, stored=%v", i, len(got), want)
		}
	}
	if n := fr.hist.count(); n != maxHistorySeriesPerCard {
		t.Fatalf("%d series stored", n)
	}
}

func TestRecordEvictsTheSeriesWrittenLongestAgo(t *testing.T) {
	fr, clk, _ := newRecorder(t, time.Minute)
	record := func(card, series string) []ChartPoint { return fr.recorder(card, time.Minute)(series, 1) }
	// 50 cards × 4 series fill the store.
	for c := range maxHistorySeries / maxHistorySeriesPerCard {
		for s := range maxHistorySeriesPerCard {
			record(fmt.Sprintf("card%d", c), fmt.Sprintf("s%d", s))
		}
	}
	if n := fr.hist.count(); n != maxHistorySeries {
		t.Fatalf("%d series", n)
	}
	clk.add(time.Minute)
	record("card0", "s0") // card0/s0 is now the most recently written
	record("new", "s0")   // the 201st: evicts the oldest, card0/s1
	if n := fr.hist.count(); n != maxHistorySeries {
		t.Fatalf("%d series after eviction", n)
	}
	clk.add(time.Minute)
	for _, tc := range []struct {
		card, series string
		kept         bool
	}{
		{"card0", "s0", true},
		{"card0", "s2", true},
		{"new", "s0", true},
		{"card49", "s3", true},
		{"card0", "s1", false}, // last: asking for it stores it again
	} {
		got := record(tc.card, tc.series)
		if tc.kept != (len(got) > 1) {
			t.Errorf("%s/%s: %d points, want kept=%v", tc.card, tc.series, len(got), tc.kept)
		}
	}
}

func TestRetainPrunesHistory(t *testing.T) {
	fr, clk, rec := newRecorder(t, time.Minute)
	other := Card{Type: "fake.card", Options: json.RawMessage(`{"x":1}`)}
	sample(t, fr, rec, card, 1)
	sample(t, fr, rec, other, 1)
	fr.Retain(map[string]bool{Key(card, "1"): true})
	clk.add(time.Minute)
	if got := vals(sample(t, fr, rec, card, 2)); got != "1 2" {
		t.Errorf("kept card lost its history: %q", got)
	}
	// The removed card is not recorded any more: no growth, no history.
	if got := vals(sample(t, fr, rec, other, 3)); got != "3" {
		t.Errorf("removed card: %q", got)
	}
	if n := fr.hist.count(); n != 1 {
		t.Errorf("%d series stored, want 1", n)
	}
	fr.Retain(map[string]bool{})
	if n := fr.hist.count(); n != 0 {
		t.Errorf("%d series after every card is gone", n)
	}
}

func TestRecordAfterTheCardWasRemovedStoresNothing(t *testing.T) {
	release := make(chan struct{})
	recording := make(chan struct{})
	f := &fake{view: "chart", ttl: time.Minute, fetch: func(_ context.Context, _ Card, env Env) (Value, error) {
		close(recording)
		<-release
		env.Record("load", 1) // after Retain removed the card
		return Value{Data: json.RawMessage(`{"series":[]}`)}, nil
	}}
	fr, _ := newTestFetcher(t, f)
	p := fr.Start(card)
	<-recording
	fr.Retain(map[string]bool{})
	close(release)
	wait(t, p)
	if n := fr.hist.count(); n != 0 {
		t.Fatalf("%d series stored for a removed card", n)
	}
}

func TestRecordWithoutRecorder(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 30, 15, 700, time.UTC)
	tests := []struct {
		name string
		env  Env
		want string
	}{
		{"with a clock", Env{Now: func() time.Time { return now }}, "2026-12-08T09:30:15Z"},
		{"no clock at all", Env{}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pts := tc.env.Record("load", 4.5)
			if len(pts) != 1 || pts[0].V == nil || *pts[0].V != 4.5 {
				t.Fatalf("points %+v", pts)
			}
			if tc.want != "" && pts[0].T != tc.want {
				t.Errorf("T = %s, want %s", pts[0].T, tc.want)
			}
			if _, err := time.Parse(time.RFC3339, pts[0].T); err != nil {
				t.Errorf("T %q: %v", pts[0].T, err)
			}
		})
	}
}

func TestRecordConcurrentFetches(t *testing.T) {
	fr, clk, _ := newRecorder(t, time.Minute)
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := fr.recorder(fmt.Sprintf("card%d", g%4), time.Minute)
			for i := range 100 {
				r(fmt.Sprintf("s%d", i%6), float64(i))
				if i%25 == 0 {
					clk.add(time.Second)
				}
				if i%40 == 0 {
					fr.Retain(map[string]bool{"card0": true, "card1": true, "card2": true})
				}
			}
		}()
	}
	wg.Wait()
	if n := fr.hist.count(); n > maxHistorySeries {
		t.Fatalf("%d series", n)
	}
}

func TestRecorderIsSetOnlyForCardFetches(t *testing.T) {
	f := &fake{view: "chart", ttl: time.Minute, fetch: func(_ context.Context, _ Card, env Env) (Value, error) {
		if env.Recorder == nil {
			return Value{}, invalidValue("no recorder in a card fetch")
		}
		return Value{Data: json.RawMessage(`{"series":[]}`)}, nil
	}}
	fr, _ := newTestFetcher(t, f)
	if res := wait(t, fr.Start(card)); res.Error != nil {
		t.Fatalf("card fetch: %+v", res.Error)
	}
	env, closeAll := fr.env(nil, nil, 0)
	defer closeAll()
	if env.Recorder != nil {
		t.Fatal("the environment of tests, actions and images has a recorder")
	}
}

// Plugins get no recorder (ADR 0059): the declarative runtime never calls it.
func TestPluginsDoNotUseTheRecorder(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "plugin", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("plugin sources not found: %v", err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if s := string(b); strings.Contains(s, ".Record(") || strings.Contains(s, "Recorder") {
			t.Errorf("%s refers to the recorder", name)
		}
	}
}

// The card checker trims holes at the ends of a series, so these tests call
// the history directly.
func TestRecordNaNIsAGapInAnExistingSeries(t *testing.T) {
	h := newHistory()
	t0 := time.Unix(1_700_000_000, 0)
	h.record("c", "s", 1, t0, time.Minute)
	h.record("c", "s", 2, t0.Add(time.Minute), time.Minute)
	if got := vals(h.record("c", "s", math.NaN(), t0.Add(2*time.Minute), time.Minute)); got != "1 2 -" {
		t.Fatalf("NaN must end the series with a gap, got %q", got)
	}
	if got := vals(h.record("c", "s", 3, t0.Add(3*time.Minute), time.Minute)); got != "1 2 - 3" {
		t.Fatalf("the gap must stay, got %q", got)
	}
}

func TestRecordFirstNaNDoesNotStartASeries(t *testing.T) {
	h := newHistory()
	t0 := time.Unix(1_700_000_000, 0)
	if got := vals(h.record("c", "s", math.NaN(), t0, time.Minute)); got != "-" {
		t.Fatalf("got %q", got)
	}
	if h.count() != 0 {
		t.Fatal("a first NaN must not start a series")
	}
	if got := vals(h.record("c", "s", 3, t0.Add(time.Minute), time.Minute)); got != "3" {
		t.Fatalf("got %q", got)
	}
}
