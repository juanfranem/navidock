package aemet

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const testKey = "k-test-1"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// upstream serves both steps from fixtures and records what it sees.
type upstream struct {
	t   *testing.T
	srv *httptest.Server
	// step1 is the fixture answered to step 1; status its HTTP status.
	step1  string
	status int
	// daily is the step-2 fixture, served with contentType.
	daily       string
	contentType string
	// raw, when set, is the step-2 body instead of the daily fixture.
	raw []byte

	mu   sync.Mutex
	keys []string // api_key header of each request
	reqs []string // paths
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, step1: "step1-ok.json", status: http.StatusOK,
		daily: "daily-utf8.json", contentType: "application/json;charset=UTF-8"}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.keys = append(u.keys, r.Header.Get("api_key"))
	u.reqs = append(u.reqs, r.URL.Path)
	u.mu.Unlock()
	switch {
	case strings.HasPrefix(r.URL.Path, "/opendata"+dailyPath), strings.HasPrefix(r.URL.Path, "/opendata"+hourlyPath),
		strings.HasPrefix(r.URL.Path, "/opendata"+warningsPath):
		if r.Header.Get("Accept") != "application/json" {
			u.t.Errorf("step 1 Accept = %q", r.Header.Get("Accept"))
		}
		body := strings.ReplaceAll(string(fixture(u.t, u.step1)), "{{BASE}}", u.srv.URL)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(u.status)
		_, _ = w.Write([]byte(body))
	case r.URL.Path == "/opendata/sh/a1b2c3d4":
		w.Header().Set("Content-Type", u.contentType)
		if u.raw != nil {
			_, _ = w.Write(u.raw)
			return
		}
		_, _ = w.Write(fixture(u.t, u.daily))
	default:
		http.NotFound(w, r)
	}
}

func (u *upstream) seen() (keys, paths []string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.keys...), append([]string(nil), u.reqs...)
}

func (u *upstream) aemet() AEMET { return newWithBase(u.srv.URL + "/opendata") }

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func card(t *testing.T, a AEMET, municipality string) integration.Card {
	t.Helper()
	return cardOf(t, a, "aemet.forecast", map[string]any{"municipality": municipality})
}

func cardOf(t *testing.T, a AEMET, typ string, opts map[string]any) integration.Card {
	t.Helper()
	conn, err := integration.ResolveConnection(a.Manifest().Connection, "k1", json.RawMessage(`{}`), false)
	if err != nil {
		t.Fatal(err)
	}
	opts["connection"] = "k1"
	raw, _ := json.Marshal(opts)
	return integration.Card{Type: typ, Options: raw, Connection: &conn}
}

