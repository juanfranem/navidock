package integration

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"time"
)

// Limits of the `gauge` and `chart` views (ADR 0059).
const (
	maxGaugeItems  = 8
	maxChartSeries = 4
	// MaxChartPoints is the most points a series keeps (the newest ones).
	MaxChartPoints = 150
	maxLabel       = 100
	maxUnit        = 16
	maxAbsNumber   = 1e15
)

// GaugeItem is one round meter of the `gauge` view: exactly one of Label or
// LabelKey, Percent (0-100) for the ring, and optionally a Value with its
// Unit for the middle and a Level that colours the ring.
type GaugeItem struct {
	Label    string   `json:"label,omitempty"`
	LabelKey string   `json:"labelKey,omitempty"`
	Percent  int64    `json:"percent"`
	Value    *float64 `json:"value,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	Level    string   `json:"level,omitempty"`
}

// GaugeData is the data of the `gauge` view.
type GaugeData struct {
	Items []GaugeItem `json:"items"`
	// UpSince is when the machine booted: an RFC 3339 time in UTC whole
	// seconds, shown as "Up for 12 days" (ADR 0068).
	UpSince string `json:"upSince,omitempty"`
}

// gaugeNow is the clock upSince is checked against; the checkers run outside
// the fetcher (they get no Env), so it is a package variable tests replace.
var gaugeNow = time.Now

// maxClockSkew is how far ahead of the clock an upSince may be.
const maxClockSkew = 5 * time.Minute

// rfc3339Shape is RFC 3339 as the browser reader accepts it: a "." fraction
// and an offset of at most 23:59 (Go alone also takes a "," fraction).
var rfc3339Shape = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-](0\d|1\d|2[0-3]):[0-5]\d)$`)

