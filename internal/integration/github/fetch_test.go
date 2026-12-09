package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
	status int
	body   []byte
}

// upstream answers GET /repos/{owner}/{repo}/releases/latest from a table and
// records the requests and the highest number in flight at once.
type upstream struct {
	srv      *httptest.Server
	mu       sync.Mutex
	seen     []*http.Request
	answers  map[string]answer // "owner/repo"
	inflight atomic.Int32
	peak     atomic.Int32
}

func newUpstream(t *testing.T, answers map[string]answer) *upstream {
	u := &upstream{answers: answers}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := u.inflight.Add(1)
		defer u.inflight.Add(-1)
		for {
			p := u.peak.Load()
			if n <= p || u.peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		u.mu.Lock()
		u.seen = append(u.seen, r.Clone(context.Background()))
		u.mu.Unlock()
		path := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/repos/"), "/releases/latest")
		if r.URL.Path == "/rate_limit" {
			path = "rate_limit"
		}
		a, ok := u.answers[path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(a.status)
		_, _ = w.Write(a.body)
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *upstream) requests() []*http.Request {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]*http.Request(nil), u.seen...)
}

func cardFor(t *testing.T, g GitHub, repos ...string) integration.Card {
	t.Helper()
	conn, err := integration.ResolveConnection(g.Manifest().Connection, "g1", json.RawMessage(`{}`), false)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"connection": "g1", "repos": repos})
	return integration.Card{Type: cardType, Options: raw, Connection: &conn}
}

func env() integration.Env {
	return integration.Env{
		HTTP:      outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true}),
		UserAgent: "NaviDock-test", Now: func() time.Time { return now },
	}
}

type secrets map[string]integration.Secret

func (s secrets) Secret(id string) (integration.Secret, bool) { v, ok := s[id]; return v, ok }

// fetch runs a fetch as the server does: through the Fetcher, which injects a
// saved token and checks the value.
func fetch(t *testing.T, g GitHub, c integration.Card, src integration.SecretSource) integration.Result {
	t.Helper()
	reg, err := integration.NewRegistry(g)
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
		UserAgent: "NaviDock/test", Secrets: src, Now: func() time.Time { return now },
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, ok := f.Start(c).Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return r
}

type gotRow struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Source  string `json:"source"`
	Time    string `json:"time"`
	Summary string `json:"summary"`
	Level   string `json:"level"`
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

const testToken = "ghp_madeUpTokenForTests0123456789"

func TestFetchRequestAndToken(t *testing.T) {
	ok := answer{200, fixture(t, "release-latest.json")}
	u := newUpstream(t, map[string]answer{"octocat/Hello-World": ok})
	g := newWithBase(u.srv.URL)

	t.Run("token", func(t *testing.T) {
		src := secrets{"g1": {Integration: "github", Origin: g.origin, Value: testToken, Rev: "1"}}
		r := fetch(t, g, cardFor(t, g, "octocat/Hello-World"), src)
		rows(t, r)
		req := u.requests()[len(u.requests())-1]
		if req.URL.Path != "/repos/octocat/Hello-World/releases/latest" || req.URL.RawQuery != "" {
			t.Errorf("request = %s", req.URL)
		}
		if got := req.Header.Get("Accept"); got != "application/vnd.github+json" {
			t.Errorf("Accept = %q", got)
		}
		if got := req.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Errorf("Authorization = %q", got)
		}
	})
	t.Run("no token", func(t *testing.T) {
		before := len(u.requests())
		r := fetch(t, g, cardFor(t, g, "octocat/Hello-World"), secrets{})
		rows(t, r)
		reqs := u.requests()
		if len(reqs) != before+1 {
			t.Fatalf("%d requests, want %d", len(reqs), before+1)
		}
		if got := reqs[before].Header.Get("Authorization"); got != "" {
			t.Errorf("Authorization = %q, want none", got)
		}
	})
}

