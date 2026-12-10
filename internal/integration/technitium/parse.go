package technitium

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/dnsstats"
)

type stats struct {
	Queries       *float64 `json:"totalQueries"`
	Blocked       *float64 `json:"totalBlocked"`
	NxDomain      *float64 `json:"totalNxDomain"`
	ServerFailure *float64 `json:"totalServerFailure"`
	Cached        *float64 `json:"totalCached"`
	Clients       *float64 `json:"totalClients"`
}

type dataset struct {
	Label string     `json:"label"`
	Data  []*float64 `json:"data"`
}

// response is the part of a "Get Stats" answer the cards use.
type response struct {
	Stats     stats `json:"stats"`
	MainChart struct {
		Labels   []string  `json:"labels"`
		Datasets []dataset `json:"datasets"`
	} `json:"mainChartData"`
}

// parse reads one answer: every answer is HTTP 200 with a JSON "status".
func parse(body []byte) (response, error) {
	var env struct {
		Status       string          `json:"status"`
		ErrorMessage string          `json:"errorMessage"`
		Response     json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return response{}, invalid(err)
	}
	switch env.Status {
	case "ok":
	case "invalid-token":
		return response{}, &integration.Error{Code: integration.CodeUpstreamUnauthorized, Status: 200, Err: errors.New("invalid token")}
	case "error":
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(env.ErrorMessage)), "access was denied") {
			return response{}, &integration.Error{Code: integration.CodeMissingPermission, Permission: permission,
				Err: errors.New("access denied")}
		}
		return response{}, invalid(errors.New("the server answered with an error"))
	default:
		return response{}, invalid(errors.New("unexpected status " + strconv.Quote(env.Status)))
	}
	var r response
	if len(env.Response) > 0 {
		if err := json.Unmarshal(env.Response, &r); err != nil {
			return response{}, invalid(err)
		}
	}
	return r, nil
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

// summaryValue builds the `counts` of technitium.summary and its stat, the
// blocked share.
func summaryValue(base *url.URL, r response) (integration.Value, error) {
	console := base.String() + "/"
	var items []integration.CountItem
	for _, c := range []struct {
		key string
		n   *float64
	}{
		{"queries", r.Stats.Queries}, {"blocked", r.Stats.Blocked}, {"nxDomain", r.Stats.NxDomain},
		{"serverFailure", r.Stats.ServerFailure}, {"cached", r.Stats.Cached}, {"clients", r.Stats.Clients},
	} {
		if v, ok := count(c.n); ok {
			items = append(items, integration.CountItem{LabelKey: c.key, Value: v, URL: console})
		}
	}
	if len(items) == 0 {
		return integration.Value{}, invalid(errors.New("statistics without usable numbers"))
	}
	var stat *integration.Stat
	q, okQ := count(r.Stats.Queries)
	b, okB := count(r.Stats.Blocked)
	if okQ && okB && q > 0 {
		stat = &integration.Stat{Value: strconv.FormatFloat(dnsstats.ShareOf(q, b), 'f', 1, 64), Unit: "%"}
	}
	return marshal(integration.CountsData{Items: items}, stat)
}

// activityValue builds the `chart` of technitium.activity from the main chart.
// Datasets shorter than the labels are aligned on their last entry.
func activityValue(r response, which string) (integration.Value, error) {
	zero := 0.0
	build := func(key, name string) (integration.ChartSeries, bool) {
		for _, d := range r.MainChart.Datasets {
			if d.Label != name {
				continue
			}
			labels, data := r.MainChart.Labels, d.Data
			n := min(len(labels), len(data))
			labels, data = labels[len(labels)-n:], data[len(data)-n:]
			var pts []integration.ChartPoint
			top := 1.0
			for i, l := range labels {
				t, err := time.Parse(time.RFC3339, strings.TrimSpace(l))
				if err != nil {
					continue
				}
				p := integration.ChartPoint{T: t.UTC().Truncate(time.Second).Format(time.RFC3339)}
				if f, ok := count(data[i]); ok {
					x := float64(f)
					p.V = &x
					top = max(top, x)
				}
				pts = append(pts, p)
			}
			pts = pts[max(len(pts)-integration.MaxChartPoints, 0):]
			return integration.ChartSeries{LabelKey: key, Min: &zero, Max: &top, Points: pts}, len(pts) > 0
		}
		return integration.ChartSeries{}, false
	}
	var series []integration.ChartSeries
	if which != "blocked" {
		s, ok := build("queries", "Total")
		if !ok {
			return integration.Value{}, invalid(errors.New("statistics without the Total chart"))
		}
		series = append(series, s)
	}
	if which != "total" {
		s, ok := build("blocked", "Blocked")
		if !ok {
			return integration.Value{}, invalid(errors.New("statistics without the Blocked chart"))
		}
		series = append(series, s)
	}
	return marshal(integration.ChartData{Series: series}, nil)
}
