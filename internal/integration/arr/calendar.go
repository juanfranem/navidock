package arr

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// Window is the calendar window of a card: [now, now + days·24 h), in UTC.
func Window(now time.Time, days int) (start, end time.Time) {
	start = now.UTC().Truncate(time.Second)
	return start, start.Add(time.Duration(days) * 24 * time.Hour)
}

// Calendar reads <api>/calendar for the window of days from now, plus the
// app's query (e.g. includeSeries=true), and returns the raw entries for
// the app to map; unmonitored items are left out.
func (c Client) Calendar(ctx context.Context, now time.Time, days int, query url.Values) ([]json.RawMessage, error) {
	start, end := Window(now, days)
	q := url.Values{}
	for k, v := range query {
		q[k] = v
	}
	q.Set("start", start.Format(time.RFC3339))
	q.Set("end", end.Format(time.RFC3339))
	q.Set("unmonitored", "false")
	body, err := c.Get(ctx, "calendar", q)
	if err != nil {
		return nil, err
	}
	var entries *[]json.RawMessage
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, Invalid(err)
	}
	if entries == nil {
		return nil, Invalid(errors.New("no calendar array"))
	}
	return *entries, nil
}

// ListValue sorts items by time, keeps the first limit and returns them as
// a `list` value without a stat.
func ListValue(items []ListItem, limit int) (integration.Value, error) {
	SortByTime(items)
	if len(items) > min(limit, maxItems) {
		items = items[:min(limit, maxItems)]
	}
	if items == nil {
		items = []ListItem{}
	}
	return value(ListData{Items: items}, nil)
}
