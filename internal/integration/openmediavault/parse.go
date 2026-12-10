package openmediavault

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxFilesystems caps the rows of openmediavault.filesystems.
const maxFilesystems = 50

// Alarm levels of the meters (as the unraid system card): warning from, error from.
const (
	cpuWarning, memoryWarning = 80, 85
	errorLevel                = 95
)

// information is the answer of system.getInformation. The member names are
// those of OpenMediaVault 6 and 7 (engined/rpc/system.inc); unknown members
// are ignored and a missing number means no meter. Sizes arrive as strings.
type information struct {
	CPUUtilization json.RawMessage `json:"cpuUtilization"`
	CPUUsage       json.RawMessage `json:"cpuUsage"`
	MemTotal       json.RawMessage `json:"memTotal"`
	MemUsed        json.RawMessage `json:"memUsed"`
	MemUtilization json.RawMessage `json:"memUtilization"`
	Uptime         json.RawMessage `json:"uptime"`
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

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func level(pct, warning int64) string {
	switch {
	case pct >= errorLevel:
		return "error"
	case pct >= warning:
		return "warning"
	}
	return ""
}

func firstNumber(raws ...json.RawMessage) (float64, bool) {
	for _, r := range raws {
		if v, ok := number(r); ok {
			return v, true
		}
	}
	return 0, false
}

// memory is the memory in use as a percent, from memUtilization or from
// memUsed over memTotal.
func (i information) memory() (pct float64, used, total float64, haveBytes, ok bool) {
	u, okU := number(i.MemUsed)
	t, okT := number(i.MemTotal)
	haveBytes = okU && okT && t > 0 && u <= t
	if v, found := number(i.MemUtilization); found {
		return v, u, t, haveBytes, true
	}
	if haveBytes {
		return u / t * 100, u, t, true, true
	}
	return 0, 0, 0, false, false
}

// upSince is the boot time as an RFC 3339 time in UTC whole seconds, from the
// uptime in seconds; "" when it is absent.
func (i information) upSince(now time.Time) string {
	s, ok := number(i.Uptime)
	if !ok || s > 100*365*24*3600 {
		return ""
	}
	return now.Add(-time.Duration(s) * time.Second).UTC().Truncate(time.Second).Format(time.RFC3339)
}

// systemValue builds the `gauge` value: CPU and memory and the boot time;
// stat = CPU %.
func systemValue(i information, now time.Time) (integration.Value, error) {
	g := integration.GaugeData{Items: []integration.GaugeItem{}, UpSince: i.upSince(now)}
	var stat *integration.Stat
	if v, ok := firstNumber(i.CPUUtilization, i.CPUUsage); ok {
		pct := clampPercent(v)
		g.Items = append(g.Items, integration.GaugeItem{LabelKey: "cpu", Percent: pct, Level: level(pct, cpuWarning)})
		stat = &integration.Stat{Value: strconv.FormatInt(pct, 10), Unit: "%"}
	}
	if v, used, _, haveBytes, ok := i.memory(); ok {
		pct := clampPercent(v)
		item := integration.GaugeItem{LabelKey: "memory", Percent: pct, Level: level(pct, memoryWarning)}
		if haveBytes {
			gb := round1(used / 1e9)
			item.Value, item.Unit = &gb, "GB"
		}
		g.Items = append(g.Items, item)
	}
	out, err := json.Marshal(g)
	return integration.Value{Data: out, Stat: stat}, err
}

// Status codes of a file system in OpenMediaVault (filesystemmgmt).
const (
	fsOnline       = 1
	fsInitializing = 2
	fsMissing      = 3
)

// filesystem is one item of filesystemmgmt.enumerateMountedFilesystems.
type filesystem struct {
	DeviceFile string          `json:"devicefile"`
	Label      string          `json:"label"`
	Mounted    *bool           `json:"mounted"`
	Status     json.RawMessage `json:"status"`
	Size       json.RawMessage `json:"size"`
	Available  json.RawMessage `json:"available"`
}

// state: mounted and online is ok, not mounted is stopped, a missing device is
// an error, anything else is unknown.
func (f filesystem) state() string {
	status, hasStatus := number(f.Status)
	switch {
	case hasStatus && int(status) == fsMissing, strings.TrimSpace(f.DeviceFile) == "" && strings.TrimSpace(f.Label) == "":
		return "error"
	case f.Mounted != nil && !*f.Mounted:
		return "stopped"
	case f.Mounted == nil:
		return "unknown"
	case !hasStatus || int(status) == fsOnline:
		return "ok"
	case int(status) == fsInitializing:
		return "warning"
	}
	return "unknown"
}

// filesystemsValue builds the `status` value: one row per file system; stat =
// mounted/total.
func filesystemsValue(list []filesystem) (integration.Value, error) {
	rows := []integration.StatusRow{}
	mounted, total := 0, 0
	for _, f := range list {
		name := strings.TrimSpace(f.Label)
		if name == "" {
			name = strings.TrimSpace(f.DeviceFile)
		}
		if name == "" {
			name = "?"
		}
		total++
		row := integration.StatusRow{Name: truncate(name, 100), State: f.state()}
		if f.Mounted != nil && *f.Mounted {
			mounted++
		}
		size, okS := number(f.Size)
		avail, okA := number(f.Available)
		if okS && okA && size > 0 && avail <= size && size < 1<<53 {
			row.Usage = &integration.Usage{Used: int64(size - avail), Total: int64(size)}
		}
		if len(rows) < maxFilesystems {
			rows = append(rows, row)
		}
	}
	data, err := json.Marshal(integration.StatusData{Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(mounted) + "/" + strconv.Itoa(total)}}, nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
