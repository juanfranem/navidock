package nextcloud

import (
	"encoding/json"
	"errors"
	"math"

	"github.com/juanfranem/navidock/internal/integration"
)

// kibPerGiB converts the KiB serverinfo reports memory in.
const kibPerGiB = 1024 * 1024

// infoData is the part of serverinfo's `ocs.data` the cards use. Every number
// is optional: an older or restricted server leaves some out.
type infoData struct {
	Nextcloud struct {
		System struct {
			CPULoad   json.RawMessage `json:"cpuload"` // [1, 5, 15 min] or false
			CPUNum    *int64          `json:"cpunum"`
			MemTotal  *int64          `json:"mem_total"` // KiB, -1 unknown
			MemFree   *int64          `json:"mem_free"`
			SwapTotal *int64          `json:"swap_total"`
			SwapFree  *int64          `json:"swap_free"`
			Apps      *struct {
				Updates *int64 `json:"num_updates_available"`
			} `json:"apps"`
		} `json:"system"`
		Storage struct {
			Files *int64 `json:"num_files"`
		} `json:"storage"`
		Shares struct {
			Shares *int64 `json:"num_shares"`
		} `json:"shares"`
	} `json:"nextcloud"`
	ActiveUsers struct {
		Last24h *int64 `json:"last24hours"`
	} `json:"activeUsers"`
}

// parseInfo reads the OCS envelope; `data` must be an object.
func parseInfo(body []byte) (*infoData, error) {
	var env struct {
		OCS struct {
			Data json.RawMessage `json:"data"`
		} `json:"ocs"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, invalid(err)
	}
	raw := env.OCS.Data
	if len(raw) == 0 || raw[0] != '{' {
		return nil, invalid(errors.New("no ocs.data object"))
	}
	var d infoData
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, invalid(err)
	}
	return &d, nil
}

// statsValue is the `counts` of users, files, shares and app updates; what
// the answer lacks is left out. The stat is the active users.
func statsValue(d *infoData) (integration.Value, error) {
	data := integration.CountsData{Items: []integration.CountItem{}}
	add := func(key string, n *int64) {
		if n != nil && *n >= 0 {
			data.Items = append(data.Items, integration.CountItem{LabelKey: key, Value: *n})
		}
	}
	add("activeUsers", d.ActiveUsers.Last24h)
	add("files", d.Nextcloud.Storage.Files)
	add("shares", d.Nextcloud.Shares.Shares)
	if a := d.Nextcloud.System.Apps; a != nil {
		add("appUpdates", a.Updates)
	}
	if len(data.Items) == 0 {
		return integration.Value{}, invalid(errors.New("no usage figures"))
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	v := integration.Value{Data: raw}
	if d.ActiveUsers.Last24h != nil && *d.ActiveUsers.Last24h >= 0 {
		v.Stat = &integration.Stat{Value: itoa(*d.ActiveUsers.Last24h)}
	}
	return v, nil
}

// systemValue is the `gauge` of memory, swap and CPU load.
func systemValue(d *infoData) (integration.Value, error) {
	s := d.Nextcloud.System
	data := integration.GaugeData{Items: []integration.GaugeItem{}}
	if g, ok := memGauge("memory", s.MemTotal, s.MemFree); ok {
		data.Items = append(data.Items, g)
	}
	if g, ok := memGauge("swap", s.SwapTotal, s.SwapFree); ok {
		data.Items = append(data.Items, g)
	}
	if g, ok := cpuGauge(s.CPULoad, s.CPUNum); ok {
		data.Items = append(data.Items, g)
	}
	if len(data.Items) == 0 {
		return integration.Value{}, invalid(errors.New("no system figures"))
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// memGauge is used memory in percent, with the used GiB in the middle; a
// missing, unknown (-1) or zero total gives no gauge.
func memGauge(key string, total, free *int64) (integration.GaugeItem, bool) {
	if total == nil || free == nil || *total <= 0 || *free < 0 || *free > *total {
		return integration.GaugeItem{}, false
	}
	used := *total - *free
	gib := round(float64(used)/kibPerGiB, 1)
	return integration.GaugeItem{
		LabelKey: key, Percent: clampPercent(float64(used) / float64(*total) * 100),
		Value: &gib, Unit: "GiB", Level: level(float64(used) / float64(*total) * 100),
	}, true
}

// cpuGauge is the 1-minute load over the number of CPUs (capped at 100 %),
// with the load itself in the middle.
func cpuGauge(raw json.RawMessage, cpus *int64) (integration.GaugeItem, bool) {
	var loads []float64
	if json.Unmarshal(raw, &loads) != nil || len(loads) == 0 || cpus == nil || *cpus <= 0 ||
		loads[0] < 0 || math.IsNaN(loads[0]) || math.IsInf(loads[0], 0) {
		return integration.GaugeItem{}, false
	}
	pct := loads[0] / float64(*cpus) * 100
	load := round(loads[0], 2)
	return integration.GaugeItem{LabelKey: "cpu", Percent: clampPercent(pct), Value: &load, Level: level(pct)}, true
}

// level colours the ring: warning from 75 %, error from 90 %.
func level(pct float64) string {
	switch {
	case pct >= 90:
		return "error"
	case pct >= 75:
		return "warning"
	}
	return ""
}

func clampPercent(p float64) int64 { return int64(math.Min(100, math.Max(0, math.Round(p)))) }

func round(f float64, decimals int) float64 {
	m := math.Pow10(decimals)
	return math.Round(f*m) / m
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
