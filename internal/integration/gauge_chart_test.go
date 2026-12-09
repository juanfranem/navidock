package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// viewCase is one entry of testdata/gauge-cases.json or chart-cases.json,
// shared with the UI readers (web/src/lib/integrations/gauge.spec.ts and
// chart.spec.ts). Keys are the manifest's English text keys; Want is the
// cleaned data, or null when the value is invalid_value.
type viewCase struct {
	Name string          `json:"name"`
	Keys []string        `json:"keys"`
	Data json.RawMessage `json:"data"`
	Want json.RawMessage `json:"want"`
}

func runViewCases(t *testing.T, view, file string) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var cases []viewCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 20 {
		t.Fatalf("%d cases in %s", len(cases), file)
	}
	for _, tt := range cases {
		t.Run(tt.Name, func(t *testing.T) {
			texts := map[string]string{}
			for _, k := range tt.Keys {
				texts[k] = "text of " + k
			}
			got, err := CheckValueWith(view, false, Value{Data: tt.Data}, texts)
			if string(tt.Want) == "null" {
				checkValueResult(t, got, err, "")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var gotV, wantV any
			if err := json.Unmarshal(got.Data, &gotV); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(tt.Want, &wantV); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotV, wantV) {
				t.Fatalf("data\n %s\nwant\n %s", got.Data, tt.Want)
			}
			again, err := CheckValueWith(view, false, got, texts)
			if err != nil || string(again.Data) != string(got.Data) {
				t.Fatalf("second check: %s, %v", again.Data, err)
			}
		})
	}
}

func TestRegistryAcceptsGaugeAndChartCards(t *testing.T) {
	for _, view := range []string{"gauge", "chart"} {
		for _, stat := range []bool{false, true} {
			m := goodManifest()
			m.Cards[0].View, m.Cards[0].Stat = view, stat
			if _, err := NewRegistry(stub{m}); err != nil {
				t.Errorf("view %s, stat %v: %v", view, stat, err)
			}
		}
	}
}

// Built in Go, the data types marshal to what the checkers return unchanged.
func TestGaugeAndChartDataRoundTrip(t *testing.T) {
	v := 13.1
	g, _ := json.Marshal(GaugeData{Items: []GaugeItem{
		{Label: "CPU", Percent: 37},
		{LabelKey: "memory", Percent: 82, Value: &v, Unit: "GB", Level: "warning"},
	}})
	lo, hi := 0.0, 100.0
	c, _ := json.Marshal(ChartData{Series: []ChartSeries{{
		Label: "Load", Unit: "%", Min: &lo, Max: &hi,
		Points: []ChartPoint{{T: "2026-12-08T09:00:00Z", V: &v}, {T: "2026-12-08T09:10:00Z"}, {T: "2026-12-08T09:20:00Z", V: &v}},
	}}})
	for view, data := range map[string][]byte{"gauge": g, "chart": c} {
		got, err := CheckValueWith(view, false, Value{Data: data}, map[string]string{"memory": "Memory"})
		if err != nil || string(got.Data) != string(data) {
			t.Errorf("%s: %s, %v; want %s", view, got.Data, err, data)
		}
	}
}

// The largest chart (4 series x 150 points, 17-digit numbers, 100-character
// labels) goes through the Fetcher under the 64 KiB cap.
func TestFetcherLargestChartFitsTheCap(t *testing.T) {
	label := strings.Repeat("ñ", 100)
	base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	var series []ChartSeries
	for range 4 {
		s := ChartSeries{Label: label, Unit: "0123456789abcdef"}
		for i := range 150 {
			v := -123456789.01234567 - float64(i)
			s.Points = append(s.Points, ChartPoint{T: base.Add(time.Duration(i) * 10 * time.Minute).Format(time.RFC3339), V: &v})
		}
		series = append(series, s)
	}
	data, _ := json.Marshal(ChartData{Series: series})
	if len(data) > maxValueBytes {
		t.Fatalf("test value is %d bytes", len(data))
	}
	f := &fake{view: "chart", fetch: func(context.Context, Card, Env) (Value, error) {
		return Value{Data: data}, nil
	}}
	fr, _ := newTestFetcher(t, f)
	res := wait(t, fr.Start(card))
	if res.Error != nil || res.Value == nil || string(res.Value.Data) != string(data) {
		t.Fatalf("result %+v (%d bytes)", res.Error, len(data))
	}
	t.Logf("largest chart: %d bytes of %d", len(data), maxValueBytes)
}

