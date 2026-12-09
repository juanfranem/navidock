package aemet

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// hourlyNow is 20:00 in Madrid on the first day of the fixture (winter time).
var hourlyNow = time.Date(2026, 12, 7, 19, 0, 0, 0, time.UTC)

func hourlyCard(t *testing.T, a AEMET, opts map[string]any) integration.Card {
	t.Helper()
	opts["municipality"] = "11012"
	return cardOf(t, a, "aemet.hourly", opts)
}

func fetchHourly(t *testing.T, u *upstream, opts map[string]any) (integration.Value, hourlyData) {
	t.Helper()
	a := u.aemet()
	u.daily = "hourly-utf8.json"
	v, err := a.Fetch(context.Background(), hourlyCard(t, a, opts), envAt(hourlyNow))
	if err != nil {
		t.Fatal(err)
	}
	var d hourlyData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return v, d
}

// AC4: the next hours, the temperature and the chance of rain per hour, the
// current temperature as the stat.
func TestHourlyItemsAndStat(t *testing.T) {
	u := newUpstream(t)
	v, d := fetchHourly(t, u, map[string]any{"hours": 12})
	if len(d.Items) != 12 {
		t.Fatalf("items = %d, want 12", len(d.Items))
	}
	want := []hourItem{
		{"Rain", "cond.rain", "20:00 · 14 °C · 10 %"},
		{"Clear", "cond.clear", "21:00 · 15 °C · 10 %"},
		{"Clear", "cond.clear", "22:00 · 15 °C · 10 %"},
		{"Clear", "cond.clear", "23:00 · 15 °C · 10 %"},
		{"Rain", "cond.rain", "12-08 00:00 · 8 °C · 10 %"},  // 1901 runs through midnight
		{"Clear", "cond.clear", "12-08 01:00 · 8 °C · 5 %"}, // 0107 starts at 01
		{"Clear", "cond.clear", "12-08 02:00 · 8 °C · 5 %"},
		{"Clear", "cond.clear", "12-08 03:00 · 9 °C · 5 %"},
		{"Clear", "cond.clear", "12-08 04:00 · 9 °C · 5 %"},
		{"Rain", "cond.rain", "12-08 05:00 · 9 °C · 5 %"},
		{"Clear", "cond.clear", "12-08 06:00 · 10 °C · 5 %"},
		{"Partly cloudy", "cond.partly-cloudy", "12-08 07:00 · 10 °C · 40 %"}, // 0713 starts at 07
	}
	if !reflect.DeepEqual(d.Items, want) {
		t.Errorf("items =\n%+v\nwant\n%+v", d.Items, want)
	}
	if v.Stat == nil || v.Stat.Value != "14" || v.Stat.Unit != "°C" || v.Stat.Label != "Cádiz" || v.Stat.Condition != "rain" {
		t.Errorf("stat = %+v", v.Stat)
	}
	if _, err := integration.CheckValueWith("list", true, v, u.aemet().Manifest().I18n["en"]); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

func TestHourlyHoursOption(t *testing.T) {
	for _, tt := range []struct {
		opts map[string]any
		want int
	}{
		{map[string]any{}, 24}, // default
		{map[string]any{"hours": 12}, 12},
		{map[string]any{"hours": 48}, 48},
		{map[string]any{"hours": 3}, 12},   // clamped
		{map[string]any{"hours": 500}, 48}, // clamped
	} {
		_, d := fetchHourly(t, newUpstream(t), tt.opts)
		if len(d.Items) != tt.want {
			t.Errorf("%v: items = %d, want %d", tt.opts, len(d.Items), tt.want)
		}
	}
}

func TestHourlyManifestAndOptions(t *testing.T) {
	a := New()
	if _, err := integration.NewRegistry(a); err != nil {
		t.Fatal(err)
	}
	spec := a.Manifest().Cards[1]
	if spec.Type != "aemet.hourly" || spec.View != "list" || !spec.Stat {
		t.Fatalf("card = %+v", spec)
	}
	for opts, want := range map[string]int{
		`{"connection":"k1","municipality":"28079","hours":24}`: 0,
		`{"connection":"k1","municipality":"28079"}`:            0,
		`{"connection":"k1","municipality":"28079","hours":11}`: 1,
		`{"connection":"k1","municipality":"28079","hours":49}`: 1,
		`{"connection":"k1","municipality":"2807"}`:             1,
	} {
		if got := integration.CheckCardOptions(spec, a, json.RawMessage(opts), "o"); len(got) != want {
			t.Errorf("%s: problems = %v", opts, got)
		}
	}
}

func TestHourlyEncodingAndErrors(t *testing.T) {
	u := newUpstream(t)
	u.contentType = "text/plain;charset=ISO-8859-15"
	a := u.aemet()
	u.daily = "hourly-latin1.json"
	v, err := a.Fetch(context.Background(), hourlyCard(t, a, map[string]any{}), envAt(hourlyNow))
	if err != nil || v.Stat.Label != "Cádiz" {
		t.Fatalf("latin1: %v %+v", err, v.Stat)
	}
	for _, tt := range []struct {
		name, fixture string
		status        int
		code          string
	}{
		{"401", "step1-401.json", http.StatusUnauthorized, integration.CodeUpstreamUnauthorized},
		{"404", "step1-404.json", http.StatusNotFound, integration.CodeUpstreamStatus},
		{"429", "step1-429.json", http.StatusTooManyRequests, integration.CodeUpstreamRateLimited},
	} {
		u := newUpstream(t)
		u.step1, u.status = tt.fixture, tt.status
		a := u.aemet()
		if _, err := a.Fetch(context.Background(), hourlyCard(t, a, map[string]any{}), envAt(hourlyNow)); code(err) != tt.code {
			t.Errorf("%s: err = %v, want %s", tt.name, err, tt.code)
		}
		if _, paths := u.seen(); len(paths) != 1 || !strings.HasSuffix(paths[0], "/horaria/11012") {
			t.Errorf("%s: paths = %v", tt.name, paths)
		}
	}
	u = newUpstream(t)
	u.daily = "step1-404.json" // an object, not an array
	a = u.aemet()
	if _, err := a.Fetch(context.Background(), hourlyCard(t, a, map[string]any{}), envAt(hourlyNow)); code(err) != integration.CodeInvalidResponse {
		t.Errorf("not an array: err = %v", err)
	}
	u = newUpstream(t)
	u.raw = []byte(`[{"nombre":"X","prediccion":{"dia":[{"fecha":"2026-12-07T00:00:00","temperatura":[{"value":"","periodo":"01"}]}]}}]`)
	a = u.aemet()
	if _, err := a.Fetch(context.Background(), hourlyCard(t, a, map[string]any{}), envAt(hourlyNow)); code(err) != integration.CodeInvalidResponse {
		t.Errorf("no temperatures: err = %v", err)
	}
}

func TestChanceAt(t *testing.T) {
	ps := []period{
		{Value: json.RawMessage(`"5"`), Periodo: "0107"}, {Value: json.RawMessage(`40`), Periodo: "0713"},
		{Value: json.RawMessage(`"10"`), Periodo: "1901"}, {Value: json.RawMessage(`"x"`), Periodo: "1319"}, {Value: json.RawMessage(`"7"`), Periodo: "07"},
	}
	for h, want := range map[int]int{1: 5, 6: 5, 7: 40, 12: 40, 19: 10, 23: 10, 0: 10} {
		if got, ok := chanceAt(ps, h); !ok || got != want {
			t.Errorf("hour %d: %d %v, want %d", h, got, ok, want)
		}
	}
	if _, ok := chanceAt(ps, 15); ok {
		t.Error("hour 15 has a range with no number: want none")
	}
}

// Hours before the current one (in the municipality's time zone) are left
// out, and the stat is the first hour that remains.
func TestHourlySkipsPastHours(t *testing.T) {
	fixed := func(now time.Time, muni string) (hourlyData, *integration.Stat, error) {
		body := fixture(t, "hourly-utf8.json")
		return parseHourly(body, "", 12, now, muni)
	}
	// 21:30 in Madrid (20:30 UTC in winter): 20:00 is past.
	d, stat, err := fixed(time.Date(2026, 12, 7, 20, 30, 0, 0, time.UTC), "11012")
	if err != nil || len(d.Items) != 12 || !strings.HasPrefix(d.Items[0].Source, "21:00") {
		t.Fatalf("items %+v, err %v", d.Items, err)
	}
	if stat.Value != "15" || stat.Condition != "clear" {
		t.Errorf("stat = %+v, want the 21:00 hour", stat)
	}
	// The same instant in the Canary Islands (UTC in winter) is 20:30: 20:00 stays.
	d, _, err = fixed(time.Date(2026, 12, 7, 20, 30, 0, 0, time.UTC), "35016")
	if err != nil || !strings.HasPrefix(d.Items[0].Source, "20:00") {
		t.Fatalf("canary: %+v, err %v", d.Items, err)
	}
	// 00:30 on the next day in Madrid: the first day is gone, and the day
	// that is now first has no date in front of its hours.
	d, _, err = fixed(time.Date(2026, 12, 7, 23, 30, 0, 0, time.UTC), "11012")
	if err != nil || !strings.HasPrefix(d.Items[0].Source, "00:00") || !strings.HasPrefix(d.Items[1].Source, "01:00") {
		t.Fatalf("after the first day: %+v, err %v", d.Items, err)
	}
	// Nothing left once the whole forecast is in the past.
	if _, _, err := fixed(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), "11012"); code(err) != integration.CodeInvalidResponse {
		t.Errorf("past forecast: err = %v", err)
	}
	// Through a fetch, with the clock of the environment.
	u := newUpstream(t)
	u.daily = "hourly-utf8.json"
	b := u.aemet()
	v, err := b.Fetch(context.Background(), hourlyCard(t, b, map[string]any{"hours": 12}), envAt(time.Date(2026, 12, 7, 20, 30, 0, 0, time.UTC)))
	if err != nil || v.Stat.Value != "15" {
		t.Fatalf("fetch: %v %+v", err, v.Stat)
	}
}

func TestMadridOffset(t *testing.T) {
	for _, tt := range []struct {
		at   time.Time
		muni string
		want int
	}{
		{time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), "28079", 1},
		{time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC), "28079", 2},
		{time.Date(2026, 3, 29, 0, 59, 0, 0, time.UTC), "28079", 1}, // before 01:00 UTC on the last Sunday
		{time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC), "28079", 2},
		{time.Date(2026, 10, 25, 0, 59, 0, 0, time.UTC), "28079", 2},
		{time.Date(2026, 10, 25, 1, 0, 0, 0, time.UTC), "28079", 1},
		{time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), "38038", 0},
		{time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC), "35016", 1},
	} {
		if got := localOffsetHours(tt.at, tt.muni); got != tt.want {
			t.Errorf("%s %s: offset %d, want %d", tt.at, tt.muni, got, tt.want)
		}
	}
}
