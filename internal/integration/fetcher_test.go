package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/outbound"
)

// fake is an integration whose Fetch a test controls.
type fake struct {
	// version is the manifest version; empty means "1".
	version string
	stat    bool
	ttl     time.Duration
	// view is the card view; empty means "list".
	view  string
	fetch func(ctx context.Context, card Card, env Env) (Value, error)
}

func (f *fake) Manifest() Manifest {
	texts := map[string]string{"card": "Card"}
	view := f.view
	if view == "" {
		view = "list"
	}
	version := f.version
	if version == "" {
		version = "1"
	}
	return Manifest{
		ID: "fake", Version: version, Contract: ContractVersion,
		Cards: []CardSpec{{Type: "fake.card", LabelKey: "card", View: view, Stat: f.stat, TTL: f.ttl, W: 1, H: 1}},
		I18n:  map[string]map[string]string{"en": texts, "es": texts},
	}
}

func (f *fake) Fetch(ctx context.Context, card Card, env Env) (Value, error) {
	return f.fetch(ctx, card, env)
}

// clock is a fake time source.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func listValue(title string) Value {
	return Value{Data: json.RawMessage(`{"items":[{"title":"` + title + `"}]}`)}
}

func newTestFetcher(t *testing.T, f *fake) (*Fetcher, *clock) {
	t.Helper()
	if f.ttl == 0 {
		f.ttl = 30 * time.Minute
	}
	reg, err := NewRegistry(f)
	if err != nil {
		t.Fatal(err)
	}
	clk := &clock{t: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	return NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Now: clk.now}), clk
}

var card = Card{Type: "fake.card", Options: json.RawMessage(`{}`)}

func wait(t *testing.T, p Pending) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	res, ok := p.Wait(ctx)
	if !ok {
		t.Fatal("fetch did not finish")
	}
	return res
}

func TestFetcherCachesForTTL(t *testing.T) {
	var calls atomic.Int32
	f := &fake{fetch: func(context.Context, Card, Env) (Value, error) {
		calls.Add(1)
		return listValue("A"), nil
	}}
	fr, clk := newTestFetcher(t, f)
	res := wait(t, fr.Start(card))
	if res.Value == nil || res.Stale || res.Error != nil || !res.FetchedAt.Equal(clk.now()) {
		t.Fatalf("first result %+v", res)
	}
	clk.add(29 * time.Minute)
	if res := wait(t, fr.Start(card)); res.Value == nil || res.Stale {
		t.Fatalf("cached result %+v", res)
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("fetched %d times within the TTL", n)
	}
	other := Card{Type: "fake.card", Options: json.RawMessage(`{"x":1}`)}
	wait(t, fr.Start(other))
	if n := calls.Load(); n != 2 {
		t.Fatalf("other options shared a cache entry (%d calls)", n)
	}
}

