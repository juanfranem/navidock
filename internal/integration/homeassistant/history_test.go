package homeassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// historyNow is the clock of the history tests; with 24 hours the window
// starts at 2026-12-07T12:00:00Z.
var historyNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func historyCard(t *testing.T, rawURL string, hours int, ids ...string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	o := map[string]any{"connection": "c1", "entities": ids}
	if hours != 0 {
		o["hours"] = hours
	}
	opts, _ := json.Marshal(o)
	return integration.Card{Type: "homeassistant.history", Options: opts, Connection: &c}
}

func historyEnv() integration.Env {
	e := env()
	e.Now = func() time.Time { return historyNow }
	return e
}

func runHistory(t *testing.T, u *upstream, hours int, ids ...string) (integration.Value, error) {
	t.Helper()
	return New().Fetch(context.Background(), historyCard(t, u.srv.URL, hours, ids...), historyEnv())
}

func chartOf(t *testing.T, v integration.Value) integration.ChartData {
	t.Helper()
	var d integration.ChartData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func pt(ts string, v float64) integration.ChartPoint { return integration.ChartPoint{T: ts, V: &v} }
func hole(ts string) integration.ChartPoint          { return integration.ChartPoint{T: ts} }

// AC4: the card type.
func TestHistoryManifest(t *testing.T) {
	var spec integration.CardSpec
	for _, c := range New().Manifest().Cards {
		if c.Type == "homeassistant.history" {
			spec = c
		}
	}
	if spec.Type == "" {
		t.Fatal("no homeassistant.history card")
	}
	if spec.View != "chart" || !spec.Stat || spec.TTL != 5*time.Minute || spec.W != 2 || spec.H != 2 || spec.Private {
		t.Errorf("spec = %+v", spec)
	}
	fields := map[string]integration.Field{}
	for _, f := range spec.Fields {
		fields[f.Key] = f
	}
	if f := fields["connection"]; f.Type != integration.FieldConnection || !f.Required {
		t.Errorf("connection = %+v", f)
	}
	if f := fields["entities"]; f.Type != integration.FieldList || f.Items != integration.FieldText || !f.Required ||
		f.MaxItems != 4 || f.MaxLength != 255 {
		t.Errorf("entities = %+v", f)
	}
	f := fields["hours"]
	if f.Type != integration.FieldNumber || f.Min == nil || *f.Min != 1 || f.Max == nil || *f.Max != 48 || string(f.Default) != "24" {
		t.Errorf("hours = %+v", f)
	}
	m := New().Manifest()
	if _, err := integration.NewRegistry(New()); err != nil {
		t.Fatal(err)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"historyCard", "historyEntities", "historyEntitiesHelp", "hours", "hoursHelp"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
}

func TestHistoryValidateOptions(t *testing.T) {
	h := New()
	var spec integration.CardSpec
	for _, c := range h.Manifest().Cards {
		if c.Type == "homeassistant.history" {
			spec = c
		}
	}
	tests := []struct {
		opts string
		want []integration.Problem
	}{
		{`{"connection":"c1","entities":["sensor.a"]}`, nil},
		{`{"connection":"c1","entities":["sensor.a","sensor.b","sensor.c","sensor.d"],"hours":48}`, nil},
		{`{"connection":"c1","entities":["sensor.a"],"hours":1}`, nil},
		{`{"connection":"c1","entities":["sensor.a","Sensor.B","../api/config"]}`, []integration.Problem{
			{Path: "o.entities[1]", Code: "invalid_format"}, {Path: "o.entities[2]", Code: "invalid_format"}}},
		{`{"connection":"c1","entities":["sensor.a","sensor.b","sensor.c","sensor.d","sensor.e"]}`, []integration.Problem{
			{Path: "o.entities", Code: "too_many"}}},
	}
	for _, tt := range tests {
		got := integration.CheckCardOptions(spec, h, json.RawMessage(tt.opts), "o")
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: problems = %+v, want %+v", tt.opts, got, tt.want)
		}
	}
	for _, opts := range []string{
		`{"connection":"c1","entities":[]}`,
		`{"connection":"c1"}`,
		`{"connection":"c1","entities":["sensor.a"],"hours":0}`,
		`{"connection":"c1","entities":["sensor.a"],"hours":49}`,
		`{"connection":"c1","entities":["sensor.a"],"hours":1.5}`,
		`{"connection":"c1","entities":["sensor.a"],"hours":"24"}`,
		`{"connection":"c1","entities":[3]}`,
	} {
		if got := integration.CheckCardOptions(spec, h, json.RawMessage(opts), "o"); len(got) == 0 {
			t.Errorf("%s: accepted", opts)
		}
	}
	// ValidateOptions alone keeps the id and count rules.
	if got := h.ValidateOptions("homeassistant.history", json.RawMessage(`{"entities":["a","sensor.b"]}`), "p"); !reflect.DeepEqual(got,
		[]integration.Problem{{Path: "p.entities[0]", Code: "invalid_format"}}) {
		t.Errorf("ValidateOptions = %+v", got)
	}
	if got := h.ValidateOptions("homeassistant.history", json.RawMessage(`{"entities":["a.a","a.b","a.c","a.d","a.e"]}`), "p"); len(got) == 0 {
		t.Error("five entities accepted")
	}
	if got := h.ValidateOptions("homeassistant.history", json.RawMessage(`[]`), "p"); len(got) == 0 {
		t.Error("not an object accepted")
	}
}

// AC5: exactly one request, shaped as the docs show.
func TestHistoryRequest(t *testing.T) {
	for _, sub := range []string{"", "/ha"} {
		t.Run("sub-path "+sub, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.histBody = fixture(t, "history-two.json") })
			c := historyCard(t, u.srv.URL+sub, 24, "sensor.living_room_temperature", "sensor.outdoor_humidity")
			if _, err := New().Fetch(context.Background(), c, historyEnv()); err != nil {
				t.Fatal(err)
			}
			reqs := u.requests()
			if len(reqs) != 1 {
				t.Fatalf("%d requests: %+v", len(reqs), reqs)
			}
			want := sub + "/api/history/period/2026-12-07T12:00:00+00:00" +
				"?filter_entity_id=sensor.living_room_temperature%2Csensor.outdoor_humidity" +
				"&end_time=2026-12-08T12%3A00%3A00%2B00%3A00&minimal_response"
			r := reqs[0]
			if r.method != "GET" || r.rawURL != want || r.accept != "application/json" || r.auth != wantAuth {
				t.Errorf("request %+v\nwant GET %s", r, want)
			}
			for _, bad := range []string{"no_attributes", "significant_changes_only", "skip_initial_state"} {
				if strings.Contains(r.rawURL, bad) {
					t.Errorf("%s in %s", bad, r.rawURL)
				}
			}
		})
	}
}

