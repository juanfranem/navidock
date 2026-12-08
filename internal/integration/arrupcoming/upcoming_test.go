package arrupcoming

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/lidarr"
	"github.com/juanfranem/navidock/internal/integration/radarr"
	"github.com/juanfranem/navidock/internal/integration/sonarr"
)

var now = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

// app describes one fake \*arr server.
type app struct {
	id, name, api string
	fixture       string
	include       string // the query parameter asking for the embedded series/artist
	key           string
	// status, when not 0, is what every request gets instead of the fixture.
	status int
	body   string // replaces the fixture when set
	// redirect, when set, is where a request with the right key is sent.
	redirect string

	mu   sync.Mutex
	reqs []*http.Request
	*httptest.Server
}

func newApp(t *testing.T, id, name, api, fixture, include string) *app {
	t.Helper()
	a := &app{id: id, name: name, api: api, fixture: fixture, include: include, key: "key-of-" + id}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.reqs = append(a.reqs, r.Clone(context.Background()))
		status, body, redirect := a.status, a.body, a.redirect
		a.mu.Unlock()
		if r.Header.Get("X-Api-Key") != a.key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if redirect != "" {
			http.Redirect(w, r, redirect+r.URL.RequestURI(), http.StatusFound)
			return
		}
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		if r.URL.Path != "/"+a.api+"/calendar" {
			http.NotFound(w, r)
			return
		}
		if body == "" {
			raw, err := os.ReadFile("../" + a.id + "/testdata/" + a.fixture)
			if err != nil {
				t.Error(err)
			}
			body = string(raw)
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(a.Close)
	return a
}

func (a *app) requests() []*http.Request {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]*http.Request(nil), a.reqs...)
}

func (a *app) set(status int, body string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.status, a.body = status, body
}

type secretMap map[string]integration.Secret

func (s secretMap) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func origin(t *testing.T, raw string) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := integration.Origin(req.URL)
	if !ok {
		t.Fatal(raw)
	}
	return o
}

type rig struct {
	sonarr, radarr, lidarr *app
	fetcher                *integration.Fetcher
	secrets                secretMap
	reg                    *integration.Registry
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{
		sonarr: newApp(t, "sonarr", "Sonarr", "api/v3", "calendar.json", "includeSeries"),
		radarr: newApp(t, "radarr", "Radarr", "api/v3", "calendar.json", ""),
		lidarr: newApp(t, "lidarr", "Lidarr", "api/v1", "calendar.json", "includeArtist"),
	}
	reg, err := integration.NewRegistry(sonarr.New(), radarr.New(), lidarr.New(), New())
	if err != nil {
		t.Fatal(err)
	}
	r.reg = reg
	r.secrets = secretMap{}
	for _, a := range []*app{r.sonarr, r.radarr, r.lidarr} {
		r.secrets["c-"+a.id] = integration.Secret{Integration: a.id, Origin: origin(t, a.URL), Value: a.key, Rev: "r1"}
	}
	r.fetcher = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.secrets, Now: func() time.Time { return now }})
	return r
}

// card is what the host builds for a card with the apps in chosen.
func (r *rig) card(t *testing.T, options string, chosen ...*app) integration.Card {
	t.Helper()
	conns := map[string]integration.Connection{}
	for _, a := range chosen {
		conns[a.id] = integration.Connection{
			ID: "c-" + a.id, Integration: a.id, Origin: origin(t, a.URL), SecretRev: "r1",
			Options: json.RawMessage(`{"url":"` + a.URL + `"}`),
		}
	}
	return integration.Card{Type: "arr.upcoming", Options: json.RawMessage(options), Connections: conns}
}

func (r *rig) fetch(t *testing.T, card integration.Card) integration.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	res, ok := r.fetcher.Start(card).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return res
}

type row struct {
	Title, TitleKey, URL, Source, Time, Level string
}

