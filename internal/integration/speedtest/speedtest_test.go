package speedtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const (
	testKey  = "1|AbCdEf0123456789tokenTOKEN"
	wantAuth = "Bearer " + testKey
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct {
	method, path, auth, accept string
	query                      url.Values
}

// upstream is a Speedtest Tracker made of fixtures: /api/v1/results/latest
// and /api/v1/results. Every request must be a GET carrying the test token.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu     sync.Mutex
	latest string
	list   string
	status int
	body   []byte
	seen   []request
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, latest: "latest.json", list: "results.json", status: http.StatusOK}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept"), r.URL.Query()})
	latest, list, status, body := u.latest, u.list, u.status, u.body
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("Authorization"); got != wantAuth {
		u.t.Errorf("%s: Authorization = %q, want %q", r.URL.Path, got, wantAuth)
	}
	name := ""
	switch {
	case strings.HasSuffix(r.URL.Path, "/api/v1/results/latest"):
		name = latest
	case strings.HasSuffix(r.URL.Path, "/api/v1/results"):
		name = list
	default:
		http.NotFound(w, r)
		return
	}
	if body == nil {
		body = fixture(u.t, name)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

func (u *upstream) set(f func(u *upstream)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f(u)
}

func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func card(t *testing.T, typ, rawURL string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	return integration.Card{Type: typ, Options: json.RawMessage(`{"connection":"c1"}`), Connection: &c}
}

type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", wantAuth)
	return k.base.RoundTrip(r)
}

func env() integration.Env {
	c := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	c.Transport = withKey{c.Transport}
	return integration.Env{HTTP: c, UserAgent: "NaviDock-test", Now: time.Now}
}

func code(err error) (string, int) {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code, e.Status
	}
	return "", 0
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