func TestHistoryHours(t *testing.T) {
	tests := []struct {
		hours int
		start string
	}{
		{0, "2026-12-07T12:00:00+00:00"}, // default 24
		{1, "2026-12-08T11:00:00+00:00"},
		{48, "2026-12-06T12:00:00+00:00"},
	}
	for _, tt := range tests {
		u := newUpstream(t)
		u.set(func(u *upstream) { u.histBody = fixture(t, "history-empty.json") })
		if _, err := runHistory(t, u, tt.hours, "sensor.a"); err != nil {
			t.Fatal(err)
		}
		if got := u.requests()[0].rawURL; !strings.HasPrefix(got, "/api/history/period/"+tt.start+"?") {
			t.Errorf("hours %d: %s, want start %s", tt.hours, got, tt.start)
		}
	}
}

func TestHistoryNotConfigured(t *testing.T) {
	tests := map[string]integration.Card{}
	u := newUpstream(t)
	tests["no entities"] = historyCard(t, u.srv.URL, 0)
	tests["five entities"] = historyCard(t, u.srv.URL, 0, "a.a", "a.b", "a.c", "a.d", "a.e")
	tests["bad id"] = historyCard(t, u.srv.URL, 0, "sensor.a", "../api/config")
	tests["hours 49"] = historyCard(t, u.srv.URL, 49, "sensor.a")
	tests["hours negative"] = historyCard(t, u.srv.URL, -1, "sensor.a")
	noConn := historyCard(t, u.srv.URL, 0, "sensor.a")
	noConn.Connection = nil
	tests["no connection"] = noConn
	for name, c := range tests {
		_, err := New().Fetch(context.Background(), c, historyEnv())
		if code, _ := code(err); code != integration.CodeNotConfigured {
			t.Errorf("%s: err = %v, want not_configured", name, err)
		}
	}
	if n := len(u.requests()); n != 0 {
		t.Errorf("%d requests for refused cards", n)
	}
}

