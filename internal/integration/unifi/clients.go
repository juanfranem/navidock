package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"sync"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxParallel is how many client counts are requested at once.
const maxParallel = 2

// clientCounts are the card's counts: a label key and the API's `filter`
// (empty = every client). Fixed text, never built from the options.
var clientCounts = []struct{ key, filter string }{
	{"total", ""},
	{"wired", "type.eq('WIRED')"},
	{"wireless", "type.eq('WIRELESS')"},
	{"vpn", "type.in('VPN','TELEPORT')"},
}

// countClients asks for one client and reads the list's totalCount. Only the
// count is decoded: no name, MAC or address.
func countClients(ctx context.Context, env integration.Env, base *url.URL, siteID, filter string) (int64, error) {
	q := url.Values{"limit": {"1"}}
	if filter != "" {
		q.Set("filter", filter)
	}
	body, err := get(ctx, env, base, q, "sites", siteID, "clients")
	if err != nil {
		return 0, err
	}
	var page struct {
		TotalCount *int64 `json:"totalCount"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return 0, invalid(err)
	}
	if page.TotalCount == nil || *page.TotalCount < 0 {
		return 0, invalid(errors.New("no valid totalCount"))
	}
	return *page.TotalCount, nil
}

// clientsValue is the `unifi.clients` card: the total, wired, wireless and
// VPN counts, at most maxParallel requests at a time. A failed filtered count
// is left out; a failed total is the card's error.
func clientsValue(ctx context.Context, env integration.Env, base *url.URL, siteID string) (integration.Value, error) {
	counts := make([]int64, len(clientCounts))
	errs := make([]error, len(clientCounts))
	sem := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup
	for i, c := range clientCounts {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			counts[i], errs[i] = countClients(ctx, env, base, siteID, c.filter)
		}()
	}
	wg.Wait()
	if errs[0] != nil {
		return integration.Value{}, errs[0]
	}
	if err := ctx.Err(); err != nil {
		return integration.Value{}, err
	}
	items := []integration.CountItem{}
	for i, c := range clientCounts {
		if errs[i] == nil {
			items = append(items, integration.CountItem{LabelKey: c.key, Value: counts[i]})
		}
	}
	data, err := json.Marshal(integration.CountsData{Items: items})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.FormatInt(counts[0], 10)}}, nil
}
