package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

func readResponse(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "responses", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// upstream is an httptest server recording requests and connections.
type upstream struct {
	*httptest.Server
	dials atomic.Int32
	reqs  chan *http.Request
}

func newUpstream(t *testing.T, tls bool, h http.HandlerFunc) *upstream {
	t.Helper()
	u := &upstream{reqs: make(chan *http.Request, 10)}
	handler := func(w http.ResponseWriter, r *http.Request) {
		select {
		case u.reqs <- r:
		default: // only the first requests are kept
		}
		h(w, r)
	}
	if tls {
		u.Server = httptest.NewTLSServer(http.HandlerFunc(handler))
	} else {
		u.Server = httptest.NewServer(http.HandlerFunc(handler))
	}
	t.Cleanup(u.Close)
	return u
}

// client sends every request, whatever its host, to the upstream, so
// fixtures can use their real host names; it counts connections.
func (u *upstream) client() *http.Client {
	tr := u.Client().Transport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		u.dials.Add(1)
		var d net.Dialer
		return d.DialContext(ctx, "tcp", u.Listener.Addr().String())
	}
	if tr.TLSClientConfig != nil {
		tr.TLSClientConfig.InsecureSkipVerify = true // the test certificate is not for the fixture host
	}
	return &http.Client{Transport: tr}
}

func (u *upstream) last(t *testing.T) *http.Request {
	t.Helper()
	select {
	case r := <-u.reqs:
		return r
	default:
		t.Fatal("no request reached the upstream")
		return nil
	}
}

func jsonHandler(body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}
}

// newPlugin compiles a one-card plugin: the checkBase card with fetch.
func newPlugin(t *testing.T, perms, fetch string) (integration.Integration, integration.CardSpec) {
	t.Helper()
	m := checkBase(t)
	var p json.RawMessage
	if perms != "" {
		p = json.RawMessage(perms)
	}
	d, ps := compile(p, map[string]json.RawMessage{"pihole.summary": json.RawMessage(fetch)}, m, Declarative{}.denied)
	if len(ps) > 0 {
		t.Fatalf("compile: %v", ps)
	}
	return d, m.Cards[0]
}

func fetchErr(t *testing.T, err error) *integration.Error {
	t.Helper()
	var e *integration.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want an *integration.Error", err)
	}
	return e
}

// AC3: the request goes through the host's client (its User-Agent), with
// the options substituted.
func TestFetchThroughHostClient(t *testing.T) {
	up := newUpstream(t, false, jsonHandler(readResponse(t, "pihole-summary.json")))
	impl, err := Declarative{}.New(examplePackage(t, "pihole.json"))
	if err != nil {
		t.Fatal(err)
	}
	reg, err := integration.NewRegistryWithPlugins(nil, []integration.Integration{impl})
	if err != nil {
		t.Fatal(err)
	}
	fetcher := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	opts, _ := json.Marshal(map[string]any{"server": up.URL + "/", "limit": 3})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	res, ok := fetcher.Start(integration.Card{Type: "pihole.summary", Options: opts}).Wait(ctx)
	if !ok || res.Error != nil || res.Value == nil {
		t.Fatalf("result = %v", res)
	}
	r := up.last(t)
	if r.Method != http.MethodGet || r.URL.Path != "/admin/api.php" || r.URL.RawQuery != "summaryRaw=&topItems=3" {
		t.Fatalf("request = %s %s", r.Method, r.URL)
	}
	if ua, acc := r.Header.Get("User-Agent"), r.Header.Get("Accept"); ua != "NaviDock/test" || acc != "application/json" {
		t.Fatalf("headers: User-Agent %q, Accept %q", ua, acc)
	}
	if res.Value.Stat == nil || res.Value.Stat.Value != "12345" {
		t.Fatalf("stat = %+v", res.Value.Stat)
	}
}

