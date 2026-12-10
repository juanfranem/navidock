package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// Gauge levels (ADR 0059: the integration decides them).
const (
	warnAt  = 80
	errorAt = 95
)

// gatewayStats holds the fields of the gateway's latest statistics.
type gatewayStats struct {
	UptimeSec *float64 `json:"uptimeSec"`
	CPU       *float64 `json:"cpuUtilizationPct"`
	Memory    *float64 `json:"memoryUtilizationPct"`
	Uplink    *struct {
		Rx *float64 `json:"rxRateBps"`
		Tx *float64 `json:"txRateBps"`
	} `json:"uplink"`
}

// gatewayStatistics finds the site's gateway (the first device whose features
// hold "gateway") and reads its latest statistics. It returns nil, nil when
// there is no gateway; the device id is used in a path only if it is a UUID.
func gatewayStatistics(ctx context.Context, env integration.Env, base *url.URL, siteID string) (*gatewayStats, error) {
	devs, err := listDevices(ctx, env, base, siteID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(devs, func(d device) bool { return slices.Contains(d.Features, "gateway") })
	if i < 0 {
		return nil, nil
	}
	if !uuidPattern.MatchString(devs[i].ID) {
		return nil, invalid(errors.New("the gateway id is not a UUID"))
	}
	body, err := get(ctx, env, base, nil, "sites", siteID, "devices", devs[i].ID, "statistics", "latest")
	if err != nil {
		return nil, err
	}
	var s gatewayStats
	if err := json.Unmarshal(body, &s); err != nil {
		return nil, invalid(err)
	}
	return &s, nil
}

func finite(v *float64) (float64, bool) {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return 0, false
	}
	return *v, true
}

func round(v float64, places int) float64 {
	p := math.Pow10(places)
	return math.Round(v*p) / p
}

func clampPercent(v float64) int64 { return int64(math.Round(math.Min(100, math.Max(0, v)))) }

func level(v float64) string {
	switch {
	case v >= errorAt:
		return "error"
	case v >= warnAt:
		return "warning"
	}
	return ""
}

// gaugeValue is the `unifi.gateway` card: CPU and memory meters and the boot
// time. Without a gateway the gauge is empty.
func gaugeValue(ctx context.Context, env integration.Env, base *url.URL, siteID string) (integration.Value, error) {
	s, err := gatewayStatistics(ctx, env, base, siteID)
	if err != nil {
		return integration.Value{}, err
	}
	g := integration.GaugeData{Items: []integration.GaugeItem{}}
	if s != nil {
		for _, m := range []struct {
			key string
			v   *float64
		}{{"cpu", s.CPU}, {"memory", s.Memory}} {
			if v, ok := finite(m.v); ok {
				shown := round(v, 1)
				g.Items = append(g.Items, integration.GaugeItem{
					LabelKey: m.key, Percent: clampPercent(v), Value: &shown, Unit: "%", Level: level(v),
				})
			}
		}
		if up, ok := finite(s.UptimeSec); ok && up >= 0 && env.Now != nil {
			g.UpSince = env.Now().Add(-time.Duration(up) * time.Second).UTC().Truncate(time.Second).Format(time.RFC3339)
		}
	}
	data, err := json.Marshal(g)
	return integration.Value{Data: data}, err
}

// wanValue is the `unifi.wan` card: the gateway's uplink download and upload
// in Mbit/s, kept by the host (Env.Record, ADR 0059). The API's rates are read
// as bits per second (ADR 0078).
func wanValue(ctx context.Context, env integration.Env, base *url.URL, siteID string) (integration.Value, error) {
	s, err := gatewayStatistics(ctx, env, base, siteID)
	if err != nil {
		return integration.Value{}, err
	}
	d := integration.ChartData{Series: []integration.ChartSeries{}}
	var stat *integration.Stat
	if s != nil && s.Uplink != nil {
		zero := 0.0
		for _, m := range []struct {
			key string
			v   *float64
		}{{"down", s.Uplink.Rx}, {"up", s.Uplink.Tx}} {
			bps, ok := finite(m.v)
			if !ok || bps < 0 {
				continue
			}
			mbit := round(bps/1e6, 2)
			d.Series = append(d.Series, integration.ChartSeries{LabelKey: m.key, Unit: "Mbit/s", Min: &zero, Points: env.Record(m.key, mbit)})
			if m.key == "down" {
				stat = &integration.Stat{Value: strconv.FormatFloat(mbit, 'f', -1, 64), Unit: "Mbit/s"}
			}
		}
	}
	data, err := json.Marshal(d)
	return integration.Value{Data: data, Stat: stat}, err
}