func rows(t *testing.T, v *integration.Value) []row {
	t.Helper()
	if v == nil {
		t.Fatal("no value")
	}
	var d struct{ Items []row }
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func brief(its []row) []string {
	var out []string
	for _, it := range its {
		out = append(out, it.Time+" "+it.Title+" | "+it.Source)
	}
	return out
}

const allOptions = `{"sonarr":"c-sonarr","radarr":"c-radarr","lidarr":"c-lidarr"}`

func TestManifest(t *testing.T) {
	m := New().Manifest()
	if err := integration.CheckManifest(m, integration.CheckOptions{RequireLocales: []string{"en", "es"}, Views: integration.Views()}); err != nil {
		t.Fatal(err)
	}
	if m.ID != "arr" || m.Connection != nil || len(m.Cards) != 1 {
		t.Fatalf("manifest %+v", m)
	}
	c := m.Cards[0]
	if c.Type != "arr.upcoming" || c.View != "list" || !c.Stat || c.TTL != 10*time.Minute || c.W != 2 || c.H != 2 {
		t.Fatalf("card %+v", c)
	}
	var keys []string
	for _, f := range c.Fields {
		keys = append(keys, f.Key)
		switch f.Key {
		case "sonarr", "radarr", "lidarr":
			if f.Type != integration.FieldConnection || f.Integration != f.Key || f.Required {
				t.Errorf("field %+v", f)
			}
		case "days":
			if *f.Min != 1 || *f.Max != 30 || string(f.Default) != "7" {
				t.Errorf("days %+v", f)
			}
		case "limit":
			if *f.Min != 1 || *f.Max != 50 || string(f.Default) != "10" {
				t.Errorf("limit %+v", f)
			}
		}
	}
	if strings.Join(keys, ",") != "sonarr,radarr,lidarr,days,limit" {
		t.Fatalf("fields %v", keys)
	}
	// The card is a built-in of the real list and sits with the apps it reads.
	if _, err := integration.NewRegistry(sonarr.New(), radarr.New(), lidarr.New(), New()); err != nil {
		t.Fatal(err)
	}
	// Every text of the failed-app rows exists in both languages.
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"sonarrDown", "radarrDown", "lidarrDown", "sonarrKey", "radarrKey", "lidarrKey", "days", "limit", "sonarr", "radarr", "lidarr", "upcoming"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s text %q missing", loc, k)
			}
		}
	}
}

func TestOptionsNeedAtLeastOneApp(t *testing.T) {
	for opts, want := range map[string][]integration.Problem{
		`{}`:                        {{Path: "options.sonarr", Code: "required"}, {Path: "options.radarr", Code: "required"}, {Path: "options.lidarr", Code: "required"}},
		`{"days":3}`:                {{Path: "options.sonarr", Code: "required"}, {Path: "options.radarr", Code: "required"}, {Path: "options.lidarr", Code: "required"}},
		`{"radarr":"c1"}`:           nil,
		`{"lidarr":"c1","limit":5}`: nil,
	} {
		spec := New().Manifest().Cards[0]
		got := integration.CheckCardOptions(spec, New(), json.RawMessage(opts), "options")
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: problems %v, want %v", opts, got, want)
		}
	}
}