func TestFetcherSingleFlightAndConcurrency(t *testing.T) {
	release := make(chan struct{})
	var running, peak atomic.Int32
	var calls sync.Map
	f := &fake{fetch: func(_ context.Context, c Card, _ Env) (Value, error) {
		n, _ := calls.LoadOrStore(string(c.Options), new(atomic.Int32))
		n.(*atomic.Int32).Add(1)
		cur := running.Add(1)
		for {
			p := peak.Load()
			if cur <= p || peak.CompareAndSwap(p, cur) {
				break
			}
		}
		<-release
		running.Add(-1)
		return listValue("A"), nil
	}}
	fr, _ := newTestFetcher(t, f)
	var pending []Pending
	for i := range 6 {
		c := Card{Type: "fake.card", Options: json.RawMessage(`{"n":` + string(rune('0'+i)) + `}`)}
		for range 3 { // three starts per key
			pending = append(pending, fr.Start(c))
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for running.Load() < 4 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // a 5th fetch would have started by now
	if n := running.Load(); n != 4 {
		t.Fatalf("%d fetches running, want 4", n)
	}
	close(release)
	for _, p := range pending {
		wait(t, p)
	}
	if p := peak.Load(); p > 4 {
		t.Fatalf("peak %d concurrent fetches", p)
	}
	calls.Range(func(k, v any) bool {
		if n := v.(*atomic.Int32).Load(); n != 1 {
			t.Errorf("key %v fetched %d times", k, n)
		}
		return true
	})
}

func TestFetcherStaleWhileRevalidate(t *testing.T) {
	title := atomic.Value{}
	title.Store("old")
	refreshed := make(chan struct{}, 1)
	f := &fake{fetch: func(context.Context, Card, Env) (Value, error) {
		defer func() { refreshed <- struct{}{} }()
		return listValue(title.Load().(string)), nil
	}}
	fr, clk := newTestFetcher(t, f)
	wait(t, fr.Start(card))
	<-refreshed
	clk.add(31 * time.Minute)
	title.Store("new")
	res := wait(t, fr.Start(card))
	if !res.Stale || !strings.Contains(string(res.Value.Data), "old") {
		t.Fatalf("past the TTL: %+v (data %s), want the old value marked stale", res, res.Value.Data)
	}
	<-refreshed
	deadline := time.Now().Add(5 * time.Second)
	for {
		res = wait(t, fr.Start(card))
		if strings.Contains(string(res.Value.Data), "new") && !res.Stale {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("refreshed value never served: %s", res.Value.Data)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestFetcherErrorsKeepLastValueAndBackOff(t *testing.T) {
	var fail atomic.Bool
	var calls atomic.Int32
	f := &fake{ttl: time.Hour, fetch: func(context.Context, Card, Env) (Value, error) {
		calls.Add(1)
		if fail.Load() {
			return Value{}, &Error{Code: CodeUpstreamStatus, Status: 503}
		}
		return listValue("A"), nil
	}}
	fr, clk := newTestFetcher(t, f)
	wait(t, fr.Start(card))
	fail.Store(true)
	clk.add(time.Hour)
	wait(t, fr.Start(card)) // stale answer; the refresh fails in the background
	res := waitFor(t, fr, func(r Result) bool { return r.Error != nil })
	if res.Value == nil || res.Error.Code != CodeUpstreamStatus || res.Error.Status != 503 || !res.Error.At.Equal(clk.now()) {
		t.Fatalf("after a failed refresh: %+v %+v", res, res.Error)
	}

	// Back-off: 5 min after the 1st error, 10 after the 2nd, capped at the TTL.
	for _, step := range []time.Duration{5 * time.Minute, 10 * time.Minute, 20 * time.Minute, 40 * time.Minute, time.Hour} {
		before := calls.Load()
		clk.add(step - time.Second)
		wait(t, fr.Start(card))
		if calls.Load() != before {
			t.Fatalf("retried before %v", step)
		}
		clk.add(time.Second)
		wait(t, fr.Start(card))
		waitFor(t, fr, func(Result) bool { return calls.Load() == before+1 })
	}

	fail.Store(false)
	clk.add(time.Hour)
	wait(t, fr.Start(card))
	res = waitFor(t, fr, func(r Result) bool { return r.Error == nil && !r.Stale })
	if res.Value == nil {
		t.Fatal("success did not clear the error")
	}

	// The success reset the count: the next error waits 5 min again.
	fail.Store(true)
	clk.add(time.Hour)
	wait(t, fr.Start(card))
	waitFor(t, fr, func(r Result) bool { return r.Error != nil })
	before := calls.Load()
	clk.add(5*time.Minute - time.Second)
	wait(t, fr.Start(card))
	if calls.Load() != before {
		t.Fatal("retried before 5 min after a recovery")
	}
	clk.add(time.Second)
	wait(t, fr.Start(card))
	waitFor(t, fr, func(Result) bool { return calls.Load() == before+1 })
}

// waitFor polls the cached result until ok (background refreshes).
func waitFor(t *testing.T, fr *Fetcher, ok func(Result) bool) Result {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		fr.mu.Lock()
		idle := len(fr.inflight) == 0
		fr.mu.Unlock()
		res := fr.peek(card)
		if idle && ok(res) {
			return res
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition not reached; last %+v", res)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestFetcherErrorCodes(t *testing.T) {
	item := `{"title":"x","summary":"` + strings.Repeat("<", 500) + `"}`
	big := `{"items":[` + strings.Repeat(item+",", 49) + item + `]}`
	for _, tt := range []struct {
		name  string
		fetch func(ctx context.Context) (Value, error)
		code  string
	}{
		{"plain error", func(context.Context) (Value, error) { return Value{}, errors.New("boom") }, CodeUpstreamUnreachable},
		{"deadline", func(ctx context.Context) (Value, error) { <-ctx.Done(); return Value{}, ctx.Err() }, CodeUpstreamTimeout},
		{"bad value", func(context.Context) (Value, error) { return Value{Data: json.RawMessage(`{"nope":1}`)}, nil }, CodeInvalidValue},
		{"panic", func(context.Context) (Value, error) { panic("bug") }, CodeInvalidValue},
		// Within every per-field limit, but "<" is stored as <: 50 items ×
		// 500 × 6 bytes is over 64 KiB.
		{"too big", func(context.Context) (Value, error) { return Value{Data: json.RawMessage(big)}, nil }, CodeInvalidValue},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fake{fetch: func(ctx context.Context, _ Card, _ Env) (Value, error) { return tt.fetch(ctx) }}
			fr, _ := newTestFetcher(t, f)
			fr.deadline = 50 * time.Millisecond
			res := wait(t, fr.Start(card))
			if res.Error == nil || res.Error.Code != tt.code || res.Value != nil {
				t.Fatalf("result %+v %+v, want %s", res, res.Error, tt.code)
			}
		})
	}
}

func TestFetcherRetain(t *testing.T) {
	f := &fake{fetch: func(context.Context, Card, Env) (Value, error) { return listValue("A"), nil }}
	fr, _ := newTestFetcher(t, f)
	other := Card{Type: "fake.card", Options: json.RawMessage(`{"x":1}`)}
	wait(t, fr.Start(card))
	wait(t, fr.Start(other))
	fr.Retain(map[string]bool{Key(card, "1"): true})
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if _, ok := fr.cache[Key(card, "1")]; !ok || len(fr.cache) != 1 {
		t.Fatalf("cache after Retain has %d entries", len(fr.cache))
	}
}

func TestFetcherUsesHostClient(t *testing.T) {
	var ua atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua.Store(r.Header.Get("User-Agent"))
		_, _ = w.Write([]byte(`ok`))
	}))
	defer srv.Close()
	get := func(ctx context.Context, env Env, url string) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := env.HTTP.Do(req) //nolint:bodyclose // ReadBody closes it
		if err != nil {
			return err
		}
		_, err = ReadBody(resp, 10)
		return err
	}
	f := &fake{fetch: func(ctx context.Context, _ Card, env Env) (Value, error) {
		if err := get(ctx, env, srv.URL); err != nil {
			return Value{}, err
		}
		return listValue("A"), nil
	}}
	fr, _ := newTestFetcher(t, f)
	if res := wait(t, fr.Start(card)); res.Error != nil {
		t.Fatalf("fetch failed: %+v", res.Error)
	}
	if got := ua.Load(); got != "NaviDock/test" {
		t.Fatalf("User-Agent = %v", got)
	}

	// The outbound rules apply: a link-local address is refused.
	f.fetch = func(ctx context.Context, _ Card, env Env) (Value, error) {
		return Value{}, get(ctx, env, "http://169.254.169.254/latest/meta-data/")
	}
	fr, _ = newTestFetcher(t, f)
	if res := wait(t, fr.Start(card)); res.Error == nil || res.Error.Code != CodeBlockedAddress {
		t.Fatalf("metadata address: %+v", res.Error)
	}
}

