package truenas

import (
	"context"
	"encoding/json"
	"html"
	"regexp"
	"sort"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	defaultAlerts = 10
	maxAlertTitle = 200
)

type alert struct {
	Level     string          `json:"level"`
	Formatted string          `json:"formatted"`
	Dismissed bool            `json:"dismissed"`
	Datetime  json.RawMessage `json:"datetime"`
}

type alertItem struct {
	Title string `json:"title"`
	Level string `json:"level,omitempty"`
	Time  string `json:"time,omitempty"`
}

// alertLevels maps the levels of TrueNAS to the list view's (ADR 0024).
var alertLevels = map[string]string{
	"INFO": "info", "NOTICE": "info", "WARNING": "warning",
	"ERROR": "error", "CRITICAL": "error", "ALERT": "error", "EMERGENCY": "error",
}

var markup = regexp.MustCompile(`<[^>]*>`)

// when reads a datetime as TrueNAS sends it ({"$date": milliseconds}) or as
// RFC 3339; "" when it is neither.
func when(raw json.RawMessage) string {
	var d struct {
		Date *int64 `json:"$date"`
	}
	if json.Unmarshal(raw, &d) == nil && d.Date != nil && *d.Date > 0 {
		return time.UnixMilli(*d.Date).UTC().Format(time.RFC3339)
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

func alerts(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	o := struct {
		Limit int `json:"limit"`
	}{defaultAlerts}
	if len(card.Options) > 0 {
		if err := json.Unmarshal(card.Options, &o); err != nil {
			return integration.Value{}, &integration.Error{Code: integration.CodeInvalidOptions, Err: err}
		}
	}
	var list []alert
	if err := env.Call(ctx, "alert.list", nil, &list); err != nil {
		return integration.Value{}, err
	}
	items := make([]alertItem, 0, len(list))
	for _, a := range list {
		if a.Dismissed {
			continue
		}
		// The text is HTML-ish: the tags go, the entities become characters.
		title := html.UnescapeString(markup.ReplaceAllString(a.Formatted, ""))
		if r := []rune(title); len(r) > maxAlertTitle {
			title = string(r[:maxAlertTitle])
		}
		items = append(items, alertItem{Title: title, Level: alertLevels[a.Level], Time: when(a.Datetime)})
	}
	// Newest first, undated last (RFC 3339 in UTC sorts as text).
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Time == "" || items[j].Time == "" {
			return items[i].Time != "" && items[j].Time == ""
		}
		return items[i].Time > items[j].Time
	})
	if o.Limit > 0 && len(items) > o.Limit {
		items = items[:o.Limit]
	}
	out, err := json.Marshal(struct {
		Items []alertItem `json:"items"`
	}{items})
	return integration.Value{Data: out}, err
}
