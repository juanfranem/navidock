package peanut

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

type gauge struct {
	LabelKey string   `json:"labelKey"`
	Percent  int64    `json:"percent"`
	Value    *float64 `json:"value"`
	Unit     string   `json:"unit"`
	Level    string   `json:"level"`
}

func gauges(t *testing.T, res integration.Result) []gauge {
	t.Helper()
	if res.Error != nil || res.Value == nil {
		t.Fatalf("result %+v", res)
	}
	var d struct{ Items []gauge }
	if err := json.Unmarshal(res.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

// AC2
func TestValue(t *testing.T) {
	tests := []struct {
		name     string
		fixture  string
		battery  *gauge // nil: left out
		load     *gauge
		watts    float64 // 0: none
		stat     string  // "": no stat
		label    string
		useList  bool
		wantNone bool
	}{
		{name: "online, numbers as strings", fixture: "device-online.json",
			battery: &gauge{Percent: 100}, load: &gauge{Percent: 25}, watts: 150, stat: "30", label: "Online, Charging"},
		{name: "online from the list, first device", fixture: "devices-online.json", useList: true,
			battery: &gauge{Percent: 100}, load: &gauge{Percent: 25}, watts: 150, stat: "30", label: "Online, Charging"},
		{name: "on battery and low, numbers", fixture: "device-on-battery.json",
			battery: &gauge{Percent: 15, Level: "error"}, load: &gauge{Percent: 90, Level: "warning"}, watts: 540, stat: "5", label: "On battery, Discharging, Low battery"},
		{name: "half charge on battery, unknown flag dropped, no real power", fixture: "device-half.json",
			battery: &gauge{Percent: 45, Level: "warning"}, load: &gauge{Percent: 82, Level: "warning"}, stat: "25", label: "On battery"},
		{name: "replace battery", fixture: "device-replace.json",
			battery: &gauge{Percent: 80, Level: "error"}, load: &gauge{Percent: 10}, stat: "10", label: "Online, Replace battery"},
		{name: "bad and out-of-range numbers leave gauges out", fixture: "device-partial.json"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			opts := `{"connection":"c1","ups":"ups"}`
			if tc.useList {
				r.f.list = read(t, tc.fixture)
				opts = `{"connection":"c1"}`
			} else {
				r.f.devices["ups"] = read(t, tc.fixture)
			}
			res := r.fetch(opts)
			got := gauges(t, res)
			by := map[string]gauge{}
			for _, g := range got {
				by[g.LabelKey] = g
			}
			check := func(key string, want *gauge) {
				g, ok := by[key]
				if want == nil {
					if ok {
						t.Errorf("%s shown: %+v", key, g)
					}
					return
				}
				if !ok || g.Percent != want.Percent || g.Level != want.Level {
					t.Errorf("%s = %+v, want %+v", key, g, want)
				}
			}
			check("battery", tc.battery)
			check("upsLoad", tc.load)
			if l, ok := by["upsLoad"]; ok {
				if tc.watts == 0 && l.Value != nil || tc.watts != 0 && (l.Value == nil || *l.Value != tc.watts || l.Unit != "W") {
					t.Errorf("watts %+v, want %v", l, tc.watts)
				}
			}
			s := res.Value.Stat
			if tc.stat == "" {
				if s != nil {
					t.Errorf("stat %+v", s)
				}
			} else if s == nil || s.Value != tc.stat || s.Unit != "min" || s.Label != "" || words(s.LabelKeys, "en") != tc.label {
				t.Errorf("stat %+v, want %s min %q", s, tc.stat, tc.label)
			}
			checked, err := integration.CheckValueWith("gauge", true, *res.Value, New().Manifest().I18n["en"])
			if err != nil {
				t.Fatalf("CheckValue: %v", err)
			}
			if again := gauges(t, integration.Result{Value: &checked}); len(again) != len(got) {
				t.Errorf("CheckValue kept %d of %d gauges", len(again), len(got))
			}
		})
	}
}

// words is the text of the keys in a language, joined as the UI joins them.
func words(keys string, lang string) string {
	texts := New().Manifest().I18n[lang]
	var out []string
	for _, k := range strings.Fields(keys) {
		out = append(out, texts[k])
	}
	return strings.Join(out, ", ")
}

// The status words come from the manifest's texts, so the UI can show them in
// the reader's language; every key has an en and an es text.
func TestStatusWordsTranslated(t *testing.T) {
	keys := strings.Fields(statusKeys("OL CHRG LB RB OVER BYPASS OFF FSD OB DISCHRG"))
	if len(keys) != 10 {
		t.Fatalf("keys %v", keys)
	}
	for _, k := range keys {
		for _, lang := range []string{"en", "es"} {
			if New().Manifest().I18n[lang][k] == "" {
				t.Errorf("%s misses %q", lang, k)
			}
		}
	}
	if got := words(statusKeys("OL CHRG"), "es"); got != "En línea, Cargando" {
		t.Errorf("es: %q", got)
	}
}

// Without a runtime the stat is the status alone.
func TestStatusWithoutRuntime(t *testing.T) {
	r := newRig(t)
	r.f.devices["ups"] = `{"ups.status":"OB LB","battery.charge":50}`
	res := r.fetch(`{"connection":"c1","ups":"ups"}`)
	gauges(t, res)
	s := res.Value.Stat
	if s == nil || s.Unit != "" || words(s.LabelKeys, "en") != "On battery, Low battery" {
		t.Fatalf("stat %+v", s)
	}
	r.f.devices["ups"] = `{"ups.status":"XX","battery.charge":50}`
	if s := r.fetch(`{"connection":"c1","ups":"ups"}`).Value.Stat; s != nil {
		t.Errorf("stat for an unknown status: %+v", s)
	}
}

func TestStatusWords(t *testing.T) {
	tests := []struct{ in, want string }{
		{"OL", "Online"}, {"OL CHRG", "Online, Charging"}, {"  ol   chrg ", ""},
		{"OB DISCHRG", "On battery, Discharging"}, {"LB RB OVER BYPASS OFF FSD", "Low battery, Replace battery, Overload, Bypass, Off, Shutting down"},
		{"XX YY", ""}, {"", ""}, {"OL OL", "Online"},
	}
	for _, tc := range tests {
		if got := words(statusKeys(tc.in), "en"); got != tc.want {
			t.Errorf("statusKeys(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
