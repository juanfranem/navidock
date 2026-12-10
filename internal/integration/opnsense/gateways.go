package opnsense

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

const maxGateways = 20

// gateway holds the fields of one item of the gateway status the card uses.
// The address OPNsense also sends is never read.
type gateway struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Delay  string `json:"delay"`
	Loss   string `json:"loss"`
}

// readGateways asks for the gateway status. failed is OPNsense's own
// "status": "failed" (it could not read the gateways); any other status than
// "ok" and "failed" is not an answer of this API.
func readGateways(ctx context.Context, env integration.Env, base *url.URL) (items []gateway, failed bool, err error) {
	body, err := get(ctx, env, base, permGateways, "routes", "gateway", "status")
	if err != nil {
		return nil, false, err
	}
	var in struct {
		Status string    `json:"status"`
		Items  []gateway `json:"items"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, false, invalid(err)
	}
	switch in.Status {
	case "ok":
		return in.Items, false, nil
	case "failed":
		return nil, true, nil
	}
	return nil, false, invalid(errors.New("the gateway status is neither ok nor failed"))
}

// levelOf maps OPNsense's gateway status onto a list level (ADR 0024): none is
// online, delay and loss are warnings, down is an error and anything else
// (still pending) is information.
func levelOf(status string) string {
	switch status {
	case "none":
		return ""
	case "delay", "loss", "delay+loss":
		return "warning"
	case "down", "force_down":
		return "error"
	}
	return "info"
}

func rank(level string) int {
	switch level {
	case "error":
		return 0
	case "warning":
		return 1
	}
	return 2
}

// gatewaysValue is the `opnsense.gateways` card: errors first, then warnings,
// then the rest by name; delay and loss as OPNsense writes them, "~" left out.
func gatewaysValue(ctx context.Context, env integration.Env, base *url.URL) (integration.Value, error) {
	gws, _, err := readGateways(ctx, env, base)
	if err != nil {
		return integration.Value{}, err
	}
	type row struct {
		name, summary, level string
	}
	rows := make([]row, 0, len(gws))
	online := 0
	for _, g := range gws {
		name := strings.TrimSpace(g.Name)
		if name == "" {
			continue
		}
		if g.Status == "none" {
			online++
		}
		var parts []string
		for _, t := range []string{g.Delay, g.Loss} {
			if t = strings.TrimSpace(t); t != "" && t != "~" {
				parts = append(parts, t)
			}
		}
		rows = append(rows, row{name, strings.Join(parts, " · "), levelOf(g.Status)})
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(rank(a.level), rank(b.level)), strings.Compare(a.name, b.name))
	})
	total := len(rows)
	if len(rows) > maxGateways {
		rows = rows[:maxGateways]
	}
	d := struct {
		Items []map[string]string `json:"items"`
	}{Items: make([]map[string]string, 0, len(rows))}
	for _, r := range rows {
		it := map[string]string{"title": r.name}
		if r.summary != "" {
			it["summary"] = r.summary
		}
		if r.level != "" {
			it["level"] = r.level
		}
		d.Items = append(d.Items, it)
	}
	data, err := json.Marshal(d)
	if err != nil {
		return integration.Value{}, err
	}
	v := integration.Value{Data: data}
	if total > 0 {
		v.Stat = &integration.Stat{Value: strconv.Itoa(online) + "/" + strconv.Itoa(total)}
	}
	return v, nil
}
