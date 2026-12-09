package frigate

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func statsCard(t *testing.T, rawURL string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	spec := New().Manifest().Cards[2]
	canon, err := integration.CanonicalOptions(spec.Fields, json.RawMessage(`{"connection":"c1"}`))
	if err != nil {
		t.Fatal(err)
	}
	return integration.Card{Type: "frigate.stats", Options: canon, Connection: &c}
}

func rowsOf(t *testing.T, r integration.Result) []integration.Entity {
	t.Helper()
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	var d integration.EntitiesData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

// AC5: the card type, its fields, view, size and refresh.
func TestStatsManifest(t *testing.T) {
	f := New()
	reg, err := integration.NewRegistry(f)
	if err != nil {
		t.Fatal(err)
	}
	spec, _, ok := reg.Lookup("frigate.stats")
	if !ok || spec.View != "entities" || !spec.Stat || spec.TTL != 30*time.Second || spec.W != 2 || spec.H != 3 {
		t.Fatalf("spec = %+v", spec)
	}
	if len(spec.Fields) != 1 || spec.Fields[0].Key != "connection" || spec.Fields[0].Type != integration.FieldConnection || !spec.Fields[0].Required {
		t.Fatalf("fields = %+v", spec.Fields)
	}
	m := f.Manifest()
	if !m.Private {
		t.Error("the integration must stay private")
	}
	for _, loc := range []string{"en", "es"} {
		if m.I18n[loc][spec.LabelKey] == "" {
			t.Errorf("%s: no text for %s", loc, spec.LabelKey)
		}
	}
	if got := integration.CheckCardOptions(spec, f, json.RawMessage(`{"connection":"c1"}`), "o"); len(got) != 0 {
		t.Errorf("problems = %+v", got)
	}
	if got := integration.CheckCardOptions(spec, f, json.RawMessage(`{}`), "o"); len(got) == 0 {
		t.Error("no connection accepted")
	}
}

// AC5 + AC6: the happy path, through the host (the value is checked).
func TestFetchStats(t *testing.T) {
	u := newUpstream(t, fixture(t, "stats.json"))
	r := fetch(t, statsCard(t, u.srv.URL), nil)
	want := []integration.Entity{
		{ID: "camera.driveway", Name: "driveway", Status: "ok", Kind: "sensor", Icon: "camera", State: "10.04", Unit: "fps"},
		{ID: "camera.front_door", Name: "front_door", Status: "ok", Kind: "sensor", Icon: "camera", State: "5", Unit: "fps"},
		{ID: "camera.garage", Name: "garage", Status: "unavailable", Kind: "sensor", Icon: "camera"},
		{ID: "detector.coral", Name: "coral", Status: "ok", Kind: "sensor", Icon: "generic", State: "8.17", Unit: "ms"},
		{ID: "detector.cpu1", Name: "cpu1", Status: "ok", Kind: "sensor", Icon: "generic", State: "31.5", Unit: "ms"},
	}
	if got := rowsOf(t, r); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n got %+v\nwant %+v", got, want)
	}
	if r.Value.Stat == nil || *r.Value.Stat != (integration.Stat{Value: "2/3"}) {
		t.Errorf("stat = %+v, want 2/3", r.Value.Stat)
	}
	req := u.only(t)
	if req.Method != http.MethodGet || req.URL.Path != "/api/stats" || req.URL.RawQuery != "" || req.Header.Get("Accept") != "application/json" {
		t.Errorf("request = %s %s accept=%q", req.Method, req.URL, req.Header.Get("Accept"))
	}
}

func TestStatsPathAndToken(t *testing.T) {
	u := newUpstream(t, fixture(t, "stats.json"))
	src := secrets{"c1": {Integration: "frigate", Origin: conn(t, u.srv.URL+"/frigate/").Origin, Value: testToken, Rev: "1"}}
	r := fetch(t, statsCard(t, u.srv.URL+"/frigate/?x=1#y"), src)
	if len(rowsOf(t, r)) != 5 {
		t.Fatalf("result = %+v", r)
	}
	req := u.only(t)
	if req.URL.Path != "/frigate/api/stats" || req.URL.RawQuery != "" {
		t.Errorf("request = %s", req.URL)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer "+testToken {
		t.Errorf("Authorization = %q", got)
	}
}