func code(err error) string {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// secrets is an in-memory integration.SecretSource.
type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

// fetchThroughHost runs a fetch the way the server does: through the
// Fetcher, which injects the key (ADR 0023).
func fetchThroughHost(t *testing.T, a AEMET, src integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(a)
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(card(t, a, "11012")).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

func TestManifestIsValid(t *testing.T) {
	a := New()
	if _, err := integration.NewRegistry(a); err != nil {
		t.Fatal(err)
	}
	m := a.Manifest()
	c := m.Connection
	if c.Origin != "https://opendata.aemet.es" || c.InsecureTLS || c.URLField != "" || len(c.Fields) != 0 {
		t.Errorf("connection = %+v", c)
	}
	if s := c.Secret; s == nil || s.In != integration.SecretInHeader || s.Name != "api_key" {
		t.Errorf("secret = %+v", c.Secret)
	}
	spec := m.Cards[0]
	if spec.Type != "aemet.forecast" || spec.View != "forecast" || !spec.Stat || spec.TTL != 30*time.Minute || spec.W != 2 || spec.H != 2 {
		t.Errorf("card = %+v", spec)
	}
	if !strings.Contains(m.I18n["en"]["keyHelp"], "https://opendata.aemet.es/centrodedescargas/altaUsuario") ||
		!strings.Contains(m.I18n["en"]["keyHelp"], "3 months") {
		t.Errorf("keyHelp = %q", m.I18n["en"]["keyHelp"])
	}
}

func TestValidateOptions(t *testing.T) {
	a := New()
	spec := a.Manifest().Cards[0]
	tests := []struct {
		opts string
		want []integration.Problem
	}{
		{`{"connection":"k1","municipality":"28079"}`, nil},
		{`{"connection":"k1","municipality":"2807"}`, []integration.Problem{{Path: "o.municipality", Code: "invalid_format"}}},
		{`{"connection":"k1","municipality":"2807a"}`, []integration.Problem{{Path: "o.municipality", Code: "invalid_format"}}},
		{`{"connection":"k1"}`, []integration.Problem{{Path: "o.municipality", Code: "required"}}},
		{`{"connection":"k1","municipality":"280790"}`, []integration.Problem{{Path: "o.municipality", Code: "too_long"}}},
	}
	for _, tt := range tests {
		got := integration.CheckCardOptions(spec, a, json.RawMessage(tt.opts), "o")
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: problems = %v, want %v", tt.opts, got, tt.want)
		}
	}
}

func TestFetchInjectsTheKeyOnBothSteps(t *testing.T) {
	u := newUpstream(t)
	a := u.aemet()
	r := fetchThroughHost(t, a, secrets{"k1": {Integration: "aemet", Origin: a.origin, Value: testKey, Rev: "1"}})
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	keys, paths := u.seen()
	wantPaths := []string{"/opendata/api/prediccion/especifica/municipio/diaria/11012", "/opendata/sh/a1b2c3d4"}
	if !reflect.DeepEqual(paths, wantPaths) {
		t.Errorf("paths = %v, want %v", paths, wantPaths)
	}
	if !reflect.DeepEqual(keys, []string{testKey, testKey}) {
		t.Errorf("api_key headers = %v", keys)
	}
}

func TestWithoutAKeyNothingIsAsked(t *testing.T) {
	u := newUpstream(t)
	r := fetchThroughHost(t, u.aemet(), secrets{})
	if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
		t.Fatalf("error = %+v, want missing_secret", r.Error)
	}
	if _, paths := u.seen(); len(paths) != 0 {
		t.Errorf("requests = %v, want none", paths)
	}
}

func TestForecastAndStat(t *testing.T) {
	u := newUpstream(t)
	a := u.aemet()
	v, err := a.Fetch(context.Background(), card(t, a, "11012"), env())
	if err != nil {
		t.Fatal(err)
	}
	var f forecast
	if err := json.Unmarshal(v.Data, &f); err != nil {
		t.Fatal(err)
	}
	ninety, ten, twenty, zero, five, seventy, forty := 90, 10, 20, 0, 5, 70, 40
	want := forecast{Place: "Cádiz", Days: []day{
		{"2026-12-07", "rain", 9, 16, &ninety},
		{"2026-12-08", "clear", 7, 18, &ten}, // 00-24 empty: the afternoon (11)
		{"2026-12-09", "overcast", 8, 17, &twenty},
		{"2026-12-10", "clear", 6, 19, &zero},
		{"2026-12-11", "fog", 5, 15, &five},
		{"2026-12-12", "thunderstorm", 10, 14, &seventy},
		{"2026-12-13", "drizzle", 9, 13, &forty},
	}}
	if !reflect.DeepEqual(f, want) {
		t.Errorf("forecast =\n%+v\nwant\n%+v", f, want)
	}
	wantStat := &integration.Stat{Value: "16", Unit: "°C", Label: "Cádiz", Condition: "rain"}
	if !reflect.DeepEqual(v.Stat, wantStat) {
		t.Errorf("stat = %+v, want %+v", v.Stat, wantStat)
	}
	if _, err := integration.CheckValue("forecast", true, v); err != nil {
		t.Errorf("CheckValue: %v", err)
	}
}