func TestFetcherUnknownType(t *testing.T) {
	fr, _ := newTestFetcher(t, &fake{fetch: func(context.Context, Card, Env) (Value, error) { return listValue("A"), nil }})
	res := wait(t, fr.Start(Card{Type: "nope.card"}))
	if res.Error == nil || res.Error.Code != CodeNotConfigured {
		t.Fatalf("unknown type: %+v", res.Error)
	}
}

func TestFetcherKeyHeadersDoNotFollowRedirectsToOtherHosts(t *testing.T) {
	var gotOther, gotSame atomic.Value
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOther.Store(r.Header.Get("X-Api-Key") + "|" + r.Header.Get("User-Agent"))
		_, _ = w.Write([]byte(`ok`))
	}))
	defer other.Close()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other.URL+"/", http.StatusFound)
		case "/here":
			http.Redirect(w, r, srv.URL+"/final", http.StatusFound)
		default:
			gotSame.Store(r.Header.Get("X-Api-Key"))
			_, _ = w.Write([]byte(`ok`))
		}
	}))
	defer srv.Close()
	f := &fake{fetch: func(ctx context.Context, c Card, env Env) (Value, error) {
		var path string
		_ = json.Unmarshal(c.Options, &struct{ Path *string }{&path})
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
		req.Header.Set("X-Api-Key", "secret")
		resp, err := env.HTTP.Do(req) //nolint:bodyclose // ReadBody closes it
		if err != nil {
			return Value{}, err
		}
		if _, err := ReadBody(resp, 10); err != nil {
			return Value{}, err
		}
		return listValue("A"), nil
	}}
	fr, _ := newTestFetcher(t, f)
	wait(t, fr.Start(Card{Type: "fake.card", Options: json.RawMessage(`{"path":"/away"}`)}))
	if got := gotOther.Load(); got != "|NaviDock/test" {
		t.Fatalf("other host got %q, want no key and the User-Agent", got)
	}
	wait(t, fr.Start(Card{Type: "fake.card", Options: json.RawMessage(`{"path":"/here"}`)}))
	if got := gotSame.Load(); got != "secret" {
		t.Fatalf("same host got %q, want the key", got)
	}
}