// AC6: mapping.
func TestHistoryMapping(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.histBody = fixture(t, "history-two.json") })
	// Card order: temperature first; the answer has humidity first.
	v, err := runHistory(t, u, 24, "sensor.living_room_temperature", "sensor.outdoor_humidity")
	if err != nil {
		t.Fatal(err)
	}
	want := integration.ChartData{Series: []integration.ChartSeries{
		{Label: "Living room temperature", Unit: "°C", Points: []integration.ChartPoint{
			pt("2026-12-07T12:00:00Z", 20.5), // HA's state from before the window, at its start
			pt("2026-12-07T13:00:00Z", 21),
			hole("2026-12-07T20:00:00Z"),
			pt("2026-12-08T08:00:00Z", 21.5),
			pt("2026-12-08T11:30:00Z", 22),
			pt("2026-12-08T12:00:00Z", 22), // now
		}},
		{Label: "Outdoor humidity", Unit: "%", Points: []integration.ChartPoint{
			pt("2026-12-07T12:00:00Z", 62),
			pt("2026-12-07T18:00:00Z", 64),
			hole("2026-12-08T02:00:00Z"),
			pt("2026-12-08T06:00:00Z", 70),
			pt("2026-12-08T09:00:00Z", 71),
			pt("2026-12-08T12:00:00Z", 71),
		}},
	}}
	if got := chartOf(t, v); !reflect.DeepEqual(got, want) {
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(want)
		t.Errorf("series\n got %s\nwant %s", gj, wj)
	}
	if want := (&integration.Stat{Value: "22", Unit: "°C", Label: "Living room temperature"}); !reflect.DeepEqual(v.Stat, want) {
		t.Errorf("stat = %+v, want %+v", v.Stat, want)
	}
	checked, err := integration.CheckValueWith("chart", true, v, nil)
	if err != nil || string(checked.Data) != string(v.Data) || !reflect.DeepEqual(checked.Stat, v.Stat) {
		t.Errorf("CheckValue changed the value (%v):\n%s\n%s", err, v.Data, checked.Data)
	}
	// Reversed card order reverses the series, not the data.
	v2, err := runHistory(t, u, 24, "sensor.outdoor_humidity", "sensor.living_room_temperature")
	if err != nil {
		t.Fatal(err)
	}
	if got := chartOf(t, v2); len(got.Series) != 2 || got.Series[0].Label != "Outdoor humidity" || got.Series[1].Label != "Living room temperature" {
		t.Errorf("series order = %+v", got)
	}
	if v2.Stat == nil || v2.Stat.Value != "71" || v2.Stat.Unit != "%" || v2.Stat.Label != "Outdoor humidity" {
		t.Errorf("stat = %+v, want the first series'", v2.Stat)
	}
}