func TestEncodings(t *testing.T) {
	tests := []struct{ fixture, contentType string }{
		{"daily-utf8.json", "application/json"},
		{"daily-utf8.json", "application/json;charset=UTF-8"},
		{"daily-latin1.json", "text/plain;charset=ISO-8859-15"},
		{"daily-latin1.json", "text/plain;charset=ISO-8859-1"},
		{"daily-latin1.json", "text/plain;charset=windows-1252"},
		{"daily-latin1.json", "text/plain"}, // not UTF-8: read as ISO-8859-15
	}
	var want any
	for i, tt := range tests {
		u := newUpstream(t)
		u.daily, u.contentType = tt.fixture, tt.contentType
		a := u.aemet()
		v, err := a.Fetch(context.Background(), card(t, a, "11012"), env())
		if err != nil {
			t.Fatalf("%s %s: %v", tt.fixture, tt.contentType, err)
		}
		if v.Stat.Label != "Cádiz" {
			t.Errorf("%s %s: place = %q", tt.fixture, tt.contentType, v.Stat.Label)
		}
		// Every encoding decodes to the same forecast as the first (UTF-8) case.
		if i == 0 {
			want = v.Data
		} else if !reflect.DeepEqual(v.Data, want) {
			t.Errorf("%s %s: data = %+v, want %+v", tt.fixture, tt.contentType, v.Data, want)
		}
	}
	u := newUpstream(t)
	u.contentType = "text/plain;charset=koi8-r"
	a := u.aemet()
	if _, err := a.Fetch(context.Background(), card(t, a, "11012"), env()); code(err) != integration.CodeInvalidResponse {
		t.Errorf("unknown charset: err = %v", err)
	}
}

func TestNightCodesAndSkippedDays(t *testing.T) {
	u := newUpstream(t)
	u.daily = "daily-night-codes.json"
	a := u.aemet()
	v, err := a.Fetch(context.Background(), card(t, a, "41091"), env())
	if err != nil {
		t.Fatal(err)
	}
	var f forecast
	_ = json.Unmarshal(v.Data, &f)
	if len(f.Days) != 2 || f.Days[0].Condition != "clear" || f.Days[1].Condition != "partly-cloudy" {
		t.Errorf("days = %+v", f.Days)
	}
}

func TestMissingPeriods(t *testing.T) {
	u := newUpstream(t)
	u.daily = "daily-missing-periods.json"
	a := u.aemet()
	v, err := a.Fetch(context.Background(), card(t, a, "09059"), env())
	if err != nil {
		t.Fatal(err)
	}
	var f forecast
	_ = json.Unmarshal(v.Data, &f)
	if d := f.Days[0]; d.Condition != "drizzle" || d.PrecipProb == nil || *d.PrecipProb != 35 {
		t.Errorf("day = %+v", d)
	}
}

func TestStep1Errors(t *testing.T) {
	tests := []struct {
		name, fixture string
		status        int
		code          string
		upstream      int
	}{
		{"401 in estado", "step1-401.json", http.StatusUnauthorized, integration.CodeUpstreamUnauthorized, 401},
		{"401 with HTTP 200", "step1-401.json", http.StatusOK, integration.CodeUpstreamUnauthorized, 401},
		{"404", "step1-404.json", http.StatusNotFound, integration.CodeUpstreamStatus, 404},
		{"429", "step1-429.json", http.StatusTooManyRequests, integration.CodeUpstreamRateLimited, 429},
		{"not JSON, HTTP 500", "daily-latin1.json", http.StatusInternalServerError, integration.CodeUpstreamStatus, 500},
		{"not an envelope", "daily-utf8.json", http.StatusOK, integration.CodeInvalidResponse, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.step1, u.status = tt.fixture, tt.status
			a := u.aemet()
			_, err := a.Fetch(context.Background(), card(t, a, "11012"), env())
			var e *integration.Error
			if !errors.As(err, &e) || e.Code != tt.code || e.Status != tt.upstream {
				t.Fatalf("err = %v, want %s (%d)", err, tt.code, tt.upstream)
			}
			if _, paths := u.seen(); len(paths) != 1 {
				t.Errorf("requests = %v, want step 1 only", paths)
			}
		})
	}
}