func TestMergesTheThreeCalendars(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(t, allOptions, r.sonarr, r.radarr, r.lidarr))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	want := []string{
		"2026-12-09T00:00:00Z Low Tide Live | Lidarr · Copper Choir",
		"2026-12-09T00:00:00Z Paper Harbor (2026) | Radarr",
		"2026-12-09T01:00:00Z Harbor Lights | Sonarr · S02E06 · Low Tide",
		"2026-12-10T00:00:00Z Lantern Bay (2026) | Radarr",
		"2026-12-10T02:00:00Z Paper Planets | Sonarr · S03E04 · Orbit",
		"2026-12-11T00:00:00Z Harbor Songs II | Lidarr · The Lanterns",
		"2026-12-11T00:00:00Z The Last Orchard (2025) | Radarr",
		"2026-12-11T18:00:00Z Behind the Waves | Sonarr · S00E03",
		"2026-12-12T00:00:00Z Untitled Sessions | Lidarr",
		"2026-12-12T20:00:00Z Glass Orchard | Sonarr · S01E01 · Seedlings",
	}
	got := rows(t, res.Value)
	if fmt.Sprint(brief(got)) != fmt.Sprint(want) {
		t.Fatalf("items:\n%s\nwant:\n%s", strings.Join(brief(got), "\n"), strings.Join(want, "\n"))
	}
	// 11 items in the window, 10 shown: the stat counts before the cut.
	if res.Value.Stat == nil || res.Value.Stat.Value != "11" || res.Value.Stat.Label != "" {
		t.Fatalf("stat %+v", res.Value.Stat)
	}
	// Each item keeps the link of the app's own calendar card.
	byTitle := map[string]string{}
	for _, it := range got {
		byTitle[it.Title] = it.URL
	}
	for title, want := range map[string]string{
		"Harbor Lights":      r.sonarr.URL + "/series/harbor-lights",
		"Lantern Bay (2026)": r.radarr.URL + "/movie/915001",
		"Harbor Songs II":    r.lidarr.URL + "/artist/0f1e2d3c-4b5a-4968-8776-a5b4c3d2e1f0",
		"Untitled Sessions":  "",
	} {
		if byTitle[title] != want {
			t.Errorf("%s links to %q, want %q", title, byTitle[title], want)
		}
	}
	// One GET per app on its own API root, the right window, only its own key.
	for _, a := range []*app{r.sonarr, r.radarr, r.lidarr} {
		reqs := a.requests()
		if len(reqs) != 1 {
			t.Fatalf("%s got %d requests", a.name, len(reqs))
		}
		q := reqs[0].URL.Query()
		if reqs[0].Method != http.MethodGet || reqs[0].URL.Path != "/"+a.api+"/calendar" ||
			q.Get("start") != "2026-12-08T10:00:00Z" || q.Get("end") != "2026-12-15T10:00:00Z" || q.Get("unmonitored") != "false" ||
			(a.include != "" && q.Get(a.include) != "true") || reqs[0].Header.Get("X-Api-Key") != a.key {
			t.Errorf("%s request %s %s key %q", a.name, reqs[0].Method, reqs[0].URL, reqs[0].Header.Get("X-Api-Key"))
		}
		if reqs[0].URL.Query().Get("includeSeries") != "" && a.id != "sonarr" {
			t.Errorf("%s asked for includeSeries", a.name)
		}
	}
}

func TestChoosesTheAppsAndTheWindow(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(t, `{"radarr":"c-radarr","days":2,"limit":2}`, r.radarr))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	// Nothing is sent to an app whose field is empty.
	if len(r.sonarr.requests())+len(r.lidarr.requests()) != 0 {
		t.Fatal("a request went to an app that was not chosen")
	}
	reqs := r.radarr.requests()
	if len(reqs) != 1 || reqs[0].URL.Query().Get("end") != "2026-12-10T10:00:00Z" {
		t.Fatalf("radarr requests %v", reqs)
	}
	for _, it := range rows(t, res.Value) {
		if it.Source != "Radarr" {
			t.Errorf("item %+v", it)
		}
	}
}

func TestLimitCutsAfterTheMerge(t *testing.T) {
	r := newRig(t)
	res := r.fetch(t, r.card(t, `{"sonarr":"c-sonarr","radarr":"c-radarr","lidarr":"c-lidarr","limit":3}`, r.sonarr, r.radarr, r.lidarr))
	got := rows(t, res.Value)
	if len(got) != 3 || got[2].Title != "Harbor Lights" || res.Value.Stat.Value != "11" {
		t.Fatalf("items %v stat %+v", brief(got), res.Value.Stat)
	}
}