func TestRequestBuilding(t *testing.T) {
	up := newUpstream(t, true, jsonHandler([]byte(`{"a":[]}`)))
	impl, _ := newPlugin(t, `{"hosts":["api.example.org"]}`, `{
		"url": "https://api.example.org/v1/{{options.name}}/{{options.limit}}",
		"query": {"q": "{{options.name}}", "kind": "{{options.kind}}", "fixed": "1 2", "both": "{{options.kind}}-{{options.name}}"},
		"headers": {"X-Kind": "{{options.kind}}", "X-Name": "n={{options.name}}"},
		"data": {"items": {"each": "/a", "title": "/t"}}}`)
	env := integration.Env{HTTP: up.client(), UserAgent: "NaviDock/test"}
	card := integration.Card{Type: "pihole.summary", Options: json.RawMessage(`{"limit":7,"name":"a b/c?d&e=f#g"}`)}
	if _, err := impl.Fetch(t.Context(), card, env); err != nil {
		t.Fatal(err)
	}
	r := up.last(t)
	if r.Host != "api.example.org" || r.RequestURI != "/v1/a%20b%2Fc%3Fd&e=f%23g/7?fixed=1+2&q=a+b%2Fc%3Fd%26e%3Df%23g" {
		t.Fatalf("request = %s %s", r.Host, r.RequestURI)
	}
	if _, ok := r.Header["X-Kind"]; ok || r.Header.Get("X-Name") != "n=a b/c?d&e=f#g" {
		t.Fatalf("headers = %v", r.Header)
	}
}