func TestStatsErrors(t *testing.T) {
	big := []byte(`{"cameras":{"a":{"camera_fps":1}},"pad":"` + strings.Repeat("x", maxBodyBytes) + `"}`)
	tests := []struct {
		name   string
		status int
		body   []byte
		code   string
		upst   int
	}{
		{"unauthorized", http.StatusUnauthorized, []byte(`{"message":"Unauthorized"}`), integration.CodeUpstreamUnauthorized, 401},
		{"forbidden", http.StatusForbidden, []byte(`{}`), integration.CodeUpstreamUnauthorized, 403},
		{"server error", http.StatusInternalServerError, []byte(`{}`), integration.CodeUpstreamStatus, 500},
		{"not found (an old Frigate)", http.StatusNotFound, []byte(`{}`), integration.CodeUpstreamStatus, 404},
		{"not an object", http.StatusOK, fixture(t, "stats-not-object.json"), integration.CodeInvalidResponse, 0},
		{"null", http.StatusOK, []byte(`null`), integration.CodeInvalidResponse, 0},
		{"malformed", http.StatusOK, []byte(`{"cameras":`), integration.CodeInvalidResponse, 0},
		{"no cameras object", http.StatusOK, []byte(`{"detectors":{"cpu":{"inference_speed":9}}}`), integration.CodeInvalidResponse, 0},
		{"cameras is a list", http.StatusOK, []byte(`{"cameras":[]}`), integration.CodeInvalidResponse, 0},
		{"cameras is null", http.StatusOK, []byte(`{"cameras":null}`), integration.CodeInvalidResponse, 0},
		{"nothing to show", http.StatusOK, fixture(t, "stats-empty.json"), integration.CodeInvalidResponse, 0},
		{"too large", http.StatusOK, big, integration.CodeInvalidResponse, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t, tt.body)
			u.status = tt.status
			_, err := New().Fetch(t.Context(), statsCard(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upst {
				t.Errorf("error = %v, want %s %d", err, tt.code, tt.upst)
			}
			r := fetch(t, statsCard(t, u.srv.URL), nil)
			if r.Error == nil || r.Error.Code != tt.code {
				t.Errorf("through the host: %+v", r)
			}
		})
	}
	if _, err := New().Fetch(t.Context(), integration.Card{Type: "frigate.stats", Options: json.RawMessage(`{}`)}, env()); err == nil {
		t.Error("no connection: no error")
	} else if c, _ := code(err); c != integration.CodeNotConfigured {
		t.Errorf("no connection: %v", err)
	}
}

// AC6: values that are not numbers are skipped; rows are still made.
func TestStatsMappingOddValues(t *testing.T) {
	u := newUpstream(t, fixture(t, "stats-strings.json"))
	r := fetch(t, statsCard(t, u.srv.URL), nil)
	want := []integration.Entity{
		{ID: "camera.attic", Name: "attic", Status: "unavailable", Kind: "sensor", Icon: "camera"},
		{ID: "camera.driveway", Name: "driveway", Status: "ok", Kind: "sensor", Icon: "camera", State: "12.5", Unit: "fps"},
		{ID: "camera.front_door", Name: "front_door", Status: "unavailable", Kind: "sensor", Icon: "camera"},
		{ID: "camera.garage", Name: "garage", Status: "unavailable", Kind: "sensor", Icon: "camera"},
		{ID: "camera.shed", Name: "shed", Status: "unavailable", Kind: "sensor", Icon: "camera"},
		{ID: "detector.coral", Name: "coral", Status: "ok", Kind: "sensor", Icon: "generic"},
		{ID: "detector.cpu1", Name: "cpu1", Status: "ok", Kind: "sensor", Icon: "generic", State: "40", Unit: "ms"},
		{ID: "detector.gpu", Name: "gpu", Status: "ok", Kind: "sensor", Icon: "generic"},
	}
	if got := rowsOf(t, r); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n got %+v\nwant %+v", got, want)
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "1/5" {
		t.Errorf("stat = %+v, want 1/5", r.Value.Stat)
	}
}

