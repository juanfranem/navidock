package unraid

import (
	"context"
	"fmt"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

const wantUPSQuery = `query { upsDevices { name model status battery { chargeLevel estimatedRuntime health } power { loadPercentage currentPower } } }`

var upsTexts = map[string]string{"battery": "Battery", "upsLoad": "Load"}

func TestUPSRequestAndMapping(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "unraid.ups", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	reqs := u.requests()
	if len(reqs) != 1 || reqs[0].query != wantUPSQuery || reqs[0].key != testKey || reqs[0].method != "POST" {
		t.Fatalf("requests = %+v", reqs)
	}
	// The first device is used (the fixture has a second one, on battery).
	g := gaugeOf(t, v)
	if len(g.Items) != 2 || g.UpSince != "" {
		t.Fatalf("gauge = %+v", g)
	}
	bat, load := g.Items[0], g.Items[1]
	if bat.LabelKey != "battery" || bat.Percent != 100 || bat.Value != nil || bat.Level != "" {
		t.Errorf("battery = %+v", bat)
	}
	// 150.5 W rounds to 151 W.
	if load.LabelKey != "upsLoad" || load.Percent != 25 || load.Value == nil || *load.Value != 151 || load.Unit != "W" || load.Level != "" {
		t.Errorf("load = %+v", load)
	}
	if s := v.Stat; s == nil || s.Value != "60" || s.Unit != "min" || s.Label != "Online" {
		t.Errorf("stat = %+v", s)
	}
	if _, err := integration.CheckValueWith("gauge", true, v, upsTexts); err != nil {
		t.Errorf("host check: %v", err)
	}
}

func TestUPSLevels(t *testing.T) {
	tests := []struct {
		name, fx   string
		batLevel   string
		loadLevel  string
		runtimeMin string
		status     string
	}{
		{"on battery at 45 %", "ups-on-battery.json", "warning", "warning", "25", "On Battery"},
		{"low battery, replace", "ups-low.json", "error", "error", "5", "Low Battery"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.ups = tt.fx })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.ups", u.srv.URL), env())
			if err != nil {
				t.Fatal(err)
			}
			g := gaugeOf(t, v)
			if g.Items[0].Level != tt.batLevel || g.Items[1].Level != tt.loadLevel {
				t.Errorf("levels = %q %q, want %q %q", g.Items[0].Level, g.Items[1].Level, tt.batLevel, tt.loadLevel)
			}
			if v.Stat == nil || v.Stat.Value != tt.runtimeMin || v.Stat.Label != tt.status {
				t.Errorf("stat = %+v", v.Stat)
			}
		})
	}
}

func upsBody(status string, charge, runtime int, health string, load int, power string) []byte {
	return []byte(fmt.Sprintf(`{"data":{"upsDevices":[{"name":"u","model":"m","status":%q,"battery":{"chargeLevel":%d,"estimatedRuntime":%d,"health":%q},"power":{"loadPercentage":%d,"currentPower":%s}}]}}`,
		status, charge, runtime, health, load, power))
}

func TestUPSBatteryAndLoadLevels(t *testing.T) {
	tests := []struct {
		name         string
		status       string
		charge       int
		health       string
		load         int
		wantB, wantL string
		wantPct      [2]int64
	}{
		{"healthy", "Online", 100, "Good", 10, "", "", [2]int64{100, 10}},
		{"51 % is fine", "Online", 51, "Good", 79, "", "", [2]int64{51, 79}},
		{"50 % warns", "Online", 50, "Good", 80, "warning", "warning", [2]int64{50, 80}},
		{"21 % online", "Online", 21, "Good", 94, "warning", "warning", [2]int64{21, 94}},
		{"20 % is an error", "Online", 20, "Good", 95, "error", "error", [2]int64{20, 95}},
		{"on battery warns even when full", "On Battery", 100, "Good", 1, "warning", "", [2]int64{100, 1}},
		{"low battery status", "Online Low Battery", 90, "Good", 1, "error", "", [2]int64{90, 1}},
		{"health Replace", "Online", 90, "Replace", 1, "error", "", [2]int64{90, 1}},
		{"health Unknown is fine", "Online", 90, "Unknown", 1, "", "", [2]int64{90, 1}},
		{"clamped", "Online", 250, "Good", -5, "", "", [2]int64{100, 0}},
		{"clamped low", "Online", -5, "Good", 500, "error", "error", [2]int64{0, 100}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			body := upsBody(tt.status, tt.charge, 600, tt.health, tt.load, "null")
			u.set(func(u *upstream) { u.body = body })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.ups", u.srv.URL), env())
			if err != nil {
				t.Fatal(err)
			}
			g := gaugeOf(t, v)
			if g.Items[0].Level != tt.wantB || g.Items[1].Level != tt.wantL || g.Items[0].Percent != tt.wantPct[0] || g.Items[1].Percent != tt.wantPct[1] {
				t.Errorf("items = %+v, want levels %q %q percents %v", g.Items, tt.wantB, tt.wantL, tt.wantPct)
			}
		})
	}
}

