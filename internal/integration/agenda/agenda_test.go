package agenda

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/calendar"
	"github.com/juanfranem/navidock/internal/integration/homeassistant"
	"github.com/juanfranem/navidock/internal/integration/lidarr"
	"github.com/juanfranem/navidock/internal/integration/radarr"
	"github.com/juanfranem/navidock/internal/integration/sonarr"
)

var now = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

const (
	haToken  = "ha-token-for-tests"
	icalPath = "/private-token-9f3/basic.ics"
	ics      = "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:20261210T100000Z\nSUMMARY:Dentist\nLOCATION:Clinic\nEND:VEVENT\n" +
		"BEGIN:VEVENT\nDTSTART;VALUE=DATE:20261211\nSUMMARY:Holiday\nEND:VEVENT\nEND:VCALENDAR\n"
)

// fake is one upstream that records its requests and can be made to fail.
type fake struct {
	*httptest.Server
	mu     sync.Mutex
	reqs   []*http.Request
	status int
	body   string
}

func newFake(t *testing.T, h func(w http.ResponseWriter, r *http.Request)) *fake {
	t.Helper()
	f := &fake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reqs = append(f.reqs, r.Clone(context.Background()))
		status, body := f.status, f.body
		f.mu.Unlock()
		switch {
		case status != 0:
			w.WriteHeader(status)
		case body != "":
			_, _ = w.Write([]byte(body))
		default:
			h(w, r)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fake) set(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.body = status, body
}

func (f *fake) requests() []*http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.reqs)
}

func file(t *testing.T, parts ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(append([]string{".."}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type secretMap map[string]integration.Secret

func (s secretMap) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func origin(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := integration.Origin(u)
	if !ok {
		t.Fatal(raw)
	}
	return o
}

type rig struct {
	ical, sonarr, radarr, ha *fake
	fetcher                  *integration.Fetcher
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{}
	r.ical = newFake(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/calendar")
		_, _ = w.Write([]byte(ics))
	})
	arrFake := func(id string) *fake {
		return newFake(t, func(w http.ResponseWriter, req *http.Request) {
			if req.Header.Get("X-Api-Key") != "key-of-"+id {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(file(t, id, "testdata", "calendar.json")))
		})
	}
	r.sonarr, r.radarr = arrFake("sonarr"), arrFake("radarr")
	r.ha = newFake(t, func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "Bearer "+haToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(req.URL.Path, "/api/calendars/calendar.") {
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write([]byte(file(t, "homeassistant", "testdata", "calendar-events.json")))
	})
	reg, err := integration.NewRegistry(calendar.New(), sonarr.New(), radarr.New(), lidarr.New(), homeassistant.New(), New())
	if err != nil {
		t.Fatal(err)
	}
	secrets := secretMap{
		"c-ical":   {Integration: "calendar", In: integration.SecretInAddress, Value: r.ical.URL + icalPath, Rev: "r1"},
		"c-sonarr": {Integration: "sonarr", Origin: origin(t, r.sonarr.URL), Value: "key-of-sonarr", Rev: "r1"},
		"c-radarr": {Integration: "radarr", Origin: origin(t, r.radarr.URL), Value: "key-of-radarr", Rev: "r1"},
		"c-ha":     {Integration: "homeassistant", Origin: origin(t, r.ha.URL), Value: haToken, Rev: "r1"},
	}
	r.fetcher = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: secrets, Now: func() time.Time { return now }})
	return r
}

// card is what the host builds for a card with the named sources.
func (r *rig) card(options string, sources ...string) integration.Card {
	conns := map[string]integration.Connection{}
	for _, s := range sources {
		switch s {
		case "calendar":
			conns[s] = integration.Connection{ID: "c-ical", Name: "Family", Integration: "calendar", Options: json.RawMessage(`{}`), SecretRev: "r1"}
		case "sonarr":
			conns[s] = integration.Connection{ID: "c-sonarr", Name: "S", Integration: "sonarr", Origin: origin2(r.sonarr), SecretRev: "r1", Options: urlOpts(r.sonarr)}
		case "radarr":
			conns[s] = integration.Connection{ID: "c-radarr", Name: "R", Integration: "radarr", Origin: origin2(r.radarr), SecretRev: "r1", Options: urlOpts(r.radarr)}
		case "homeassistant":
			conns[s] = integration.Connection{ID: "c-ha", Name: "H", Integration: "homeassistant", Origin: origin2(r.ha), SecretRev: "r1", Options: urlOpts(r.ha)}
		}
	}
	return integration.Card{Type: "agenda.events", Options: json.RawMessage(options), Connections: conns}
}

