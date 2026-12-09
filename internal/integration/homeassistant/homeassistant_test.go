package homeassistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

// testToken is a made-up long-lived access token (HA tokens are JWTs).
const (
	testToken = "eyJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJuYXZpZG9jay10ZXN0In0.c2lnbmF0dXJlLW5vdC1yZWFs"
	wantAuth  = "Bearer " + testToken
)

// fixtures maps the entity ids the test server knows to their state object.
var fixtures = map[string]string{
	"sensor.living_room_temperature": "sensor-temperature.json",
	"sensor.server_power":            "sensor-power.json",
	"sensor.washer_status":           "sensor-text.json",
	"binary_sensor.front_door":       "binary-door-off.json",
	"binary_sensor.hall_motion":      "binary-motion-on.json",
	"binary_sensor.back_door_lock":   "binary-lock-on.json",
	"light.kitchen":                  "light-on.json",
	"switch.coffee_maker":            "switch-unavailable.json",
	"person.ana":                     "person-not-home.json",
	"person.luis":                    "person-zone.json",
	"lock.front_door":                "lock-jammed.json",
	"cover.garage":                   "cover-opening.json",
	"binary_sensor.bedroom_window":   "unknown-state.json",
	"fan.bedroom":                    "no-friendly-name.json",
	"sensor.broken":                  "malformed.json",
	"sensor.no_state":                "no-state.json",
	"climate.living_room":            "climate-heating.json",
	"climate.bedroom":                "climate-off.json",
	"climate.office":                 "climate-no-current.json",
	"cover.living_blind":             "cover-position.json",
	"cover.bad_blind":                "cover-bad-position.json",
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct {
	method, path, auth, accept string
	// rawURL is path and query as sent, e.g. /api/history/period/…?end_time=…
	rawURL string
}

// upstream is a Home Assistant made of fixtures, also under the /ha
// sub-path. Every request must be a GET with the bearer token; it counts
// the requests in flight.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu       sync.Mutex
	seen     []request
	inflight int
	peak     int
	delay    time.Duration
	// status answers an entity id with that status instead of its fixture.
	status map[string]int
	// body answers an entity id with that body.
	body map[string][]byte
	// api is the GET /api/ answer.
	apiStatus int
	apiBody   []byte
	// onRequest runs for each request, before it is answered.
	onRequest func()
	// cfgStatus and cfgBody answer GET /api/config (200 and config.json by
	// default); histStatus and histBody answer GET /api/history/period/…
	// (404 without a body by default).
	cfgStatus, histStatus int
	cfgBody, histBody     []byte
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, status: map[string]int{}, body: map[string][]byte{}, apiStatus: http.StatusOK, apiBody: fixture(t, "api-running.json"),
		cfgBody: fixture(t, "config.json")}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept"), r.URL.RequestURI()})
	u.inflight++
	u.peak = max(u.peak, u.inflight)
	delay, on := u.delay, u.onRequest
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		u.inflight--
		u.mu.Unlock()
	}()
	if on != nil {
		on()
	}
	time.Sleep(delay)
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("Authorization"); got != wantAuth {
		u.t.Errorf("%s: Authorization = %q, want the bearer token", r.URL.Path, got)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/ha")
	w.Header().Set("Content-Type", "application/json")
	if p == "/api/" {
		u.mu.Lock()
		status, body := u.apiStatus, u.apiBody
		u.mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	}
	if p == "/api/config" || strings.HasPrefix(p, "/api/history/period/") {
		u.mu.Lock()
		status, body := u.cfgStatus, u.cfgBody
		if p != "/api/config" {
			status, body = u.histStatus, u.histBody
		}
		u.mu.Unlock()
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	}
	id, ok := strings.CutPrefix(p, "/api/states/")
	u.mu.Lock()
	status, body := u.status[id], u.body[id]
	u.mu.Unlock()
	name := fixtures[id]
	switch {
	case !ok:
		http.NotFound(w, r)
	case status != 0:
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"error"}`))
	case body != nil:
		_, _ = w.Write(body)
	case name == "":
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Entity not found."}`))
	default:
		_, _ = w.Write(fixture(u.t, name))
	}
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

