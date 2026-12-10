package synology

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxVolumes caps the rows of synology.volumes.
const maxVolumes = 50

// Alarm levels of the meters (as the unraid system card): warning from, error from.
const (
	cpuWarning, memoryWarning = 80, 85
	errorLevel                = 95
)

// utilization is data of SYNO.Core.System.Utilization. The names come from
// DSM's web UI; unknown members are ignored and a missing number means no meter.
type utilization struct {
	CPU *struct {
		User   json.RawMessage `json:"user_load"`
		System json.RawMessage `json:"system_load"`
		Other  json.RawMessage `json:"other_load"`
	} `json:"cpu"`
	Memory *struct {
		RealUsage json.RawMessage `json:"real_usage"`
	} `json:"memory"`
}

// number reads a number sent as a JSON number or a string.
func number(raw json.RawMessage) (float64, bool) {
	s := strings.TrimSpace(string(raw))
	if uq, err := strconv.Unquote(s); err == nil {
		s = uq
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) && f >= 0
}

func clampPercent(v float64) int64 { return int64(math.Min(100, math.Max(0, math.Round(v)))) }

func level(pct, warning int64) string {
	switch {
	case pct >= errorLevel:
		return "error"
	case pct >= warning:
		return "warning"
	}
	return ""
}

// cpu is user + system + other load, whichever are present (at least one).
func (u utilization) cpu() (float64, bool) {
	if u.CPU == nil {
		return 0, false
	}
	sum, found := 0.0, false
	for _, raw := range []json.RawMessage{u.CPU.User, u.CPU.System, u.CPU.Other} {
		if v, ok := number(raw); ok {
			sum += v
			found = true
		}
	}
	return sum, found
}

func (u utilization) memory() (float64, bool) {
	if u.Memory == nil {
		return 0, false
	}
	return number(u.Memory.RealUsage)
}

// systemValue builds the `gauge` value: CPU and memory; stat = CPU %.
func systemValue(u utilization) (integration.Value, error) {
	g := integration.GaugeData{Items: []integration.GaugeItem{}}
	var stat *integration.Stat
	if v, ok := u.cpu(); ok {
		pct := clampPercent(v)
		g.Items = append(g.Items, integration.GaugeItem{LabelKey: "cpu", Percent: pct, Level: level(pct, cpuWarning)})
		stat = &integration.Stat{Value: strconv.FormatInt(pct, 10), Unit: "%"}
	}
	if v, ok := u.memory(); ok {
		pct := clampPercent(v)
		g.Items = append(g.Items, integration.GaugeItem{LabelKey: "memory", Percent: pct, Level: level(pct, memoryWarning)})
	}
	out, err := json.Marshal(g)
	return integration.Value{Data: out, Stat: stat}, err
}

// storage is data of SYNO.Storage.CGI.Storage load_info.
type storage struct {
	Volumes []struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
		VolPath     string `json:"vol_path"`
		Status      string `json:"status"`
		Size        *struct {
			Used  json.RawMessage `json:"used"`
			Total json.RawMessage `json:"total"`
		} `json:"size"`
	} `json:"volumes"`
}

// volumeStates maps DSM's volume status onto the `status` states.
var volumeStates = map[string]string{
	"normal": "ok", "degraded": "warning", "attention": "warning", "crashed": "error",
}

func mapState(status string) string {
	if s, ok := volumeStates[strings.ToLower(strings.TrimSpace(status))]; ok {
		return s
	}
	return "unknown"
}

// volumesValue builds the `status` value: one row per volume; stat = normal/total.
func volumesValue(s storage) (integration.Value, error) {
	rows := []integration.StatusRow{}
	normal, total := 0, 0
	for _, v := range s.Volumes {
		name := strings.TrimSpace(v.DisplayName)
		if name == "" {
			name = strings.TrimSpace(v.VolPath)
		}
		if name == "" {
			name = strings.TrimSpace(v.ID)
		}
		if name == "" {
			continue
		}
		total++
		row := integration.StatusRow{Name: truncate(name, 100), State: mapState(v.Status)}
		if row.State == "ok" {
			normal++
		}
		if v.Size != nil {
			used, okU := number(v.Size.Used)
			size, okT := number(v.Size.Total)
			if okU && okT && size > 0 && used <= size && size < 1<<53 {
				row.Usage = &integration.Usage{Used: int64(used), Total: int64(size)}
			}
		}
		if len(rows) < maxVolumes {
			rows = append(rows, row)
		}
	}
	data, err := json.Marshal(integration.StatusData{Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(normal) + "/" + strconv.Itoa(total)}}, nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
