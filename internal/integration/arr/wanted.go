package arr

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxCount bounds a record count read from an app (ADR 0024: 2^53 - 1).
const maxCount = 1<<53 - 1

// Wanted reads how many monitored items are missing and how many have a file
// that does not meet the quality cutoff: one request each, page size 1, only
// `totalRecords` is read (ADR 0064 Decision 8).
func (c Client) Wanted(ctx context.Context) (missing, cutoff int64, err error) {
	if missing, err = c.wantedTotal(ctx, "wanted/missing"); err != nil {
		return 0, 0, err
	}
	if cutoff, err = c.wantedTotal(ctx, "wanted/cutoff"); err != nil {
		return 0, 0, err
	}
	return missing, cutoff, nil
}

func (c Client) wantedTotal(ctx context.Context, path string) (int64, error) {
	body, err := c.Get(ctx, path, url.Values{"page": {"1"}, "pageSize": {"1"}, "monitored": {"true"}})
	if err != nil {
		return 0, err
	}
	var page struct {
		TotalRecords json.RawMessage `json:"totalRecords"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return 0, Invalid(err)
	}
	n, err := strconv.ParseInt(string(page.TotalRecords), 10, 64)
	if err != nil || n < 0 || n > maxCount {
		return 0, Invalid(errors.New("no valid totalRecords in " + path))
	}
	return n, nil
}

// WantedValue is the `wanted` card: a `counts` value with the missing and the
// cutoff-unmet numbers, linked to the app's own Wanted pages, and the missing
// count as stat.
func (c Client) WantedValue(ctx context.Context) (integration.Value, error) {
	missing, cutoff, err := c.Wanted(ctx)
	if err != nil {
		return integration.Value{}, err
	}
	page := func(name string) string { return c.Base.JoinPath("wanted", name).String() }
	d := integration.CountsData{Items: []integration.CountItem{
		{LabelKey: "missing", Value: missing, URL: page("missing")},
		{LabelKey: "cutoffUnmet", Value: cutoff, URL: page("cutoffunmet")},
	}}
	return value(d, &integration.Stat{Value: strconv.FormatInt(missing, 10)})
}
