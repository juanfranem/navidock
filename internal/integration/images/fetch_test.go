package images

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

var now = time.Unix(1796720400, 0).UTC() // 2026-12-08T09:00:00Z

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type answer struct {
	status  int
	body    []byte
	headers map[string]string
}

// registry is one httptest server that records its requests and answers from
// a handler keyed by "path" (r.URL.Path); a missing key is a 404.
type registry struct {
	srv      *httptest.Server
	mu       sync.Mutex
	seen     []*http.Request
	answers  map[string]answer
	handler  func(r *http.Request) (answer, bool)
	inflight atomic.Int32
	peak     atomic.Int32
}

func newRegistry(t *testing.T, answers map[string]answer) *registry {
	g := &registry{answers: answers}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := g.inflight.Add(1)
		defer g.inflight.Add(-1)
		for {
			p := g.peak.Load()
			if n <= p || g.peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		g.mu.Lock()
		g.seen = append(g.seen, r.Clone(context.Background()))
		g.mu.Unlock()
		a, ok := answer{}, false
		if g.handler != nil {
			a, ok = g.handler(r)
		}
		if !ok {
			a, ok = g.answers[r.URL.Path]
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		for k, v := range a.headers {
			w.Header().Set(k, v)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(a.status)
		_, _ = w.Write(a.body)
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *registry) requests() []*http.Request {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]*http.Request(nil), g.seen...)
}

func cardFor(images ...string) integration.Card {
	raw, _ := json.Marshal(map[string]any{"images": images})
	return integration.Card{Type: cardType, Options: raw}
}

func env() integration.Env {
	return integration.Env{
		HTTP:      outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true}),
		UserAgent: "NaviDock-test", Now: func() time.Time { return now },
	}
}

// fetch runs a fetch as the server does: through the Fetcher, which checks the
// value.
func fetch(t *testing.T, g Images, c integration.Card) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(g)
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Now: func() time.Time { return now },
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

type gotRow struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Source string `json:"source"`
	Time   string `json:"time"`
	Level  string `json:"level"`
}

func rows(t *testing.T, r integration.Result) []gotRow {
	t.Helper()
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	var d struct{ Items []gotRow }
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

func TestDockerHub(t *testing.T) {
	hub := newRegistry(t, map[string]answer{
		"/v2/namespaces/library/repositories/nginx/tags":           {200, fixture(t, "dockerhub-tags-nginx.json"), nil},
		"/v2/namespaces/linuxserver/repositories/sonarr/tags":      {200, fixture(t, "dockerhub-tags-linuxserver.json"), nil},
		"/v2/namespaces/linuxserver/repositories/no-such-app/tags": {404, fixture(t, "dockerhub-not-found.json"), nil},
	})
	ghcr := newRegistry(t, nil)
	g := newWithBases(hub.srv.URL, ghcr.srv.URL)

	r := fetch(t, g, cardFor("nginx", "docker.io/linuxserver/sonarr"))
	got := rows(t, r)
	want := []gotRow{
		{"nginx", "https://hub.docker.com/_/nginx", "1.27.3", "2026-12-02T07:59:00Z", ""},
		{"docker.io/linuxserver/sonarr", "https://hub.docker.com/r/linuxserver/sonarr", "4.0.11.2680-ls263", "2026-12-06T08:00:00Z", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("rows = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}

	reqs := hub.requests()
	if len(reqs) != 2 || len(ghcr.requests()) != 0 {
		t.Fatalf("hub saw %d, ghcr saw %d", len(reqs), len(ghcr.requests()))
	}
	for _, req := range reqs {
		if req.Method != http.MethodGet || req.URL.RawQuery != "page_size=100" {
			t.Errorf("request = %s %s", req.Method, req.URL)
		}
		if req.Header.Get("Authorization") != "" {
			t.Error("Authorization sent to Docker Hub")
		}
	}
}

func TestDockerHubTimeFallback(t *testing.T) {
	body := []byte(`{"results":[{"name":"2.0.0","last_updated":"2026-11-01T10:00:00.123456Z","tag_last_pushed":null}]}`)
	hub := newRegistry(t, map[string]answer{"/v2/namespaces/library/repositories/app/tags": {200, body, nil}})
	g := newWithBases(hub.srv.URL, newRegistry(t, nil).srv.URL)
	got := rows(t, fetch(t, g, cardFor("app")))
	if got[0].Source != "2.0.0" || got[0].Time != "2026-11-01T10:00:00Z" {
		t.Errorf("row = %+v", got[0])
	}
}
