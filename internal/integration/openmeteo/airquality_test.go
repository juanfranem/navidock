package openmeteo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func airCard(opts string) integration.Card {
	return integration.Card{Type: "openmeteo.air-quality", Options: json.RawMessage(opts)}
}

type airRow struct {
	Title    string `json:"title"`
	TitleKey string `json:"titleKey"`
	Summary  string `json:"summary"`
	Level    string `json:"level"`
}

func airRows(t *testing.T, v integration.Value) []airRow {
	t.Helper()
	var d struct {
		Items []airRow `json:"items"`
	}
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func TestAirQualityManifest(t *testing.T) {
	o := New()
	if _, err := integration.NewRegistry(o); err != nil {
		t.Fatal(err)
	}
	m := o.Manifest()
	var spec integration.CardSpec
	for _, c := range m.Cards {
		if c.Type == "openmeteo.air-quality" {
			spec = c
		}
	}
	if spec.View != "list" || !spec.Stat || spec.TTL != 30*60*1e9 {
		t.Fatalf("spec = %+v", spec)
	}
	// Every label, help and band text exists in both languages.
	keys := []string{spec.LabelKey}
	for _, f := range spec.Fields {
		keys = append(keys, f.LabelKey)
	}
	for _, b := range aqiBands {
		keys = append(keys, b.key)
	}
	for _, b := range uvBands {
		keys = append(keys, b.key)
	}
	for _, lang := range []string{"en", "es"} {
		for _, k := range keys {
			if m.I18n[lang][k] == "" {
				t.Errorf("%s: no text for %q", lang, k)
			}
		}
	}
	// Validation is the forecast's.
	problems := integration.CheckCardOptions(spec, o, json.RawMessage(`{"latitude":"95","longitude":"x"}`), "o")
	want := []integration.Problem{{Path: "o.latitude", Code: "out_of_range"}, {Path: "o.longitude", Code: "invalid_format"}}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("problems = %v", problems)
	}
	if p := integration.CheckCardOptions(spec, o, json.RawMessage(`{"name":"Madrid","latitude":"40.4","longitude":"-3.7"}`), "o"); p != nil {
		t.Errorf("valid options: %v", p)
	}
}

func TestAirQualityRequest(t *testing.T) {
	u := newUpstream(t, "air-quality-current.json")
	if _, err := u.integration().Fetch(context.Background(), airCard(`{"latitude":"40.42","longitude":"-3.7"}`), env()); err != nil {
		t.Fatal(err)
	}
	reqs := u.requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d", len(reqs))
	}
	q := reqs[0].URL.Query()
	want := map[string]string{
		"latitude": "40.42", "longitude": "-3.7", "current": "european_aqi,pm10,pm2_5,uv_index", "timezone": "auto",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if reqs[0].URL.Path != "/v1/air-quality" || len(q) != len(want) || reqs[0].Header.Get("Authorization") != "" {
		t.Errorf("url = %s", reqs[0].URL)
	}
	if airDefaultBase != "https://air-quality-api.open-meteo.com" || New().airBase != airDefaultBase {
		t.Errorf("origin = %q", New().airBase)
	}
}

func TestAQIBands(t *testing.T) {
	tests := []struct {
		v     float64
		band  string
		level string
	}{
		{0, "aqiGood", ""}, {20, "aqiGood", ""}, {21, "aqiFair", ""}, {40, "aqiFair", ""}, {41, "aqiModerate", "info"},
		{60, "aqiModerate", "info"}, {61, "aqiPoor", "warning"}, {80, "aqiPoor", "warning"}, {81, "aqiVeryPoor", "error"},
		{100, "aqiVeryPoor", "error"}, {101, "aqiExtremelyPoor", "error"}, {500, "aqiExtremelyPoor", "error"},
	}
	for _, tt := range tests {
		if b := bandOf(aqiBands, tt.v); b.key != tt.band || b.level != tt.level {
			t.Errorf("aqi %v = %+v, want %s/%s", tt.v, b, tt.band, tt.level)
		}
	}
}

