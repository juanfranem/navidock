package truenas

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxDisks is the most rows the disks card shows (the status view's own cap).
const maxDisks = 50

// vdev is one node of a pool's topology: a disk, or a group of vdevs.
type vdev struct {
	Type   string  `json:"type"`
	Name   string  `json:"name"`
	Disk   *string `json:"disk"`
	Status string  `json:"status"`
	Stats  struct {
		Read     int64 `json:"read_errors"`
		Write    int64 `json:"write_errors"`
		Checksum int64 `json:"checksum_errors"`
	} `json:"stats"`
	Children []vdev `json:"children"`
}

type pool struct {
	Name      string            `json:"name"`
	Status    string            `json:"status"`
	Healthy   *bool             `json:"healthy"`
	Size      *int64            `json:"size"`
	Allocated *int64            `json:"allocated"`
	Topology  map[string][]vdev `json:"topology"`
}

// topologyKeys is the order the groups of a pool are listed in.
var topologyKeys = []string{"data", "log", "cache", "spare", "special", "dedup"}

// queryPools is pool.query with only the fields the cards use.
func queryPools(ctx context.Context, env integration.Env) ([]pool, error) {
	var list []pool
	params := []any{[]any{}, map[string]any{"select": []string{"name", "status", "healthy", "size", "allocated", "topology"}}}
	if err := env.Call(ctx, "pool.query", params, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (p pool) state() string {
	switch p.Status {
	case "ONLINE":
		if p.Healthy != nil && !*p.Healthy {
			return "warning"
		}
		return "ok"
	case "DEGRADED":
		return "warning"
	case "FAULTED", "UNAVAIL", "OFFLINE", "REMOVED":
		return "error"
	}
	return "unknown"
}

func (p pool) usage() *integration.Usage {
	if p.Size == nil || p.Allocated == nil || *p.Size <= 0 || *p.Allocated < 0 || *p.Allocated > *p.Size {
		return nil
	}
	return &integration.Usage{Used: *p.Allocated, Total: *p.Size}
}

func marshal(rows []integration.StatusRow, stat *integration.Stat) (integration.Value, error) {
	out, err := json.Marshal(integration.StatusData{Items: rows})
	return integration.Value{Data: out, Stat: stat}, err
}

func pools(ctx context.Context, env integration.Env) (integration.Value, error) {
	list, err := queryPools(ctx, env)
	if err != nil {
		return integration.Value{}, err
	}
	rows := make([]integration.StatusRow, 0, len(list))
	healthy := 0
	for _, p := range list {
		r := integration.StatusRow{Name: p.Name, State: p.state(), Usage: p.usage()}
		if r.State == "ok" {
			healthy++
		}
		rows = append(rows, r)
	}
	stat := &integration.Stat{Value: strconv.Itoa(healthy) + "/" + strconv.Itoa(len(list)), LabelKeys: "poolsHealthy"}
	return marshal(rows, stat)
}

// leaves lists the disks of a vdev tree: the nodes with no children.
func leaves(vs []vdev, out *[]vdev) {
	for _, v := range vs {
		if len(v.Children) > 0 {
			leaves(v.Children, out)
			continue
		}
		*out = append(*out, v)
	}
}

// diskState: a spare that is waiting (AVAIL) or in use is fine; read, write or
// checksum errors and a degraded disk are warnings; any other status is an
// error, and one NaviDock does not know is unknown.
func (v vdev) diskState() string {
	switch v.Status {
	case "ONLINE", "AVAIL", "INUSE":
		if v.Stats.Read+v.Stats.Write+v.Stats.Checksum > 0 {
			return "warning"
		}
		return "ok"
	case "DEGRADED":
		return "warning"
	case "FAULTED", "UNAVAIL", "OFFLINE", "REMOVED":
		return "error"
	}
	return "unknown"
}

func disks(ctx context.Context, env integration.Env) (integration.Value, error) {
	list, err := queryPools(ctx, env)
	if err != nil {
		return integration.Value{}, err
	}
	var all []vdev
	for _, p := range list {
		for _, k := range topologyKeys {
			leaves(p.Topology[k], &all)
		}
	}
	if len(all) > maxDisks {
		all = all[:maxDisks]
	}
	var names []string
	for _, v := range all {
		if v.Disk != nil {
			names = append(names, *v.Disk)
		}
	}
	temps, err := temperatures(ctx, env, names)
	if err != nil {
		return integration.Value{}, err
	}
	rows := make([]integration.StatusRow, 0, len(all))
	for _, v := range all {
		r := integration.StatusRow{Name: v.Name, State: v.diskState()}
		if v.Disk != nil {
			r.Name = *v.Disk
			if t, ok := temps[*v.Disk]; ok {
				c := int64(math.Round(t))
				r.Temp = &c
			}
		}
		rows = append(rows, r)
	}
	return marshal(rows, nil)
}

// temperatures asks disk.temperatures; a disk with no reading (null) is left
// out. Any *integration.Error from that one call (a refusal by the role, an
// older TrueNAS without the method, an answer NaviDock cannot read) only hides
// the temperatures: transport errors still fail the card.
func temperatures(ctx context.Context, env integration.Env, names []string) (map[string]float64, error) {
	if len(names) == 0 {
		return nil, nil
	}
	var raw map[string]*float64
	if err := env.Call(ctx, "disk.temperatures", []any{names}, &raw); err != nil {
		var ie *integration.Error
		if errors.As(err, &ie) {
			return nil, nil
		}
		return nil, err
	}
	temps := make(map[string]float64, len(raw))
	for k, t := range raw {
		if t != nil && !math.IsNaN(*t) && !math.IsInf(*t, 0) {
			temps[k] = *t
		}
	}
	return temps, nil
}
