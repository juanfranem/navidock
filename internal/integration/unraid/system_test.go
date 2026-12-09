package unraid

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	wantSystemQuery = `query { metrics { cpu { percentTotal } memory { total available percentTotal } } info { os { uptime } } }`
	wantLoadQuery   = `query { metrics { cpu { percentTotal } memory { percentTotal } } }`
)

func gaugeOf(t *testing.T, v integration.Value) integration.GaugeData {
	t.Helper()
	var d integration.GaugeData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func metricsBody(cpu, mem string) []byte {
	return []byte(fmt.Sprintf(`{"data":{"metrics":{"cpu":%s,"memory":%s},"info":{"os":{"uptime":"2026-11-27T08:00:00.000Z"}}}}`, cpu, mem))
}

func TestSystemRequestAndMapping(t *testing.T) {
	for _, fx := range []string{"system.json", "system-strings.json"} {
		t.Run(fx, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.system = fx })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.system", u.srv.URL), env())
			if err != nil {
				t.Fatal(err)
			}
			reqs := u.requests()
			if len(reqs) != 1 || reqs[0].query != wantSystemQuery || reqs[0].key != testKey || reqs[0].method != http.MethodPost {
				t.Fatalf("requests = %+v", reqs)
			}
			if v.Stat != nil {
				t.Errorf("stat = %+v, want none", v.Stat)
			}
			g := gaugeOf(t, v)
			if len(g.Items) != 2 || g.UpSince != "2026-11-27T08:00:00Z" {
				t.Fatalf("gauge = %+v", g)
			}
			cpu, mem := g.Items[0], g.Items[1]
			if cpu.LabelKey != "cpu" || cpu.Percent != 37 || cpu.Value != nil || cpu.Level != "" {
				t.Errorf("cpu = %+v", cpu)
			}
			if mem.LabelKey != "memory" || mem.Percent != 75 || mem.Value == nil || *mem.Value != 25.8 || mem.Unit != "GB" || mem.Level != "" {
				t.Errorf("memory = %+v", mem)
			}
			// The host accepts what the integration returns.
			if _, err := integration.CheckValueWith("gauge", false, v, map[string]string{"cpu": "CPU", "memory": "Memory"}); err != nil {
				t.Errorf("host check: %v", err)
			}
		})
	}
}

func TestSystemLevelsAndClamping(t *testing.T) {
	tests := []struct {
		cpu, mem       float64
		wantCPU, wantM string
		pctCPU, pctM   int64
	}{
		{79.4, 84.4, "", "", 79, 84},
		{80, 85, "warning", "warning", 80, 85},
		{79.5, 84.5, "warning", "warning", 80, 85},
		{94.4, 94.4, "warning", "warning", 94, 94},
		{95, 95, "error", "error", 95, 95},
		{100, 100, "error", "error", 100, 100},
		{150, 250, "error", "error", 100, 100},
		{-3, -0.2, "", "", 0, 0},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%v/%v", tt.cpu, tt.mem), func(t *testing.T) {
			u := newUpstream(t)
			body := metricsBody(fmt.Sprintf(`{"percentTotal":%v}`, tt.cpu), fmt.Sprintf(`{"total":1000,"available":100,"percentTotal":%v}`, tt.mem))
			u.set(func(u *upstream) { u.body = body })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.system", u.srv.URL), env())
			if err != nil {
				t.Fatal(err)
			}
			g := gaugeOf(t, v)
			if g.Items[0].Percent != tt.pctCPU || g.Items[0].Level != tt.wantCPU || g.Items[1].Percent != tt.pctM || g.Items[1].Level != tt.wantM {
				t.Errorf("items = %+v", g.Items)
			}
		})
	}
}