func (u *upstream) set(f func(u *upstream)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(u)
}

func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func card(t *testing.T, rawURL string, ids ...string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	opts, _ := json.Marshal(map[string]any{"connection": "c1", "entities": ids})
	return integration.Card{Type: "homeassistant.entities", Options: opts, Connection: &c}
}

// withToken stands in for the host's injector in tests that call Fetch
// directly.
type withToken struct{ base http.RoundTripper }

func (k withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", wantAuth)
	return k.base.RoundTrip(r)
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	c.Transport = withToken{c.Transport}
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func code(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func tokenFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "homeassistant", Origin: conn(t, rawURL).Origin, Value: testToken, Rev: "1"}}
}

// fetchThroughHost runs a fetch as the server does: through the Fetcher,
// which injects the token and checks the value.
func fetchThroughHost(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

func rowsOf(t *testing.T, data json.RawMessage) []integration.Entity {
	t.Helper()
	var d integration.EntitiesData
	if err := json.Unmarshal(data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func TestManifestIsValid(t *testing.T) {
	h := New()
	reg, err := integration.NewRegistry(h)
	if err != nil {
		t.Fatal(err)
	}
	m := h.Manifest()
	if m.ID != "homeassistant" || m.Version != "1.1.0" {
		t.Errorf("manifest = %s %s", m.ID, m.Version)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Origin != "" ||
		len(c.Fields) != 1 || c.Fields[0].Key != "url" || c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	wantSecret := integration.SecretSpec{
		LabelKey: "access", HelpKey: "accessHelp", In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer ",
	}
	if c.Secret == nil || *c.Secret != wantSecret {
		t.Errorf("secret = %+v", c.Secret)
	}
	if len(m.Cards) != 2 {
		t.Fatalf("cards = %+v", m.Cards)
	}
	spec := m.Cards[0]
	if spec.Type != "homeassistant.entities" || spec.View != "entities" || !spec.Stat || spec.TTL != 15*time.Second || spec.W != 2 || spec.H != 2 {
		t.Errorf("card = %+v", spec)
	}
	if got, _, _ := reg.Lookup("homeassistant.entities"); got.TTL != 15*time.Second {
		t.Errorf("registry TTL = %v, want 15s", got.TTL)
	}
	fields := map[string]integration.Field{}
	for _, f := range spec.Fields {
		fields[f.Key] = f
	}
	if f := fields["connection"]; f.Type != integration.FieldConnection || !f.Required {
		t.Errorf("connection field = %+v", f)
	}
	if f := fields["entities"]; f.Type != integration.FieldList || f.Items != integration.FieldText || !f.Required ||
		f.MaxItems != 20 || f.MaxLength != 255 {
		t.Errorf("entities field = %+v", f)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"urlHelp", "accessHelp", "entitiesHelp"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
}

func TestValidateOptions(t *testing.T) {
	h := New()
	spec := h.Manifest().Cards[0]
	twenty := make([]string, 21)
	for i := range twenty {
		twenty[i] = fmt.Sprintf("sensor.s%d", i)
	}
	many, _ := json.Marshal(map[string]any{"connection": "c1", "entities": twenty})
	tests := []struct {
		opts string
		want []integration.Problem
	}{
		{`{"connection":"c1","entities":["sensor.living_room_temperature","light.kitchen","binary_sensor.door_2"]}`, nil},
		{`{"connection":"c1","entities":["sensor.ok","Sensor.Upper"]}`, []integration.Problem{{Path: "o.entities[1]", Code: "invalid_format"}}},
		{`{"connection":"c1","entities":["no_domain","sensor.","sensor.a.b","sensor.a b","../api/config"]}`, []integration.Problem{
			{Path: "o.entities[0]", Code: "invalid_format"}, {Path: "o.entities[1]", Code: "invalid_format"},
			{Path: "o.entities[2]", Code: "invalid_format"}, {Path: "o.entities[3]", Code: "invalid_format"},
			{Path: "o.entities[4]", Code: "invalid_format"},
		}},
	}
	for _, tt := range tests {
		if got := integration.CheckCardOptions(spec, h, json.RawMessage(tt.opts), "o"); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: problems = %+v, want %+v", tt.opts, got, tt.want)
		}
	}
	for _, opts := range []string{`{"connection":"c1","entities":[]}`, `{"connection":"c1"}`, `{"entities":["sensor.a"]}`, string(many)} {
		if got := integration.CheckCardOptions(spec, h, json.RawMessage(opts), "o"); len(got) == 0 {
			t.Errorf("%s: accepted", opts)
		}
	}
}

func TestRequests(t *testing.T) {
	for _, path := range []string{"", "/", "/ha", "/ha/?x=1#y"} {
		t.Run(path, func(t *testing.T) {
			u := newUpstream(t)
			raw := u.srv.URL + path
			r := fetchThroughHost(t, card(t, raw, "sensor.living_room_temperature", "light.kitchen"), tokenFor(t, raw))
			if r.Error != nil || r.Value == nil {
				t.Fatalf("result = %+v", r)
			}
			prefix := strings.TrimSuffix(strings.SplitN(path, "?", 2)[0], "/")
			want := []string{prefix + "/api/states/sensor.living_room_temperature", prefix + "/api/states/light.kitchen"}
			reqs := u.requests()
			var got []string
			for _, q := range reqs {
				got = append(got, q.path)
				if q.method != http.MethodGet || q.auth != wantAuth || q.accept != "application/json" {
					t.Errorf("request = %+v", q)
				}
			}
			// Sent in parallel: any order.
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("paths = %q, want %q", got, want)
			}
			if rows := rowsOf(t, r.Value.Data); len(rows) != 2 || rows[0].ID != "sensor.living_room_temperature" || rows[1].ID != "light.kitchen" {
				t.Errorf("rows = %+v", rows)
			}
		})
	}
}

func TestAtMostFourAtATime(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.delay = 30 * time.Millisecond })
	var ids []string
	for id := range fixtures {
		if id != "sensor.broken" && id != "sensor.no_state" {
			ids = append(ids, id)
		}
	}
	for len(ids) < 20 {
		ids = append(ids, fmt.Sprintf("sensor.missing_%d", len(ids)))
	}
	v, err := New().Fetch(context.Background(), card(t, u.srv.URL, ids...), env())
	if err != nil {
		t.Fatal(err)
	}
	rows := rowsOf(t, v.Data)
	for i, r := range rows {
		if r.ID != ids[i] {
			t.Fatalf("row %d = %s, want %s (configured order)", i, r.ID, ids[i])
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	states := 0
	for _, r := range u.seen {
		if strings.Contains(r.path, "/api/states/") {
			states++
		}
	}
	if states != 20 || u.peak > 4 || u.peak < 2 {
		t.Errorf("%d state requests, peak %d in flight; want 20, at most 4", states, u.peak)
	}
}

func TestMapping(t *testing.T) {
	on, off := true, false
	tests := []struct {
		id   string
		want integration.Entity
	}{
		{"sensor.living_room_temperature", integration.Entity{Name: "Living room temperature", Status: "ok", Kind: "sensor",
			State: "21.5", Unit: "°C", Icon: "temperature", ChangedAt: "2026-12-07T09:12:00Z"}},
		{"sensor.server_power", integration.Entity{Name: "Server power", Status: "ok", Kind: "sensor",
			State: "143.27", Unit: "W", Icon: "power", ChangedAt: "2026-12-07T09:13:05Z"}},
		{"sensor.washer_status", integration.Entity{Name: "Washer", Status: "ok", Kind: "sensor",
			State: "Washing", Icon: "generic", ChangedAt: "2026-12-07T08:40:00Z"}},
		{"binary_sensor.front_door", integration.Entity{Name: "Front door", Status: "ok", Kind: "binary", On: &off,
			StateKey: "closed", Icon: "door", ChangedAt: "2026-12-07T07:55:10Z"}},
		{"binary_sensor.hall_motion", integration.Entity{Name: "Hall motion", Status: "ok", Kind: "binary", On: &on,
			StateKey: "detected", Icon: "motion", ChangedAt: "2026-12-07T09:14:02Z"}},
		{"binary_sensor.back_door_lock", integration.Entity{Name: "Back door lock", Status: "ok", Kind: "binary", On: &on,
			StateKey: "unlocked", Icon: "lock", ChangedAt: "2026-12-07T06:30:00Z"}},
		{"light.kitchen", integration.Entity{Name: "Kitchen", Status: "ok", Kind: "toggle", On: &on,
			StateKey: "on", Icon: "light", ChangedAt: "2026-12-07T09:01:00Z"}},
		{"switch.coffee_maker", integration.Entity{Name: "Coffee maker", Status: "unavailable", Kind: "toggle",
			Icon: "switch", ChangedAt: "2026-12-07T05:00:00Z"}},
		{"person.ana", integration.Entity{Name: "Ana", Status: "ok", Kind: "sensor",
			StateKey: "away", Icon: "person", ChangedAt: "2026-12-07T08:05:00Z"}},
		{"person.luis", integration.Entity{Name: "Luis", Status: "ok", Kind: "sensor",
			State: "Work", Icon: "person", ChangedAt: "2026-12-07T08:45:00Z"}},
		{"lock.front_door", integration.Entity{Name: "Front door lock", Status: "ok", Kind: "sensor",
			StateKey: "jammed", Icon: "lock", ChangedAt: "2026-12-07T07:58:00Z"}},
		{"cover.garage", integration.Entity{Name: "Garage door", Status: "ok", Kind: "sensor",
			StateKey: "opening", Icon: "cover", ChangedAt: "2026-12-07T09:14:20Z", Position: ptrI(40)}},
		{"binary_sensor.bedroom_window", integration.Entity{Name: "Bedroom window", Status: "ok", Kind: "binary",
			StateKey: "unknown", Icon: "window", ChangedAt: "2026-12-07T04:00:00Z"}},
		{"fan.bedroom", integration.Entity{Name: "fan.bedroom", Status: "ok", Kind: "toggle", On: &off,
			StateKey: "off", Icon: "fan", ChangedAt: "2026-12-06T23:00:00Z"}},
		{"sensor.gone", integration.Entity{Name: "sensor.gone", Status: "not_found", Kind: "sensor", Icon: "generic"}},
	}
	u := newUpstream(t)
	var ids []string
	for _, tt := range tests {
		ids = append(ids, tt.id)
	}
	v, err := New().Fetch(context.Background(), card(t, u.srv.URL, ids...), env())
	if err != nil {
		t.Fatal(err)
	}
	rows := rowsOf(t, v.Data)
	if len(rows) != len(tests) {
		t.Fatalf("rows = %+v", rows)
	}
	for i, tt := range tests {
		tt.want.ID = tt.id
		if !reflect.DeepEqual(rows[i], tt.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", tt.id, rows[i], tt.want)
		}
	}
	checked, err := integration.CheckValue("entities", true, v)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(checked.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
	}
}

func TestDomainTable(t *testing.T) {
	tests := []struct {
		id, state, class string
		kind, key, raw   string
		on               *bool
		icon             string
	}{
		{"sensor.h", "40", "humidity", "sensor", "", "40", nil, "humidity"},
		{"sensor.m", "40", "moisture", "sensor", "", "40", nil, "humidity"},
		{"sensor.e", "1.2", "energy", "sensor", "", "1.2", nil, "power"},
		{"sensor.v", "230", "voltage", "sensor", "", "230", nil, "power"},
		{"sensor.c", "2", "current", "sensor", "", "2", nil, "power"},
		{"sensor.a", "2", "apparent_power", "sensor", "", "2", nil, "power"},
		{"sensor.b", "80", "battery", "sensor", "", "80", nil, "battery"},
		{"sensor.p", "1000", "pressure", "sensor", "", "1000", nil, "generic"},
		{"binary_sensor.g", "on", "garage_door", "binary", "open", "", ptr(true), "door"},
		{"binary_sensor.o", "off", "opening", "binary", "closed", "", ptr(false), "door"},
		{"binary_sensor.w", "on", "window", "binary", "open", "", ptr(true), "window"},
		{"binary_sensor.oc", "on", "occupancy", "binary", "detected", "", ptr(true), "motion"},
		{"binary_sensor.pr", "off", "presence", "binary", "clear", "", ptr(false), "motion"},
		{"binary_sensor.mv", "on", "moving", "binary", "detected", "", ptr(true), "generic"},
		{"binary_sensor.so", "on", "sound", "binary", "detected", "", ptr(true), "generic"},
		{"binary_sensor.vi", "off", "vibration", "binary", "clear", "", ptr(false), "generic"},
		{"binary_sensor.sm", "on", "smoke", "binary", "detected", "", ptr(true), "generic"},
		{"binary_sensor.ga", "on", "gas", "binary", "detected", "", ptr(true), "generic"},
		{"binary_sensor.co", "off", "carbon_monoxide", "binary", "clear", "", ptr(false), "generic"},
		{"binary_sensor.ta", "on", "tamper", "binary", "detected", "", ptr(true), "generic"},
		{"binary_sensor.wt", "on", "moisture", "binary", "wet", "", ptr(true), "humidity"},
		{"binary_sensor.dr", "off", "moisture", "binary", "dry", "", ptr(false), "humidity"},
		{"binary_sensor.cn", "on", "connectivity", "binary", "connected", "", ptr(true), "generic"},
		{"binary_sensor.dc", "off", "connectivity", "binary", "disconnected", "", ptr(false), "generic"},
		{"binary_sensor.bl", "on", "battery", "binary", "low", "", ptr(true), "battery"},
		{"binary_sensor.bn", "off", "battery", "binary", "normal", "", ptr(false), "battery"},
		{"binary_sensor.pb", "on", "problem", "binary", "problem", "", ptr(true), "generic"},
		{"binary_sensor.ok", "off", "problem", "binary", "ok", "", ptr(false), "generic"},
		{"binary_sensor.lk", "off", "lock", "binary", "locked", "", ptr(false), "lock"},
		{"binary_sensor.x", "on", "", "binary", "on", "", ptr(true), "generic"},
		{"binary_sensor.y", "off", "heat", "binary", "off", "", ptr(false), "generic"},
		{"input_boolean.guest", "on", "", "toggle", "on", "", ptr(true), "switch"},
		{"switch.s", "off", "", "toggle", "off", "", ptr(false), "switch"},
		{"lock.l", "locked", "", "sensor", "locked", "", nil, "lock"},
		{"lock.u", "unlocked", "", "sensor", "unlocked", "", nil, "lock"},
		{"lock.o", "open", "", "sensor", "open", "", nil, "lock"},
		{"lock.op", "opening", "", "sensor", "opening", "", nil, "lock"},
		{"lock.ul", "unlocking", "", "sensor", "", "unlocking", nil, "lock"},
		{"cover.o", "open", "", "sensor", "open", "", nil, "cover"},
		{"cover.c", "closed", "", "sensor", "closed", "", nil, "cover"},
		{"cover.cl", "closing", "", "sensor", "closing", "", nil, "cover"},
		{"cover.s", "stopped", "", "sensor", "", "stopped", nil, "cover"},
		{"person.h", "home", "", "sensor", "home", "", nil, "person"},
		{"device_tracker.p", "not_home", "", "sensor", "away", "", nil, "person"},
		{"device_tracker.z", "Gym", "", "sensor", "", "Gym", nil, "person"},
		{"climate.living", "heat", "", "sensor", "", "", nil, "thermostat"}, // M13a2: the state is current_temperature
	}
	for _, tt := range tests {
		e := toEntity(tt.id, stateObject{EntityID: tt.id, State: tt.state, DeviceClass: tt.class}, "")
		if e.Kind != tt.kind || e.StateKey != tt.key || e.State != tt.raw || e.Icon != tt.icon ||
			(e.On == nil) != (tt.on == nil) || e.On != nil && *e.On != *tt.on {
			t.Errorf("%s %q (%s): got %+v", tt.id, tt.state, tt.class, e)
		}
	}
}

func ptr(b bool) *bool { return &b }

func TestFetchErrors(t *testing.T) {
	big := []byte(`{"entity_id":"sensor.a","state":"1","attributes":{"x":"` + strings.Repeat("a", maxBodyBytes) + `"}}`)
	tests := []struct {
		name   string
		set    func(u *upstream)
		code   string
		status int
	}{
		{"401", func(u *upstream) { u.status["light.kitchen"] = 401 }, integration.CodeUpstreamUnauthorized, 401},
		{"403", func(u *upstream) { u.status["light.kitchen"] = 403 }, integration.CodeUpstreamUnauthorized, 403},
		{"500", func(u *upstream) { u.status["light.kitchen"] = 500 }, integration.CodeUpstreamStatus, 500},
		{"over 256 KiB", func(u *upstream) { u.body["light.kitchen"] = big }, integration.CodeInvalidResponse, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(tt.set)
			_, err := New().Fetch(context.Background(), card(t, u.srv.URL, "sensor.living_room_temperature", "light.kitchen"), env())
			if c, s := code(err); c != tt.code || s != tt.status {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.status)
			}
		})
	}
}

// TestMalformedEntity: one state object NaviDock cannot read makes only its
// row unavailable; the other rows still show.
func TestMalformedEntity(t *testing.T) {
	for name, body := range map[string][]byte{
		"malformed JSON": fixture(t, "malformed.json"),
		"no state":       fixture(t, "no-state.json"),
		"no entity_id":   []byte(`{"state":"on"}`),
		"an array":       []byte(`[]`),
	} {
		t.Run(name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body["light.kitchen"] = body })
			v, err := New().Fetch(context.Background(), card(t, u.srv.URL, "sensor.living_room_temperature", "light.kitchen"), env())
			if err != nil {
				t.Fatal(err)
			}
			rows := rowsOf(t, v.Data)
			want := integration.Entity{ID: "light.kitchen", Name: "light.kitchen", Status: "unavailable", Kind: "toggle", Icon: "light"}
			if len(rows) != 2 || rows[0].Status != "ok" || !reflect.DeepEqual(rows[1], want) {
				t.Errorf("rows = %+v, want the second %+v", rows, want)
			}
		})
	}
}

