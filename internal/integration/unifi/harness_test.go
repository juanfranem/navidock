package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

const (
	testKey   = "test-api-key-0123456789"
	prefix    = "/ui/proxy/network/integration/v1"
	siteID    = "11111111-1111-4111-8111-111111111111"
	gatewayID = "a0000000-0000-4000-8000-000000000001"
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
	method, path, key string
	query             url.Values
}

// upstream is a UniFi console made of fixtures. Every request must be a GET
// carrying the test key.
type upstream struct {
	t   *testing.T
	srv *httptest.Server

	mu      sync.Mutex
	status  map[string]int    // path (below prefix) -> status
	body    map[string][]byte // path -> body
	fixture map[string]string
	counts  map[string]int // clients filter -> totalCount
	failing map[string]int // clients filter -> status
	seen    []request

	inFlight, maxInFlight atomic.Int32
	delay                 time.Duration
	noTotal               bool
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{t: t, status: map[string]int{}, body: map[string][]byte{}, failing: map[string]int{},
		fixture: map[string]string{
			"/info":                         "info.json",
			"/sites":                        "sites-one.json",
			"/sites/" + siteID + "/devices": "devices.json",
			"/sites/" + siteID + "/devices/" + gatewayID + "/statistics/latest": "stats-gateway.json",
		},
		counts: map[string]int{"": 41, "type.eq('WIRED')": 12, "type.eq('WIRELESS')": 27, "type.in('VPN','TELEPORT')": 2},
	}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	n := u.inFlight.Add(1)
	defer u.inFlight.Add(-1)
	for {
		m := u.maxInFlight.Load()
		if n <= m || u.maxInFlight.CompareAndSwap(m, n) {
			break
		}
	}
	if u.delay > 0 {
		time.Sleep(u.delay)
	}
	path := strings.TrimPrefix(r.URL.Path, prefix)
	u.mu.Lock()
	u.seen = append(u.seen, request{r.Method, r.URL.Path, r.Header.Get("X-API-KEY"), r.URL.Query()})
	status, body := u.status[path], u.body[path]
	name, ok := u.fixture[path]
	u.mu.Unlock()
	if r.Method != http.MethodGet {
		u.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if got := r.Header.Get("X-API-KEY"); got != testKey {
		u.t.Errorf("%s: X-API-KEY = %q", r.URL.Path, got)
	}
	if !strings.HasPrefix(r.URL.Path, prefix+"/") {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(path, "/clients") {
		u.clients(w, r)
		return
	}
	if !ok && body == nil {
		http.NotFound(w, r)
		return
	}
	if body == nil {
		body = fixture(u.t, name)
	}
	if status == 0 {
		status = http.StatusOK
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (u *upstream) clients(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("filter")
	if r.URL.Query().Get("limit") != "1" {
		u.t.Errorf("clients limit = %q, want 1", r.URL.Query().Get("limit"))
	}
	u.mu.Lock()
	n, known := u.counts[filter]
	st := u.failing[filter]
	u.mu.Unlock()
	if !known {
		u.t.Errorf("unexpected clients filter %q", filter)
		http.Error(w, "bad filter", http.StatusBadRequest)
		return
	}
	if st != 0 {
		http.Error(w, "fail", st)
		return
	}
	var page map[string]any
	if err := json.Unmarshal(fixture(u.t, "clients-page.json"), &page); err != nil {
		u.t.Fatal(err)
	}
	page["totalCount"] = n
	if u.noTotal {
		delete(page, "totalCount")
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(page)
}

func (u *upstream) requests() []request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]request(nil), u.seen...)
}

// answer replaces what path (below the API prefix) says.
func (u *upstream) answer(path string, status int, body []byte) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.status[path], u.body[path] = status, body
}

func (u *upstream) use(path, name string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.fixture[path], u.body[path] = name, nil
}

func (u *upstream) url() string { return u.srv.URL + "/ui" }

func conn(t *testing.T, rawURL string) integration.Connection {
	t.Helper()
	opts, _ := json.Marshal(map[string]string{"url": rawURL})
	c, err := integration.ResolveConnection(New().Manifest().Connection, "c1", opts, false)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func card(t *testing.T, typ, rawURL, opts string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	if opts == "" {
		opts = `{"connection":"c1"}`
	}
	return integration.Card{Type: typ, Options: json.RawMessage(opts), Connection: &c}
}

// withKey stands in for the host's injector in tests that call Fetch directly.
type withKey struct{ base http.RoundTripper }

func (k withKey) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-API-KEY", testKey)
	return k.base.RoundTrip(r)
}

// recorder is a fake Env.Recorder: it keeps every sample per series.
type recorder struct {
	mu   sync.Mutex
	vals map[string][]float64
}

func (r *recorder) record(series string, v float64) []integration.ChartPoint {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.vals == nil {
		r.vals = map[string][]float64{}
	}
	r.vals[series] = append(r.vals[series], v)
	pts := []integration.ChartPoint{}
	for i, x := range r.vals[series] {
		x := x
		pts = append(pts, integration.ChartPoint{T: time.Unix(1700000000+int64(i)*30, 0).UTC().Format(time.RFC3339), V: &x})
	}
	return pts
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
	return secrets{"c1": {Integration: "unifi", Origin: conn(t, rawURL).Origin, Value: testKey, Rev: "1"}}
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

// fetch runs a card directly (the key is added by the test transport).
func fetch(t *testing.T, typ string, u *upstream, opts string) (integration.Value, error) {
	t.Helper()
	return fetchWith(t, typ, u, opts, env())
}

func fetchWith(t *testing.T, typ string, u *upstream, opts string, e integration.Env) (integration.Value, error) {
	t.Helper()
	v, err := New().Fetch(context.Background(), card(t, typ, u.url(), opts), e)
	if err == nil {
		m := New().Manifest()
		for _, cs := range m.Cards {
			if cs.Type == typ {
				if _, cerr := integration.CheckValueWith(cs.View, cs.Stat, v, m.I18n["en"]); cerr != nil {
					t.Fatalf("CheckValueWith: %v", cerr)
				}
			}
		}
	}
	return v, err
}
