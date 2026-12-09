package adguard

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strconv"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// stats is ServerStats of the OpenAPI schema, the fields the cards use. A
// number that is missing is nil.
type stats struct {
	TimeUnits    string     `json:"time_units"`
	Queries      *float64   `json:"num_dns_queries"`
	Blocked      *float64   `json:"num_blocked_filtering"`
	SafeBrowsing *float64   `json:"num_replaced_safebrowsing"`
	SafeSearch   *float64   `json:"num_replaced_safesearch"`
	Parental     *float64   `json:"num_replaced_parental"`
	AvgTime      *float64   `json:"avg_processing_time"`
	DNSQueries   []*float64 `json:"dns_queries"`
	BlockedByDay []*float64 `json:"blocked_filtering"`
}

// parseStats reads /control/stats. Without num_dns_queries the body is not
// AdGuard Home's statistics.
func parseStats(body []byte) (stats, error) {
	var s stats
	if err := json.Unmarshal(body, &s); err != nil {
		return stats{}, invalid(err)
	}
	if s.Queries == nil {
		return stats{}, invalid(errors.New("statistics without num_dns_queries"))
	}
	return s, nil
}

// status is ServerStatus, the fields the cards use.
type status struct {
	ProtectionEnabled *bool  `json:"protection_enabled"`
	DisabledMillis    int64  `json:"protection_disabled_duration"`
	Running           *bool  `json:"running"`
	Version           string `json:"version"`
}

func parseStatus(body []byte) (status, error) {
	var s status
	if err := json.Unmarshal(body, &s); err != nil {
		return status{}, invalid(err)
	}
	if s.ProtectionEnabled == nil {
		return status{}, invalid(errors.New("status without protection_enabled"))
	}
	return s, nil
}

// count is a statistics number as a whole count: false when it is missing,
// negative, not finite or too large.
func count(n *float64) (int64, bool) {
	if n == nil || math.IsNaN(*n) || *n < 0 || *n > 1e15 {
		return 0, false
	}
	return int64(math.Round(*n)), true
}

func marshal(data any, stat *integration.Stat) (integration.Value, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw, Stat: stat}, nil
}

// share is blocked over queries in percent with one decimal; false when
// there are no queries or a number is missing.
func share(s stats) (float64, bool) {
	q, okQ := count(s.Queries)
	b, okB := count(s.Blocked)
	if !okQ || !okB || q == 0 {
		return 0, false
	}
	return math.Round(float64(b)/float64(q)*1000) / 10, true
}

// summaryValue builds the `counts` of adguard.summary and its stat, the
// blocked share.
func summaryValue(base *url.URL, s stats) (integration.Value, error) {
	dashboard := base.String() + "/#"
	logs := base.String() + "/#logs"
	var items []integration.CountItem
	add := func(key string, n *float64, link string) {
		if v, ok := count(n); ok {
			items = append(items, integration.CountItem{LabelKey: key, Value: v, URL: link})
		}
	}
	add("queries", s.Queries, dashboard)
	add("blocked", s.Blocked, logs)
	add("safeBrowsing", s.SafeBrowsing, dashboard)
	add("parental", s.Parental, dashboard)
	add("safeSearch", s.SafeSearch, dashboard)
	if s.AvgTime != nil && !math.IsNaN(*s.AvgTime) && *s.AvgTime >= 0 && *s.AvgTime <= 1e9 {
		items = append(items, integration.CountItem{LabelKey: "avgMs", Value: int64(math.Round(*s.AvgTime * 1000)), URL: dashboard})
	}
	if len(items) == 0 {
		return integration.Value{}, invalid(errors.New("statistics without usable numbers"))
	}
	var stat *integration.Stat
	if p, ok := share(s); ok {
		stat = &integration.Stat{Value: strconv.FormatFloat(p, 'f', 1, 64), Unit: "%"}
	}
	return marshal(integration.CountsData{Items: items}, stat)
}

// blockedValue builds the one gauge of adguard.blocked.
func blockedValue(st status, s stats) (integration.Value, error) {
	if _, ok := count(s.Blocked); !ok {
		return integration.Value{}, invalid(errors.New("statistics without num_blocked_filtering"))
	}
	if _, ok := count(s.Queries); !ok {
		return integration.Value{}, invalid(errors.New("statistics without a usable num_dns_queries"))
	}
	p, _ := share(s) // no queries: 0 %
	item := integration.GaugeItem{
		LabelKey: "blocked", Percent: int64(math.Round(min(max(p, 0), 100))), Value: &p, Unit: "%",
	}
	switch {
	case st.Running != nil && !*st.Running:
		item.LabelKey, item.Level = "notRunning", "error"
	case !*st.ProtectionEnabled || st.DisabledMillis > 0:
		item.LabelKey, item.Level = "blockedOff", "warning"
	}
	return marshal(integration.GaugeData{Items: []integration.GaugeItem{item}}, nil)
}

// activityValue builds the `chart` of adguard.activity. The last entry of an
// array is the current hour (or UTC day), each earlier one a unit before;
// arrays of different lengths are aligned on their last entry.
func activityValue(s stats, which string, now time.Time) (integration.Value, error) {
	var step func(t time.Time, back int) time.Time
	var current time.Time
	now = now.UTC()
	switch s.TimeUnits {
	case "hours":
		current = now.Truncate(time.Hour)
		step = func(t time.Time, back int) time.Time { return t.Add(-time.Duration(back) * time.Hour) }
	case "days":
		current = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		step = func(t time.Time, back int) time.Time { return t.AddDate(0, 0, -back) }
	default:
		return integration.Value{}, invalid(errors.New("unknown time_units"))
	}
	zero := 0.0
	build := func(key string, values []*float64) integration.ChartSeries {
		values = values[max(len(values)-integration.MaxChartPoints, 0):]
		pts := make([]integration.ChartPoint, len(values))
		top := 1.0
		for i, v := range values {
			p := integration.ChartPoint{T: step(current, len(values)-1-i).Format(time.RFC3339)}
			if f, ok := count(v); ok {
				x := float64(f)
				p.V = &x
				top = max(top, x)
			}
			pts[i] = p
		}
		// The host keeps a fixed scale only when it has both ends: from zero
		// up to the largest value shown.
		return integration.ChartSeries{LabelKey: key, Min: &zero, Max: &top, Points: pts}
	}
	var series []integration.ChartSeries
	if which != "blocked" {
		if s.DNSQueries == nil {
			return integration.Value{}, invalid(errors.New("statistics without dns_queries"))
		}
		series = append(series, build("queries", s.DNSQueries))
	}
	if which != "total" {
		if s.BlockedByDay == nil {
			return integration.Value{}, invalid(errors.New("statistics without blocked_filtering"))
		}
		series = append(series, build("blocked", s.BlockedByDay))
	}
	return marshal(integration.ChartData{Series: series}, nil)
}