func TestFetcherClientTimeoutIsABackstop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		for range 100 { // one byte at a time
			_, _ = w.Write([]byte("x"))
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}))
	defer srv.Close()
	// This integration ignores its context.
	g := &fake{fetch: func(_ context.Context, _ Card, env Env) (Value, error) {
		req, _ := http.NewRequest(http.MethodGet, srv.URL, nil) //nolint:noctx // the point of the test
		resp, err := env.HTTP.Do(req)                           //nolint:bodyclose // ReadBody closes it
		if err != nil {
			return Value{}, err
		}
		if _, err := ReadBody(resp, 1<<10); err != nil {
			return Value{}, err
		}
		return listValue("A"), nil
	}}
	fr, _ := newTestFetcher(t, g)
	fr.clientTimeout = 100 * time.Millisecond
	res := wait(t, fr.Start(card))
	if res.Error == nil || res.Error.Code != CodeUpstreamTimeout {
		t.Fatalf("slow body: %+v", res.Error)
	}
}

func TestFetcherDoesNotCacheRemovedCards(t *testing.T) {
	release := make(chan struct{})
	f := &fake{fetch: func(context.Context, Card, Env) (Value, error) {
		<-release
		return listValue("A"), nil
	}}
	fr, _ := newTestFetcher(t, f)
	p := fr.Start(card)
	fr.Retain(map[string]bool{}) // the card was removed while it was fetched
	close(release)
	if res := wait(t, p); res.Value == nil {
		t.Fatal("waiting callers lost the value")
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if len(fr.cache) != 0 {
		t.Fatalf("removed card cached again (%d entries)", len(fr.cache))
	}
}

func TestKeyIgnoresLayout(t *testing.T) {
	a := Key(Card{Type: "fake.card", Options: json.RawMessage(`{"a":1}`)}, "1")
	b := Key(Card{Type: "fake.card", Options: json.RawMessage("{\n  \"a\": 1\n}")}, "1")
	c := Key(Card{Type: "fake.card", Options: json.RawMessage(`{"a":2}`)}, "1")
	d := Key(Card{Type: "fake.card", Options: json.RawMessage(`{"a":1}`)}, "2")
	if a != b || a == c || a == d {
		t.Fatalf("keys %s %s %s %s", a, b, c, d)
	}
}

func TestFetcherRefetchesAfterVersionChange(t *testing.T) {
	one := &fake{ttl: time.Hour, fetch: func(context.Context, Card, Env) (Value, error) { return listValue("one"), nil }}
	two := &fake{version: "2", ttl: time.Hour, fetch: func(context.Context, Card, Env) (Value, error) { return listValue("two"), nil }}
	regOne, err := NewRegistry(one)
	if err != nil {
		t.Fatal(err)
	}
	regTwo, err := NewRegistry(two)
	if err != nil {
		t.Fatal(err)
	}
	cat := NewCatalog(regOne)
	fr := NewFetcher(cat, FetcherOptions{})
	if res := wait(t, fr.Start(card)); !strings.Contains(string(res.Value.Data), "one") {
		t.Fatalf("first fetch: %s", res.Value.Data)
	}
	cat.Swap(regTwo)
	if res := wait(t, fr.Start(card)); !strings.Contains(string(res.Value.Data), "two") {
		t.Fatalf("after the swap: %s, want a fetch by version 2", res.Value.Data)
	}
}

func TestFetcherStartInSkipsAStaleRegistry(t *testing.T) {
	var fetches atomic.Int32
	f := &fake{ttl: time.Hour, fetch: func(context.Context, Card, Env) (Value, error) {
		fetches.Add(1)
		return listValue("one"), nil
	}}
	regOne, err := NewRegistry(f)
	if err != nil {
		t.Fatal(err)
	}
	cat := NewCatalog(regOne)
	fr := NewFetcher(cat, FetcherOptions{})
	reg, _ := cat.Snapshot()
	cat.Swap(nil) // the plugin is removed after the card index was built
	if _, ok := fr.StartIn(reg, card); ok {
		t.Fatal("StartIn fetched with a registry that is no longer current")
	}
	if n := fetches.Load(); n != 0 {
		t.Fatalf("%d fetches, want none", n)
	}
	cat.Swap(regOne)
	reg, gen := cat.Snapshot()
	if gen != cat.Generation() || reg != regOne {
		t.Fatalf("snapshot = %p/%d", reg, gen)
	}
	p, ok := fr.StartIn(reg, card)
	if !ok {
		t.Fatal("StartIn refused the current registry")
	}
	if res := wait(t, p); res.Value == nil {
		t.Fatalf("result = %v", res)
	}
}

// getFetch is a fake fetch that GETs the URL in its options' "url".
func getFetch(ctx context.Context, c Card, env Env) (Value, error) {
	var o struct{ URL string }
	_ = json.Unmarshal(c.Options, &o)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.URL, nil)
	if err != nil {
		return Value{}, err
	}
	resp, err := env.HTTP.Do(req) //nolint:bodyclose // ReadBody closes it
	if err != nil {
		return Value{}, err
	}
	if _, err := ReadBody(resp, 10); err != nil {
		return Value{}, err
	}
	return listValue("A"), nil
}

