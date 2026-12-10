package unifi

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

var fixedNow = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func envAt(rec *recorder) integration.Env {
	e := env()
	e.Now = func() time.Time { return fixedNow }
	if rec != nil {
		e.Recorder = rec.record
	}
	return e
}

type gaugeOut struct {
	Items []struct {
		LabelKey string
		Percent  int64
		Value    *float64
		Unit     string
		Level    string
	}
	UpSince string
}

func gatewayOf(t *testing.T, u *upstream, e integration.Env) gaugeOut {
	t.Helper()
	v, err := fetchWith(t, "unifi.gateway", u, "", e)
	if err != nil {
		t.Fatal(err)
	}
	var g gaugeOut
	if err := json.Unmarshal(v.Data, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func TestGateway(t *testing.T) {
	u := newUpstream(t)
	g := gatewayOf(t, u, envAt(nil))
	if len(g.Items) != 2 {
		t.Fatalf("items = %+v", g.Items)
	}
	cpu, mem := g.Items[0], g.Items[1]
	if cpu.LabelKey != "cpu" || cpu.Percent != 12 || cpu.Value == nil || *cpu.Value != 12.5 || cpu.Unit != "%" || cpu.Level != "" {
		t.Errorf("cpu = %+v", cpu)
	}
	if mem.LabelKey != "memory" || mem.Percent != 43 || mem.Value == nil || *mem.Value != 43.2 || mem.Unit != "%" || mem.Level != "" {
		t.Errorf("memory = %+v", mem)
	}
	if g.UpSince != "2026-02-28T12:00:00Z" {
		t.Errorf("upSince = %q", g.UpSince)
	}
	// The statistics come from the device with the gateway feature.
	last := u.requests()[len(u.requests())-1]
	if want := prefix + "/sites/" + siteID + "/devices/" + gatewayID + "/statistics/latest"; last.path != want {
		t.Errorf("last request = %s, want %s", last.path, want)
	}
}

func TestGatewayLevels(t *testing.T) {
	tests := []struct {
		pct     float64
		percent int64
		level   string
	}{
		{0, 0, ""}, {79.9, 80, ""}, {80, 80, "warning"}, {94.9, 95, "warning"}, {95, 95, "error"},
		{130, 100, "error"}, {-5, 0, ""},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprint(tc.pct), func(t *testing.T) {
			u := newUpstream(t)
			u.answer("/sites/"+siteID+"/devices/"+gatewayID+"/statistics/latest", 200,
				[]byte(fmt.Sprintf(`{"uptimeSec":60,"cpuUtilizationPct":%v,"memoryUtilizationPct":%v}`, tc.pct, tc.pct)))
			g := gatewayOf(t, u, envAt(nil))
			for _, it := range g.Items {
				if it.Percent != tc.percent || it.Level != tc.level {
					t.Errorf("%s = %d %q, want %d %q", it.LabelKey, it.Percent, it.Level, tc.percent, tc.level)
				}
			}
		})
	}
}

func TestGatewayMissingFieldsAreLeftOut(t *testing.T) {
	u := newUpstream(t)
	u.answer("/sites/"+siteID+"/devices/"+gatewayID+"/statistics/latest", 200, []byte(`{"cpuUtilizationPct":10}`))
	g := gatewayOf(t, u, envAt(nil))
	if len(g.Items) != 1 || g.Items[0].LabelKey != "cpu" || g.UpSince != "" {
		t.Errorf("gauge = %+v", g)
	}
}

func TestGatewayAbsent(t *testing.T) {
	for _, typ := range []string{"unifi.gateway", "unifi.wan"} {
		u := newUpstream(t)
		u.use("/sites/"+siteID+"/devices", "devices-no-gateway.json")
		v, err := fetchWith(t, typ, u, "", envAt(nil))
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		if string(v.Data) != map[string]string{"unifi.gateway": `{"items":[]}`, "unifi.wan": `{"series":[]}`}[typ] || v.Stat != nil {
			t.Errorf("%s = %s %+v", typ, v.Data, v.Stat)
		}
		for _, r := range u.requests() {
			if len(r.path) > 0 && r.path[len(r.path)-6:] == "latest" {
				t.Errorf("%s asked for statistics: %s", typ, r.path)
			}
		}
	}
}

type chartOut struct {
	Series []struct {
		LabelKey string
		Unit     string
		Min      *float64
		Points   []struct {
			T string
			V *float64
		}
	}
}

func TestWan(t *testing.T) {
	u := newUpstream(t)
	rec := &recorder{}
	var last integration.Value
	for range 2 {
		v, err := fetchWith(t, "unifi.wan", u, "", envAt(rec))
		if err != nil {
			t.Fatal(err)
		}
		last = v
	}
	var c chartOut
	if err := json.Unmarshal(last.Data, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Series) != 2 || c.Series[0].LabelKey != "down" || c.Series[1].LabelKey != "up" {
		t.Fatalf("series = %+v", c.Series)
	}
	for i, want := range []float64{50, 10} {
		s := c.Series[i]
		if s.Unit != "Mbit/s" || s.Min == nil || *s.Min != 0 || len(s.Points) != 2 || *s.Points[1].V != want {
			t.Errorf("series %d = %+v (want last %v)", i, s, want)
		}
	}
	if !reflect.DeepEqual(rec.vals, map[string][]float64{"down": {50, 50}, "up": {10, 10}}) {
		t.Errorf("recorded = %v", rec.vals)
	}
	if last.Stat == nil || last.Stat.Value != "50" || last.Stat.Unit != "Mbit/s" {
		t.Errorf("stat = %+v", last.Stat)
	}
}

func TestWanRoundsToTwoDecimals(t *testing.T) {
	u := newUpstream(t)
	u.answer("/sites/"+siteID+"/devices/"+gatewayID+"/statistics/latest", 200,
		[]byte(`{"uplink":{"rxRateBps":123456789,"txRateBps":1000}}`))
	rec := &recorder{}
	v, err := fetchWith(t, "unifi.wan", u, "", envAt(rec))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rec.vals, map[string][]float64{"down": {123.46}, "up": {0}}) {
		t.Errorf("recorded = %v", rec.vals)
	}
	if v.Stat.Value != "123.46" {
		t.Errorf("stat = %+v", v.Stat)
	}
}