func TestHistoryMissingEntities(t *testing.T) {
	for name, body := range map[string][]byte{
		"empty answer":  fixture(t, "history-empty.json"),
		"empty lists":   []byte(`[[],[]]`),
		"other entity":  []byte(`[[{"entity_id":"sensor.other","state":"1","attributes":{},"last_changed":"2026-12-08T10:00:00+00:00"}]]`),
		"null lists":    []byte(`[null,[]]`),
		"no entity_id":  []byte(`[[{"state":"1","last_changed":"2026-12-08T10:00:00+00:00"}]]`),
		"only a hole":   []byte(`[[{"entity_id":"sensor.a","state":"unavailable","attributes":{},"last_changed":"2026-12-08T10:00:00+00:00"}]]`),
		"text states":   []byte(`[[{"entity_id":"sensor.a","state":"on","attributes":{"friendly_name":"Named"},"last_changed":"2026-12-08T10:00:00+00:00"}]]`),
		"bad time":      []byte(`[[{"entity_id":"sensor.a","state":"1","attributes":{},"last_changed":"yesterday"}]]`),
		"non finite":    []byte(`[[{"entity_id":"sensor.a","state":"NaN","attributes":{},"last_changed":"2026-12-08T10:00:00+00:00"},{"state":"inf","last_changed":"2026-12-08T10:10:00+00:00"},{"state":"1e999","last_changed":"2026-12-08T10:20:00+00:00"},{"state":"0x10","last_changed":"2026-12-08T10:30:00+00:00"},{"state":"1e16","last_changed":"2026-12-08T10:40:00+00:00"}]]`),
		"states absent": []byte(`[[{"entity_id":"sensor.a","attributes":{},"last_changed":"2026-12-08T10:00:00+00:00"}]]`),
	} {
		t.Run(name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.histBody = body })
			v, err := runHistory(t, u, 24, "sensor.a", "sensor.b")
			if err != nil {
				t.Fatal(err)
			}
			d := chartOf(t, v)
			if len(d.Series) != 2 {
				t.Fatalf("series = %+v", d)
			}
			for i, id := range []string{"sensor.a", "sensor.b"} {
				if len(d.Series[i].Points) != 0 {
					t.Errorf("%s has points %+v", id, d.Series[i].Points)
				}
			}
			if d.Series[1].Label != "sensor.b" || d.Series[1].Unit != "" {
				t.Errorf("missing entity series = %+v, want its id as label", d.Series[1])
			}
			if v.Stat != nil {
				t.Errorf("stat = %+v, want none", v.Stat)
			}
			if !strings.Contains(string(v.Data), `"points":[]`) {
				t.Errorf("points must be [] not null: %s", v.Data)
			}
			if _, err := integration.CheckValueWith("chart", true, v, nil); err != nil {
				t.Errorf("CheckValue: %v", err)
			}
		})
	}
}

func TestHistoryLabelsAndUnits(t *testing.T) {
	long := strings.Repeat("u", 40)
	body := fmt.Sprintf(`[[{"entity_id":"sensor.a","state":"1","attributes":{"friendly_name":"  ","unit_of_measurement":%q},"last_changed":"2026-12-08T10:00:00+00:00"}],
[{"entity_id":"sensor.b","state":"2","attributes":{"friendly_name":5,"unit_of_measurement":7},"last_changed":"2026-12-08T10:00:00+00:00"}]]`, long)
	u := newUpstream(t)
	u.set(func(u *upstream) { u.histBody = []byte(body) })
	v, err := runHistory(t, u, 24, "sensor.a", "sensor.b")
	if err != nil {
		t.Fatal(err)
	}
	d := chartOf(t, v)
	if d.Series[0].Label != "sensor.a" || d.Series[0].Unit != long[:16] {
		t.Errorf("series 0 = %+v, want the id and a unit cut at 16", d.Series[0])
	}
	if d.Series[1].Label != "sensor.b" || d.Series[1].Unit != "" {
		t.Errorf("series 1 = %+v", d.Series[1])
	}
}