func TestFetcherTLSFollowsTheConnection(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`ok`)) }))
	defer srv.Close()
	fr, _ := newTestFetcher(t, &fake{fetch: getFetch})
	opts := json.RawMessage(`{"url":"` + srv.URL + `"}`)
	tests := []struct {
		name string
		conn *Connection
		ok   bool
	}{
		{"no connection", nil, false},
		{"connection checking certificates", &Connection{ID: "k1", Origin: srv.URL}, false},
		{"connection with insecureTls", &Connection{ID: "k2", Origin: srv.URL, InsecureTLS: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := wait(t, fr.Start(Card{Type: "fake.card", Options: opts, Connection: tt.conn}))
			if (res.Error == nil) != tt.ok {
				t.Fatalf("error %+v, want ok=%v", res.Error, tt.ok)
			}
		})
	}
}

func TestFetcherRefusesLocalAfterPublic(t *testing.T) {
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`ok`)) }))
	defer local.Close()
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, local.URL+"/", http.StatusFound)
	}))
	defer public.Close()
	f := &fake{fetch: getFetch}
	card := Card{Type: "fake.card", Options: json.RawMessage(`{"url":"` + public.URL + `"}`)}

	// Both on loopback: a LAN service redirecting within the LAN works.
	fr, _ := newTestFetcher(t, f)
	if res := wait(t, fr.Start(card)); res.Error != nil {
		t.Fatalf("local → local: %+v", res.Error)
	}

	// The first server counted as public: its redirect into the LAN is refused.
	defer outbound.SetPublicForTest(public.Listener.Addr().String())()
	fr, _ = newTestFetcher(t, f)
	if res := wait(t, fr.Start(card)); res.Error == nil || res.Error.Code != CodeBlockedAddress {
		t.Fatalf("public → local: %+v", res.Error)
	}
}