func TestUPSPowerAndRuntime(t *testing.T) {
	tests := []struct {
		name          string
		power         string
		runtime       int
		wantW         *float64
		wantStatValue string
	}{
		{"whole watts", "200", 90, f64(200), "2"},
		{"rounded", "149.4", 29, f64(149), "0"},
		{"zero watts", "0", 30, f64(0), "1"},
		{"null power", "null", 3600, nil, "60"},
		{"negative power", "-4", 3600, nil, "60"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			body := upsBody("Online", 100, tt.runtime, "Good", 5, tt.power)
			u.set(func(u *upstream) { u.body = body })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.ups", u.srv.URL), env())
			if err != nil {
				t.Fatal(err)
			}
			load := gaugeOf(t, v).Items[1]
			if (load.Value == nil) != (tt.wantW == nil) || load.Value != nil && *load.Value != *tt.wantW || (load.Value != nil) != (load.Unit == "W") {
				t.Errorf("load = %+v, want %v", load, tt.wantW)
			}
			if v.Stat == nil || v.Stat.Value != tt.wantStatValue || v.Stat.Unit != "min" {
				t.Errorf("stat = %+v, want %s min", v.Stat, tt.wantStatValue)
			}
		})
	}
}

func f64(v float64) *float64 { return &v }

func TestUPSPartialDevice(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		items []string
		stat  bool
	}{
		{"no power block", `{"data":{"upsDevices":[{"status":"Online","battery":{"chargeLevel":80,"estimatedRuntime":600,"health":"Good"},"power":null}]}}`, []string{"battery"}, true},
		{"no battery block", `{"data":{"upsDevices":[{"status":"Online","battery":null,"power":{"loadPercentage":30}}]}}`, []string{"upsLoad"}, false},
		{"no runtime", `{"data":{"upsDevices":[{"status":"Online","battery":{"chargeLevel":80,"health":"Good"},"power":{"loadPercentage":30}}]}}`, []string{"battery", "upsLoad"}, false},
		{"neither block", `{"data":{"upsDevices":[{"status":"Online","battery":null,"power":null}]}}`, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body = []byte(tt.body) })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.ups", u.srv.URL), env())
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, it := range gaugeOf(t, v).Items {
				got = append(got, it.LabelKey)
			}
			if fmt.Sprint(got) != fmt.Sprint(tt.items) || (v.Stat != nil) != tt.stat {
				t.Errorf("items %v stat %+v, want %v %v", got, v.Stat, tt.items, tt.stat)
			}
		})
	}
}

func TestUPSStatLabelIsCapped(t *testing.T) {
	u := newUpstream(t)
	body := upsBody("Online"+fmt.Sprintf("%0200d", 0), 100, 600, "Good", 5, "null")
	u.set(func(u *upstream) { u.body = body })
	v, err := New().Fetch(context.Background(), cardOf(t, "unraid.ups", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(v.Stat.Label)); n != 100 {
		t.Errorf("label has %d characters, want 100", n)
	}
}

// AC2: no UPS is an empty gauge without a stat, not an error.
func TestUPSNone(t *testing.T) {
	for _, fx := range []string{"ups-empty.json", "ups-no-data.json"} {
		t.Run(fx, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.ups = fx })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.ups", u.srv.URL), env())
			if err != nil {
				t.Fatal(err)
			}
			if string(v.Data) != `{"items":[]}` || v.Stat != nil {
				t.Errorf("value = %s %+v", v.Data, v.Stat)
			}
			if _, err := integration.CheckValueWith("gauge", true, v, upsTexts); err != nil {
				t.Errorf("host check: %v", err)
			}
		})
	}
}

func TestUPSErrors(t *testing.T) {
	tests := []struct {
		name string
		body []byte
		fx   string
		code string
		perm string
	}{
		{"refused", nil, "ups-forbidden.json", integration.CodeMissingPermission, "CONFIG:READ_ANY"},
		{"refused, no path", []byte(`{"errors":[{"message":"Forbidden resource","extensions":{"code":"FORBIDDEN"}}],"data":null}`), "", integration.CodeMissingPermission, "CONFIG:READ_ANY"},
		// The message is only matched, never trusted: another error is a bad answer.
		{"other error", []byte(`{"errors":[{"message":"boom","path":["upsDevices"]}],"data":null}`), "", integration.CodeInvalidResponse, ""},
		{"UNAUTHENTICATED", nil, "errors-unauthenticated.json", integration.CodeUpstreamUnauthorized, ""},
		{"null list", []byte(`{"data":{"upsDevices":null}}`), "", integration.CodeInvalidResponse, ""},
		{"wrong type", []byte(`{"data":{"upsDevices":"x"}}`), "", integration.CodeInvalidResponse, ""},
		{"older API", nil, "errors-validation.json", integration.CodeInvalidResponse, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body, u.ups = tt.body, tt.fx })
			_, err := New().Fetch(context.Background(), cardOf(t, "unraid.ups", u.srv.URL), env())
			if c, _ := code(err); c != tt.code || permissionOf(err) != tt.perm {
				t.Fatalf("err = %v, want %q %q", err, tt.code, tt.perm)
			}
		})
	}
}

// UPS is public: only the notifications card is private (ADR 0065).
func TestUPSIsPublic(t *testing.T) {
	m := New().Manifest()
	for _, c := range m.Cards {
		if c.Type == "unraid.ups" && integration.PrivateCard(m, c) {
			t.Error("unraid.ups must be public")
		}
	}
}
