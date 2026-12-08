package unraid

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// arrayData is the part of the array query's answer this package reads
// (schema: UnraidArray, ArrayDisk, ArrayCapacity, InfoOs).
type arrayData struct {
	Array *array `json:"array"`
	Info  *struct {
		OS *struct {
			Hostname string `json:"hostname"`
		} `json:"os"`
	} `json:"info"`
}

type array struct {
	State    string `json:"state"`
	Capacity struct {
		Kilobytes struct {
			Used  json.RawMessage `json:"used"`
			Total json.RawMessage `json:"total"`
		} `json:"kilobytes"`
	} `json:"capacity"`
	Parities []disk `json:"parities"`
	Disks    []disk `json:"disks"`
	Caches   []disk `json:"caches"`
}

type disk struct {
	Name   string          `json:"name"`
	Status string          `json:"status"`
	Temp   json.RawMessage `json:"temp"`
	FsSize json.RawMessage `json:"fsSize"`
	FsUsed json.RawMessage `json:"fsUsed"`
}

// arrayStates maps ArrayState onto the status vocabulary; STARTED is "ok"
// unless a disk says otherwise (arrayValue).
var arrayStates = map[string]string{
	"STARTED":                "ok",
	"STOPPED":                "stopped",
	"NEW_ARRAY":              "warning",
	"RECON_DISK":             "warning",
	"DISABLE_DISK":           "warning",
	"SWAP_DSBL":              "warning",
	"INVALID_EXPANSION":      "error",
	"PARITY_NOT_BIGGEST":     "error",
	"TOO_MANY_MISSING_DISKS": "error",
	"NEW_DISK_TOO_SMALL":     "error",
	"NO_DATA_DISKS":          "error",
}

// diskStates maps ArrayDiskStatus; DISK_NP (an empty slot) is not a disk.
var diskStates = map[string]string{
	"DISK_OK":         "ok",
	"DISK_NEW":        "warning",
	"DISK_DSBL_NEW":   "warning",
	"DISK_NP_MISSING": "error",
	"DISK_INVALID":    "error",
	"DISK_WRONG":      "error",
	"DISK_DSBL":       "error",
	"DISK_NP_DSBL":    "error",
}

const emptySlot = "DISK_NP"

func mapState(m map[string]string, s string) string {
	if v, ok := m[s]; ok {
		return v
	}
	return "unknown"
}

// kilobytes reads a size in KiB, sent as a JSON number or a string
// (BigInt, Capacity), as bytes; false when it is not a whole number in
// [0, 2^53] bytes.
func kilobytes(raw json.RawMessage) (int64, bool) {
	s := strings.TrimSpace(string(raw))
	if uq, err := strconv.Unquote(s); err == nil {
		s = uq
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 || n > (1<<53)/1024 {
		return 0, false
	}
	return n * 1024, true
}

// usage is used/total in bytes, or nil when either is missing or total is 0.
func usage(usedRaw, totalRaw json.RawMessage) *integration.Usage {
	used, okU := kilobytes(usedRaw)
	total, okT := kilobytes(totalRaw)
	if !okU || !okT || total == 0 || used > total {
		return nil
	}
	return &integration.Usage{Used: used, Total: total}
}

// arrayValue builds the `status` value: the array as summary, then the
// parity, data and cache disks; stat = used %.
func arrayValue(a array, host string) (integration.Value, error) {
	summary := integration.StatusRow{
		Name:  host,
		State: mapState(arrayStates, a.State),
		Usage: usage(a.Capacity.Kilobytes.Used, a.Capacity.Kilobytes.Total),
	}
	items := []integration.StatusRow{}
	troubled := false
	for _, group := range [][]disk{a.Parities, a.Disks, a.Caches} {
		for _, d := range group {
			if d.Status == emptySlot || strings.TrimSpace(d.Name) == "" {
				continue
			}
			row := integration.StatusRow{
				Name:  d.Name,
				State: mapState(diskStates, d.Status),
				Usage: usage(d.FsUsed, d.FsSize),
			}
			if t, err := strconv.ParseInt(string(d.Temp), 10, 64); err == nil && t >= -40 && t <= 150 {
				row.Temp = &t
			}
			troubled = troubled || row.State == "error" || row.State == "warning"
			items = append(items, row)
		}
	}
	if summary.State == "ok" && troubled {
		summary.State = "warning"
	}
	v := integration.Value{}
	if u := summary.Usage; u != nil {
		pct := int(math.Round(float64(u.Used) / float64(u.Total) * 100))
		v.Stat = &integration.Stat{Value: strconv.Itoa(pct), Unit: "%", Label: host}
	}
	data, err := json.Marshal(integration.StatusData{Summary: &summary, Items: items})
	if err != nil {
		return integration.Value{}, err
	}
	v.Data = data
	return v, nil
}