func TestFetcherSkipsTLSChecksOnlyForTheConnectionsOrigin(t *testing.T) {
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`ok`)) }))
	defer other.Close()
	self := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/away" {
			http.Redirect(w, r, other.URL+"/", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte(`ok`))
	}))
	defer self.Close()
	fr, _ := newTestFetcher(t, &fake{fetch: getFetch})
	conn := &Connection{ID: "k1", Origin: self.URL, InsecureTLS: true}
	for _, tt := range []struct {
		url string
		ok  bool
	}{{self.URL + "/", true}, {self.URL + "/away", false}, {other.URL + "/", false}} {
		res := wait(t, fr.Start(Card{Type: "fake.card", Options: json.RawMessage(`{"url":"` + tt.url + `"}`), Connection: conn}))
		if (res.Error == nil) != tt.ok {
			t.Errorf("%s: error %+v, want ok=%v", tt.url, res.Error, tt.ok)
		}
	}
}

// closer counts CloseIdleConnections calls.
type closer struct {
	http.RoundTripper
	n int
}

func (c *closer) CloseIdleConnections() { c.n++ }

func TestUserAgentPassesCloseIdleConnections(t *testing.T) {
	base := &closer{}
	client := &http.Client{Transport: userAgent{base: base, ua: "t"}}
	client.CloseIdleConnections()
	if base.n != 1 {
		t.Fatalf("CloseIdleConnections reached the transport %d times", base.n)
	}
}

// NewHTTP gives an integration clients with state of their own: a public
// address seen by one does not stop another from reaching a LAN address.
func TestNewHTTPClientsAreIndependent(t *testing.T) {
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`ok`)) }))
	defer local.Close()
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`ok`)) }))
	defer public.Close()
	restore := outbound.SetPublicForTest(strings.TrimPrefix(public.URL, "http://"))
	defer restore()
	get := func(ctx context.Context, c *http.Client, u string) error {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		resp, err := c.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	}
	fr, _ := newTestFetcher(t, &fake{fetch: func(ctx context.Context, _ Card, env Env) (Value, error) {
		if err := get(ctx, env.HTTP, public.URL); err != nil {
			return Value{}, err
		}
		if err := get(ctx, env.HTTP, local.URL); err == nil {
			return Value{}, errors.New("the shared client reached a local address after a public one")
		}
		if err := get(ctx, env.NewHTTP(), local.URL); err != nil {
			return Value{}, err
		}
		return Value{Data: json.RawMessage(`{"items":[]}`)}, nil
	}})
	if res := wait(t, fr.Start(Card{Type: "fake.card", Options: json.RawMessage(`{}`)})); res.Error != nil {
		t.Fatalf("error %+v", res.Error)
	}
}

func TestBackOff(t *testing.T) {
	tests := []struct {
		n    int
		ttl  time.Duration
		want time.Duration
	}{
		{1, time.Hour, 5 * time.Minute},
		{2, time.Hour, 10 * time.Minute},
		{3, time.Hour, 20 * time.Minute},
		{5, time.Hour, time.Hour},
		// A live card keeps the 5 min floor after an error instead of its 30 s TTL.
		{1, 30 * time.Second, 5 * time.Minute},
		{3, 30 * time.Second, 5 * time.Minute},
	}
	for _, tt := range tests {
		if got := backOff(tt.n, tt.ttl); got != tt.want {
			t.Errorf("backOff(%d, %v) = %v, want %v", tt.n, tt.ttl, got, tt.want)
		}
	}
}

// ADR 0024: a counts labelKey must name a text of the card's own manifest.
func TestFetcherChecksCountKeysAgainstTheManifest(t *testing.T) {
	f := &fake{view: "counts", fetch: func(context.Context, Card, Env) (Value, error) {
		return Value{Data: json.RawMessage(`{"items":[{"labelKey":"card","value":1},{"labelKey":"nope","value":2},{"label":"Movies","value":3}]}`)}, nil
	}}
	fr, _ := newTestFetcher(t, f)
	res := wait(t, fr.Start(card))
	if res.Value == nil || string(res.Value.Data) != `{"items":[{"labelKey":"card","value":1},{"label":"Movies","value":3}]}` {
		t.Fatalf("result %+v", res)
	}
}
