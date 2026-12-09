package homeassistant

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

func configRequests(u *upstream) int {
	n := 0
	for _, r := range u.requests() {
		if strings.HasSuffix(r.path, "/api/config") {
			n++
		}
	}
	return n
}

func fetchRows(t *testing.T, u *upstream, ids ...string) (integration.Value, []integration.Entity) {
	t.Helper()
	v, err := New().Fetch(context.Background(), card(t, u.srv.URL, ids...), env())
	if err != nil {
		t.Fatal(err)
	}
	return v, rowsOf(t, v.Data)
}

func ptrF(f float64) *float64 { return &f }
func ptrI(i int64) *int64     { return &i }

// AC2: climate rows.
func TestClimateRows(t *testing.T) {
	u := newUpstream(t)
	v, rows := fetchRows(t, u, "climate.living_room", "climate.bedroom", "climate.office")
	want := []integration.Entity{
		{ID: "climate.living_room", Name: "Living room thermostat", Status: "ok", Kind: "sensor", Icon: "thermostat",
			State: "21.5", Unit: "°C", Target: ptrF(22), Activity: "heating", ChangedAt: "2026-12-07T06:30:00Z"},
		// off state without hvac_action: activity off.
		{ID: "climate.bedroom", Name: "Bedroom thermostat", Status: "ok", Kind: "sensor", Icon: "thermostat",
			State: "19", Unit: "°C", Target: ptrF(17), Activity: "off", ChangedAt: "2026-12-07T05:00:00Z"},
		// no current_temperature: no state; hvac_action outside the vocabulary: no activity.
		{ID: "climate.office", Name: "Office thermostat", Status: "ok", Kind: "sensor", Icon: "thermostat",
			Unit: "°C", Target: ptrF(21), ChangedAt: "2026-12-07T05:00:00Z"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows\n got %+v\nwant %+v", rows, want)
	}
	if n := configRequests(u); n != 1 {
		t.Errorf("/api/config asked %d times for three climate rows, want once", n)
	}
	checked, err := integration.CheckValue("entities", true, v)
	if err != nil || string(checked.Data) != string(v.Data) {
		t.Errorf("CheckValue: %v\n%s\n%s", err, v.Data, checked.Data)
	}
}

func TestClimateConfigOnlyWithClimate(t *testing.T) {
	u := newUpstream(t)
	fetchRows(t, u, "sensor.living_room_temperature", "cover.living_blind")
	if n := configRequests(u); n != 0 {
		t.Errorf("/api/config asked %d times without climate rows", n)
	}
	for _, r := range u.requests() {
		if r.method != "GET" || r.auth != wantAuth {
			t.Errorf("request %+v", r)
		}
	}
}

func TestClimateConfigFailures(t *testing.T) {
	bodies := map[string]func(u *upstream){
		"500":            func(u *upstream) { u.cfgStatus = 500 },
		"401":            func(u *upstream) { u.cfgStatus = 401 },
		"404":            func(u *upstream) { u.cfgStatus = 404 },
		"malformed":      func(u *upstream) { u.cfgBody = []byte(`{"unit_system":`) },
		"no unit_system": func(u *upstream) { u.cfgBody = []byte(`{}`) },
		"unit not text":  func(u *upstream) { u.cfgBody = []byte(`{"unit_system":{"temperature":3}}`) },
		"over the cap":   func(u *upstream) { u.cfgBody = []byte(`{"x":"` + strings.Repeat("a", maxBodyBytes) + `"}`) },
	}
	for name, set := range bodies {
		t.Run(name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(set)
			_, rows := fetchRows(t, u, "climate.living_room", "sensor.living_room_temperature")
			if rows[0].Unit != "" || rows[0].State != "21.5" || rows[0].Target == nil || *rows[0].Target != 22 {
				t.Errorf("climate row = %+v, want state and target but no unit", rows[0])
			}
			if rows[1].Unit != "°C" {
				t.Errorf("other rows must keep their unit: %+v", rows[1])
			}
		})
	}
}