// AC4: mapping from handcrafted responses, then CheckValue as the fetcher
// does it.
func TestMapping(t *testing.T) {
	tests := []struct {
		name, view, response, data, stat string
		want                             string // data then stat, as JSON
	}{
		{
			name: "pihole fixture", view: "list", response: "pihole-summary.json",
			data: `{"items": {"each": "/top_queries", "max": 10, "title": "/domain",
				"summary": {"concat": [{"path": "/count", "type": "text"}, {"const": " queries"}]}}}`,
			stat: `{"value": "/dns_queries_today", "unit": {"const": "q"}, "label": {"const": "Pi-hole"}}`,
			want: `{"stat": {"value": "12345", "unit": "q", "label": "Pi-hole"}, "data": {"items": [
				{"title": "example.com", "summary": "120 queries"},
				{"title": "<b>x</b>", "summary": "3 queries"},
				{"title": "nas.lan", "summary": "1 queries"}]}}`,
		},
		{
			name: "weather fixture", view: "forecast", response: "weather-week.json",
			data: `{"place": "/location/name", "issuedAt": {"path": "/generated", "type": "time", "unit": "s"},
				"days": {"each": "/daily", "date": "/date",
					"condition": {"path": "/code", "map": {"0": "clear", "61": "rain", "3": "overcast"}, "default": "unknown"},
					"min": "/temp/min", "max": "/temp/max", "precipProb": {"path": "/pop", "type": "int"}}}`,
			want: `{"data": {"place": "Madrid", "issuedAt": "2026-12-07T10:00:00Z", "days": [
				{"date": "2026-12-07", "condition": "clear", "min": 2, "max": 14, "precipProb": 40},
				{"date": "2026-12-08", "condition": "rain", "min": 5, "max": 11, "precipProb": 70},
				{"date": "2026-12-09", "condition": "unknown", "min": 4, "max": 9}]}}`,
		},
		{
			name: "expressions", view: "list", response: "mapping.json",
			data: `{"items": {"each": "/items", "max": 3, "title": "/name", "url": "/link",
				"time": {"path": "/when", "type": "time"},
				"source": {"path": "/state", "map": {"up": "Online", "down": "Offline"}},
				"summary": {"concat": ["/state", {"const": " - "}, {"count": "/tags"}, {"const": " tags"}]}}}`,
			stat: `{"value": "/a~1b/m~0n", "unit": {"const": 5}, "label": {"path": "/items/0/ok", "type": "text"},
				"condition": {"path": "/items/1/state", "map": {"up": "clear"}}}`,
			want: `{"stat": {"value": "escaped", "unit": "5", "label": "true"}, "data": {"items": [
				{"title": "One", "time": "2026-12-07T10:00:00Z", "source": "Online", "summary": "up - 3 tags"},
				{"title": "Two", "url": "https://two.example/x", "time": "2026-12-08T00:00:00Z", "summary": "weird - 0 tags"},
				{"title": "Four", "source": "Offline"}]}}`,
		},
		{
			name: "unix milliseconds and numbers as text", view: "list", response: "mapping.json",
			data: `{"items": {"each": "/items", "title": {"concat": ["/name", {"const": " "}, {"path": "/n", "type": "int"}]},
				"time": {"path": "/ms", "type": "time", "unit": "ms"}, "summary": "/n"}}`,
			want: `{"data": {"items": [
				{"title": "One 42", "summary": "41.6"},
				{"title": "Two 7", "summary": "7"},
				{"title": "Four 1", "time": "2026-12-07T10:00:00Z", "summary": "1"}]}}`,
		},
		{
			name: "dates keep the local day of the response", view: "forecast", response: "local-dates.json",
			data: `{"issuedAt": {"path": "/generated", "type": "time"},
				"days": {"each": "/daily", "date": {"path": "/time", "type": "time"}, "condition": {"const": "clear"},
					"min": {"const": 1}, "max": {"const": 9}}}`,
			want: `{"data": {"place": "", "issuedAt": "2026-12-06T23:30:00Z", "days": [
				{"date": "2026-12-07", "condition": "clear", "min": 1, "max": 9},
				{"date": "2026-12-08", "condition": "clear", "min": 1, "max": 9}]}}`,
		},
		{
			name: "progress view", view: "progress", response: "downloads.json",
			data: `{"items": {"each": "/jobs", "max": 10, "title": "/name", "subtitle": "/client", "url": "/page",
				"summary": {"concat": ["/status"]}, "progress": "/pct",
				"state": {"path": "/status", "map": {"downloading": "active", "complete": "done"}},
				"eta": {"path": "/ends", "type": "time"}}}`,
			stat: `{"value": {"count": "/jobs"}}`,
			want: `{"stat": {"value": "4"}, "data": {"items": [
				{"title": "harbor.lights.s02e05.mkv", "subtitle": "qBittorrent", "url": "https://downloads.lan/jobs/1",
					"summary": "downloading", "progress": 42, "state": "active", "eta": "2026-12-07T20:30:00Z"},
				{"title": "quiet.tides.flac", "subtitle": "SABnzbd", "summary": "complete", "progress": 100, "state": "done"},
				{"title": "paper.planets.iso", "summary": "stalled"}]}}`,
		},
		{
			name: "list level (ADR 0024)", view: "list", response: "mapping.json",
			data: `{"items": {"each": "/items", "max": 3, "title": "/name",
				"level": {"path": "/state", "map": {"up": "info", "down": "error"}}}}`,
			want: `{"data": {"items": [{"title": "One", "level": "info"}, {"title": "Two"}, {"title": "Four", "level": "error"}]}}`,
		},
		{
			// Items without a value are skipped by the runtime, without a
			// label by the check.
			name: "counts view", view: "counts", response: "indexers.json",
			data: `{"items": {"each": "/indexers", "max": 20, "label": "/name", "value": "/enabled", "url": "/page"}}`,
			want: `{"data": {"items": [
				{"label": "Harbor Trackers", "value": 12, "url": "https://prowlarr.lan/indexers"},
				{"label": "Quiet Usenet", "value": 7},
				{"label": "Broken", "value": 3}]}}`,
		},
		{
			// ADR 0024: a labelKey names a text of the plugin's own manifest.
			name: "counts view with label keys", view: "counts", response: "indexers.json",
			data: `{"items": {"each": "/indexers", "max": 2, "labelKey": {"const": "f.limit"}, "value": "/enabled"}}`,
			want: `{"data": {"items": [{"labelKey": "f.limit", "value": 12}, {"labelKey": "f.limit", "value": 7}]}}`,
		},
		{
			name: "counts view with a label key from the response that is not a text", view: "counts", response: "indexers.json",
			data: `{"items": {"each": "/indexers", "max": 1, "labelKey": "/name", "value": "/enabled"}}`,
			want: `{"data": {"items": []}}`,
		},
		{
			// ADR 0059: numbers are not rounded; an item without a percent is
			// skipped by the runtime, without a label by the check, and a
			// value that is not a number is dropped with its unit.
			name: "gauge view", view: "gauge", response: "system-stats.json",
			data: `{"items": {"each": "/disks", "max": 8, "label": "/name", "percent": "/pct", "value": "/used",
				"unit": {"const": "GB"}, "level": {"path": "/state", "map": {"full": "error", "ok": "info"}}}}`,
			want: `{"data": {"items": [
				{"label": "cache", "percent": 91, "value": 410.5, "unit": "GB", "level": "error"},
				{"label": "array", "percent": 57, "value": 12040.25, "unit": "GB", "level": "info"},
				{"label": "flash", "percent": 3, "level": "info"}]}}`,
		},
		{
			name: "gauge view with a label key", view: "gauge", response: "system-stats.json",
			data: `{"items": {"each": "/disks", "max": 2, "labelKey": {"const": "f.limit"}, "percent": "/pct"}}`,
			want: `{"data": {"items": [{"labelKey": "f.limit", "percent": 91}, {"labelKey": "f.limit", "percent": 57}]}}`,
		},
		{
			name: "missing array", view: "list", response: "mapping.json",
			data: `{"items": {"each": "/nothing", "title": "/name"}}`,
			stat: `{"value": "/nothing"}`,
			want: `{"data": {"items": []}}`,
		},
		{
			name: "count as stat text", view: "list", response: "mapping.json",
			data: `{"items": {"each": "", "title": "/total"}}`,
			stat: `{"value": {"count": "/items"}}`,
			want: `{"stat": {"value": "5"}, "data": {"items": []}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fetch := `{"url": "{{options.server}}/", "data": ` + tt.data
			if tt.stat != "" {
				fetch += `, "stat": ` + tt.stat
			}
			m := checkBase(t)
			m.Cards[0].View = tt.view
			m.Cards[0].Stat = true
			d, ps := compile(nil, map[string]json.RawMessage{"pihole.summary": json.RawMessage(fetch + "}")}, m, Declarative{}.denied)
			if len(ps) > 0 {
				t.Fatalf("compile: %v", ps)
			}
			doc, err := decodeJSON(readResponse(t, tt.response))
			if err != nil {
				t.Fatal(err)
			}
			v, err := d.cards["pihole.summary"].mapValue(doc)
			if err != nil {
				t.Fatal(err)
			}
			v, err = integration.CheckValueWith(tt.view, true, v, m.I18n["en"])
			if err != nil {
				t.Fatal(err)
			}
			got, _ := json.Marshal(v)
			var g, w any
			_ = json.Unmarshal(got, &g)
			if err := json.Unmarshal([]byte(tt.want), &w); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(g, w) {
				t.Fatalf("value\n %s\nwant\n %s", got, tt.want)
			}
		})
	}
}

// AC5: upstream status and body handling.
func TestStatusAndBody(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		code   string
	}{
		{"unauthorized", 401, `{}`, integration.CodeUpstreamUnauthorized},
		{"forbidden", 403, `{}`, integration.CodeUpstreamUnauthorized},
		{"rate limited", 429, `{}`, integration.CodeUpstreamRateLimited},
		{"server error", 500, `{}`, integration.CodeUpstreamStatus},
		{"not found", 404, `{}`, integration.CodeUpstreamStatus},
		{"not json", 200, `<html>`, integration.CodeInvalidResponse},
		{"two values", 200, `{} {}`, integration.CodeInvalidResponse},
		{"over maxBytes", 200, `{"a":"` + string(make([]byte, 64)) + `"}`, integration.CodeInvalidResponse},
		{"at maxBytes", 200, `{"a":[]}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			up := newUpstream(t, false, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})
			impl, _ := newPlugin(t, "", `{"url": "{{options.server}}/x", "maxBytes": 8, "data": {"items": {"each": "/a", "title": "/t"}}}`)
			opts, _ := json.Marshal(map[string]string{"server": up.URL})
			_, err := impl.Fetch(t.Context(), integration.Card{Type: "pihole.summary", Options: opts}, integration.Env{HTTP: up.client()})
			if tt.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			e := fetchErr(t, err)
			wantStatus := 0
			if tt.status != 200 {
				wantStatus = tt.status
			}
			if e.Code != tt.code || e.Status != wantStatus {
				t.Fatalf("error = %s %d, want %s %d", e.Code, e.Status, tt.code, wantStatus)
			}
		})
	}
}