func origin2(f *fake) string {
	u, _ := url.Parse(f.URL)
	o, _ := integration.Origin(u)
	return o
}

func urlOpts(f *fake) json.RawMessage { return json.RawMessage(`{"url":"` + f.URL + `"}`) }

func (r *rig) fetch(t *testing.T, c integration.Card) integration.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	res, ok := r.fetcher.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return res
}

type row struct{ Title, TitleKey, URL, Source, Time, TimeStyle, Level string }

func rowsOf(t *testing.T, res integration.Result) []row {
	t.Helper()
	if res.Error != nil || res.Value == nil {
		t.Fatalf("result: %+v", res)
	}
	var d struct{ Items []row }
	if err := json.Unmarshal(res.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func brief(rs []row) []string {
	var out []string
	for _, r := range rs {
		out = append(out, strings.TrimSpace(r.Level+" "+r.Time+" "+r.Title)+" | "+r.Source)
	}
	return out
}

const all = `{"calendar":"c-ical","sonarr":"c-sonarr","radarr":"c-radarr","homeassistant":"c-ha","haCalendars":["calendar.family"],"timeZone":"Europe/Madrid","limit":50}`

var allSources = []string{"calendar", "sonarr", "radarr", "homeassistant"}

func TestManifest(t *testing.T) {
	m := New().Manifest()
	if err := integration.CheckManifest(m, integration.CheckOptions{RequireLocales: []string{"en", "es"}, Views: integration.Views()}); err != nil {
		t.Fatal(err)
	}
	if m.ID != "agenda" || m.Connection != nil || !m.Private || m.Category != integration.CategoryInfo || len(m.Cards) != 1 {
		t.Fatalf("manifest %+v", m)
	}
	c := m.Cards[0]
	if c.Type != "agenda.events" || c.View != "list" || !c.Stat || c.TTL != 10*time.Minute || c.W != 2 || c.H != 3 {
		t.Fatalf("card %+v", c)
	}
	var keys []string
	for _, f := range c.Fields {
		keys = append(keys, f.Key)
		if f.Type == integration.FieldConnection && (f.Required || f.Integration == "") {
			t.Errorf("field %+v", f)
		}
	}
	if got := strings.Join(keys, ","); got != "calendar,sonarr,radarr,lidarr,homeassistant,haCalendars,days,limit,timeZone" {
		t.Fatalf("fields %s", got)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"agenda", "calendarKey", "calendarDown", "sonarrKey", "sonarrDown", "radarrKey", "radarrDown",
			"lidarrKey", "lidarrDown", "homeassistantKey", "homeassistantDown", "untitled", "days", "limit", "timeZone", "haCalendars"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s text %q missing", loc, k)
			}
		}
	}
}