func TestNotConfigured(t *testing.T) {
	u := newUpstream(t)
	c := card(t, u.srv.URL, "sensor.a")
	for _, opts := range []string{`{"connection":"c1","entities":[]}`, `{"connection":"c1","entities":["../api/config"]}`, `[]`} {
		c.Options = json.RawMessage(opts)
		if _, err := New().Fetch(context.Background(), c, env()); func() string { s, _ := code(err); return s }() != integration.CodeNotConfigured {
			t.Errorf("%s: err = %v, want not_configured", opts, err)
		}
	}
	if len(u.requests()) != 0 {
		t.Errorf("requests = %+v, want none", u.requests())
	}
}

func TestCancelStopsTheRest(t *testing.T) {
	u := newUpstream(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u.set(func(u *upstream) {
		u.delay = 20 * time.Millisecond
		u.onRequest = cancel
	})
	ids := make([]string, 20)
	for i := range ids {
		ids[i] = fmt.Sprintf("sensor.s%d", i)
	}
	_, err := New().Fetch(ctx, card(t, u.srv.URL, ids...), env())
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(u.requests()); n > 4 {
		t.Errorf("%d requests after the cancel, want at most the first 4", n)
	}
}

func TestNoTokenNoRequest(t *testing.T) {
	u := newUpstream(t)
	r := fetchThroughHost(t, card(t, u.srv.URL, "light.kitchen"), secrets{})
	if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
		t.Errorf("error = %+v, want missing_secret", r.Error)
	}
	if reqs := u.requests(); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

func TestStat(t *testing.T) {
	row := func(status, state, key, unit, name string) integration.Entity {
		return integration.Entity{ID: "sensor.x", Name: name, Status: status, Kind: "sensor", State: state, StateKey: key, Unit: unit, Icon: "generic"}
	}
	tests := []struct {
		name string
		rows []integration.Entity
		want *integration.Stat
	}{
		{"first numeric", []integration.Entity{row("ok", "Washing", "", "", "Washer"), row("ok", "21.5", "", "°C", "Living"), row("ok", "3", "", "", "Other")},
			&integration.Stat{Value: "21.5", Unit: "°C", Label: "Living"}},
		{"words and unavailable rows are skipped", []integration.Entity{row("ok", "", "closed", "", "Door"), row("unavailable", "", "", "", "Off"), row("ok", "-4", "", "", "Freezer")},
			&integration.Stat{Value: "-4", Label: "Freezer"}},
		{"16 characters are kept as is", []integration.Entity{row("ok", "1234567890.12340", "", "", "Long")},
			&integration.Stat{Value: "1234567890.12340", Label: "Long"}},
		{"longer numbers are written shorter, never cut", []integration.Entity{row("ok", "100000000000000000000", "", "W", "Big")},
			&integration.Stat{Value: "1e+20", Unit: "W", Label: "Big"}},
		{"tiny", []integration.Entity{row("ok", "0.000000000000000001", "", "", "Small")},
			&integration.Stat{Value: "1e-18", Label: "Small"}},
		{"numbers that do not fit are skipped", []integration.Entity{
			row("ok", "12345678901234567", "", "", "17 digits"),
			row("ok", "1.2345678901234e+20", "", "", "Exponent"),
			row("ok", "1234567890.123456789", "", "", "Decimals"),
			row("ok", "7", "", "", "Next"),
		}, &integration.Stat{Value: "7", Label: "Next"}},
		{"none", []integration.Entity{row("ok", "Washing", "", "", "Washer"), row("ok", "NaN", "", "", "n"), row("ok", "Inf", "", "", "i"), row("ok", "1e999", "", "", "big"), row("ok", "0x10", "", "", "hex")}, nil},
	}
	for _, tt := range tests {
		got := stat(tt.rows)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: stat = %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestTestConnection(t *testing.T) {
	for _, path := range []string{"", "/ha/"} {
		u := newUpstream(t)
		if err := New().TestConnection(context.Background(), conn(t, u.srv.URL+path), env()); err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		want := strings.TrimSuffix(path, "/") + "/api/"
		if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != want || reqs[0].method != http.MethodGet || reqs[0].auth != wantAuth {
			t.Errorf("%q: requests = %+v, want GET %s", path, reqs, want)
		}
	}
	tests := []struct {
		name   string
		status int
		body   string
		code   string
	}{
		{"401", 401, `{"message":"Unauthorized"}`, integration.CodeUpstreamUnauthorized},
		{"other body", 200, `{"message":"Hello"}`, integration.CodeInvalidResponse},
		{"login page", 200, `<!doctype html><title>Home Assistant</title>`, integration.CodeInvalidResponse},
		{"500", 500, `{}`, integration.CodeUpstreamStatus},
	}
	for _, tt := range tests {
		u := newUpstream(t)
		u.set(func(u *upstream) { u.apiStatus, u.apiBody = tt.status, []byte(tt.body) })
		if c, _ := code(New().TestConnection(context.Background(), conn(t, u.srv.URL), env())); c != tt.code {
			t.Errorf("%s: code = %s, want %s", tt.name, c, tt.code)
		}
	}

	// Unreachable: a closed port, through the host so the error is mapped.
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	s := tokenFor(t, gone.URL)["c1"]
	info := f.TestConnection(context.Background(), New(), conn(t, gone.URL), New().Manifest().Connection.Secret, &s)
	if info == nil || info.Code != integration.CodeUpstreamUnreachable {
		t.Errorf("unreachable: %+v", info)
	}
}
