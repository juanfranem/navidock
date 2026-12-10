package opnsense

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strconv"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// counter reads a byte counter that OPNsense writes as a JSON number or as a
// numeric string.
type counter float64

func (c *counter) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 1 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		b = []byte(s)
	}
	f, err := strconv.ParseFloat(string(b), 64)
	if err != nil {
		return err
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return errors.New("not a finite number")
	}
	*c = counter(f)
	return nil
}

type ifaceStats struct {
	In  *counter `json:"inbytes"`
	Out *counter `json:"outbytes"`
}

// readCounters reads the byte counters of one interface key.
func readCounters(ctx context.Context, env integration.Env, base *url.URL, key string) (in, out float64, err error) {
	body, err := get(ctx, env, base, permTraffic, "diagnostics", "traffic", "interface")
	if err != nil {
		return 0, 0, err
	}
	var d struct {
		Interfaces map[string]json.RawMessage `json:"interfaces"`
	}
	if err := json.Unmarshal(body, &d); err != nil || d.Interfaces == nil {
		return 0, 0, invalid(errors.Join(err, errors.New("no interfaces in the answer")))
	}
	raw, ok := d.Interfaces[key]
	if !ok {
		return 0, 0, invalid(errors.New("the interface key is not in the answer"))
	}
	var s ifaceStats
	if err := json.Unmarshal(raw, &s); err != nil || s.In == nil || s.Out == nil || *s.In < 0 || *s.Out < 0 {
		return 0, 0, invalid(errors.Join(err, errors.New("the interface has no byte counters")))
	}
	return float64(*s.In), float64(*s.Out), nil
}

// rateMbit is the rate between the last two points of a recorded counter
// series, in Mbit/s (ADR 0080); ok is false without a previous point, after a
// hole, when the time did not advance or when the counter went down.
func rateMbit(pts []integration.ChartPoint) (float64, bool) {
	n := len(pts)
	if n < 2 || pts[n-2].V == nil || pts[n-1].V == nil {
		return 0, false
	}
	t0, err0 := time.Parse(time.RFC3339, pts[n-2].T)
	t1, err1 := time.Parse(time.RFC3339, pts[n-1].T)
	if err0 != nil || err1 != nil {
		return 0, false
	}
	dt := t1.Sub(t0).Seconds()
	delta := *pts[n-1].V - *pts[n-2].V
	if dt <= 0 || delta < 0 {
		return 0, false
	}
	return math.Round(delta*8/dt/1e6*100) / 100, true
}

// trafficValue is the `opnsense.traffic` card: the interface's download and
// upload in Mbit/s, computed from two samples of its counters kept by the host
// (Env.Record). A fetch with no rate puts a hole in both series and no stat.
func trafficValue(ctx context.Context, env integration.Env, base *url.URL, key string) (integration.Value, error) {
	in, out, err := readCounters(ctx, env, base, key)
	if err != nil {
		return integration.Value{}, err
	}
	inRate, inOK := rateMbit(env.Record("in.total", in))
	outRate, outOK := rateMbit(env.Record("out.total", out))
	zero := 0.0
	d := integration.ChartData{Series: make([]integration.ChartSeries, 0, 2)}
	var stat *integration.Stat
	for _, s := range []struct {
		key  string
		rate float64
		ok   bool
	}{{"down", inRate, inOK}, {"up", outRate, outOK}} {
		v := math.NaN() // a hole
		if s.ok {
			v = s.rate
		}
		d.Series = append(d.Series, integration.ChartSeries{LabelKey: s.key, Unit: "Mbit/s", Min: &zero, Points: env.Record(s.key, v)})
	}
	if inOK {
		stat = &integration.Stat{Value: strconv.FormatFloat(inRate, 'f', -1, 64), Unit: "Mbit/s"}
	}
	data, err := json.Marshal(d)
	return integration.Value{Data: data, Stat: stat}, err
}
