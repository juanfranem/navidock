package peanut

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const password = "correct-horse-battery"

// rec is one request the fake saw.
type rec struct {
	method, uri, auth string
}

// fake is a PeaNUT server serving the fixtures behind optional HTTP Basic.
type fake struct {
	mu       sync.Mutex
	prefix   string
	needAuth bool
	reqs     []rec
	list     string            // answer of GET /api/v1/devices
	devices  map[string]string // answers of GET /api/v1/devices/<name>
	// httpStatus makes every answer this status.
	httpStatus int
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, rec{r.Method, r.RequestURI, r.Header.Get("Authorization")})
	if f.needAuth && r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("ana:"+password)) {
		w.Header().Set("WWW-Authenticate", `Basic realm="PeaNUT"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if f.httpStatus != 0 {
		http.Error(w, "x", f.httpStatus)
		return
	}
	path := r.URL.Path
	if len(path) < len(f.prefix) || path[:len(f.prefix)] != f.prefix {
		http.NotFound(w, r)
		return
	}
	path = path[len(f.prefix):]
	if r.Method != http.MethodGet {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	switch {
	case path == "/api/v1/devices":
		if r.URL.Query().Get("meta") != "true" {
			http.Error(w, "meta", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(f.list))
	case len(path) > len("/api/v1/devices/"):
		body, ok := f.devices[path[len("/api/v1/devices/"):]]
		if !ok {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	default:
		http.NotFound(w, r)
	}
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

type rig struct {
	t    *testing.T
	f    *fake
	srv  *httptest.Server
	fr   *integration.Fetcher
	reg  *integration.Registry
	conn integration.Connection
	src  secrets
}

func newRig(t *testing.T) *rig { return newRigAt(t, "") }

func newRigAt(t *testing.T, prefix string) *rig {
	t.Helper()
	f := &fake{needAuth: true, prefix: prefix, list: read(t, "devices-online.json"),
		devices: map[string]string{"ups": read(t, "device-online.json")}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("peanut")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"username":"ana"}`, srv.URL+prefix)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, reg: reg, conn: conn}
	r.src = secrets{"c1": {Integration: "peanut", Origin: conn.Origin, Value: password, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src,
	})
	return r
}

func (r *rig) fetch(options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: "peanut.ups", Options: json.RawMessage(options), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	res, ok := r.fr.Refresh(r.reg, card).Wait(ctx)
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	return res
}

func code(res integration.Result) string {
	if res.Error == nil {
		return ""
	}
	return res.Error.Code
}

// AC1
func TestManifest(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, impl, _ := reg.Integration("peanut")
	if m.Private || m.Category != integration.CategoryServer {
		t.Error("peanut must be a public server integration")
	}
	if s := m.Connection.Secret; !m.Connection.Testable || s == nil || s.In != integration.SecretInBasic || s.UserField != "username" || !s.Optional || !m.Connection.InsecureTLS {
		t.Errorf("connection %+v", m.Connection)
	}
	if _, ok := impl.(integration.ConnectionTester); !ok {
		t.Error("not a ConnectionTester")
	}
	spec, _, ok := reg.Lookup("peanut.ups")
	if !ok || spec.View != "gauge" || !spec.Stat || spec.TTL != 30*time.Second || spec.W != 2 || spec.H != 2 || spec.Private {
		t.Errorf("card spec %+v", spec)
	}
	for opts, valid := range map[string]bool{
		`{"connection":"c1"}`:                                         true,
		`{"connection":"c1","ups":"ups"}`:                             true,
		`{"connection":"c1","ups":""}`:                                true,
		`{"connection":"c1","ups":12}`:                                false,
		`{"connection":"c1","ups":"` + string(make([]byte, 0)) + `"}`: true,
	} {
		if got := len(integration.ValidateOptions(spec.Fields, json.RawMessage(opts), "options")) == 0; got != valid {
			t.Errorf("%s: valid %v, want %v", opts, got, valid)
		}
	}
	if len(m.I18n["en"]) < 8 || len(m.I18n["en"]) != len(m.I18n["es"]) {
		t.Errorf("texts: en %d, es %d", len(m.I18n["en"]), len(m.I18n["es"]))
	}
	for k := range m.I18n["en"] {
		if _, ok := m.I18n["es"][k]; !ok {
			t.Errorf("es misses %q", k)
		}
	}
}