func TestUVBands(t *testing.T) {
	tests := []struct {
		v     float64
		band  string
		level string
	}{
		{0, "uvLow", ""}, {2.9, "uvLow", ""}, {3, "uvModerate", "info"}, {5.9, "uvModerate", "info"}, {6, "uvHigh", "warning"},
		{7.9, "uvHigh", "warning"}, {8, "uvVeryHigh", "error"}, {10.9, "uvVeryHigh", "error"}, {11, "uvExtreme", "error"},
		{16, "uvExtreme", "error"},
	}
	for _, tt := range tests {
		if b := bandOf(uvBands, tt.v); b.key != tt.band || b.level != tt.level {
			t.Errorf("uv %v = %+v, want %s/%s", tt.v, b, tt.band, tt.level)
		}
	}
}

func TestAirQualityValue(t *testing.T) {
	u := newUpstream(t, "air-quality-current.json")
	v, err := u.integration().Fetch(context.Background(), airCard(`{"name":"Madrid","latitude":"40.42","longitude":"-3.7"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	want := []airRow{
		{TitleKey: "aqiFair", Title: "Air quality", Summary: "AQI 34"},
		{Title: "PM2.5", Summary: "9.7 µg/m³"},
		{Title: "PM10", Summary: "18.4 µg/m³"},
		{TitleKey: "uvLow", Title: "UV index", Summary: "2.4"},
	}
	if got := airRows(t, v); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v\nwant %+v", got, want)
	}
	if !reflect.DeepEqual(v.Stat, &integration.Stat{Value: "34", Label: "Madrid"}) {
		t.Errorf("stat = %+v", v.Stat)
	}
	texts := New().Manifest().I18n["en"]
	checked, err := integration.CheckValueWith("list", true, v, texts)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if got := airRows(t, checked); !reflect.DeepEqual(got, want) {
		t.Errorf("checked rows = %+v", got)
	}
}

func TestAirQualityGaps(t *testing.T) {
	u := newUpstream(t, "air-quality-gaps.json")
	v, err := u.integration().Fetch(context.Background(), airCard(`{"latitude":"52.5","longitude":"13.4"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	want := []airRow{
		{Title: "PM10", Summary: "55 µg/m³"},
		{TitleKey: "uvExtreme", Title: "UV index", Summary: "11.4", Level: "error"},
	}
	if got := airRows(t, v); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %+v", got)
	}
	if v.Stat != nil {
		t.Errorf("stat = %+v, want none without an AQI", v.Stat)
	}
}

func TestAirQualityInvalidBodies(t *testing.T) {
	for name, body := range map[string]string{
		"not json":   `<html>`,
		"no current": `{"latitude":1}`,
		"all null":   `{"current":{"european_aqi":null,"pm10":null,"pm2_5":null,"uv_index":null}}`,
		"empty":      `{"current":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
			defer srv.Close()
			_, err := newWithBase(srv.URL).Fetch(context.Background(), airCard(`{"latitude":"1","longitude":"1"}`), env())
			if code(err) != integration.CodeInvalidResponse {
				t.Errorf("err = %v, want invalid_response", err)
			}
		})
	}
}

func TestAirQualityErrors(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		fixture string
		code    string
	}{
		{"400", http.StatusBadRequest, "error-400.json", integration.CodeInvalidOptions},
		{"429", http.StatusTooManyRequests, "", integration.CodeUpstreamRateLimited},
		{"500", http.StatusInternalServerError, "", integration.CodeUpstreamStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t, tt.fixture)
			u.status = tt.status
			_, err := u.integration().Fetch(context.Background(), airCard(`{"latitude":"1","longitude":"1"}`), env())
			if code(err) != tt.code {
				t.Fatalf("err = %v, want %s", err, tt.code)
			}
			if strings.Contains(err.Error(), "Latitude") {
				t.Errorf("upstream text leaked: %v", err)
			}
		})
	}
}

func TestAirQualityBodyCappedAndNotConfigured(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"current":` + strings.Repeat(" ", maxBodyBytes) + `{}}`))
	}))
	defer srv.Close()
	_, err := newWithBase(srv.URL).Fetch(context.Background(), airCard(`{"latitude":"1","longitude":"1"}`), env())
	if code(err) != integration.CodeInvalidResponse {
		t.Errorf("err = %v", err)
	}
	u := newUpstream(t, "air-quality-current.json")
	_, err = u.integration().Fetch(context.Background(), airCard(`{"latitude":"x","longitude":"1"}`), env())
	if code(err) != integration.CodeNotConfigured || len(u.requests()) != 0 {
		t.Errorf("err = %v, requests = %d", err, len(u.requests()))
	}
}