func TestStatsMappingNumbers(t *testing.T) {
	body := `{"cameras":{"a":{"camera_fps":-1},"b":{"camera_fps":0.5},"c":{"camera_fps":1e3},"d":{"camera_fps":1e300},` +
		`"e":{"camera_fps":0.0000001},"f":{"camera_fps":25}},` +
		`"detectors":{"x":{"inference_speed":0},"y":{"inference_speed":-3},"z":{"inference_speed":1e20}}}`
	u := newUpstream(t, []byte(body))
	rows := rowsOf(t, fetch(t, statsCard(t, u.srv.URL), nil))
	got := map[string]string{}
	for _, r := range rows {
		got[r.ID] = r.Status + ":" + r.State
	}
	want := map[string]string{
		"camera.a": "unavailable:", "camera.b": "ok:0.5", "camera.c": "ok:1000", "camera.d": "unavailable:",
		"camera.e": "ok:0.0000001", "camera.f": "ok:25",
		"detector.x": "ok:0", "detector.y": "ok:", "detector.z": "ok:",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n got %v\nwant %v", got, want)
	}
}

// Only detectors, or only cameras: still a card. Cut at 40 cameras and 10
// detectors, cameras first, each sorted.
func TestStatsCaps(t *testing.T) {
	cams, dets := map[string]any{}, map[string]any{}
	for i := range 45 {
		cams[fmt.Sprintf("cam%02d", i)] = map[string]any{"camera_fps": 5}
	}
	for i := range 12 {
		dets[fmt.Sprintf("det%02d", i)] = map[string]any{"inference_speed": 10 + i}
	}
	body, _ := json.Marshal(map[string]any{"cameras": cams, "detectors": dets})
	u := newUpstream(t, body)
	r := fetch(t, statsCard(t, u.srv.URL), nil)
	rows := rowsOf(t, r)
	if len(rows) != 50 || rows[0].ID != "camera.cam00" || rows[39].ID != "camera.cam39" || rows[40].ID != "detector.det00" || rows[49].ID != "detector.det09" {
		t.Fatalf("%d rows, first %s, 40th %s, 41st %s, last %s", len(rows), rows[0].ID, rows[39].ID, rows[40].ID, rows[len(rows)-1].ID)
	}
	if r.Value.Stat.Value != "45/45" {
		t.Errorf("stat = %+v", r.Value.Stat)
	}

	only := newUpstream(t, []byte(`{"cameras":{},"detectors":{"cpu":{"inference_speed":12.25}}}`))
	rows = rowsOf(t, fetch(t, statsCard(t, only.srv.URL), nil))
	if len(rows) != 1 || rows[0].ID != "detector.cpu" || rows[0].State != "12.25" {
		t.Errorf("rows = %+v", rows)
	}
	cameras := newUpstream(t, []byte(`{"cameras":{"a":{"camera_fps":3}}}`))
	rows = rowsOf(t, fetch(t, statsCard(t, cameras.srv.URL), nil))
	if len(rows) != 1 || rows[0].ID != "camera.a" {
		t.Errorf("rows = %+v", rows)
	}
}

// A row needs a name: an empty one is skipped, not a failure of the card.
func TestStatsSkipsNamelessRows(t *testing.T) {
	u := newUpstream(t, []byte(`{"cameras":{"":{"camera_fps":5}," ":{"camera_fps":5},"ok":{"camera_fps":5}},"detectors":{"":{"inference_speed":1}}}`))
	rows := rowsOf(t, fetch(t, statsCard(t, u.srv.URL), nil))
	if len(rows) != 1 || rows[0].ID != "camera.ok" {
		t.Errorf("rows = %+v", rows)
	}
}