func TestSystemPartialAndErrors(t *testing.T) {
	tests := []struct {
		name  string
		body  []byte
		fx    string
		items []string
		code  string
		perm  string
		up    string
	}{
		{"no memory", metricsBody(`{"percentTotal":10}`, `null`), "", []string{"cpu"}, "", "", "2026-11-27T08:00:00Z"},
		{"no cpu", metricsBody(`null`, `{"total":2000000000,"available":1000000000,"percentTotal":50}`), "", []string{"memory"}, "", "", "2026-11-27T08:00:00Z"},
		{"cpu without a number", metricsBody(`{}`, `{"total":1,"available":1,"percentTotal":50}`), "", []string{"memory"}, "", "", "2026-11-27T08:00:00Z"},
		{"memory sizes missing: percent only", metricsBody(`{"percentTotal":10}`, `{"percentTotal":50}`), "", []string{"cpu", "memory"}, "", "", "2026-11-27T08:00:00Z"},
		{"no uptime", []byte(`{"data":{"metrics":{"cpu":{"percentTotal":10},"memory":null},"info":null}}`), "", []string{"cpu"}, "", "", ""},
		{"uptime that is not a time", []byte(`{"data":{"metrics":{"cpu":{"percentTotal":10},"memory":null},"info":{"os":{"uptime":"3 days"}}}}`), "", []string{"cpu"}, "", "", ""},
		{"uptime as a number", []byte(`{"data":{"metrics":{"cpu":{"percentTotal":10},"memory":null},"info":{"os":{"uptime":12}}}}`), "", []string{"cpu"}, "", "", ""},
		{"uptime with an offset", []byte(`{"data":{"metrics":{"cpu":{"percentTotal":10},"memory":null},"info":{"os":{"uptime":"2026-11-27T10:00:00+02:00"}}}}`), "", []string{"cpu"}, "", "", "2026-11-27T08:00:00Z"},
		{"both missing", metricsBody(`null`, `null`), "", nil, integration.CodeInvalidResponse, "", ""},
		{"metrics null, no error", []byte(`{"data":{"metrics":null,"info":null}}`), "", nil, integration.CodeInvalidResponse, "", ""},
		{"metrics refused", nil, "system-no-metrics.json", nil, integration.CodeMissingPermission, "INFO:READ_ANY", ""},
		{"older API without metrics", nil, "errors-validation.json", nil, integration.CodeInvalidResponse, "", ""},
		{"UNAUTHENTICATED", nil, "errors-unauthenticated.json", nil, integration.CodeUpstreamUnauthorized, "", ""},
		{"wrong type", []byte(`{"data":{"metrics":{"cpu":"x"}}}`), "", nil, integration.CodeInvalidResponse, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body, u.system = tt.body, tt.fx })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.system", u.srv.URL), env())
			if c, _ := code(err); c != tt.code || permissionOf(err) != tt.perm {
				t.Fatalf("err = %v, want %q %q", err, tt.code, tt.perm)
			}
			if tt.code != "" {
				return
			}
			g := gaugeOf(t, v)
			var got []string
			for _, it := range g.Items {
				got = append(got, it.LabelKey)
			}
			if strings.Join(got, ",") != strings.Join(tt.items, ",") || g.UpSince != tt.up {
				t.Errorf("gauge = %+v, want %v up %q", g, tt.items, tt.up)
			}
		})
	}
}