// AC6: only declared hosts and the card's url origins, on every hop.
func TestDestinationGuard(t *testing.T) {
	tests := []struct {
		name     string
		start    string // the url option
		redirect string // "" = answer
		blocked  bool
	}{
		{"declared host", "http://api.example.org", "", false},
		{"declared host, explicit default port", "http://api.example.org:80", "", false},
		{"redirect to a declared subdomain", "http://api.example.org", "http://cdn.example.net/x", false},
		{"redirect to the suffix itself", "http://api.example.org", "http://example.net/x", true},
		{"redirect to an undeclared host", "http://api.example.org", "http://evil.example/x", true},
		{"redirect to a declared host on another port", "http://api.example.org", "http://api.example.org:8080/x", true},
		{"redirect to a declared host on port 80", "http://api.example.org", "http://API.example.org:80/x", false},
		{"url origin", "http://nas.lan:8080", "", false},
		{"url origin, redirect to its path", "http://nas.lan:8080", "http://nas.lan:8080/y", false},
		{"url origin, redirect to another port", "http://nas.lan:8080", "http://nas.lan:9090/y", true},
		{"url origin, redirect to https", "http://nas.lan:8080", "https://nas.lan:8080/y", true},
		{"declared IP", "http://192.168.1.2", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			up := newUpstream(t, false, func(w http.ResponseWriter, r *http.Request) {
				if tt.redirect != "" && r.URL.Path == "/" {
					http.Redirect(w, r, tt.redirect, http.StatusFound)
					return
				}
				_, _ = w.Write([]byte(`{"a":[]}`))
			})
			impl, _ := newPlugin(t, `{"hosts":["api.example.org","*.example.net","192.168.1.2"]}`,
				`{"url": "{{options.server}}/", "data": {"items": {"each": "/a", "title": "/t"}}}`)
			opts, _ := json.Marshal(map[string]string{"server": tt.start})
			_, err := impl.Fetch(t.Context(), integration.Card{Type: "pihole.summary", Options: opts}, integration.Env{HTTP: up.client()})
			if !tt.blocked {
				if err != nil {
					t.Fatalf("err = %v, want allowed", err)
				}
				return
			}
			if !errors.Is(err, outbound.ErrBlocked) {
				t.Fatalf("err = %v, want blocked", err)
			}
			if n := up.dials.Load(); n != 1 {
				t.Fatalf("%d connections, want 1: the blocked hop must not connect", n)
			}
		})
	}
}