func keyFor(t *testing.T, rawURL string) secrets {
	return secrets{"c1": {Integration: "speedtest", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
}

func fetchThroughHost(t *testing.T, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

func checked(t *testing.T, typ string, v integration.Value) integration.Value {
	t.Helper()
	for _, c := range New().Manifest().Cards {
		if c.Type == typ {
			out, err := integration.CheckValueWith(c.View, c.Stat, v, New().Manifest().I18n["en"])
			if err != nil {
				t.Fatalf("CheckValueWith: %v", err)
			}
			return out
		}
	}
	t.Fatalf("no card %s", typ)
	return v
}

func fetch(t *testing.T, typ string, u *upstream) (integration.Value, error) {
	t.Helper()
	return New().Fetch(context.Background(), card(t, typ, u.srv.URL), env())
}

func fl(f float64) *float64 { return &f }

func TestManifestIsValid(t *testing.T) {
	s := New()
	if _, err := integration.NewRegistry(s); err != nil {
		t.Fatal(err)
	}
	m := s.Manifest()
	if m.ID != "speedtest" || len(m.Cards) != 2 {
		t.Fatalf("manifest = %s %+v", m.ID, m.Cards)
	}
	c := m.Connection
	if c == nil || c.URLField != "url" || !c.InsecureTLS || c.Origin != "" ||
		len(c.Fields) != 1 || c.Fields[0].Key != "url" || c.Fields[0].Type != integration.FieldURL || !c.Fields[0].Required {
		t.Fatalf("connection = %+v", c)
	}
	want := integration.SecretSpec{LabelKey: "key", HelpKey: "keyHelp", In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer "}
	if c.Secret == nil || *c.Secret != want {
		t.Errorf("secret = %+v", c.Secret)
	}
	views := map[string]string{}
	for _, cs := range m.Cards {
		views[cs.Type] = cs.View
		if got := integration.CheckCardOptions(cs, s, json.RawMessage(`{"connection":"c1"}`), "o"); len(got) != 0 {
			t.Errorf("%s: options problems %v", cs.Type, got)
		}
		if got := integration.CheckCardOptions(cs, s, json.RawMessage(`{}`), "o"); len(got) == 0 {
			t.Errorf("%s: a card without connection is accepted", cs.Type)
		}
	}
	if views["speedtest.latest"] != "counts" || views["speedtest.history"] != "chart" || !m.Cards[0].Stat {
		t.Errorf("views = %v, stat = %v", views, m.Cards[0].Stat)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"connection", "url", "urlHelp", "key", "keyHelp", "server", "latest", "history", "download", "upload", "ping"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
}

func TestLatest(t *testing.T) {
	tests := []struct {
		fixture string
		items   []integration.CountItem
		stat    string
	}{
		// bits per second are preferred; 943000000 bit/s = 943 Mbps.
		{"latest.json", []integration.CountItem{{LabelKey: "download", Value: 943}, {LabelKey: "upload", Value: 412}, {LabelKey: "ping", Value: 12}}, "943"},
		// bytes per second × 8: 12500000 B/s = 100 Mbps.
		{"latest-bytes-only.json", []integration.CountItem{{LabelKey: "download", Value: 100}, {LabelKey: "upload", Value: 20}, {LabelKey: "ping", Value: 8}}, "100"},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.latest = tt.fixture })
			r := fetchThroughHost(t, card(t, "speedtest.latest", u.srv.URL), keyFor(t, u.srv.URL))
			if r.Error != nil || r.Value == nil {
				t.Fatalf("result = %+v", r)
			}
			reqs := u.requests()
			if len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != "/api/v1/results/latest" ||
				reqs[0].auth != wantAuth || reqs[0].accept != "application/json" {
				t.Fatalf("requests = %+v", reqs)
			}
			var d integration.CountsData
			if err := json.Unmarshal(checked(t, "speedtest.latest", *r.Value).Data, &d); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(d.Items, tt.items) {
				t.Errorf("items = %+v, want %+v", d.Items, tt.items)
			}
			if r.Value.Stat == nil || r.Value.Stat.Value != tt.stat || r.Value.Stat.Unit != "Mbps" {
				t.Errorf("stat = %+v", r.Value.Stat)
			}
		})
	}
}

func TestLatestWrappedAndSubPath(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) {
		u.body = []byte(`{"data":` + string(fixture(t, "latest.json")) + `,"message":"ok"}`)
	})
	v, err := New().Fetch(context.Background(), card(t, "speedtest.latest", u.srv.URL+"/speed/"), env())
	if err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].path != "/speed/api/v1/results/latest" {
		t.Errorf("requests = %+v", reqs)
	}
	if v.Stat == nil || v.Stat.Value != "943" {
		t.Errorf("stat = %+v", v.Stat)
	}
}

func TestLatestWithoutMeasurements(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.latest = "latest-failed.json" })
	_, err := fetch(t, "speedtest.latest", u)
	if c, _ := code(err); c != integration.CodeInvalidResponse {
		t.Errorf("err = %v, want invalid_response", err)
	}
}

func TestSpeedConversion(t *testing.T) {
	tests := []struct {
		bits, bytes *float64
		want        float64
		ok          bool
	}{
		{fl(943000000), nil, 943, true},
		{fl(901250000), fl(1), 901.25, true}, // bits win
		{nil, fl(117875000), 943, true},
		{nil, fl(12500000), 100, true},
		{fl(1), nil, 0, true},             // 1 bit/s rounds to 0.00 Mbps
		{fl(-1), fl(12500000), 100, true}, // invalid bits fall back to bytes
		{fl(math.NaN()), fl(12500000), 100, true},
		{fl(-5), nil, 0, false},
		{fl(-5), fl(-1), 0, false},
		{nil, nil, 0, false},
	}
	for i, tt := range tests {
		got, ok := mbps(tt.bits, tt.bytes)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("case %d: mbps = %v %v, want %v %v", i, got, ok, tt.want, tt.ok)
		}
	}
}

