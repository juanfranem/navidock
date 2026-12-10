package opnsense

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

type listItem struct {
	Title   string `json:"title"`
	Summary string `json:"source"`
	Level   string `json:"level"`
}

func listOf(t *testing.T, res integration.Result) []listItem {
	t.Helper()
	if res.Error != nil || res.Value == nil {
		t.Fatalf("result %+v", res)
	}
	var d struct{ Items []listItem }
	if err := json.Unmarshal(res.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

// AC3
func TestGateways(t *testing.T) {
	r := newRig(t)
	res := r.fetch("opnsense.gateways", `{"connection":"c1"}`)
	got := listOf(t, res)
	want := []listItem{
		{"MANUAL_OFF", "", "error"}, {"VPN_OFFICE", "100.0 %", "error"},
		{"BACKUP_LTE", "180.5 ms · 0.0 %", "warning"}, {"CABLE", "9.1 ms · 12.0 %", "warning"}, {"SAT", "620.0 ms · 8.0 %", "warning"},
		{"IDLE", "", ""}, {"NEW_LINK", "", "info"}, {"WAN_DHCP", "1.2 ms · 0.0 %", ""},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("items\n got %v\nwant %v", got, want)
	}
	if res.Value.Stat == nil || res.Value.Stat.Value != "2/8" {
		t.Errorf("stat %+v", res.Value.Stat)
	}
	if strings.Contains(string(res.Value.Data), "198.51.100") {
		t.Error("an address reached the value")
	}

	t.Run("failed is an empty list", func(t *testing.T) {
		r := newRig(t)
		r.f.set(gatewaysPath, 200, fixture(t, "gateways-failed.json"))
		res := r.fetch("opnsense.gateways", `{"connection":"c1"}`)
		if items := listOf(t, res); len(items) != 0 || res.Value.Stat != nil {
			t.Errorf("items %v stat %+v", items, res.Value.Stat)
		}
	})
	t.Run("cut to 20", func(t *testing.T) {
		var sb strings.Builder
		sb.WriteString(`{"status":"ok","items":[`)
		for i := range 30 {
			if i > 0 {
				sb.WriteString(",")
			}
			fmt.Fprintf(&sb, `{"name":"GW%02d","status":"none","delay":"1 ms","loss":"0 %%"}`, i)
		}
		sb.WriteString(`]}`)
		r := newRig(t)
		r.f.set(gatewaysPath, 200, []byte(sb.String()))
		res := r.fetch("opnsense.gateways", `{"connection":"c1"}`)
		if n := len(listOf(t, res)); n != 20 || res.Value.Stat.Value != "30/30" {
			t.Errorf("%d items, stat %+v", n, res.Value.Stat)
		}
	})
}

type chart struct {
	Series []struct {
		LabelKey string
		Points   []struct {
			T string
			V *float64
		}
	}
}

// last is the value of the newest point of the series, nil for a hole.
func (c chart) last(t *testing.T, key string) *float64 {
	t.Helper()
	for _, s := range c.Series {
		if s.LabelKey == key {
			if len(s.Points) == 0 {
				return nil // the host drops holes at the ends
			}
			return s.Points[len(s.Points)-1].V
		}
	}
	t.Fatalf("no series %s", key)
	return nil
}

// shape renders the points of a series as "10 - 10" ("-" is a hole).
func (c chart) shape(key string) string {
	for _, s := range c.Series {
		if s.LabelKey == key {
			var out []string
			for _, p := range s.Points {
				if p.V == nil {
					out = append(out, "-")
				} else {
					out = append(out, strconv.FormatFloat(*p.V, 'f', 0, 64))
				}
			}
			return strings.Join(out, " ")
		}
	}
	return "no series"
}

func chartOf(t *testing.T, res integration.Result) chart {
	t.Helper()
	if res.Error != nil || res.Value == nil {
		t.Fatalf("result %+v", res)
	}
	var c chart
	if err := json.Unmarshal(res.Value.Data, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func near(v *float64, want float64) bool { return v != nil && *v > want-0.005 && *v < want+0.005 }

// AC4
func TestTraffic(t *testing.T) {
	opts := `{"connection":"c1","interface":"wan"}`
	step := func(r *rig, fixtureName string, after time.Duration) integration.Result {
		r.now = r.now.Add(after)
		r.f.set(trafficPath, 200, fixture(t, fixtureName))
		return r.fetch("opnsense.traffic", opts)
	}

	t.Run("two fetches 30 s apart", func(t *testing.T) {
		r := newRig(t)
		first := step(r, "traffic-1.json", 0)
		if c := chartOf(t, first); c.last(t, "down") != nil || c.last(t, "up") != nil || first.Value.Stat != nil {
			t.Errorf("first fetch: %s stat %+v", first.Value.Data, first.Value.Stat)
		}
		second := step(r, "traffic-2.json", 30*time.Second)
		c := chartOf(t, second)
		if !near(c.last(t, "down"), 10) || !near(c.last(t, "up"), 1) {
			t.Errorf("rates: %s", second.Value.Data)
		}
		if s := second.Value.Stat; s == nil || s.Value != "10" || s.Unit != "Mbit/s" {
			t.Errorf("stat %+v", s)
		}
		// Strings and numbers both parse: 37.5 MB / 30 s = 10 Mbit/s down, 3.75 MB: 1 Mbit/s up.
		third := step(r, "traffic-strings.json", 30*time.Second)
		if c := chartOf(t, third); !near(c.last(t, "down"), 10) || !near(c.last(t, "up"), 1) {
			t.Errorf("rates: %s", third.Value.Data)
		}
	})
	t.Run("a counter that went down", func(t *testing.T) {
		r := newRig(t)
		step(r, "traffic-1.json", 0)
		res := step(r, "traffic-reset.json", 30*time.Second)
		if c := chartOf(t, res); c.last(t, "down") != nil || res.Value.Stat != nil {
			t.Errorf("reset: %s stat %+v", res.Value.Data, res.Value.Stat)
		}
		// The next fetch measures from the reset counters again.
		back := step(r, "traffic-strings.json", 30*time.Second)
		if back.Value.Stat == nil {
			t.Errorf("no rate after the reset: %s", back.Value.Data)
		}
	})
	t.Run("a reset or a pause keeps the earlier points and leaves a gap", func(t *testing.T) {
		for _, tc := range []struct {
			name, file string
			after      time.Duration
		}{{"counter went down", "traffic-reset.json", 30 * time.Second}, {"pause", "traffic-2.json", 10 * time.Minute}} {
			r := newRig(t)
			step(r, "traffic-1.json", 0)
			step(r, "traffic-2.json", 30*time.Second) // 10 Mbit/s down
			res := step(r, tc.file, tc.after)
			if got := chartOf(t, res).shape("down"); got != "10" {
				t.Errorf("%s: earlier points lost: %q", tc.name, got)
			}
			back := step(r, "traffic-strings.json", 30*time.Second)
			if got := chartOf(t, back).shape("down"); !strings.HasPrefix(got, "10 - ") {
				t.Errorf("%s: no gap after the break: %q", tc.name, got)
			}
		}
	})
	t.Run("a hole", func(t *testing.T) {
		r := newRig(t)
		step(r, "traffic-1.json", 0)
		res := step(r, "traffic-2.json", 10*time.Minute)
		if c := chartOf(t, res); c.last(t, "down") != nil || res.Value.Stat != nil {
			t.Errorf("hole: %s stat %+v", res.Value.Data, res.Value.Stat)
		}
	})
	t.Run("time did not advance", func(t *testing.T) {
		r := newRig(t)
		step(r, "traffic-1.json", 0)
		res := step(r, "traffic-2.json", 0)
		if c := chartOf(t, res); c.last(t, "down") != nil || res.Value.Stat != nil {
			t.Errorf("dt 0: %s stat %+v", res.Value.Data, res.Value.Stat)
		}
	})
	t.Run("unknown interface", func(t *testing.T) {
		r := newRig(t)
		if c := code(r.fetch("opnsense.traffic", `{"connection":"c1","interface":"opt9"}`)); c != integration.CodeInvalidResponse {
			t.Errorf("code %q", c)
		}
	})
	t.Run("another interface and the default", func(t *testing.T) {
		r := newRig(t)
		r.fetch("opnsense.traffic", `{"connection":"c1","interface":"lan"}`)
		r.fetch("opnsense.traffic", `{"connection":"c1"}`)
	})
	t.Run("a bad key is not configured", func(t *testing.T) {
		r := newRig(t)
		for _, k := range []string{"WAN", "wan/../x", "a b"} {
			if c := code(r.fetch("opnsense.traffic", fmt.Sprintf(`{"connection":"c1","interface":%q}`, k))); c != integration.CodeNotConfigured {
				t.Errorf("%q: code %q", k, c)
			}
		}
	})
	t.Run("no counters", func(t *testing.T) {
		for name, body := range map[string]string{
			"no inbytes":    `{"interfaces":{"wan":{"name":"WAN","outbytes":"1"}}}`,
			"not numeric":   `{"interfaces":{"wan":{"inbytes":"lots","outbytes":"1"}}}`,
			"negative":      `{"interfaces":{"wan":{"inbytes":-1,"outbytes":"1"}}}`,
			"no interfaces": `{"time":1}`,
		} {
			r := newRig(t)
			r.f.set(trafficPath, 200, []byte(body))
			if c := code(r.fetch("opnsense.traffic", opts)); c != integration.CodeInvalidResponse {
				t.Errorf("%s: code %q", name, c)
			}
		}
	})
}

// AC5
func TestErrors(t *testing.T) {
	big := append([]byte(`{"status":"ok","items":[],"x":"`), append(bytes.Repeat([]byte("a"), 1<<20), []byte(`"}`)...)...)
	tests := []struct {
		name   string
		status int
		body   []byte
		code   string
		perm   string
	}{
		{"401", 401, []byte(`{}`), integration.CodeUpstreamUnauthorized, ""},
		{"403", 403, []byte(`{}`), integration.CodeMissingPermission, "%s"},
		{"404", 404, []byte(`{}`), integration.CodeUpstreamStatus, ""},
		{"500", 500, []byte(`{}`), integration.CodeUpstreamStatus, ""},
		{"503", 503, []byte(`{}`), integration.CodeUpstreamStatus, ""},
		{"not JSON", 200, []byte(`plain text`), integration.CodeInvalidResponse, ""},
		{"HTML login page", 200, nil, integration.CodeInvalidResponse, ""},
		{"over 1 MiB", 200, big, integration.CodeInvalidResponse, ""},
	}
	for _, tc := range tests {
		for _, c := range []struct{ typ, path, perm string }{
			{"opnsense.gateways", gatewaysPath, permGateways}, {"opnsense.traffic", trafficPath, permTraffic},
		} {
			t.Run(tc.name+" "+c.typ, func(t *testing.T) {
				r := newRig(t)
				body := tc.body
				if body == nil {
					body = fixture(t, "login-page.html")
				}
				r.f.set(c.path, tc.status, body)
				res := r.fetch(c.typ, `{"connection":"c1"}`)
				if code(res) != tc.code {
					t.Fatalf("code %q, want %q", code(res), tc.code)
				}
				if tc.code == integration.CodeMissingPermission && res.Error.Permission != c.perm {
					t.Errorf("permission %q, want %q", res.Error.Permission, c.perm)
				}
				for _, q := range r.f.requests() {
					if q.method != http.MethodGet {
						t.Errorf("method %s", q.method)
					}
				}
			})
		}
	}
}