// The stat is the last number of the first series that has one.
func TestHistoryStat(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) {
		u.histBody = []byte(`[
[{"entity_id":"sensor.a","state":"on","attributes":{"friendly_name":"Text"},"last_changed":"2026-12-08T10:00:00+00:00"}],
[{"entity_id":"sensor.b","state":"1.50","attributes":{"friendly_name":"B","unit_of_measurement":"W"},"last_changed":"2026-12-08T10:00:00+00:00"},
 {"state":"3.25","last_changed":"2026-12-08T10:30:00+00:00"},
 {"state":"unavailable","last_changed":"2026-12-08T11:00:00+00:00"}]]`)
	})
	v, err := runHistory(t, u, 24, "sensor.a", "sensor.b")
	if err != nil {
		t.Fatal(err)
	}
	if want := (&integration.Stat{Value: "3.25", Unit: "W", Label: "B"}); !reflect.DeepEqual(v.Stat, want) {
		t.Errorf("stat = %+v, want %+v", v.Stat, want)
	}
	// A trailing hole is not extended to now; the chart trims it.
	d := chartOf(t, v)
	got := d.Series[1].Points
	want := []integration.ChartPoint{pt("2026-12-08T10:00:00Z", 1.5), pt("2026-12-08T10:30:00Z", 3.25)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("points = %+v, want %+v", got, want)
	}
}

func TestHistoryNowPoint(t *testing.T) {
	tests := []struct {
		name, last string
		want       int
	}{
		{"before now", "2026-12-08T11:59:59+00:00", 2},
		{"at now", "2026-12-08T12:00:00+00:00", 1},
		{"after now", "2026-12-08T12:30:00+00:00", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) {
				u.histBody = []byte(`[[{"entity_id":"sensor.a","state":"1","attributes":{},"last_changed":"2026-12-08T10:00:00+00:00"},` +
					`{"entity_id":"sensor.a","state":"2","attributes":{},"last_changed":"` + tt.last + `"}]]`)
			})
			v, err := runHistory(t, u, 24, "sensor.a")
			if err != nil {
				t.Fatal(err)
			}
			pts := chartOf(t, v).Series[0].Points
			// 10:00 and the last one: two points, plus now when the last is earlier.
			if n := len(pts) - 1; n != tt.want {
				t.Errorf("points = %+v", pts)
			}
			if _, err := integration.CheckValueWith("chart", true, v, nil); err != nil {
				t.Error(err)
			}
		})
	}
}

// Thinning: 150 buckets over the window, each with its last state.
func TestHistoryThinning(t *testing.T) {
	start := historyNow.Add(-24 * time.Hour)
	width := 24 * time.Hour / 150 // 9m36s
	var b strings.Builder
	b.WriteString(`[[`)
	// Three states in the first bucket, two in the second, one in the 150th.
	states := []struct {
		at time.Time
		v  string
	}{
		{start.Add(-time.Hour), "1"},
		{start.Add(time.Minute), "2"},
		{start.Add(width - time.Second), "3"},
		{start.Add(width), "4"},
		{start.Add(width + time.Second), "5"},
		{start.Add(24*time.Hour - time.Second), "6"},
	}
	for i, s := range states {
		if i == 0 {
			fmt.Fprintf(&b, `{"entity_id":"sensor.a","state":%q,"attributes":{},"last_changed":%q}`, s.v, s.at.Format(time.RFC3339))
			continue
		}
		fmt.Fprintf(&b, `,{"state":%q,"last_changed":%q}`, s.v, s.at.Format(time.RFC3339))
	}
	b.WriteString(`]]`)
	u := newUpstream(t)
	u.set(func(u *upstream) { u.histBody = []byte(b.String()) })
	v, err := runHistory(t, u, 24, "sensor.a")
	if err != nil {
		t.Fatal(err)
	}
	got := chartOf(t, v).Series[0].Points
	want := []integration.ChartPoint{
		pt(start.Add(width-time.Second).Format(time.RFC3339), 3),
		pt(start.Add(width+time.Second).Format(time.RFC3339), 5),
		pt(start.Add(24*time.Hour-time.Second).Format(time.RFC3339), 6),
		pt(historyNow.Format(time.RFC3339), 6),
	}
	if !reflect.DeepEqual(got, want) {
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(want)
		t.Errorf("points\n got %s\nwant %s", gj, wj)
	}
}