func TestGuardRefusesUndeclaredFirstRequest(t *testing.T) {
	up := newUpstream(t, false, jsonHandler([]byte(`{"a":[]}`)))
	// The card's url option is not of type url here: no origin is allowed.
	impl, _ := newPlugin(t, `{"hosts":["api.example.org"]}`,
		`{"url": "http://api.example.org/{{options.name}}", "data": {"items": {"each": "/a", "title": "/t"}}}`)
	opts := json.RawMessage(`{"name":"x","server":"http://other.example"}`)
	if _, err := impl.Fetch(t.Context(), integration.Card{Type: "pihole.summary", Options: opts}, integration.Env{HTTP: up.client()}); err != nil {
		t.Fatalf("declared host: %v", err)
	}
	d := impl.(*declarative)
	d.hosts = nil // as if the host were not declared
	_, err := impl.Fetch(t.Context(), integration.Card{Type: "pihole.summary", Options: opts}, integration.Env{HTTP: up.client()})
	if !errors.Is(err, outbound.ErrBlocked) {
		t.Fatalf("err = %v, want blocked", err)
	}
}

// compileView compiles one card's fetch mapping for a view.
func compileView(t *testing.T, view, data string) (*cardFetch, integration.Manifest, []Problem) {
	t.Helper()
	m := checkBase(t)
	m.Cards[0].View = view
	fetch := `{"url": "{{options.server}}/", "data": ` + data + `}`
	d, ps := compile(nil, map[string]json.RawMessage{"pihole.summary": json.RawMessage(fetch)}, m, Declarative{}.denied)
	if len(ps) > 0 {
		return nil, m, ps
	}
	return d.cards["pihole.summary"], m, nil
}