func TestSystemMemoryValue(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) {
		u.body = metricsBody(`{"percentTotal":1}`, `{"total":"16000000000","available":"15960000000","percentTotal":0.25}`)
	})
	v, err := New().Fetch(context.Background(), cardOf(t, "unraid.system", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	if m := gaugeOf(t, v).Items[1]; m.Value == nil || *m.Value != 0 || m.Unit != "GB" || m.Percent != 0 {
		t.Errorf("memory = %+v (0.04 GB rounds to 0.0)", m)
	}
}

func TestLoadRequestAndRecording(t *testing.T) {
	u := newUpstream(t)
	clk := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	now := func() time.Time { return clk }
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: keyFor(t, u.srv.URL), Now: now})
	c := cardOf(t, "unraid.load", u.srv.URL)
	var last integration.Result
	for i := range 3 {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		last, _ = f.Refresh(reg, c).Wait(ctx)
		cancel()
		if last.Value == nil {
			t.Fatalf("fetch %d: %+v", i, last.Error)
		}
		clk = clk.Add(time.Minute)
	}
	reqs := u.requests()
	if len(reqs) != 3 || reqs[0].query != wantLoadQuery || reqs[0].key != testKey {
		t.Fatalf("requests = %+v", reqs)
	}
	var d integration.ChartData
	if err := json.Unmarshal(last.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Series) != 2 || d.Series[0].LabelKey != "cpu" || d.Series[1].LabelKey != "memory" {
		t.Fatalf("series = %+v", d.Series)
	}
	for _, s := range d.Series {
		if len(s.Points) != 3 || s.Unit != "%" || s.Min == nil || *s.Min != 0 || s.Max == nil || *s.Max != 100 {
			t.Errorf("%s = %+v", s.LabelKey, s)
		}
		for i, p := range s.Points {
			want := clk.Add(time.Duration(i-3) * time.Minute).Format(time.RFC3339)
			if p.T != want || p.V == nil {
				t.Errorf("%s point %d = %+v, want %s", s.LabelKey, i, p, want)
			}
		}
	}
	if v := *d.Series[0].Points[2].V; v != 37.2 {
		t.Errorf("cpu = %v, want 37.2 (one decimal)", v)
	}
	if v := *d.Series[1].Points[2].V; v != 75.1 {
		t.Errorf("memory = %v, want 75.1", v)
	}
	if s := last.Value.Stat; s == nil || s.Value != "37.2" || s.Unit != "%" || s.Label != "" {
		t.Errorf("stat = %+v", s)
	}
}

func TestLoadWithoutRecorderKeepsOnePoint(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), cardOf(t, "unraid.load", u.srv.URL), env())
	if err != nil {
		t.Fatal(err)
	}
	var d integration.ChartData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Series) != 2 || len(d.Series[0].Points) != 1 || len(d.Series[1].Points) != 1 {
		t.Fatalf("series = %+v", d.Series)
	}
}

func TestLoadPartialAndErrors(t *testing.T) {
	tests := []struct {
		name   string
		body   []byte
		fx     string
		series []string
		stat   bool
		code   string
		perm   string
	}{
		{"memory only", []byte(`{"data":{"metrics":{"cpu":null,"memory":{"percentTotal":40}}}}`), "", []string{"memory"}, false, "", ""},
		{"cpu only", []byte(`{"data":{"metrics":{"cpu":{"percentTotal":40},"memory":null}}}`), "", []string{"cpu"}, true, "", ""},
		{"nothing", []byte(`{"data":{"metrics":{"cpu":null,"memory":null}}}`), "", nil, false, integration.CodeInvalidResponse, ""},
		{"refused", nil, "system-no-metrics.json", nil, false, integration.CodeMissingPermission, "INFO:READ_ANY"},
		{"older API", nil, "errors-validation.json", nil, false, integration.CodeInvalidResponse, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body, u.load = tt.body, tt.fx })
			v, err := New().Fetch(context.Background(), cardOf(t, "unraid.load", u.srv.URL), env())
			if c, _ := code(err); c != tt.code || permissionOf(err) != tt.perm {
				t.Fatalf("err = %v, want %q %q", err, tt.code, tt.perm)
			}
			if tt.code != "" {
				return
			}
			var d integration.ChartData
			if err := json.Unmarshal(v.Data, &d); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, s := range d.Series {
				got = append(got, s.LabelKey)
			}
			if strings.Join(got, ",") != strings.Join(tt.series, ",") || (v.Stat != nil) != tt.stat {
				t.Errorf("series %v stat %+v, want %v %v", got, v.Stat, tt.series, tt.stat)
			}
		})
	}
}

func TestSystemAndLoadHTTPErrors(t *testing.T) {
	for _, typ := range []string{"unraid.system", "unraid.load", "unraid.shares", "unraid.ups", "unraid.notifications"} {
		for _, tt := range errorCases {
			t.Run(typ+"/"+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				u.set(func(u *upstream) {
					u.status, u.body = tt.status, tt.body
					u.system, u.load, u.shares = tt.fixture, tt.fixture, tt.fixture
					u.ups, u.notifications, u.warnings = tt.fixture, tt.fixture, tt.fixture
				})
				_, err := New().Fetch(context.Background(), cardOf(t, typ, u.srv.URL), env())
				if c, s := code(err); c != tt.code || s != tt.upCode {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
				}
			})
		}
	}
}