func TestWanWithoutRecorderIsOnePoint(t *testing.T) {
	u := newUpstream(t)
	v, err := fetchWith(t, "unifi.wan", u, "", envAt(nil))
	if err != nil {
		t.Fatal(err)
	}
	var c chartOut
	if err := json.Unmarshal(v.Data, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Series) != 2 || len(c.Series[0].Points) != 1 || len(c.Series[1].Points) != 1 {
		t.Errorf("series = %+v", c.Series)
	}
}

func TestWanNoUplinkNumbers(t *testing.T) {
	u := newUpstream(t)
	u.answer("/sites/"+siteID+"/devices/"+gatewayID+"/statistics/latest", 200, []byte(`{"uptimeSec":5}`))
	v, err := fetchWith(t, "unifi.wan", u, "", envAt(&recorder{}))
	if err != nil {
		t.Fatal(err)
	}
	if string(v.Data) != `{"series":[]}` || v.Stat != nil {
		t.Errorf("value = %s %+v", v.Data, v.Stat)
	}
}

func TestStatisticsErrors(t *testing.T) {
	u := newUpstream(t)
	u.answer("/sites/"+siteID+"/devices/"+gatewayID+"/statistics/latest", 404, []byte(`{}`))
	_, err := fetch(t, "unifi.gateway", u, "")
	if c, st := code(err); c != integration.CodeUpstreamStatus || st != 404 {
		t.Errorf("code = %q %d", c, st)
	}
	u.answer("/sites/"+siteID+"/devices/"+gatewayID+"/statistics/latest", 200, []byte(`[]`))
	_, err = fetch(t, "unifi.gateway", u, "")
	if c, _ := code(err); c != integration.CodeInvalidResponse {
		t.Errorf("code = %q", c)
	}
}

func TestGatewayDeviceIDMustBeUUID(t *testing.T) {
	u := newUpstream(t)
	u.answer("/sites/"+siteID+"/devices", 200,
		[]byte(`{"data":[{"id":"../x","name":"G","state":"ONLINE","features":["gateway"]}]}`))
	_, err := fetch(t, "unifi.gateway", u, "")
	if c, _ := code(err); c != integration.CodeInvalidResponse {
		t.Errorf("code = %q (%v)", c, err)
	}
	if n := len(u.requests()); n != 2 {
		t.Errorf("%d requests, want sites and devices only", n)
	}
}
