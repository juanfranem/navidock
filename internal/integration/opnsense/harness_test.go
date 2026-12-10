package opnsense

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	testKey    = "AbCdEf0123456789key"
	testSecret = "s3cr3t-0123456789-secret"

	gatewaysPath = "/api/routes/gateway/status"
	trafficPath  = "/api/diagnostics/traffic/interface"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type request struct{ method, path, auth string }

// fake is an OPNsense made of fixtures behind HTTP Basic. Every request must be
// a GET.
type fake struct {
	t  *testing.T
	mu sync.Mutex
	// bodies and statuses by path; an unknown path is a 404.
	body     map[string][]byte
	status   map[string]int
	needAuth bool
	seen     []request
	// redirect, when set, answers the gateway status with a redirect to it.
	redirect string
}

func newFake(t *testing.T) (*fake, *httptest.Server) {
	f := &fake{t: t, needAuth: true, body: map[string][]byte{
		gatewaysPath: fixture(t, "gateways.json"),
		trafficPath:  fixture(t, "traffic-1.json"),
	}, status: map[string]int{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, request{r.Method, r.URL.Path, r.Header.Get("Authorization")})
	if r.Method != http.MethodGet {
		f.t.Errorf("%s %s: only GET is allowed", r.Method, r.URL.Path)
	}
	if f.redirect != "" && r.URL.Path == gatewaysPath {
		http.Redirect(w, r, f.redirect, http.StatusFound)
		return
	}
	body, ok := f.body[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte(testKey+":"+testSecret))
	if f.needAuth && r.Header.Get("Authorization") != want {
		http.Error(w, `{"status":401,"message":"Authentication Failed"}`, http.StatusUnauthorized)
		return
	}
	st := f.status[r.URL.Path]
	if st == 0 {
		st = http.StatusOK
	}
	w.WriteHeader(st)
	_, _ = w.Write(body)
}

func (f *fake) set(path string, status int, body []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.body[path], f.status[path] = body, status
}

func (f *fake) requests() []request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]request(nil), f.seen...)
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

// rig runs cards through the host's fetcher with a fake clock, so the host's
// own history (Env.Record) records the traffic counters.
type rig struct {
	t    *testing.T
	f    *fake
	srv  *httptest.Server
	fr   *integration.Fetcher
	reg  *integration.Registry
	conn integration.Connection
	src  secrets
	now  time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	f, srv := newFake(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := reg.Integration("opnsense")
	conn, err := integration.ResolveConnection(m.Connection, "c1", json.RawMessage(fmt.Sprintf(`{"url":%q,"key":%q}`, srv.URL, testKey)), false)
	if err != nil {
		t.Fatal(err)
	}
	conn.SecretRev = "r1"
	r := &rig{t: t, f: f, srv: srv, reg: reg, conn: conn, now: time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)}
	r.src = secrets{"c1": {Integration: "opnsense", Origin: conn.Origin, Value: testSecret, Rev: "r1"}}
	r.fr = integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: r.src, Now: func() time.Time { return r.now },
	})
	return r
}

func (r *rig) fetch(typ, options string) integration.Result {
	r.t.Helper()
	conn := r.conn
	card := integration.Card{Type: typ, Options: json.RawMessage(options), Connection: &conn}
	ctx, cancel := context.WithTimeout(r.t.Context(), 5*time.Second)
	defer cancel()
	res, ok := r.fr.Refresh(r.reg, card).Wait(ctx)
	if !ok {
		r.t.Fatal("fetch did not finish")
	}
	if res.Error == nil {
		m := New().Manifest()
		for _, cs := range m.Cards {
			if cs.Type == typ {
				if _, err := integration.CheckValueWith(cs.View, cs.Stat, *res.Value, m.I18n["en"]); err != nil {
					r.t.Fatalf("CheckValueWith: %v", err)
				}
			}
		}
	}
	return res
}

func code(res integration.Result) string {
	if res.Error == nil {
		return ""
	}
	return res.Error.Code
}
