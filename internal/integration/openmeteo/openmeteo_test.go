package openmeteo

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// upstream serves one fixture with a status and records the requests.
type upstream struct {
	srv     *httptest.Server
	fixture string
	status  int
	mu      sync.Mutex
	reqs    []*http.Request
}

func newUpstream(t *testing.T, fixtureName string) *upstream {
	u := &upstream{fixture: fixtureName, status: http.StatusOK}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.reqs = append(u.reqs, r)
		u.mu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(u.status)
		if u.fixture != "" {
			_, _ = w.Write(fixture(t, u.fixture))
		}
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) integration() OpenMeteo { return newWithBase(u.srv.URL) }

func (u *upstream) requests() []*http.Request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]*http.Request(nil), u.reqs...)
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func card(opts string) integration.Card {
	return integration.Card{Type: "openmeteo.forecast", Options: json.RawMessage(opts)}
}

func code(err error) string {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestManifestIsValid(t *testing.T) {
	o := New()
	if _, err := integration.NewRegistry(o); err != nil {
		t.Fatal(err)
	}
	m := o.Manifest()
	if m.Connection != nil {
		t.Errorf("connection = %+v, want none", m.Connection)
	}
	spec := m.Cards[0]
	if spec.Type != "openmeteo.forecast" || spec.View != "forecast" || !spec.Stat || spec.TTL != 30*time.Minute {
		t.Errorf("card = %+v", spec)
	}
	for _, lang := range []string{"en", "es"} {
		if !strings.Contains(m.I18n[lang]["attribution"], "Open-Meteo.com") {
			t.Errorf("%s attribution = %q", lang, m.I18n[lang]["attribution"])
		}
	}
}

func TestValidateOptions(t *testing.T) {
	o := New()
	spec := o.Manifest().Cards[0]
	p := func(path, code string) []integration.Problem {
		return []integration.Problem{{Path: "o." + path, Code: code}}
	}
	tests := []struct {
		name, opts string
		want       []integration.Problem
	}{
		{"minimal", `{"latitude":"40.42","longitude":"-3.7"}`, nil},
		{"all", `{"name":"Madrid","latitude":"40.4168","longitude":"-3.7038","units":"imperial","days":7}`, nil},
		{"integers", `{"latitude":"0","longitude":"-180"}`, nil},
		{"limits", `{"latitude":"-90","longitude":"180.0"}`, nil},
		{"no latitude", `{"longitude":"1"}`, p("latitude", "required")},
		{"no longitude", `{"latitude":"1"}`, p("longitude", "required")},
		{"latitude too big", `{"latitude":"90.1","longitude":"1"}`, p("latitude", "out_of_range")},
		{"latitude too small", `{"latitude":"-91","longitude":"1"}`, p("latitude", "out_of_range")},
		{"longitude too big", `{"latitude":"1","longitude":"180.5"}`, p("longitude", "out_of_range")},
		{"longitude too small", `{"latitude":"1","longitude":"-181"}`, p("longitude", "out_of_range")},
		{"not a number", `{"latitude":"north","longitude":"1"}`, p("latitude", "invalid_format")},
		{"comma decimal", `{"latitude":"40,4","longitude":"1"}`, p("latitude", "invalid_format")},
		{"exponent", `{"latitude":"1e1","longitude":"1"}`, p("latitude", "invalid_format")},
		{"plus sign", `{"latitude":"+1","longitude":"1"}`, p("latitude", "invalid_format")},
		{"too many decimals", `{"latitude":"1.12345678","longitude":"1"}`, p("latitude", "invalid_format")},
		{"spaces", `{"latitude":" 1","longitude":"1"}`, p("latitude", "invalid_format")},
		{"name too long", `{"name":"` + strings.Repeat("a", 61) + `","latitude":"1","longitude":"1"}`, p("name", "too_long")},
		{"bad units", `{"latitude":"1","longitude":"1","units":"kelvin"}`, p("units", "invalid_format")},
		{"days 0", `{"latitude":"1","longitude":"1","days":0}`, p("days", "out_of_range")},
		{"days 8", `{"latitude":"1","longitude":"1","days":8}`, p("days", "out_of_range")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := integration.CheckCardOptions(spec, o, json.RawMessage(tt.opts), "o")
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("problems = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRequestMetric(t *testing.T) {
	u := newUpstream(t, "forecast-metric.json")
	o := u.integration()
	if _, err := o.Fetch(context.Background(), card(`{"latitude":"40.42","longitude":"-3.7","days":5}`), env()); err != nil {
		t.Fatal(err)
	}
	reqs := u.requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d, want 1", len(reqs))
	}
	r := reqs[0]
	q := r.URL.Query()
	want := map[string]string{
		"latitude": "40.42", "longitude": "-3.7",
		"daily":         "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max",
		"timezone":      "auto",
		"forecast_days": "5",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if r.URL.Path != "/v1/forecast" || q.Has("temperature_unit") || q.Has("apikey") || len(q) != len(want) {
		t.Errorf("url = %s", r.URL)
	}
	if r.Header.Get("Authorization") != "" {
		t.Error("an Authorization header was sent")
	}
}

func TestRequestImperialAndDefaults(t *testing.T) {
	u := newUpstream(t, "forecast-imperial.json")
	o := u.integration()
	if _, err := o.Fetch(context.Background(), card(`{"latitude":"33.45","longitude":"-112.07","units":"imperial"}`), env()); err != nil {
		t.Fatal(err)
	}
	q := u.requests()[0].URL.Query()
	if q.Get("temperature_unit") != "fahrenheit" || q.Get("forecast_days") != "5" {
		t.Errorf("query = %v", q)
	}
}

func TestDefaultOrigin(t *testing.T) {
	if New().base != "https://api.open-meteo.com" {
		t.Errorf("base = %q", New().base)
	}
}

func TestForecastAndStat(t *testing.T) {
	u := newUpstream(t, "forecast-metric.json")
	o := u.integration()
	v, err := o.Fetch(context.Background(), card(`{"name":"Madrid","latitude":"40.42","longitude":"-3.7"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	var f forecast
	if err := json.Unmarshal(v.Data, &f); err != nil {
		t.Fatal(err)
	}
	pp := func(n int) *int { return &n }
	want := forecast{Place: "Madrid", Days: []day{
		{"2026-12-08", "overcast", 3, 12, pp(10)},
		{"2026-12-09", "rain", 6, 10, pp(85)}, // 9.5 rounds up, 5.5 too
		{"2026-12-10", "clear", 2, 14, pp(0)},
		{"2026-12-11", "thunderstorm", 0, 11, pp(60)}, // -0.4 -> 0
		{"2026-12-12", "snow", -5, 3, pp(30)},
	}}
	if !reflect.DeepEqual(f, want) {
		t.Errorf("forecast =\n%+v\nwant\n%+v", f, want)
	}
	wantStat := &integration.Stat{Value: "12", Unit: "°C", Label: "Madrid", Condition: "overcast"}
	if !reflect.DeepEqual(v.Stat, wantStat) {
		t.Errorf("stat = %+v, want %+v", v.Stat, wantStat)
	}
	if _, err := integration.CheckValue("forecast", true, v); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

func TestImperialStatAndValue(t *testing.T) {
	u := newUpstream(t, "forecast-imperial.json")
	o := u.integration()
	v, err := o.Fetch(context.Background(), card(`{"latitude":"33.45","longitude":"-112.07","units":"imperial","days":2}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if v.Stat.Value != "118" || v.Stat.Unit != "°F" || v.Stat.Label != "" {
		t.Errorf("stat = %+v", v.Stat)
	}
	if _, err := integration.CheckValue("forecast", true, v); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

func TestDaysLimitsTheAnswer(t *testing.T) {
	u := newUpstream(t, "forecast-metric.json") // always five days
	o := u.integration()
	v, err := o.Fetch(context.Background(), card(`{"latitude":"1","longitude":"1","days":2}`), env())
	if err != nil {
		t.Fatal(err)
	}
	var f forecast
	_ = json.Unmarshal(v.Data, &f)
	if len(f.Days) != 2 {
		t.Errorf("days = %d, want 2", len(f.Days))
	}
}

func TestGaps(t *testing.T) {
	u := newUpstream(t, "forecast-gaps.json")
	o := u.integration()
	v, err := o.Fetch(context.Background(), card(`{"latitude":"52.52","longitude":"13.42"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	var f forecast
	_ = json.Unmarshal(v.Data, &f)
	want := []day{
		{"2026-12-08", "fog", 1, 4, nil},
		{"2026-12-10", "unknown", -2, 3, nil}, // 09 has no maximum; 130% is dropped
	}
	if !reflect.DeepEqual(f.Days, want) {
		t.Errorf("days = %+v, want %+v", f.Days, want)
	}
}

func TestInvalidBodies(t *testing.T) {
	for name, body := range map[string]string{
		"not json":      `<html>`,
		"no daily":      `{"latitude":1}`,
		"no days":       `{"daily":{"time":[],"temperature_2m_max":[],"temperature_2m_min":[]}}`,
		"short arrays":  `{"daily":{"time":["2026-12-08"],"temperature_2m_max":[],"temperature_2m_min":[]}}`,
		"bad date":      `{"daily":{"time":["x"],"temperature_2m_max":[1],"temperature_2m_min":[0]}}`,
		"all days null": `{"daily":{"time":["2026-12-08"],"temperature_2m_max":[null],"temperature_2m_min":[0]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
			defer srv.Close()
			_, err := newWithBase(srv.URL).Fetch(context.Background(), card(`{"latitude":"1","longitude":"1"}`), env())
			if code(err) != integration.CodeInvalidResponse {
				t.Errorf("err = %v, want invalid_response", err)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		fixture string
		code    string
	}{
		{"400 with reason", http.StatusBadRequest, "error-400.json", integration.CodeInvalidOptions},
		{"400 without body", http.StatusBadRequest, "", integration.CodeInvalidOptions},
		{"429", http.StatusTooManyRequests, "error-400.json", integration.CodeUpstreamRateLimited},
		{"500", http.StatusInternalServerError, "", integration.CodeUpstreamStatus},
		{"503", http.StatusServiceUnavailable, "", integration.CodeUpstreamStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t, tt.fixture)
			u.status = tt.status
			_, err := u.integration().Fetch(context.Background(), card(`{"latitude":"1","longitude":"1"}`), env())
			if code(err) != tt.code {
				t.Fatalf("err = %v, want %s", err, tt.code)
			}
			// The upstream's reason is never passed on.
			if strings.Contains(err.Error(), "Latitude") {
				t.Errorf("upstream text leaked: %v", err)
			}
		})
	}
}

func TestBodyIsCapped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"daily":` + strings.Repeat(" ", maxBodyBytes) + `{}}`))
	}))
	defer srv.Close()
	_, err := newWithBase(srv.URL).Fetch(context.Background(), card(`{"latitude":"1","longitude":"1"}`), env())
	if code(err) != integration.CodeInvalidResponse {
		t.Errorf("err = %v, want invalid_response", err)
	}
}

func TestNotConfigured(t *testing.T) {
	u := newUpstream(t, "forecast-metric.json")
	for _, opts := range []string{`{}`, `{"latitude":"x","longitude":"1"}`, `{"latitude":"95","longitude":"1"}`, `nope`} {
		_, err := u.integration().Fetch(context.Background(), card(opts), env())
		if code(err) != integration.CodeNotConfigured {
			t.Errorf("%s: err = %v", opts, err)
		}
	}
	if n := len(u.requests()); n != 0 {
		t.Errorf("requests = %d, want none", n)
	}
}

func TestConditions(t *testing.T) {
	want := map[int]string{
		0: "clear", 1: "clear", 2: "partly-cloudy", 3: "overcast",
		45: "fog", 48: "fog",
		51: "drizzle", 53: "drizzle", 55: "drizzle", 56: "sleet", 57: "sleet",
		61: "rain", 63: "rain", 65: "rain", 66: "sleet", 67: "sleet",
		71: "snow", 73: "snow", 75: "snow", 77: "snow",
		80: "showers", 81: "showers", 82: "showers", 85: "snow", 86: "snow",
		95: "thunderstorm", 96: "thunderstorm", 97: "thunderstorm", 99: "thunderstorm",
	}
	if len(want) != 29 { // every code of the docs table
		t.Fatalf("table has %d codes, the docs list 29", len(want))
	}
	for c, cond := range want {
		if got := condition(&c); got != cond {
			t.Errorf("condition(%d) = %q, want %q", c, got, cond)
		}
	}
	for _, c := range []int{-1, 4, 44, 100, 1234} {
		if got := condition(&c); got != "unknown" {
			t.Errorf("condition(%d) = %q, want unknown", c, got)
		}
	}
	if condition(nil) != "unknown" {
		t.Error("nil code is not unknown")
	}
}