func TestHistory(t *testing.T) {
	u := newUpstream(t)
	r := fetchThroughHost(t, card(t, "speedtest.history", u.srv.URL), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	wantQuery := url.Values{"per_page": {"150"}, "sort": {"-created_at"}}
	if len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != "/api/v1/results" ||
		reqs[0].auth != wantAuth || !reflect.DeepEqual(reqs[0].query, wantQuery) {
		t.Fatalf("requests = %+v", reqs)
	}
	var d integration.ChartData
	if err := json.Unmarshal(checked(t, "speedtest.history", *r.Value).Data, &d); err != nil {
		t.Fatal(err)
	}
	pt := func(ts string, v float64) integration.ChartPoint { return integration.ChartPoint{T: ts, V: fl(v)} }
	want := []integration.ChartSeries{
		{LabelKey: "download", Unit: "Mbps", Points: []integration.ChartPoint{
			pt("2025-01-15T05:30:05Z", 88), pt("2025-01-15T07:30:05Z", 901.25), pt("2025-01-15T08:30:05Z", 943)}},
		{LabelKey: "upload", Unit: "Mbps", Points: []integration.ChartPoint{
			pt("2025-01-15T05:30:05Z", 16), pt("2025-01-15T07:30:05Z", 395.5), pt("2025-01-15T08:30:05Z", 412)}},
	}
	if !reflect.DeepEqual(d.Series, want) {
		t.Errorf("series =\n%+v\nwant\n%+v", d.Series, want)
	}
}

// TestHistoryOrder: the points follow their own times, whatever order the
// server answers in.
func TestHistoryOrder(t *testing.T) {
	row := func(h int, mbps int) string {
		return fmt.Sprintf(`{"download_bits":%d,"upload_bits":1000000,"created_at":"2025-01-15T%02d:00:00Z"}`, mbps*1000000, h)
	}
	orders := map[string][]string{
		"oldest first": {row(1, 10), row(2, 20), row(3, 30)},
		"shuffled":     {row(2, 20), row(3, 30), row(1, 10)},
		"newest first": {row(3, 30), row(2, 20), row(1, 10)},
	}
	for name, rows := range orders {
		t.Run(name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.body = []byte(`{"data":[` + strings.Join(rows, ",") + `]}`) })
			v, err := fetch(t, "speedtest.history", u)
			if err != nil {
				t.Fatal(err)
			}
			var d integration.ChartData
			if err := json.Unmarshal(checked(t, "speedtest.history", v).Data, &d); err != nil {
				t.Fatal(err)
			}
			var got []float64
			for _, p := range d.Series[0].Points {
				got = append(got, *p.V)
			}
			if !reflect.DeepEqual(got, []float64{10, 20, 30}) {
				t.Errorf("download = %v, want [10 20 30]", got)
			}
		})
	}
}

func TestLatestInvalidBitsFallBackToBytes(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.body = []byte(`{"download_bits": -1, "download": 12500000}`) })
	v, err := fetch(t, "speedtest.latest", u)
	if err != nil {
		t.Fatal(err)
	}
	if v.Stat == nil || v.Stat.Value != "100" {
		t.Errorf("stat = %+v, want 100 Mbps", v.Stat)
	}
}

