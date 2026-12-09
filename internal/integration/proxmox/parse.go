package proxmox

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxRows is the `status` view's own row cap.
const maxRows = 50

type nodeEntry struct {
	Node   string   `json:"node"`
	Status string   `json:"status"`
	Mem    *float64 `json:"mem"`
	MaxMem *float64 `json:"maxmem"`
}

type guestEntry struct {
	VMID     json.Number `json:"vmid"`
	Name     string      `json:"name"`
	Node     string      `json:"node"`
	Type     string      `json:"type"`
	Status   string      `json:"status"`
	Template json.Number `json:"template"`
	Mem      *float64    `json:"mem"`
	MaxMem   *float64    `json:"maxmem"`
}

// usage is the memory in use, when both numbers are known and sensible.
func usage(mem, maxMem *float64) *integration.Usage {
	if mem == nil || maxMem == nil || *mem < 0 || *maxMem <= 0 || *maxMem > 1<<53 || math.IsNaN(*mem) {
		return nil
	}
	used := int64(math.Min(*mem, *maxMem))
	return &integration.Usage{Used: used, Total: int64(*maxMem)}
}

// nodesValue is the `proxmox.nodes` card. An answer with no node, or with
// none that reports its memory, means the token cannot audit the nodes
// (Sys.Audit): the API hides what the token may not see.
func nodesValue(data json.RawMessage, host string) (integration.Value, error) {
	var nodes []nodeEntry
	if err := json.Unmarshal(data, &nodes); err != nil {
		return integration.Value{}, invalid(err)
	}
	known := false
	for _, n := range nodes {
		if n.MaxMem != nil && *n.MaxMem > 0 {
			known = true
		}
	}
	if !known {
		return integration.Value{}, &integration.Error{Code: integration.CodeMissingPermission, Permission: permNodes,
			Err: errors.New("no node reports its statistics")}
	}
	rows := []integration.StatusRow{}
	online := 0
	for _, n := range nodes {
		name := strings.TrimSpace(n.Node)
		if name == "" {
			continue
		}
		state := "unknown"
		switch n.Status {
		case "online":
			state = "ok"
			online++
		case "offline":
			state = "error"
		}
		rows = append(rows, integration.StatusRow{Name: name, State: state, Usage: usage(n.Mem, n.MaxMem)})
	}
	slices.SortStableFunc(rows, func(a, b integration.StatusRow) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	total := len(rows)
	if len(rows) > maxRows {
		rows = rows[:maxRows]
	}
	return statusValue(host, rows, countStat(online, total, host))
}

func guestState(s string) string {
	switch s {
	case "running":
		return "running"
	case "stopped":
		return "stopped"
	case "paused", "suspended":
		return "paused"
	}
	return "unknown"
}

// guestsValue is the `proxmox.guests` card: templates are skipped, kind and
// node narrow the list, the stat counts what is left before `show`.
func guestsValue(data json.RawMessage, host string, o guestOptions) (integration.Value, error) {
	var guests []guestEntry
	if err := json.Unmarshal(data, &guests); err != nil {
		return integration.Value{}, invalid(err)
	}
	rows := []integration.StatusRow{}
	running, total := 0, 0
	for _, g := range guests {
		if g.Type != "qemu" && g.Type != "lxc" {
			continue
		}
		if t, err := g.Template.Int64(); err == nil && t != 0 {
			continue
		}
		if o.Kind == "qemu" && g.Type != "qemu" || o.Kind == "lxc" && g.Type != "lxc" {
			continue
		}
		if n := strings.TrimSpace(o.Node); n != "" && g.Node != n {
			continue
		}
		name := strings.TrimSpace(g.Name)
		if name == "" {
			name = strings.TrimSpace(g.VMID.String())
		}
		if name == "" {
			continue
		}
		state := guestState(g.Status)
		total++
		if state == "running" {
			running++
		}
		if o.Show == "running" && state != "running" {
			continue
		}
		row := integration.StatusRow{Name: name, State: state}
		if state == "running" {
			row.Usage = usage(g.Mem, g.MaxMem)
		}
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, func(a, b integration.StatusRow) int {
		if ra, rb := a.State == "running", b.State == "running"; ra != rb {
			if ra {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	if len(rows) > maxRows {
		rows = rows[:maxRows]
	}
	return statusValue(host, rows, &integration.Stat{Value: strconv.Itoa(running) + "/" + strconv.Itoa(total), Label: host})
}