func TestEachServerSeesOnlyItsOwnKey(t *testing.T) {
	r := newRig(t)
	// The fixed keys differ per app: a request carrying another app's key gets
	// 401 from the fake, so any mix-up shows as a warning row.
	res := r.fetch(t, r.card(t, allOptions, r.sonarr, r.radarr, r.lidarr))
	for _, it := range rows(t, res.Value) {
		if it.Level != "" {
			t.Fatalf("warning row %+v: a server got the wrong key", it)
		}
	}
	for _, a := range []*app{r.sonarr, r.radarr, r.lidarr} {
		for _, req := range a.requests() {
			if got := req.Header.Get("X-Api-Key"); got != a.key {
				t.Errorf("%s got key %q", a.name, got)
			}
		}
	}
}

// A redirect from one app to another app's origin carries no key.
func TestARedirectToAnotherAppCarriesNoKey(t *testing.T) {
	r := newRig(t)
	r.sonarr.mu.Lock()
	r.sonarr.redirect = r.radarr.URL
	r.sonarr.mu.Unlock()
	res := r.fetch(t, r.card(t, `{"sonarr":"c-sonarr"}`, r.sonarr))
	// The only chosen app failed (radarr's fake refused the keyless request).
	if res.Error == nil {
		t.Fatalf("result %+v", res)
	}
	reqs := r.radarr.requests()
	if len(reqs) == 0 {
		t.Fatal("the redirect was not followed")
	}
	for _, req := range reqs {
		if got := req.Header.Get("X-Api-Key"); got != "" {
			t.Errorf("the other app got key %q through a redirect", got)
		}
	}
}

func TestOneAppDown(t *testing.T) {
	cases := []struct {
		name   string
		break_ func(r *rig)
		key    string // expected titleKey of the warning row
	}{
		{"401", func(r *rig) { r.radarr.set(http.StatusUnauthorized, "") }, "radarrKey"},
		{"500", func(r *rig) { r.radarr.set(http.StatusInternalServerError, "") }, "radarrDown"},
		{"broken JSON", func(r *rig) { r.radarr.set(0, "{not json") }, "radarrDown"},
		{"not an array", func(r *rig) { r.radarr.set(0, `{"a":1}`) }, "radarrDown"},
		{"no usable secret", func(r *rig) {
			s := r.secrets["c-radarr"]
			s.Origin = "http://moved.example"
			r.secrets["c-radarr"] = s
		}, "radarrKey"},
		{"no secret at all", func(r *rig) { delete(r.secrets, "c-radarr") }, "radarrKey"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.break_(r)
			res := r.fetch(t, r.card(t, allOptions, r.sonarr, r.radarr, r.lidarr))
			if res.Error != nil {
				t.Fatalf("error %+v", res.Error)
			}
			v := *res.Value
			got := rows(t, &v)
			warn := got[0]
			if warn.TitleKey != tt.key || warn.Level != "warning" || warn.Time != "" || warn.URL != "" || warn.Title == "" {
				t.Fatalf("first row %+v", warn)
			}
			for _, it := range got[1:] {
				if it.Level != "" || it.Source == "Radarr" {
					t.Errorf("row %+v", it)
				}
			}
			// The failed row is not counted: Sonarr 4 + Lidarr 3.
			if v.Stat == nil || v.Stat.Value != "7" || len(got) != 8 {
				t.Fatalf("stat %+v, %d rows", v.Stat, len(got))
			}
			if strings.HasPrefix(tt.name, "no ") {
				if n := len(r.radarr.requests()); n != 0 {
					t.Fatalf("%d requests sent to an app without a usable secret", n)
				}
			}
		})
	}
}

