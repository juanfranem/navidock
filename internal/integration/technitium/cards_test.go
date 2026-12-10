package technitium

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

type counts struct {
	Items []struct {
		LabelKey string `json:"labelKey"`
		Value    int64  `json:"value"`
		URL      string `json:"url"`
	} `json:"items"`
}

// AC4
func TestSummary(t *testing.T) {
	t.Run("the six counts and the stat", func(t *testing.T) {
		r := newRig(t)
		v := r.data("technitium.summary", conf)
		var c counts
		if err := json.Unmarshal(v.Data, &c); err != nil {
			t.Fatal(err)
		}
		want := map[string]int64{"queries": 12345, "blocked": 2469, "nxDomain": 288, "serverFailure": 12, "cached": 3000, "clients": 17}
		if len(c.Items) != len(want) {
			t.Fatalf("items %+v", c.Items)
		}
		for _, it := range c.Items {
			if want[it.LabelKey] != it.Value || it.URL != r.srv.URL+"/" {
				t.Errorf("item %+v", it)
			}
		}
		if v.Stat == nil || v.Stat.Value != "20.0" || v.Stat.Unit != "%" || v.Stat.Label != "" {
			t.Errorf("stat %+v", v.Stat)
		}
	})
	t.Run("zero queries have no stat", func(t *testing.T) {
		r := newRig(t)
		r.f.day = read(t, "stats-zero.json")
		v := r.data("technitium.summary", conf)
		if v.Stat != nil {
			t.Errorf("stat %+v", v.Stat)
		}
	})
	t.Run("missing and negative numbers are left out", func(t *testing.T) {
		r := newRig(t)
		r.f.day = `{"status":"ok","response":{"stats":{"totalQueries":10,"totalBlocked":-1,"totalClients":3}}}`
		var c counts
		_ = json.Unmarshal(r.data("technitium.summary", conf).Data, &c)
		if len(c.Items) != 2 || c.Items[0].LabelKey != "queries" || c.Items[1].LabelKey != "clients" {
			t.Errorf("items %+v", c.Items)
		}
	})
	t.Run("none usable", func(t *testing.T) {
		r := newRig(t)
		r.f.day = `{"status":"ok","response":{"stats":{}}}`
		if res := r.fetch("technitium.summary", conf); code(res) != integration.CodeInvalidResponse {
			t.Errorf("code %q", code(res))
		}
	})
}

type chart struct {
	Series []struct {
		LabelKey string `json:"labelKey"`
		Min, Max *float64
		Points   []struct {
			T string   `json:"t"`
			V *float64 `json:"v"`
		} `json:"points"`
	} `json:"series"`
}

func (r *rig) chart(options string) chart {
	r.t.Helper()
	var c chart
	if err := json.Unmarshal(r.data("technitium.activity", options).Data, &c); err != nil {
		r.t.Fatal(err)
	}
	return c
}

// AC5
func TestActivity(t *testing.T) {
	t.Run("24 points per series, oldest first", func(t *testing.T) {
		c := newRig(t).chart(conf)
		if len(c.Series) != 2 || c.Series[0].LabelKey != "queries" || c.Series[1].LabelKey != "blocked" {
			t.Fatalf("series %+v", c.Series)
		}
		for _, s := range c.Series {
			if len(s.Points) != 24 || s.Points[0].T != "2026-12-09T15:00:00Z" || s.Points[23].T != "2026-12-10T14:00:00Z" {
				t.Errorf("%s: points %d %v..", s.LabelKey, len(s.Points), s.Points[0].T)
			}
			if *s.Min != 0 {
				t.Errorf("min %v", *s.Min)
			}
		}
		if *c.Series[0].Points[0].V != 100 || *c.Series[0].Max != 330 || *c.Series[1].Max != 33 {
			t.Errorf("values %v max %v %v", *c.Series[0].Points[0].V, *c.Series[0].Max, *c.Series[1].Max)
		}
	})
	t.Run("series picks one or both", func(t *testing.T) {
		for opt, want := range map[string]string{"total": "queries", "blocked": "blocked"} {
			c := newRig(t).chart(`{"connection":"c1","series":"` + opt + `"}`)
			if len(c.Series) != 1 || c.Series[0].LabelKey != want {
				t.Errorf("%s: %+v", opt, c.Series)
			}
		}
	})
	t.Run("uneven datasets align on the last entry", func(t *testing.T) {
		r := newRig(t)
		r.f.day = read(t, "stats-uneven.json")
		c := r.chart(conf)
		b := c.Series[1]
		if len(b.Points) != 3 || b.Points[2].T != "2026-12-10T14:00:00Z" || b.Points[0].T != "2026-12-10T12:00:00Z" {
			t.Errorf("blocked points %+v", b.Points)
		}
	})
	t.Run("a bad label drops its point", func(t *testing.T) {
		r := newRig(t)
		r.f.day = strings.Replace(read(t, "stats-lastday.json"), `"2026-12-09T16:00:00Z"`, `"later"`, 1)
		c := r.chart(conf)
		if len(c.Series[0].Points) != 23 {
			t.Errorf("points %d", len(c.Series[0].Points))
		}
	})
	t.Run("only the newest 150 are kept", func(t *testing.T) {
		var labels, data []string
		base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 200; i++ {
			labels = append(labels, `"`+base.Add(time.Duration(i)*time.Hour).Format(time.RFC3339)+`"`)
			data = append(data, "1")
		}
		r := newRig(t)
		r.f.day = `{"status":"ok","response":{"stats":{"totalQueries":1},"mainChartData":{"labels":[` + strings.Join(labels, ",") +
			`],"datasets":[{"label":"Total","data":[` + strings.Join(data, ",") + `]},{"label":"Blocked","data":[` + strings.Join(data, ",") + `]}]}}}`
		if c := r.chart(conf); len(c.Series[0].Points) != 150 {
			t.Errorf("points %d", len(c.Series[0].Points))
		}
	})
	t.Run("no chart data", func(t *testing.T) {
		r := newRig(t)
		r.f.day = `{"status":"ok","response":{"stats":{"totalQueries":1}}}`
		if res := r.fetch("technitium.activity", conf); code(res) != integration.CodeInvalidResponse {
			t.Errorf("code %q", code(res))
		}
	})
}