func TestValidateOptions(t *testing.T) {
	tests := []struct {
		name, options string
		want          []string
	}{
		{"ical alone", `{"calendar":"a"}`, nil},
		{"arr alone", `{"radarr":"a"}`, nil},
		{"nothing chosen", `{}`, []string{"x.calendar", "x.sonarr", "x.radarr", "x.lidarr", "x.homeassistant"}},
		{"blank is not chosen", `{"sonarr":" "}`, []string{"x.calendar", "x.sonarr", "x.radarr", "x.lidarr", "x.homeassistant"}},
		{"home assistant needs entities", `{"homeassistant":"a"}`, []string{"x.haCalendars"}},
		{"entities need home assistant", `{"calendar":"a","haCalendars":["calendar.family"]}`, []string{"x.homeassistant"}},
		{"home assistant with calendar", `{"homeassistant":"a","haCalendars":["calendar.family"]}`, nil},
		{"bad entity", `{"homeassistant":"a","haCalendars":["calendar.family","sensor.x"]}`, []string{"x.haCalendars[1]"}},
		{"not an object", `[]`, []string{"x"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, p := range New().ValidateOptions("agenda.events", json.RawMessage(tc.options), "x") {
				got = append(got, p.Path)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("paths = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMergedValue(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(all, allSources...))
	got := brief(rowsOf(t, res))
	want := []string{
		"2026-12-09T01:00:00Z Harbor Lights | Sonarr · S02E06 · Low Tide",
		"2026-12-09T00:00:00Z Paper Harbor (2026) | Radarr",
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("missing %q in %v", w, got)
		}
	}
	rs := rowsOf(t, res)
	// The two Dentist rows are the Home Assistant and the iCal ones, in that
	// order (09:00Z before 10:00Z), and the all-day ones use the day style.
	var times []string
	for _, x := range rs {
		times = append(times, x.Time)
	}
	if !slices.IsSorted(times) {
		t.Errorf("not sorted by time: %v", times)
	}
	find := func(title, srcPrefix string) row {
		for _, x := range rs {
			if x.Title == title && strings.HasPrefix(x.Source, srcPrefix) {
				return x
			}
		}
		t.Fatalf("no %q from %q in %v", title, srcPrefix, brief(rs))
		return row{}
	}
	if x := find("Dentist", "Family"); x.Time != "2026-12-10T10:00:00Z" || x.TimeStyle != "dayTime" || x.Source != "Family · Clinic" {
		t.Errorf("iCal row %+v", x)
	}
	if x := find("Holiday", "Family"); x.Time != "2026-12-11T00:00:00Z" || x.TimeStyle != "day" {
		t.Errorf("iCal all-day row %+v", x)
	}
	if x := find("Dentist", "Home Assistant"); x.Time != "2026-12-10T09:00:00Z" || x.Source != "Home Assistant · Clinic Norte" {
		t.Errorf("Home Assistant row %+v", x)
	}
	if x := find("Bin day", "Home Assistant"); x.Time != "2026-12-12T00:00:00Z" || x.TimeStyle != "day" || x.Source != "Home Assistant" {
		t.Errorf("Home Assistant all-day row %+v", x)
	}
	if res.Value.Stat == nil || res.Value.Stat.Value != strconv.Itoa(len(rs)) {
		t.Errorf("stat %+v for %d rows", res.Value.Stat, len(rs))
	}

	// Each upstream got its own credential only, and the Home Assistant one the window.
	for _, q := range r.sonarr.requests() {
		if q.Header.Get("X-Api-Key") != "key-of-sonarr" || q.Header.Get("Authorization") != "" {
			t.Errorf("sonarr request headers %v", q.Header)
		}
	}
	for _, q := range r.ha.requests() {
		if q.Header.Get("Authorization") != "Bearer "+haToken || q.Header.Get("X-Api-Key") != "" {
			t.Errorf("home assistant request headers %v", q.Header)
		}
		if q.URL.Path != "/api/calendars/calendar.family" || q.URL.Query().Get("start") != "2026-12-08T10:00:00Z" ||
			q.URL.Query().Get("end") != "2026-12-15T10:00:00Z" {
			t.Errorf("home assistant request %s", q.URL.RequestURI())
		}
	}
	for _, q := range r.ical.requests() {
		if q.URL.Path != icalPath || q.Header.Get("Authorization") != "" || q.Header.Get("X-Api-Key") != "" {
			t.Errorf("ical request %s %v", q.URL.Path, q.Header)
		}
	}
}

func TestEmptyFieldsGetNoRequests(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(`{"calendar":"c-ical","timeZone":"Europe/Madrid"}`, "calendar"))
	rs := rowsOf(t, res)
	if len(rs) != 2 {
		t.Fatalf("rows %v", brief(rs))
	}
	for name, f := range map[string]*fake{"sonarr": r.sonarr, "radarr": r.radarr, "home assistant": r.ha} {
		if n := len(f.requests()); n != 0 {
			t.Errorf("%s got %d requests", name, n)
		}
	}
}

func TestLimitCutsEventsNotWarnings(t *testing.T) {
	r := newRig(t)
	r.ha.set(500, "")
	res := r.fetch(t, r.card(`{"calendar":"c-ical","homeassistant":"c-ha","haCalendars":["calendar.family"],"limit":1,"timeZone":"Europe/Madrid"}`, "calendar", "homeassistant"))
	rs := rowsOf(t, res)
	if len(rs) != 2 || rs[0].Level != "warning" || rs[1].Title != "Dentist" {
		t.Fatalf("rows %v", brief(rs))
	}
	if res.Value.Stat.Value != "2" {
		t.Errorf("stat %+v counts events in the window, not rows", res.Value.Stat)
	}
}

func TestSourceDown(t *testing.T) {
	tests := []struct {
		name       string
		breakIt    func(r *rig)
		wantTitle  string
		wantKey    string
		wantSource string
	}{
		{"ical 404", func(r *rig) { r.ical.set(404, "") }, "Calendar: check the address", "calendarKey", ""},
		{"ical 500", func(r *rig) { r.ical.set(500, "") }, "Calendar did not answer", "calendarDown", ""},
		{"sonarr 401", func(r *rig) { r.sonarr.set(401, "") }, "Sonarr: check the API key", "sonarrKey", ""},
		{"radarr 500", func(r *rig) { r.radarr.set(500, "") }, "Radarr did not answer", "radarrDown", ""},
		{"radarr broken json", func(r *rig) { r.radarr.set(0, "{not json") }, "Radarr did not answer", "radarrDown", ""},
		{"home assistant 401", func(r *rig) { r.ha.set(401, "") }, "Home Assistant: check the access token", "homeassistantKey", ""},
		{"home assistant 500", func(r *rig) { r.ha.set(500, "") }, "Home Assistant did not answer", "homeassistantDown", ""},
		{"home assistant broken json", func(r *rig) { r.ha.set(0, "oops") }, "Home Assistant did not answer", "homeassistantDown", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			tc.breakIt(r)
			rs := rowsOf(t, r.fetch(t, r.card(all, allSources...)))
			if len(rs) < 2 || rs[0].Level != "warning" || rs[0].Title != tc.wantTitle || rs[0].TitleKey != tc.wantKey {
				t.Fatalf("first row %+v in %v", rs[0], brief(rs))
			}
			if rs[1].Level == "warning" {
				t.Errorf("more than one warning: %v", brief(rs))
			}
			if strings.Contains(rs[0].Title+rs[0].Source, "not json") || strings.Contains(rs[0].Title, haToken) {
				t.Errorf("upstream text in warning %+v", rs[0])
			}
		})
	}
}

func TestAllSourcesDown(t *testing.T) {
	r := newRig(t)
	r.ical.set(500, "")
	r.sonarr.set(401, "")
	res := r.fetch(t, r.card(`{"calendar":"c-ical","sonarr":"c-sonarr"}`, "calendar", "sonarr"))
	if res.Value != nil || res.Error == nil {
		t.Fatalf("result %+v", res)
	}
	// The first source in field order decides: the calendar's server error.
	if res.Error.Code != integration.CodeUpstreamStatus {
		t.Errorf("error %+v", res.Error)
	}
}

func TestMissingSecretIsAWarning(t *testing.T) {
	r := newRig(t)
	c := r.card(all, allSources...)
	h := c.Connections["homeassistant"]
	h.ID = "c-missing"
	c.Connections["homeassistant"] = h
	rs := rowsOf(t, r.fetch(t, c))
	if rs[0].TitleKey != "homeassistantKey" || rs[0].Level != "warning" {
		t.Errorf("rows %v", brief(rs))
	}
}

// A late evening event west of UTC is the day before its UTC date: it sorts
// before the all-day event of the next local day and survives the limit.
func TestOrderUsesTheZoneDay(t *testing.T) {
	r := newRig(t)
	r.ha.set(0, `[
	  {"summary":"All day","start":{"date":"2026-12-11"},"end":{"date":"2026-12-12"}},
	  {"summary":"Late","start":{"dateTime":"2026-12-10T20:00:00-05:00"},"end":{"dateTime":"2026-12-10T21:00:00-05:00"}}
	]`)
	opts := `{"homeassistant":"c-ha","haCalendars":["calendar.family"],"timeZone":"America/New_York","limit":1}`
	rs := rowsOf(t, r.fetch(t, r.card(opts, "homeassistant")))
	if len(rs) != 1 || rs[0].Title != "Late" {
		t.Fatalf("rows %v", brief(rs))
	}
}

func TestNoClientForIsNotConfigured(t *testing.T) {
	var o options
	conn := integration.Connection{ID: "c-ha", Integration: "homeassistant"}
	res := read(t.Context(), source{key: "homeassistant"}, conn, integration.Env{}, o, time.UTC, now, now)
	var e *integration.Error
	if !errors.As(res.err, &e) || e.Code != integration.CodeNotConfigured {
		t.Fatalf("err %v", res.err)
	}
}