func TestDatosOnlyOnTheAPIHost(t *testing.T) {
	var foreign []string
	var mu sync.Mutex
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, r.URL.Path)
		mu.Unlock()
	}))
	defer other.Close()
	for _, datos := range []string{
		other.URL + "/opendata/sh/a1b2c3d4",
		strings.Replace(other.URL, "http:", "https:", 1) + "/x",
		"//elsewhere.example/x",
		"",
	} {
		u := newUpstream(t)
		u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"estado": 200, "datos": datos})
		})
		a := u.aemet()
		if _, err := a.Fetch(context.Background(), card(t, a, "11012"), env()); code(err) != integration.CodeInvalidResponse {
			t.Errorf("datos %q: err = %v, want invalid_response", datos, err)
		}
	}
	if len(foreign) != 0 {
		t.Errorf("foreign host contacted: %v", foreign)
	}
}

func TestStep2Errors(t *testing.T) {
	u := newUpstream(t)
	u.daily = "step1-404.json" // an object, not the forecast array
	a := u.aemet()
	if _, err := a.Fetch(context.Background(), card(t, a, "11012"), env()); code(err) != integration.CodeInvalidResponse {
		t.Errorf("err = %v, want invalid_response", err)
	}
	big := newUpstream(t)
	big.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/opendata/api/") {
			_ = json.NewEncoder(w).Encode(map[string]any{"estado": 200, "datos": big.srv.URL + "/opendata/sh/x"})
			return
		}
		_, _ = w.Write([]byte("[" + strings.Repeat(" ", maxBodyBytes) + "]"))
	})
	a = big.aemet()
	if _, err := a.Fetch(context.Background(), card(t, a, "11012"), env()); code(err) != integration.CodeInvalidResponse {
		t.Errorf("large body: err = %v, want invalid_response", err)
	}
}

func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	a := u.aemet()
	if err := a.TestConnection(context.Background(), integration.Connection{}, env()); err != nil {
		t.Fatal(err)
	}
	if _, paths := u.seen(); !reflect.DeepEqual(paths, []string{"/opendata" + dailyPath + testMunicipality}) {
		t.Errorf("paths = %v, want step 1 for %s only", paths, testMunicipality)
	}
	u.step1, u.status = "step1-401.json", http.StatusUnauthorized
	if err := a.TestConnection(context.Background(), integration.Connection{}, env()); code(err) != integration.CodeUpstreamUnauthorized {
		t.Errorf("err = %v, want upstream_unauthorized", err)
	}
}

func TestConditions(t *testing.T) {
	want := map[string]string{
		"11": "clear", "11n": "clear",
		"12": "partly-cloudy", "13": "partly-cloudy", "17": "partly-cloudy", "17n": "partly-cloudy",
		"14": "cloudy", "15": "cloudy", "16": "overcast",
		"81": "fog", "82": "fog", "83": "fog",
		"": "unknown", "99": "unknown", "abc": "unknown", "n": "unknown",
	}
	for c := 23; c <= 26; c++ {
		want[strconv.Itoa(c)] = "rain"
	}
	for c := 43; c <= 46; c++ {
		want[strconv.Itoa(c)] = "drizzle"
	}
	for _, r := range [][2]int{{33, 36}, {71, 74}} {
		for c := r[0]; c <= r[1]; c++ {
			want[strconv.Itoa(c)] = "snow"
		}
	}
	for _, r := range [][2]int{{51, 54}, {61, 64}} {
		for c := r[0]; c <= r[1]; c++ {
			want[strconv.Itoa(c)] = "thunderstorm"
			want[strconv.Itoa(c)+"n"] = "thunderstorm"
		}
	}
	for code, cond := range want {
		if got := condition(code); got != cond {
			t.Errorf("condition(%q) = %q, want %q", code, got, cond)
		}
	}
}