func TestClimateUnavailableAndUnknown(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) {
		u.body["climate.living_room"] = []byte(`{"entity_id":"climate.living_room","state":"unavailable","attributes":{"current_temperature":21.5,"temperature":22,"hvac_action":"heating"}}`)
		u.body["climate.bedroom"] = []byte(`{"entity_id":"climate.bedroom","state":"unknown","attributes":{"current_temperature":19,"temperature":17,"hvac_action":"idle"}}`)
	})
	_, rows := fetchRows(t, u, "climate.living_room", "climate.bedroom")
	if r := rows[0]; r.Status != "unavailable" || r.State != "" || r.Target != nil || r.Activity != "" || r.Icon != "thermostat" {
		t.Errorf("unavailable row = %+v", r)
	}
	if r := rows[1]; r.Status != "ok" || r.StateKey != "unknown" || r.State != "" || r.Target != nil || r.Activity != "" {
		t.Errorf("unknown row = %+v", r)
	}
}

func TestClimateAttributeRules(t *testing.T) {
	tests := []struct {
		name, attrs string
		state, act  string
		target      *float64
	}{
		{"numbers as written", `{"current_temperature":21.50,"temperature":22.5}`, "21.5", "", ptrF(22.5)},
		{"integer", `{"current_temperature":-3,"temperature":0}`, "-3", "", ptrF(0)},
		{"text is not a number", `{"current_temperature":"21.5","temperature":"22"}`, "", "", nil},
		{"null", `{"current_temperature":null,"temperature":null}`, "", "", nil},
		{"huge exponent", `{"current_temperature":1e20,"temperature":1e20}`, "100000000000000000000", "", nil},
		{"unknown action", `{"hvac_action":"smoking"}`, "", "", nil},
		{"every action idle", `{"hvac_action":"idle"}`, "", "idle", nil},
		{"action text type", `{"hvac_action":3}`, "", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) {
				u.body["climate.x"] = []byte(`{"entity_id":"climate.x","state":"heat","attributes":` + tt.attrs + `}`)
			})
			_, rows := fetchRows(t, u, "climate.x")
			r := rows[0]
			if r.State != tt.state || r.Activity != tt.act || !reflect.DeepEqual(r.Target, tt.target) {
				t.Errorf("row = %+v, want state %q activity %q target %v", r, tt.state, tt.act, tt.target)
			}
		})
	}
}

// The stat never comes from a climate row.
func TestClimateRowsAreNotTheStat(t *testing.T) {
	u := newUpstream(t)
	v, _ := fetchRows(t, u, "climate.living_room", "sensor.living_room_temperature")
	if v.Stat == nil || v.Stat.Label != "Living room temperature" {
		t.Errorf("stat = %+v, want the sensor's", v.Stat)
	}
	v, _ = fetchRows(t, u, "climate.living_room", "climate.bedroom")
	if v.Stat != nil {
		t.Errorf("stat = %+v, want none for climate rows alone", v.Stat)
	}
}

// AC3: cover position.
func TestCoverPosition(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) {
		for id, pos := range map[string]string{
			"cover.zero": "0", "cover.hundred": "100", "cover.over": "140", "cover.neg": "-1",
			"cover.frac": "40.5", "cover.null": "null", "cover.whole_float": "40.0",
		} {
			u.body[id] = []byte(`{"entity_id":"` + id + `","state":"open","attributes":{"current_position":` + pos + `}}`)
		}
		u.body["cover.unknown"] = []byte(`{"entity_id":"cover.unknown","state":"unknown","attributes":{"current_position":40}}`)
		u.body["cover.gone"] = []byte(`{"entity_id":"cover.gone","state":"unavailable","attributes":{"current_position":40}}`)
	})
	ids := []string{
		"cover.living_blind", "cover.bad_blind", "cover.zero", "cover.hundred", "cover.over", "cover.neg",
		"cover.frac", "cover.null", "cover.whole_float", "cover.unknown", "cover.gone",
	}
	_, rows := fetchRows(t, u, ids...)
	want := []*int64{ptrI(40), nil, ptrI(0), ptrI(100), nil, nil, nil, nil, ptrI(40), nil, nil}
	for i, r := range rows {
		if !reflect.DeepEqual(r.Position, want[i]) {
			t.Errorf("%s: position = %v, want %v", ids[i], r.Position, want[i])
		}
	}
	if r := rows[0]; r.StateKey != "open" || r.Icon != "cover" || r.Kind != "sensor" || r.State != "" {
		t.Errorf("cover row = %+v, want today's stateKey mapping", r)
	}
	if n := configRequests(u); n != 0 {
		t.Errorf("/api/config asked for covers")
	}
}