// upSince reads the boot time of a gauge: RFC 3339, in UTC whole seconds,
// not later than 5 minutes from now; "" when it is not one.
func upSince(raw json.RawMessage) string {
	var s string
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil {
		return ""
	}
	if !rfc3339Shape.MatchString(s) {
		return ""
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil || t.After(gaugeNow().Add(maxClockSkew)) {
		return ""
	}
	return t.UTC().Truncate(time.Second).Format(time.RFC3339)
}

// ChartPoint is one sample of a series: T an RFC 3339 time in UTC whole
// seconds, V a number or nil for a hole.
type ChartPoint struct {
	T string   `json:"t"`
	V *float64 `json:"v"`
}

// ChartSeries is one small history line of the `chart` view.
type ChartSeries struct {
	Label    string       `json:"label,omitempty"`
	LabelKey string       `json:"labelKey,omitempty"`
	Unit     string       `json:"unit,omitempty"`
	Min      *float64     `json:"min,omitempty"`
	Max      *float64     `json:"max,omitempty"`
	Points   []ChartPoint `json:"points"`
}

// ChartData is the data of the `chart` view.
type ChartData struct {
	Series []ChartSeries `json:"series"`
}

// finiteNumber reads a JSON number that is finite and at most 10^15 in
// size; text, null, booleans and numbers too large for a float64 are not.
func finiteNumber(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 || raw[0] == 'n' {
		return 0, false
	}
	var f float64
	if json.Unmarshal(raw, &f) != nil || math.IsNaN(f) || math.Abs(f) > maxAbsNumber {
		return 0, false
	}
	return f, true
}

// checkGauge checks the `gauge` view: a bad percent or both label kinds make
// the value invalid; an item without a label, or whose labelKey is not in
// texts, is skipped; a bad value, unit or level is dropped.
func checkGauge(raw json.RawMessage, texts map[string]string) (json.RawMessage, error) {
	var in struct {
		Items *[]struct {
			Label    string          `json:"label"`
			LabelKey string          `json:"labelKey"`
			Percent  json.RawMessage `json:"percent"`
			Value    json.RawMessage `json:"value"`
			Unit     string          `json:"unit"`
			Level    string          `json:"level"`
		} `json:"items"`
		UpSince json.RawMessage `json:"upSince"`
	}
	if err := decodeData(raw, &in); err != nil {
		return nil, err
	}
	if in.Items == nil {
		return nil, invalidValue("gauge: no items")
	}
	out := GaugeData{Items: make([]GaugeItem, 0, min(len(*in.Items), maxGaugeItems)), UpSince: upSince(in.UpSince)}
	for i, it := range *in.Items {
		if len(out.Items) == maxGaugeItems {
			break
		}
		pct, ok := boundedInt(it.Percent, 0, 100)
		if !ok {
			return nil, invalidValue("gauge item %d: percent %s", i, it.Percent)
		}
		if it.Label != "" && it.LabelKey != "" {
			return nil, invalidValue("gauge item %d: both label and labelKey", i)
		}
		g := GaugeItem{Label: cleanText(it.Label, maxLabel), LabelKey: it.LabelKey, Percent: pct}
		if _, known := texts[g.LabelKey]; g.LabelKey != "" && !known {
			continue
		}
		if g.Label == "" && g.LabelKey == "" {
			continue
		}
		if v, ok := finiteNumber(it.Value); ok {
			g.Value = &v
			g.Unit = cleanText(it.Unit, maxUnit)
		}
		if slices.Contains(Levels, it.Level) {
			g.Level = it.Level
		}
		out.Items = append(out.Items, g)
	}
	return json.Marshal(out)
}

// checkChart checks the `chart` view (ADR 0059).
func checkChart(raw json.RawMessage, texts map[string]string) (json.RawMessage, error) {
	var in struct {
		Series *[]struct {
			Label    string          `json:"label"`
			LabelKey string          `json:"labelKey"`
			Unit     string          `json:"unit"`
			Min      json.RawMessage `json:"min"`
			Max      json.RawMessage `json:"max"`
			Points   *[]struct {
				T json.RawMessage `json:"t"`
				V json.RawMessage `json:"v"`
			} `json:"points"`
		} `json:"series"`
	}
	if err := decodeData(raw, &in); err != nil {
		return nil, err
	}
	if in.Series == nil {
		return nil, invalidValue("chart: no series")
	}
	out := ChartData{Series: make([]ChartSeries, 0, min(len(*in.Series), maxChartSeries))}
	for i, s := range *in.Series {
		if len(out.Series) == maxChartSeries {
			break
		}
		if s.Points == nil {
			return nil, invalidValue("chart series %d: no points", i)
		}
		if s.Label != "" && s.LabelKey != "" {
			return nil, invalidValue("chart series %d: both label and labelKey", i)
		}
		cs := ChartSeries{Label: cleanText(s.Label, maxLabel), Unit: cleanText(s.Unit, maxUnit)}
		if _, known := texts[s.LabelKey]; known {
			cs.LabelKey = s.LabelKey
		}
		lo, okLo := finiteNumber(s.Min)
		hi, okHi := finiteNumber(s.Max)
		if okLo && okHi && lo < hi {
			cs.Min, cs.Max = &lo, &hi
		}

		pts := make([]ChartPoint, 0, len(*s.Points))
		var last time.Time
		for _, p := range *s.Points {
			var ts string
			if json.Unmarshal(p.T, &ts) != nil {
				continue
			}
			t, err := time.Parse(time.RFC3339, ts)
			if err != nil {
				continue
			}
			t = t.UTC().Truncate(time.Second)
			if len(pts) > 0 && !t.After(last) {
				continue
			}
			pt := ChartPoint{T: t.Format(time.RFC3339)}
			if len(p.V) > 0 && string(p.V) != "null" {
				v, ok := finiteNumber(p.V)
				if !ok {
					continue
				}
				pt.V = &v
			} else if len(p.V) == 0 {
				continue // v is required (null is a hole)
			}
			last = t
			pts = append(pts, pt)
		}
		cs.Points = trimHoles(pts)
		if len(cs.Points) > MaxChartPoints {
			cs.Points = trimHoles(cs.Points[len(cs.Points)-MaxChartPoints:])
		}
		out.Series = append(out.Series, cs)
	}
	return json.Marshal(out)
}

// trimHoles drops the nulls at the start and the end: a hole is kept only
// between two numbers.
func trimHoles(pts []ChartPoint) []ChartPoint {
	for len(pts) > 0 && pts[0].V == nil {
		pts = pts[1:]
	}
	for len(pts) > 0 && pts[len(pts)-1].V == nil {
		pts = pts[:len(pts)-1]
	}
	return pts
}
