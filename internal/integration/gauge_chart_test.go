package integration

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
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