func TestFetchValue(t *testing.T) {
	u := newUpstream(t, map[string]answer{
		"octocat/Hello-World": {200, fixture(t, "release-latest.json")},
		"acme/tool.v2":        {200, fixture(t, "release-named.json")},
	})
	g := newWithBase(u.srv.URL)
	r := fetch(t, g, cardFor(t, g, "acme/tool.v2", "octocat/Hello-World"), secrets{})
	got := rows(t, r)
	want := []gotRow{
		{Title: "acme/tool.v2", URL: "https://github.com/acme/tool.v2/releases/latest", Source: "release-2026.12",
			Time: "2026-12-01T10:00:00Z", Summary: "Winter release <b>edition</b>"},
		{Title: "octocat/Hello-World", URL: "https://github.com/octocat/Hello-World/releases/latest", Source: "v1.0.0",
			Time: "2013-02-27T19:35:32Z"},
	}
	if len(got) != len(want) {
		t.Fatalf("rows = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("gotRow %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if strings.Contains(string(r.Value.Data), "evil.example") {
		t.Error("a link from the response reached the value")
	}
}

func TestFetchParallelismIsBounded(t *testing.T) {
	answers := map[string]answer{}
	var repos []string
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		answers["o/"+n] = answer{200, fixture(t, "release-latest.json")}
		repos = append(repos, "o/"+n)
	}
	u := newUpstream(t, answers)
	g := newWithBase(u.srv.URL)
	if got := rows(t, fetch(t, g, cardFor(t, g, repos...), secrets{})); len(got) != 8 || got[7].Title != "o/h" {
		t.Fatalf("rows = %+v", got)
	}
	if p := u.peak.Load(); p > parallel || p < 2 {
		t.Errorf("peak in flight = %d, want 2..%d", p, parallel)
	}
}

func code(err error) string {
	var e *integration.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestFetchFailures(t *testing.T) {
	good := answer{200, fixture(t, "release-latest.json")}
	tests := []struct {
		name    string
		answers map[string]answer
		repos   []string
		want    []string // levels per gotRow
		errCode string
	}{
		{"one has no release", map[string]answer{"a/b": good, "c/d": {404, fixture(t, "not-found.json")}},
			[]string{"c/d", "a/b"}, []string{"warning", ""}, ""},
		{"one is rate limited", map[string]answer{"a/b": good, "c/d": {429, nil}},
			[]string{"a/b", "c/d"}, []string{"", "warning"}, ""},
		{"one is garbage", map[string]answer{"a/b": good, "c/d": {200, []byte(`not json`)}},
			[]string{"a/b", "c/d"}, []string{"", "warning"}, ""},
		{"one has no tag", map[string]answer{"a/b": good, "c/d": {200, []byte(`{"name":"x"}`)}},
			[]string{"a/b", "c/d"}, []string{"", "warning"}, ""},
		{"all rate limited", map[string]answer{"a/b": {429, nil}, "c/d": {429, nil}},
			[]string{"a/b", "c/d"}, nil, integration.CodeUpstreamRateLimited},
		{"all garbage", map[string]answer{"a/b": {200, []byte(`[`)}},
			[]string{"a/b"}, nil, integration.CodeInvalidResponse},
		{"single 500", map[string]answer{"a/b": {500, nil}},
			[]string{"a/b"}, nil, integration.CodeUpstreamStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t, tt.answers)
			g := newWithBase(u.srv.URL)
			r := fetch(t, g, cardFor(t, g, tt.repos...), secrets{})
			if tt.errCode != "" {
				if r.Error == nil || r.Error.Code != tt.errCode {
					t.Fatalf("error = %+v, want %s", r.Error, tt.errCode)
				}
				return
			}
			got := rows(t, r)
			if len(got) != len(tt.want) {
				t.Fatalf("rows = %+v", got)
			}
			for i, lvl := range tt.want {
				if got[i].Level != lvl {
					t.Errorf("gotRow %d level = %q, want %q", i, got[i].Level, lvl)
				}
				if lvl == "warning" && got[i].Source != "—" {
					t.Errorf("gotRow %d source = %q", i, got[i].Source)
				}
			}
		})
	}
}

func TestFetchBodyCapped(t *testing.T) {
	big := []byte(`{"tag_name":"v1","name":"` + strings.Repeat("x", maxBodyBytes) + `"}`)
	u := newUpstream(t, map[string]answer{"a/b": {200, big}})
	g := newWithBase(u.srv.URL)
	if r := fetch(t, g, cardFor(t, g, "a/b"), secrets{}); r.Error == nil {
		t.Errorf("an oversized body gave %+v", r.Value)
	}
}

func TestFetchLongTextIsCut(t *testing.T) {
	body := []byte(`{"tag_name":"` + strings.Repeat("v", 500) + `","name":"` + strings.Repeat("n", 500) + `","published_at":"nope"}`)
	u := newUpstream(t, map[string]answer{"a/b": {200, body}})
	g := newWithBase(u.srv.URL)
	got := rows(t, fetch(t, g, cardFor(t, g, "a/b"), secrets{}))
	if len(got) != 1 || len(got[0].Source) > 64 || len(got[0].Summary) > 120 || got[0].Time != "" {
		t.Errorf("gotRow = %+v", got)
	}
}

func TestFetchNotConfigured(t *testing.T) {
	g := newWithBase("http://127.0.0.1:1")
	for _, raw := range []string{`{`, `{"repos":["../x"]}`, `{"repos":[]}`} {
		c := integration.Card{Type: cardType, Options: json.RawMessage(raw)}
		if _, err := g.Fetch(context.Background(), c, env()); code(err) != integration.CodeNotConfigured {
			t.Errorf("%s: error = %v", raw, err)
		}
	}
}

func TestConnectionTest(t *testing.T) {
	tests := []struct {
		name   string
		answer answer
		want   string
	}{
		{"ok", answer{200, fixture(t, "rate-limit.json")}, ""},
		{"bad token", answer{401, []byte(`{"message":"Bad credentials"}`)}, integration.CodeUpstreamUnauthorized},
		{"garbage", answer{200, []byte(`<html>`)}, integration.CodeInvalidResponse},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t, map[string]answer{"rate_limit": tt.answer})
			g := newWithBase(u.srv.URL)
			c := cardFor(t, g, "a/b")
			err := g.TestConnection(context.Background(), *c.Connection, env())
			if code(err) != tt.want {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
		})
	}
}
