package pihole

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// summary is the part of GET /api/stats/summary the cards use. Numbers are
// pointers so a missing one is told from a zero.
type summary struct {
	Queries *struct {
		Total          *float64 `json:"total"`
		Blocked        *float64 `json:"blocked"`
		PercentBlocked *float64 `json:"percent_blocked"`
		UniqueDomains  *float64 `json:"unique_domains"`
		Cached         *float64 `json:"cached"`
		Forwarded      *float64 `json:"forwarded"`
	} `json:"queries"`
	Clients *struct {
		Active *float64 `json:"active"`
	} `json:"clients"`
	Gravity *struct {
		DomainsBeingBlocked *float64 `json:"domains_being_blocked"`
	} `json:"gravity"`
}

// count turns a count into a whole number; a missing, negative or absurd one
// is not a count.
func count(f *float64) (int64, bool) {
	if f == nil || math.IsNaN(*f) || *f < 0 || *f > 1<<53-1 {
		return 0, false
	}
	return int64(math.Round(*f)), true
}

// round1 rounds to one decimal.
func round1(f float64) float64 { return math.Round(f*10) / 10 }

// summaryValue is the `counts` of today's numbers: what is missing or
// negative is left out; the stat is the share blocked. No item at all is
// invalid_response.
func summaryValue(s summary, base *url.URL) (integration.Value, error) {
	if s.Queries == nil {
		return integration.Value{}, invalid(errors.New("stats/summary has no queries object"))
	}
	admin := base.JoinPath("admin").String() + "/"
	queriesPage := base.JoinPath("admin", "queries").String()
	var clients, blocklist *float64
	if s.Clients != nil {
		clients = s.Clients.Active
	}
	if s.Gravity != nil {
		blocklist = s.Gravity.DomainsBeingBlocked
	}
	data := integration.CountsData{Items: []integration.CountItem{}}
	for _, it := range []struct {
		key  string
		n    *float64
		link string
	}{
		{"queries", s.Queries.Total, queriesPage},
		{"blocked", s.Queries.Blocked, queriesPage},
		{"cached", s.Queries.Cached, admin},
		{"forwarded", s.Queries.Forwarded, admin},
		{"domains", s.Queries.UniqueDomains, admin},
		{"clients", clients, admin},
		{"blocklist", blocklist, admin},
	} {
		if n, ok := count(it.n); ok {
			data.Items = append(data.Items, integration.CountItem{LabelKey: it.key, Value: n, URL: it.link})
		}
	}
	if len(data.Items) == 0 {
		return integration.Value{}, invalid(errors.New("stats/summary has no counts"))
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	v := integration.Value{Data: raw}
	if p, ok := percent(s); ok {
		v.Stat = &integration.Stat{Value: strconv.FormatFloat(round1(p), 'f', 1, 64), Unit: "%"}
	}
	return v, nil
}

// percent is percent_blocked when it is a share (0 to 100).
func percent(s summary) (float64, bool) {
	if s.Queries == nil || s.Queries.PercentBlocked == nil {
		return 0, false
	}
	p := *s.Queries.PercentBlocked
	return p, !math.IsNaN(p) && p >= 0 && p <= 100
}

// blocking is GET /api/dns/blocking: enabled, disabled, failed or unknown.
type blocking struct {
	Blocking *string `json:"blocking"`
}

// blockedValue is the `gauge` of the share blocked. The ring is the rounded
// percent clamped to 0 to 100; the label and level say whether blocking is
// on. A missing percent or blocking state is invalid_response.
func blockedValue(s summary, b blocking) (integration.Value, error) {
	if s.Queries == nil || s.Queries.PercentBlocked == nil || math.IsNaN(*s.Queries.PercentBlocked) || math.IsInf(*s.Queries.PercentBlocked, 0) {
		return integration.Value{}, invalid(errors.New("stats/summary has no percent_blocked"))
	}
	if b.Blocking == nil {
		return integration.Value{}, invalid(errors.New("dns/blocking has no blocking state"))
	}
	p := *s.Queries.PercentBlocked
	value := round1(p)
	item := integration.GaugeItem{
		LabelKey: "blocked", Percent: int64(min(max(math.Round(p), 0), 100)),
		Value: &value, Unit: "%",
	}
	switch *b.Blocking {
	case "disabled":
		item.LabelKey, item.Level = "blockedOff", "warning"
	case "failed":
		item.LabelKey, item.Level = "blockedFailed", "error"
	}
	raw, err := json.Marshal(integration.GaugeData{Items: []integration.GaugeItem{item}})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// seriesOf reads the "series" option: both (the default), total or blocked.
func seriesOf(options json.RawMessage) (string, error) {
	var o struct {
		Series string `json:"series"`
	}
	if err := json.Unmarshal(options, &o); err != nil {
		return "", &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	switch o.Series {
	case "":
		return "both", nil
	case "both", "total", "blocked":
		return o.Series, nil
	}
	return "", &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("unknown series option")}
}

// history is GET /api/history: 10-minute slots of the last 24 hours.
type history struct {
	History *[]struct {
		Timestamp *float64 `json:"timestamp"`
		Total     *float64 `json:"total"`
		Blocked   *float64 `json:"blocked"`
	} `json:"history"`
}

// activityValue is the `chart` of the history, oldest first: the chosen
// series with UTC times. A row with a bad timestamp or a negative or missing
// count of a chosen series is dropped; the newest MaxChartPoints are kept.
func activityValue(h history, series string) (integration.Value, error) {
	if h.History == nil {
		return integration.Value{}, invalid(errors.New("history has no history array"))
	}
	type row struct {
		t              int64
		total, blocked float64
	}
	wantTotal, wantBlocked := series != "blocked", series != "total"
	var rows []row
	for _, r := range *h.History {
		if r.Timestamp == nil || math.IsNaN(*r.Timestamp) || *r.Timestamp < 1 || *r.Timestamp > 253402300799 {
			continue
		}
		var tot, blk int64
		var ok bool
		if wantTotal {
			if tot, ok = count(r.Total); !ok {
				continue
			}
		}
		if wantBlocked {
			if blk, ok = count(r.Blocked); !ok {
				continue
			}
		}
		rows = append(rows, row{t: int64(*r.Timestamp), total: float64(tot), blocked: float64(blk)})
	}
	slices.SortStableFunc(rows, func(a, b row) int { return int(a.t - b.t) })
	if n := len(rows); n > integration.MaxChartPoints {
		rows = rows[n-integration.MaxChartPoints:]
	}
	// The scale is left to the chart: a fixed Min only counts together with a
	// Max (ADR 0059), and the busiest slot is not known to the service.
	build := func(labelKey string, pick func(row) float64) integration.ChartSeries {
		s := integration.ChartSeries{LabelKey: labelKey, Points: make([]integration.ChartPoint, 0, len(rows))}
		for _, r := range rows {
			v := pick(r)
			s.Points = append(s.Points, integration.ChartPoint{T: time.Unix(r.t, 0).UTC().Format(time.RFC3339), V: &v})
		}
		return s
	}
	data := integration.ChartData{Series: []integration.ChartSeries{}}
	if wantTotal {
		data.Series = append(data.Series, build("queries", func(r row) float64 { return r.total }))
	}
	if wantBlocked {
		data.Series = append(data.Series, build("blocked", func(r row) float64 { return r.blocked }))
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}
