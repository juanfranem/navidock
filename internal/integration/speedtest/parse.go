package speedtest

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// result is the part of a Speedtest Tracker result the cards use. The
// speeds are bytes per second (download, upload) and bits per second
// (download_bits, upload_bits); a failed test has null measurements.
type result struct {
	Ping         *float64 `json:"ping"` // milliseconds
	Download     *float64 `json:"download"`
	Upload       *float64 `json:"upload"`
	DownloadBits *float64 `json:"download_bits"`
	UploadBits   *float64 `json:"upload_bits"`
	CreatedAt    string   `json:"created_at"`
}

// mbps is a speed in megabits per second with two decimals: from bits per
// second when given, else bytes per second × 8. Negative or non-finite
// values are not speeds.
func mbps(bits, bytes *float64) (float64, bool) {
	var b float64
	switch {
	case bits != nil:
		b = *bits
	case bytes != nil:
		b = *bytes * 8
	default:
		return 0, false
	}
	if b < 0 || math.IsNaN(b) || math.IsInf(b, 0) || b > 1e15 {
		return 0, false
	}
	return round(b/1e6, 2), true
}

func (r result) download() (float64, bool) { return mbps(r.DownloadBits, r.Download) }
func (r result) upload() (float64, bool)   { return mbps(r.UploadBits, r.Upload) }

// latestValue is the `counts` of the last result: download and upload in
// Mbps, ping in ms, whole numbers; what is missing is left out. The stat is
// the download.
func latestValue(body []byte) (integration.Value, error) {
	// The docs show a bare result (whose own `data` is the raw test payload);
	// a `{"data": result}` wrapper is tolerated when the bare one has no
	// measurement at all.
	var r result
	if err := json.Unmarshal(body, &r); err != nil {
		return integration.Value{}, invalid(err)
	}
	if r.Ping == nil && r.Download == nil && r.Upload == nil && r.DownloadBits == nil && r.UploadBits == nil {
		var w struct {
			Data *result `json:"data"`
		}
		if json.Unmarshal(body, &w) == nil && w.Data != nil {
			r = *w.Data
		}
	}
	data := integration.CountsData{Items: []integration.CountItem{}}
	down, hasDown := r.download()
	if hasDown {
		data.Items = append(data.Items, integration.CountItem{LabelKey: "download", Value: int64(math.Round(down))})
	}
	if up, ok := r.upload(); ok {
		data.Items = append(data.Items, integration.CountItem{LabelKey: "upload", Value: int64(math.Round(up))})
	}
	if r.Ping != nil && *r.Ping >= 0 && *r.Ping < 1e9 && !math.IsNaN(*r.Ping) {
		data.Items = append(data.Items, integration.CountItem{LabelKey: "ping", Value: int64(math.Round(*r.Ping))})
	}
	if len(data.Items) == 0 {
		return integration.Value{}, invalid(errors.New("the last result has no measurements"))
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	v := integration.Value{Data: raw}
	if hasDown {
		v.Stat = &integration.Stat{Value: strconv.FormatFloat(round(down, 1), 'f', -1, 64), Unit: "Mbps"}
	}
	return v, nil
}

// parseList reads the paginated list: an object with a `data` array.
func parseList(body []byte) ([]result, error) {
	var l struct {
		Data *[]result `json:"data"`
	}
	if err := json.Unmarshal(body, &l); err != nil {
		return nil, invalid(err)
	}
	if l.Data == nil {
		return nil, invalid(errors.New("no data array"))
	}
	return *l.Data, nil
}

// historyValue is the `chart` of download and upload (Mbps) of the newest
// results, oldest first, at most MaxChartPoints; results without a speed or
// without a valid time are skipped.
func historyValue(body []byte) (integration.Value, error) {
	list, err := parseList(body)
	if err != nil {
		return integration.Value{}, err
	}
	down := integration.ChartSeries{LabelKey: "download", Unit: "Mbps", Points: []integration.ChartPoint{}}
	up := integration.ChartSeries{LabelKey: "upload", Unit: "Mbps", Points: []integration.ChartPoint{}}
	// The list is newest first: walk it backwards for oldest first.
	for _, r := range slices.Backward(list) {
		t, err := time.Parse(time.RFC3339, r.CreatedAt)
		if err != nil {
			continue
		}
		ts := t.UTC().Truncate(time.Second).Format(time.RFC3339)
		d, okD := r.download()
		u, okU := r.upload()
		if !okD && !okU {
			continue
		}
		down.Points = append(down.Points, point(ts, d, okD))
		up.Points = append(up.Points, point(ts, u, okU))
	}
	for _, s := range []*integration.ChartSeries{&down, &up} {
		if n := len(s.Points); n > integration.MaxChartPoints {
			s.Points = s.Points[n-integration.MaxChartPoints:]
		}
	}
	raw, err := json.Marshal(integration.ChartData{Series: []integration.ChartSeries{down, up}})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// point is a sample, or a hole when the speed is missing.
func point(ts string, v float64, ok bool) integration.ChartPoint {
	if !ok {
		return integration.ChartPoint{T: ts}
	}
	return integration.ChartPoint{T: ts, V: &v}
}

func round(f float64, decimals int) float64 {
	m := math.Pow10(decimals)
	return math.Round(f*m) / m
}

func itoa(n int) string { return strconv.Itoa(n) }