// ADR 0059: a chart maps one series flat; its points keep the last `max`
// elements of the upstream array, and the result passes the checker unchanged.
func TestChartMapping(t *testing.T) {
	doc, err := decodeJSON(readResponse(t, "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	const mapping = `{"label": "/entity", "unit": "/unit", "min": "/min", "max": "/max",
		"points": {"each": "/history", "max": %d, "t": {"path": "/ts", "type": "time", "unit": "s"}, "v": "/state"}}`
	for _, limit := range []int{150, 3} {
		t.Run(fmt.Sprint("max ", limit), func(t *testing.T) {
			c, m, ps := compileView(t, "chart", fmt.Sprintf(mapping, limit))
			if len(ps) > 0 {
				t.Fatalf("compile: %v", ps)
			}
			v, err := c.mapValue(doc)
			if err != nil {
				t.Fatal(err)
			}
			got, err := integration.CheckValueWith("chart", false, v, m.I18n["en"])
			if err != nil {
				t.Fatal(err)
			}
			if again, err := integration.CheckValueWith("chart", false, v, m.I18n["en"]); err != nil || string(again.Data) != string(got.Data) {
				t.Fatalf("not stable: %s, %v", again.Data, err)
			}
			var out integration.ChartData
			if err := json.Unmarshal(got.Data, &out); err != nil {
				t.Fatal(err)
			}
			if len(out.Series) != 1 {
				t.Fatalf("%d series: %s", len(out.Series), got.Data)
			}
			s := out.Series[0]
			lo, hi := 10.0, 35.0
			if s.Label != "sensor.living_room" || s.Unit != "°C" || s.Min == nil || *s.Min != lo || s.Max == nil || *s.Max != hi {
				t.Fatalf("series %+v", s)
			}
			// Element 5 is "unavailable" and is skipped; the last `limit` of
			// the rest are kept, oldest first.
			var want []int
			for i := range 160 {
				if i != 5 {
					want = append(want, i)
				}
			}
			want = want[len(want)-min(limit, len(want)):]
			if len(s.Points) != len(want) {
				t.Fatalf("%d points, want %d", len(s.Points), len(want))
			}
			base := time.Unix(1796720400, 0).UTC()
			for k, i := range want {
				p := s.Points[k]
				wantV := math.Round((18+float64(i%17)*0.5)*10) / 10
				if p.T != base.Add(time.Duration(i)*10*time.Minute).Format(time.RFC3339) || p.V == nil || *p.V != wantV {
					t.Fatalf("point %d = %+v, want element %d (%v)", k, p, i, wantV)
				}
			}
		})
	}
}

func TestChartMappingWithoutOptionalFields(t *testing.T) {
	c, m, ps := compileView(t, "chart", `{"labelKey": {"const": "f.limit"},
		"points": {"each": "/history", "max": 2, "t": {"path": "/ts", "type": "time", "unit": "s"}, "v": "/state"}}`)
	if len(ps) > 0 {
		t.Fatal(ps)
	}
	doc, _ := decodeJSON(readResponse(t, "history.json"))
	v, err := c.mapValue(doc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := integration.CheckValueWith("chart", false, v, m.I18n["en"])
	if err != nil {
		t.Fatal(err)
	}
	var out any
	_ = json.Unmarshal(got.Data, &out)
	w := `{"series": [{"labelKey": "f.limit", "points": [
		{"t": "2026-12-09T11:20:00Z", "v": 20.5}, {"t": "2026-12-09T11:30:00Z", "v": 21}]}]}`
	var want any
	_ = json.Unmarshal([]byte(w), &want)
	if !reflect.DeepEqual(out, want) {
		t.Fatalf("got %s", got.Data)
	}
}

func TestNumberOf(t *testing.T) {
	tests := []struct {
		in   any
		want float64
		ok   bool
	}{
		{json.Number("41.6"), 41.6, true},
		{json.Number("-0.25"), -0.25, true},
		{json.Number("1e3"), 1000, true},
		{" 7.5 ", 7.5, true},
		{"12040.25", 12040.25, true},
		{"n/a", 0, false},
		{"", 0, false},
		{"NaN", 0, false},
		{"Inf", 0, false},
		{"1e999", 0, false},
		{json.Number("1e999"), 0, false},
		{true, 0, false},
		{nil, 0, false},
	}
	for _, tt := range tests {
		if got, ok := numberOf(tt.in); ok != tt.ok || got != tt.want {
			t.Errorf("numberOf(%#v) = %v, %v; want %v, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

// ADR 0059: gauge and chart label mappings follow the counts rules.
func TestGaugeChartMappingLabels(t *testing.T) {
	tests := []struct {
		name, view, data string
		want             []Problem
	}{
		{"gauge label", "gauge", `{"items": {"each": "/x", "label": "/name", "percent": "/n"}}`, nil},
		{"gauge known key", "gauge", `{"items": {"each": "/x", "labelKey": {"const": "f.limit"}, "percent": "/n"}}`, nil},
		{"gauge unknown key", "gauge", `{"items": {"each": "/x", "labelKey": {"const": "nope"}, "percent": "/n"}}`,
			[]Problem{{Path: "manifest.cards[0].fetch.data.items.labelKey", Code: integration.CodeMissingLabel}}},
		{"gauge both", "gauge", `{"items": {"each": "/x", "label": "/a", "labelKey": {"const": "f.limit"}, "percent": "/n"}}`,
			[]Problem{{Path: "manifest.cards[0].fetch.data.items.labelKey", Code: CodeInvalidFormat}}},
		{"chart label", "chart", `{"label": "/name", "points": {"each": "/x", "t": "/t", "v": "/v"}}`, nil},
		{"chart key from data", "chart", `{"labelKey": "/k", "points": {"each": "/x", "t": "/t", "v": "/v"}}`, nil},
		{"chart unknown key", "chart", `{"labelKey": {"const": "nope"}, "points": {"each": "/x", "t": "/t", "v": "/v"}}`,
			[]Problem{{Path: "manifest.cards[0].fetch.data.labelKey", Code: integration.CodeMissingLabel}}},
		{"chart both", "chart", `{"label": "/a", "labelKey": {"const": "f.limit"}, "points": {"each": "/x", "t": "/t", "v": "/v"}}`,
			[]Problem{{Path: "manifest.cards[0].fetch.data.labelKey", Code: CodeInvalidFormat}}},
		{"chart points need t and v", "chart", `{"points": {"each": "/x", "t": "/t"}}`,
			[]Problem{{Path: "manifest.cards[0].fetch.data.points.v", Code: CodeRequired}}},
		{"chart points max", "chart", `{"points": {"each": "/x", "max": 151, "t": "/t", "v": "/v"}}`,
			[]Problem{{Path: "manifest.cards[0].fetch.data.points.max", Code: CodeOutOfRange}}},
		{"gauge items max", "gauge", `{"items": {"each": "/x", "max": 9, "label": "/a", "percent": "/n"}}`,
			[]Problem{{Path: "manifest.cards[0].fetch.data.items.max", Code: CodeOutOfRange}}},
		{"chart needs points", "chart", `{"label": "/a"}`,
			[]Problem{{Path: "manifest.cards[0].fetch.data.points", Code: CodeRequired}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, ps := compileView(t, tt.view, tt.data)
			if !slices.Equal(ps, tt.want) {
				t.Fatalf("problems %v, want %v", ps, tt.want)
			}
		})
	}
}

// ADR 0024: a counts mapping never maps both label kinds, and a constant
// labelKey is one of the plugin's English texts.
func TestCountsMappingLabels(t *testing.T) {
	const items = "manifest.cards[0].fetch.data.items.labelKey"
	tests := []struct {
		name, data string
		want       []Problem
	}{
		{"label from data", `{"items": {"each": "/x", "label": "/name", "value": "/n"}}`, nil},
		{"known constant key", `{"items": {"each": "/x", "labelKey": {"const": "f.limit"}, "value": "/n"}}`, nil},
		{"key from data", `{"items": {"each": "/x", "labelKey": "/key", "value": "/n"}}`, nil},
		{"unknown constant key", `{"items": {"each": "/x", "labelKey": {"const": "nope"}, "value": "/n"}}`,
			[]Problem{{Path: items, Code: integration.CodeMissingLabel}}},
		{"number constant key", `{"items": {"each": "/x", "labelKey": {"const": 7}, "value": "/n"}}`,
			[]Problem{{Path: items, Code: integration.CodeMissingLabel}}},
		{"both label kinds", `{"items": {"each": "/x", "label": "/name", "labelKey": {"const": "f.limit"}, "value": "/n"}}`,
			[]Problem{{Path: items, Code: CodeInvalidFormat}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := checkBase(t)
			m.Cards[0].View = "counts"
			fetch := `{"url": "{{options.server}}/", "data": ` + tt.data + `}`
			_, ps := compile(nil, map[string]json.RawMessage{"pihole.summary": json.RawMessage(fetch)}, m, Declarative{}.denied)
			if !slices.Equal(ps, tt.want) {
				t.Fatalf("problems %v, want %v", ps, tt.want)
			}
		})
	}
}