func TestTimeoutIsAWarningRow(t *testing.T) {
	r := newRig(t)
	slow := &http.Client{Timeout: 50 * time.Millisecond}
	block := make(chan struct{})
	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { <-block }))
	t.Cleanup(hung.Close)
	t.Cleanup(func() { close(block) })
	clients := map[string]*http.Client{"radarr": slow}
	// Radarr's connection points at the hung server.
	card := r.card(t, allOptions, r.sonarr, r.radarr, r.lidarr)
	conn := card.Connections["radarr"]
	conn.Options = json.RawMessage(`{"url":"` + hung.URL + `"}`)
	card.Connections["radarr"] = conn
	env := integration.Env{Now: func() time.Time { return now }, ClientFor: func(key string) (*http.Client, error) {
		if c := clients[key]; c != nil {
			return c, nil
		}
		// the other fakes need their key: add it
		a := map[string]*app{"sonarr": r.sonarr, "lidarr": r.lidarr}[key]
		return &http.Client{Transport: keyed{a.key}}, nil
	}}
	v, err := New().Fetch(t.Context(), card, env)
	if err != nil {
		t.Fatal(err)
	}
	got := rows(t, &v)
	if got[0].TitleKey != "radarrDown" || got[0].Level != "warning" || v.Stat.Value != "7" {
		t.Fatalf("rows %v stat %+v", got, v.Stat)
	}
}

type keyed struct{ key string }

func (k keyed) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Api-Key", k.key)
	return http.DefaultTransport.RoundTrip(r)
}

func TestWarningRowsDoNotCountAgainstTheLimit(t *testing.T) {
	r := newRig(t)
	r.radarr.set(http.StatusInternalServerError, "")
	r.lidarr.set(http.StatusUnauthorized, "")
	res := r.fetch(t, r.card(t, `{"sonarr":"c-sonarr","radarr":"c-radarr","lidarr":"c-lidarr","limit":2}`, r.sonarr, r.radarr, r.lidarr))
	if res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
	got := rows(t, res.Value)
	// two warnings (field order: radarr, lidarr) then the two soonest Sonarr rows.
	if len(got) != 4 || got[0].TitleKey != "radarrDown" || got[1].TitleKey != "lidarrKey" || got[2].Level != "" || got[3].Level != "" {
		t.Fatalf("rows %+v", got)
	}
	if res.Value.Stat.Value != "4" {
		t.Fatalf("stat %+v", res.Value.Stat)
	}
}

func TestEveryChosenAppFailing(t *testing.T) {
	r := newRig(t)
	r.sonarr.set(http.StatusInternalServerError, "")
	r.radarr.set(http.StatusUnauthorized, "")
	res := r.fetch(t, r.card(t, `{"sonarr":"c-sonarr","radarr":"c-radarr"}`, r.sonarr, r.radarr))
	// The error of the first app in field order (sonarr: a 500).
	if res.Error == nil || res.Error.Code != integration.CodeUpstreamStatus || res.Error.Status != 500 || res.Value != nil {
		t.Fatalf("result %+v", res)
	}
	// And a single chosen app that fails is the card's error too.
	r2 := newRig(t)
	r2.lidarr.set(http.StatusUnauthorized, "")
	res = r2.fetch(t, r2.card(t, `{"lidarr":"c-lidarr"}`, r2.lidarr))
	if res.Error == nil || res.Error.Code != integration.CodeUpstreamUnauthorized {
		t.Fatalf("result %+v", res)
	}
}

func TestTheFailedAppsTextIsNeverTheUpstreams(t *testing.T) {
	r := newRig(t)
	r.radarr.set(0, `{"message":"secret internal path /srv/x"}`)
	res := r.fetch(t, r.card(t, allOptions, r.sonarr, r.radarr, r.lidarr))
	raw, _ := json.Marshal(res.Value)
	if strings.Contains(string(raw), "secret internal") || strings.Contains(string(raw), "/srv/x") {
		t.Fatalf("value %s", raw)
	}
}

func TestBadOptionsAreNotConfigured(t *testing.T) {
	r := newRig(t)
	// A field set in the options but with no connection from the host.
	card := r.card(t, `{"sonarr":"c-sonarr"}`)
	res := r.fetch(t, card)
	var e *integration.Error
	_, err := New().Fetch(t.Context(), card, integration.Env{Now: func() time.Time { return now }})
	if !errors.As(err, &e) || e.Code != integration.CodeNotConfigured {
		t.Fatalf("Fetch error %v", err)
	}
	if res.Error == nil {
		t.Fatalf("result %+v", res)
	}
}