// AC7: sizes.
func TestHistoryBigAnswer(t *testing.T) {
	var b strings.Builder
	b.WriteString(`[[{"entity_id":"sensor.a","state":"0","attributes":{"unit_of_measurement":"W","friendly_name":"Big"},"last_changed":"2026-12-07T12:00:00+00:00"}`)
	start := historyNow.Add(-24 * time.Hour)
	for i := 1; i < 20000; i++ {
		at := start.Add(time.Duration(i) * 24 * time.Hour / 20000)
		state := fmt.Sprint(i % 97)
		if i%500 == 0 {
			state = "unavailable"
		}
		fmt.Fprintf(&b, `,{"state":%q,"last_changed":%q}`, state, at.Format("2006-01-02T15:04:05.000000+00:00"))
	}
	b.WriteString(`]]`)
	u := newUpstream(t)
	u.set(func(u *upstream) { u.histBody = []byte(b.String()) })
	v, err := runHistory(t, u, 24, "sensor.a")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(chartOf(t, v).Series[0].Points); n > integration.MaxChartPoints || n < 100 {
		t.Errorf("%d points, want at most %d", n, integration.MaxChartPoints)
	}
	if len(v.Data) >= 64<<10 {
		t.Errorf("value is %d bytes, want under 64 KiB", len(v.Data))
	}
	if _, err := integration.CheckValueWith("chart", true, v, nil); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

func TestHistoryBodyCap(t *testing.T) {
	pad := func(n int) []byte {
		head := `[[{"entity_id":"sensor.a","state":"1","attributes":{"x":"`
		tail := `"},"last_changed":"2026-12-08T10:00:00+00:00"}]]`
		return []byte(head + strings.Repeat("a", n-len(head)-len(tail)) + tail)
	}
	const limit = 4 << 20
	u := newUpstream(t)
	u.set(func(u *upstream) { u.histBody = pad(limit) })
	if v, err := runHistory(t, u, 24, "sensor.a"); err != nil || len(chartOf(t, v).Series[0].Points) == 0 {
		t.Errorf("a body of exactly 4 MiB: %v", err)
	}
	u.set(func(u *upstream) { u.histBody = pad(limit + 1) })
	_, err := runHistory(t, u, 24, "sensor.a")
	if c, _ := code(err); c != integration.CodeInvalidResponse {
		t.Errorf("4 MiB + 1 byte: err = %v, want invalid_response", err)
	}
}

func TestHistoryErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   []byte
		code   string
		http   int
	}{
		{"401", 401, nil, integration.CodeUpstreamUnauthorized, 401},
		{"403", 403, nil, integration.CodeUpstreamUnauthorized, 403},
		{"404", 404, nil, integration.CodeUpstreamStatus, 404},
		{"500", 500, nil, integration.CodeUpstreamStatus, 500},
		{"malformed", 200, fixture(t, "history-malformed.json"), integration.CodeInvalidResponse, 0},
		{"an object", 200, []byte(`{"a":1}`), integration.CodeInvalidResponse, 0},
		{"list of objects", 200, []byte(`[{"entity_id":"sensor.a"}]`), integration.CodeInvalidResponse, 0},
		{"empty body", 200, nil, integration.CodeInvalidResponse, 0},
		{"null", 200, []byte(`null`), integration.CodeInvalidResponse, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.histStatus, u.histBody = tt.status, tt.body })
			_, err := runHistory(t, u, 24, "sensor.a")
			if c, s := code(err); c != tt.code || s != tt.http {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.http)
			}
		})
	}
}

// Through the host: the value passes the checker and the card is public.
func TestHistoryThroughHost(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.histBody = fixture(t, "history-two.json") })
	c := historyCard(t, u.srv.URL, 24, "sensor.living_room_temperature", "sensor.outdoor_humidity")
	r := fetchThroughHost(t, c, tokenFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	// The host's clock is the real one, so only the shape is checked.
	if got := chartOf(t, *r.Value); len(got.Series) != 2 {
		t.Errorf("value = %s", r.Value.Data)
	}
}
