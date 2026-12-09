package unifi

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// device holds the fields of a device the cards use. Addresses and MACs are
// not decoded: nothing here can leak them.
type device struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Model    string   `json:"model"`
	State    string   `json:"state"`
	Features []string `json:"features"`
}

// deviceStates maps the API's device states onto the status vocabulary
// (ADR 0078); anything else is "unknown".
var deviceStates = map[string]string{
	"ONLINE":                 "ok",
	"UPDATING":               "warning",
	"GETTING_READY":          "warning",
	"ADOPTING":               "warning",
	"PENDING_ADOPTION":       "warning",
	"OFFLINE":                "error",
	"CONNECTION_INTERRUPTED": "error",
	"ISOLATED":               "error",
	"DELETING":               "error",
	"U5G_INCORRECT_TOPOLOGY": "error",
}

func deviceState(s string) string {
	if st, ok := deviceStates[s]; ok {
		return st
	}
	return "unknown"
}

// listDevices reads the site's devices (the first 200).
func listDevices(ctx context.Context, env integration.Env, base *url.URL, siteID string) ([]device, error) {
	body, err := get(ctx, env, base, url.Values{"limit": {"200"}}, "sites", siteID, "devices")
	if err != nil {
		return nil, err
	}
	var list struct {
		Data []device `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, invalid(err)
	}
	return list.Data, nil
}

// devicesValue is the `unifi.devices` card: one row per device, the ones
// that are not ok first, then by name; cut to limit; stat online/total.
func devicesValue(ctx context.Context, env integration.Env, base *url.URL, siteID string, limit int) (integration.Value, error) {
	devs, err := listDevices(ctx, env, base, siteID)
	if err != nil {
		return integration.Value{}, err
	}
	if limit < 1 || limit > maxLimit {
		limit = defaultLimit
	}
	rows := []integration.StatusRow{}
	online := 0
	for _, d := range devs {
		name := strings.TrimSpace(d.Name)
		if name == "" {
			name = strings.TrimSpace(d.Model)
		}
		if name == "" {
			continue
		}
		state := deviceState(d.State)
		if state == "ok" {
			online++
		}
		rows = append(rows, integration.StatusRow{Name: name, State: state})
	}
	total := len(rows)
	slices.SortStableFunc(rows, func(a, b integration.StatusRow) int {
		if oa, ob := a.State == "ok", b.State == "ok"; oa != ob {
			if !oa {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	data, err := json.Marshal(integration.StatusData{Items: rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(online) + "/" + strconv.Itoa(total)}}, nil
}