func TestCheckValueGauge(t *testing.T) {
	runViewCases(t, "gauge", "testdata/gauge-cases.json")

	// Plain CheckValue knows no manifest keys; the stat is kept when allowed.
	got, err := CheckValue("gauge", true, Value{
		Stat: &Stat{Value: "37", Unit: "%"},
		Data: json.RawMessage(`{"items":[{"labelKey":"a","percent":1},{"label":"B","percent":2}]}`),
	})
	if err != nil || string(got.Data) != `{"items":[{"label":"B","percent":2}]}` || got.Stat == nil {
		t.Fatalf("→ %s %+v, %v", got.Data, got.Stat, err)
	}
}

func TestCheckValueChart(t *testing.T) {
	runViewCases(t, "chart", "testdata/chart-cases.json")

	// Of more than 150 points the newest 150 are kept.
	var pts []string
	for i := range 160 {
		pts = append(pts, fmt.Sprintf(`{"t":"2026-12-08T%02d:%02d:00Z","v":%d}`, i/60, i%60, i))
	}
	got, err := CheckValue("chart", false, Value{Data: json.RawMessage(`{"series":[{"points":[` + strings.Join(pts, ",") + `]}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	var out ChartData
	if err := json.Unmarshal(got.Data, &out); err != nil {
		t.Fatal(err)
	}
	p := out.Series[0].Points
	if len(p) != 150 || *p[0].V != 10 || *p[149].V != 159 {
		t.Fatalf("%d points, first %v last %v; want the newest 150", len(p), *p[0].V, *p[149].V)
	}

	// A null that becomes the first point after the cut is dropped.
	pts = pts[:0]
	pts = append(pts, `{"t":"2026-12-08T00:00:00Z","v":1}`)
	for i := 1; i < 152; i++ {
		v := "null"
		if i > 150 {
			v = "2"
		}
		pts = append(pts, fmt.Sprintf(`{"t":"2026-12-08T%02d:%02d:00Z","v":%s}`, i/60, i%60, v))
	}
	got, err = CheckValue("chart", false, Value{Data: json.RawMessage(`{"series":[{"points":[` + strings.Join(pts, ",") + `]}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	out = ChartData{}
	if err := json.Unmarshal(got.Data, &out); err != nil {
		t.Fatal(err)
	}
	p = out.Series[0].Points
	if len(p) != 1 || p[0].V == nil || *p[0].V != 2 {
		t.Fatalf("%+v; want only the last number", p)
	}
}

// upSince is dropped when it is more than 5 minutes ahead of the clock
// (ADR 0068); the shared cases only use times far from now.
func TestGaugeUpSinceClock(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	old := gaugeNow
	gaugeNow = func() time.Time { return now }
	t.Cleanup(func() { gaugeNow = old })
	for _, tt := range []struct{ up, want string }{
		{"2026-12-09T12:05:00Z", "2026-12-09T12:05:00Z"},
		{"2026-12-09T12:05:01Z", ""},
		{"2026-12-09T14:05:00+02:00", "2026-12-09T12:05:00Z"},
		{"2026-12-09T11:59:59Z", "2026-12-09T11:59:59Z"},
	} {
		got, err := CheckValueWith("gauge", false, Value{Data: json.RawMessage(`{"items":[],"upSince":"` + tt.up + `"}`)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"items":[]}`
		if tt.want != "" {
			want = `{"items":[],"upSince":"` + tt.want + `"}`
		}
		if string(got.Data) != want {
			t.Errorf("%s: %s, want %s", tt.up, got.Data, want)
		}
	}
}
