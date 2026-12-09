package unraid

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// Constant read queries of the system and load cards (M13b1, ADR 0041).
const (
	systemQuery = `query { metrics { cpu { percentTotal } memory { total available percentTotal } } info { os { uptime } } }`
	loadQuery   = `query { metrics { cpu { percentTotal } memory { percentTotal } } }`
)

// metricsData is the part of the answers this file reads (schema: Metrics,
// CpuUtilization, MemoryUtilization, InfoOs). A field is a pointer, or raw,
// so an absent or null one is told from zero.
type metricsData struct {
	Metrics *struct {
		CPU *struct {
			PercentTotal *float64 `json:"percentTotal"`
		} `json:"cpu"`
		Memory *struct {
			Total        json.RawMessage `json:"total"`
			Available    json.RawMessage `json:"available"`
			PercentTotal *float64        `json:"percentTotal"`
		} `json:"memory"`
	} `json:"metrics"`
	Info *struct {
		OS *struct {
			// Uptime is the boot time as an ISO string (InfoOs.uptime).
			Uptime json.RawMessage `json:"uptime"`
		} `json:"os"`
	} `json:"info"`
}

// cpu is the CPU utilisation, and false when the answer has none.
func (d metricsData) cpu() (float64, bool) {
	if d.Metrics == nil || d.Metrics.CPU == nil || d.Metrics.CPU.PercentTotal == nil {
		return 0, false
	}
	return *d.Metrics.CPU.PercentTotal, true
}

// memory is the memory utilisation, and false when the answer has none.
func (d metricsData) memory() (float64, bool) {
	if d.Metrics == nil || d.Metrics.Memory == nil || d.Metrics.Memory.PercentTotal == nil {
		return 0, false
	}
	return *d.Metrics.Memory.PercentTotal, true
}

func (d metricsData) usable() bool {
	_, c := d.cpu()
	_, m := d.memory()
	return c || m
}

// bootTime is info.os.uptime as an RFC 3339 time in UTC whole seconds, or ""
// when it is absent or not a time.
func (d metricsData) bootTime() string {
	if d.Info == nil || d.Info.OS == nil {
		return ""
	}
	var s string
	if json.Unmarshal(d.Info.OS.Uptime, &s) != nil {
		return ""
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	return t.UTC().Truncate(time.Second).Format(time.RFC3339)
}

// Alarm levels of the meters: warning from, error from (percent).
const (
	cpuWarning, memoryWarning = 80, 85
	errorLevel                = 95
)

// clampPercent is v rounded to a whole percent in [0, 100].
func clampPercent(v float64) int64 {
	return int64(math.Min(100, math.Max(0, math.Round(v))))
}

func level(pct int64, warning int64) string {
	switch {
	case pct >= errorLevel:
		return "error"
	case pct >= warning:
		return "warning"
	}
	return ""
}

// number reads a size sent as a JSON number or a string (BigInt).
func number(raw json.RawMessage) (float64, bool) {
	s := strings.TrimSpace(string(raw))
	if uq, err := strconv.Unquote(s); err == nil {
		s = uq
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) && f >= 0
}

// round1 is v rounded to one decimal.
func round1(v float64) float64 { return math.Round(v*10) / 10 }

// fetchSystem is the `unraid.system` card: CPU and memory meters, and the
// boot time for the uptime line.
func fetchSystem(ctx context.Context, env integration.Env, base *url.URL) (integration.Value, error) {
	var data metricsData
	if err := query(ctx, env, base, systemQuery, &data, permInfo, func() bool { return data.usable() }); err != nil {
		return integration.Value{}, err
	}
	g := integration.GaugeData{Items: []integration.GaugeItem{}, UpSince: data.bootTime()}
	if v, ok := data.cpu(); ok {
		pct := clampPercent(v)
		g.Items = append(g.Items, integration.GaugeItem{LabelKey: "cpu", Percent: pct, Level: level(pct, cpuWarning)})
	}
	if v, ok := data.memory(); ok {
		pct := clampPercent(v)
		item := integration.GaugeItem{LabelKey: "memory", Percent: pct, Level: level(pct, memoryWarning)}
		total, okT := number(data.Metrics.Memory.Total)
		avail, okA := number(data.Metrics.Memory.Available)
		if okT && okA && avail <= total {
			used := round1((total - avail) / 1e9)
			item.Value, item.Unit = &used, "GB"
		}
		g.Items = append(g.Items, item)
	}
	out, err := json.Marshal(g)
	return integration.Value{Data: out}, err
}

// fetchLoad is the `unraid.load` card: CPU and memory history, kept by the
// host (Env.Record, ADR 0059), and the last CPU value as the stat.
func fetchLoad(ctx context.Context, env integration.Env, base *url.URL) (integration.Value, error) {
	var data metricsData
	if err := query(ctx, env, base, loadQuery, &data, permInfo, func() bool { return data.usable() }); err != nil {
		return integration.Value{}, err
	}
	lo, hi := 0.0, 100.0
	series := func(key string, v float64) integration.ChartSeries {
		return integration.ChartSeries{
			LabelKey: key, Unit: "%", Min: &lo, Max: &hi,
			Points: env.Record(key, round1(v)),
		}
	}
	d := integration.ChartData{Series: []integration.ChartSeries{}}
	var stat *integration.Stat
	if v, ok := data.cpu(); ok {
		d.Series = append(d.Series, series("cpu", v))
		stat = &integration.Stat{Value: strconv.FormatFloat(round1(v), 'f', -1, 64), Unit: "%"}
	}
	if v, ok := data.memory(); ok {
		d.Series = append(d.Series, series("memory", v))
	}
	out, err := json.Marshal(d)
	return integration.Value{Data: out, Stat: stat}, err
}