func TestHistoryEmptyAndCapped(t *testing.T) {
	u := newUpstream(t)
	u.set(func(u *upstream) { u.list = "results-empty.json" })
	v, err := fetch(t, "speedtest.history", u)
	if err != nil {
		t.Fatal(err)
	}
	checked(t, "speedtest.history", v)

	// 200 results newest first: only the newest 150 are kept, oldest first.
	var b strings.Builder
	b.WriteString(`{"data":[`)
	base := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 200; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"download_bits":%d,"upload_bits":1000000,"status":"completed","created_at":%q}`,
			(200-i)*1000000, base.Add(time.Duration(200-i)*time.Hour).Format(time.RFC3339))
	}
	b.WriteString(`]}`)
	u.set(func(u *upstream) { u.body = []byte(b.String()) })
	v, err = fetch(t, "speedtest.history", u)
	if err != nil {
		t.Fatal(err)
	}
	var d integration.ChartData
	if err := json.Unmarshal(checked(t, "speedtest.history", v).Data, &d); err != nil {
		t.Fatal(err)
	}
	p := d.Series[0].Points
	if len(p) != 150 || *p[0].V != 51 || *p[149].V != 200 {
		t.Errorf("points = %d, first %v, last %v", len(p), *p[0].V, *p[len(p)-1].V)
	}
}

var errorCases = []struct {
	name    string
	status  int
	fixture string
	body    []byte
	code    string
	upCode  int
}{
	{"401", http.StatusUnauthorized, "results-empty.json", nil, integration.CodeUpstreamUnauthorized, 401},
	{"403", http.StatusForbidden, "results-empty.json", nil, integration.CodeUpstreamUnauthorized, 403},
	{"404", http.StatusNotFound, "results-empty.json", nil, integration.CodeUpstreamStatus, 404},
	{"500", http.StatusInternalServerError, "results-empty.json", nil, integration.CodeUpstreamStatus, 500},
	{"login page with 200", http.StatusOK, "login-page.html", nil, integration.CodeInvalidResponse, 0},
	{"JSON array", http.StatusOK, "", []byte(`[]`), integration.CodeInvalidResponse, 0},
	{"body over 1 MiB", http.StatusOK, "", []byte(`{"data":[]` + strings.Repeat(" ", maxBodyBytes) + `}`), integration.CodeInvalidResponse, 0},
}

func TestFetchErrors(t *testing.T) {
	for _, typ := range []string{"speedtest.latest", "speedtest.history"} {
		for _, tt := range errorCases {
			t.Run(typ+"/"+tt.name, func(t *testing.T) {
				u := newUpstream(t)
				u.set(func(u *upstream) { u.status, u.latest, u.list, u.body = tt.status, tt.fixture, tt.fixture, tt.body })
				_, err := fetch(t, typ, u)
				if c, s := code(err); c != tt.code || s != tt.upCode {
					t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
				}
			})
		}
	}
}

func TestTestConnection(t *testing.T) {
	u := newUpstream(t)
	if err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env()); err != nil {
		t.Fatal(err)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != "/api/v1/results" ||
		!reflect.DeepEqual(reqs[0].query, url.Values{"per_page": {"1"}}) || reqs[0].accept != "application/json" {
		t.Errorf("requests = %+v", reqs)
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.list, u.body = tt.status, tt.fixture, tt.body })
			err := New().TestConnection(context.Background(), conn(t, u.srv.URL), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

func TestTestConnectionThroughHost(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test"})
	s := keyFor(t, u.srv.URL)["c1"]
	if info := f.TestConnection(context.Background(), New(), conn(t, u.srv.URL), New().Manifest().Connection.Secret, &s); info != nil {
		t.Fatalf("test = %+v", info)
	}
	if reqs := u.requests(); len(reqs) != 1 || reqs[0].auth != wantAuth {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestNoKeyNoRequest(t *testing.T) {
	u := newUpstream(t)
	other := newUpstream(t)
	for name, src := range map[string]integration.SecretSource{
		"no secret":                 secrets{},
		"secret for another origin": keyFor(t, other.srv.URL),
	} {
		r := fetchThroughHost(t, card(t, "speedtest.latest", u.srv.URL), src)
		if r.Error == nil || r.Error.Code != integration.CodeMissingSecret {
			t.Errorf("%s: error = %+v, want missing_secret", name, r.Error)
		}
	}
	if reqs := append(u.requests(), other.requests()...); len(reqs) != 0 {
		t.Errorf("requests = %+v, want none", reqs)
	}
}

func TestRedirectToAnotherHostCarriesNoKey(t *testing.T) {
	var mu sync.Mutex
	var foreign []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		foreign = append(foreign, request{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization")})
		mu.Unlock()
		_, _ = w.Write(fixture(t, "latest.json"))
	}))
	defer other.Close()
	u := newUpstream(t)
	u.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	r := fetchThroughHost(t, card(t, "speedtest.latest", u.srv.URL), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(foreign) != 1 || foreign[0].auth != "" {
		t.Errorf("other host saw %+v, want one request without Authorization", foreign)
	}
}
