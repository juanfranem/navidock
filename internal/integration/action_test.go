package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// actorFake is a fake integration that also acts.
type actorFake struct {
	*fake
	act func(ctx context.Context, card Card, target, action string, env Env) error
}

func (actorFake) ActionPolicy() ActionPolicy { return ActWrite }
func (actorFake) Actions(Card, *Value) []ActionTarget {
	return []ActionTarget{{ID: "x", Actions: []string{ActionToggle}}}
}
func (a actorFake) Act(ctx context.Context, card Card, target, action string, env Env) error {
	return a.act(ctx, card, target, action, env)
}

// connActor is connFake that also acts.
type connActor struct {
	connFake
	act func(ctx context.Context, card Card, target, action string, env Env) error
}

func (connActor) ActionPolicy() ActionPolicy          { return ActWrite }
func (connActor) Actions(Card, *Value) []ActionTarget { return nil }
func (a connActor) Act(ctx context.Context, c Card, t, ac string, env Env) error {
	return a.act(ctx, c, t, ac, env)
}

func TestActionVocabulary(t *testing.T) {
	want := []string{"toggle", "turn_on", "turn_off", "activate", "run", "press", "start", "stop", "restart", "pause", "resume", "pauseAll", "resumeAll", "pause5m", "pause30m", "pauseIndef", "resumeBlocking", "approve", "decline"}
	if got := ActionNames(); !slices.Equal(got, want) {
		t.Fatalf("vocabulary %v, want %v", got, want)
	}
	for _, n := range want {
		if !IsAction(n) {
			t.Errorf("IsAction(%q) = false", n)
		}
	}
	for _, n := range []string{"", "set_brightness", "Toggle", "turn_on "} {
		if IsAction(n) {
			t.Errorf("IsAction(%q) = true", n)
		}
	}
}

func TestRegistryActorBuiltinsOnly(t *testing.T) {
	builtinActor := actorFake{fake: &fake{}}
	m := goodManifest()
	m.ID, m.Cards[0].Type = "plug", "plug.card"
	plugin := connActor{connFake: connFake{m: m}}
	other := connFake{m: connManifest()} // "demo", not an actor
	reg, err := NewRegistryWithPlugins([]Integration{builtinActor, other}, []Integration{plugin})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Actor("fake.card"); !ok {
		t.Error("built-in actor not returned")
	}
	if _, ok := reg.Actor("demo.card"); ok {
		t.Error("non-actor built-in returned an actor")
	}
	if _, ok := reg.Actor("plug.card"); ok {
		t.Error("plugin returned an actor")
	}
	if _, ok := reg.Actor("nope.card"); ok {
		t.Error("unknown type returned an actor")
	}
	var nilReg *Registry
	if _, ok := nilReg.Actor("fake.card"); ok {
		t.Error("nil registry returned an actor")
	}
}

func TestActionMap(t *testing.T) {
	got := ActionMap([]ActionTarget{
		{ID: "a", Actions: []string{"toggle", "bogus"}},
		{ID: "b", Actions: []string{"bogus"}},
		{ID: "", Actions: []string{"run"}},
		{ID: "a", Actions: []string{"run"}},
	})
	if len(got) != 1 || !slices.Equal(got["a"], []string{"toggle"}) {
		t.Fatalf("ActionMap = %v", got)
	}
	if ActionMap(nil) != nil {
		t.Fatal("empty map not nil")
	}
}

func TestActInjectsSecretOnlyToBoundOrigin(t *testing.T) {
	var other seen
	srvB := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { other.add(r) }))
	defer srvB.Close()
	var own seen
	srvA := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { own.add(r) }))
	defer srvA.Close()
	conn := Connection{ID: "c1", Origin: origin(t, srvA.URL)}
	src := secretMap{"c1": {Integration: "demo", Origin: conn.Origin, Value: "k3y"}}
	m := connManifest()
	actor := connActor{connFake: connFake{m: m}, act: func(ctx context.Context, _ Card, _, _ string, env Env) error {
		if err := get(ctx, env, srvA.URL+"/a"); err != nil {
			return err
		}
		return get(ctx, env, srvB.URL+"/b")
	}}
	reg, err := NewRegistry(actor)
	if err != nil {
		t.Fatal(err)
	}
	fr := NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Secrets: src})
	if info := fr.Act(t.Context(), reg, connCard(conn), actor, "x", "toggle"); info != nil {
		t.Fatalf("Act = %+v", info)
	}
	if r := own.get(); len(r) != 1 || r[0].Header.Get("X-Api-Key") != "k3y" {
		t.Fatalf("own origin requests %v", r)
	}
	if r := other.get(); len(r) != 1 || r[0].Header.Get("X-Api-Key") != "" {
		t.Fatalf("other origin got the secret: %v", r)
	}

	// No saved secret: missing_secret and no request at all.
	var calls atomic.Int32
	actor.act = func(context.Context, Card, string, string, Env) error { calls.Add(1); return nil }
	empty := NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test", Secrets: secretMap{}})
	if info := empty.Act(t.Context(), reg, connCard(conn), actor, "x", "toggle"); info == nil || info.Code != CodeMissingSecret {
		t.Fatalf("without secret Act = %+v", info)
	}
	if calls.Load() != 0 {
		t.Fatal("Act ran without a secret")
	}
}

func newActFetcher(t *testing.T, act func(context.Context, Card, string, string, Env) error, fetch func(context.Context, Card, Env) (Value, error)) (*Fetcher, *Registry, actorFake) {
	t.Helper()
	a := actorFake{fake: &fake{ttl: 30 * time.Minute, fetch: fetch}, act: act}
	reg, err := NewRegistry(a)
	if err != nil {
		t.Fatal(err)
	}
	return NewFetcher(NewCatalog(reg), FetcherOptions{UserAgent: "NaviDock/test"}), reg, a
}

func TestActErrors(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()
	tests := []struct {
		name string
		act  func(context.Context, Card, string, string, Env) error
		want ErrorInfo
	}{
		{"status", func(context.Context, Card, string, string, Env) error { return StatusError(503) }, ErrorInfo{Code: CodeUpstreamStatus, Status: 503}},
		{"unauthorized", func(context.Context, Card, string, string, Env) error { return StatusError(401) }, ErrorInfo{Code: CodeUpstreamUnauthorized, Status: 401}},
		{"unreachable", func(ctx context.Context, _ Card, _, _ string, env Env) error { return get(ctx, env, closedURL) }, ErrorInfo{Code: CodeUpstreamUnreachable}},
		{"panic", func(context.Context, Card, string, string, Env) error { panic("boom") }, ErrorInfo{Code: CodeInvalidResponse}},
		{"deadline", func(ctx context.Context, _ Card, _, _ string, _ Env) error { <-ctx.Done(); return ctx.Err() }, ErrorInfo{Code: CodeUpstreamTimeout}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fr, reg, a := newActFetcher(t, tt.act, nil)
			fr.actDeadline = 50 * time.Millisecond
			info := fr.Act(t.Context(), reg, card, a, "x", "toggle")
			if info == nil || info.Code != tt.want.Code || info.Status != tt.want.Status {
				t.Fatalf("Act = %+v, want %+v", info, tt.want)
			}
		})
	}
	fr, reg, a := newActFetcher(t, func(context.Context, Card, string, string, Env) error { return nil }, nil)
	if info := fr.Act(t.Context(), reg, card, a, "x", "toggle"); info != nil {
		t.Fatalf("ok Act = %+v", info)
	}
}

func TestActSharesTheSemaphore(t *testing.T) {
	release := make(chan struct{})
	var running atomic.Int32
	var acted atomic.Bool
	fr, reg, a := newActFetcher(t,
		func(context.Context, Card, string, string, Env) error { acted.Store(true); return nil },
		func(context.Context, Card, Env) (Value, error) {
			running.Add(1)
			<-release
			return listValue("A"), nil
		})
	var pending []Pending
	for i := range 4 {
		pending = append(pending, fr.Start(Card{Type: "fake.card", Options: json.RawMessage(fmt.Sprintf(`{"n":%d}`, i))}))
	}
	deadline := time.Now().Add(5 * time.Second)
	for running.Load() < 4 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	done := make(chan *ErrorInfo)
	go func() { done <- fr.Act(context.Background(), reg, card, a, "x", "toggle") }()
	select {
	case <-done:
		t.Fatal("a fifth call did not wait for a slot")
	case <-time.After(50 * time.Millisecond):
	}
	if acted.Load() {
		t.Fatal("Act ran while 4 fetches held the semaphore")
	}
	close(release)
	if info := <-done; info != nil || !acted.Load() {
		t.Fatalf("Act after release = %+v", info)
	}
	for _, p := range pending {
		wait(t, p)
	}
}

func TestLastAndRefresh(t *testing.T) {
	var n atomic.Int32
	block := make(chan struct{})
	blocking := atomic.Bool{}
	started := make(chan int32, 4)
	fr, reg, _ := newActFetcher(t, nil, func(context.Context, Card, Env) (Value, error) {
		i := n.Add(1)
		started <- i
		if blocking.Load() && i == 2 {
			<-block
		}
		return listValue(fmt.Sprint(i)), nil
	})
	if fr.Last(reg, card) != nil {
		t.Fatal("Last before any fetch is not nil")
	}
	wait(t, fr.Start(card))
	<-started
	if v := fr.Last(reg, card); v == nil || !json.Valid(v.Data) || string(v.Data) != `{"items":[{"title":"1"}]}` {
		t.Fatalf("Last = %v", v)
	}

	// Nothing running: Refresh fetches again although the value is fresh.
	if res := wait(t, fr.Refresh(reg, card)); string(res.Value.Data) != `{"items":[{"title":"2"}]}` {
		t.Fatalf("Refresh = %v", res)
	}
	<-started
	if v := fr.Last(reg, card); string(v.Data) != `{"items":[{"title":"2"}]}` {
		t.Fatalf("after Refresh Last = %s", v.Data)
	}

	// A fetch already blocked in flight: Refresh's result comes from a fetch
	// started after it was called.
	n.Store(1)
	blocking.Store(true)
	fr2, reg2, _ := newActFetcher(t, nil, func(context.Context, Card, Env) (Value, error) {
		i := n.Add(1)
		started <- i
		if i == 2 {
			<-block
		}
		return listValue(fmt.Sprint(i)), nil
	})
	first := fr2.Start(card)
	if i := <-started; i != 2 {
		t.Fatalf("first fetch #%d", i)
	}
	refreshed := fr2.Refresh(reg2, card)
	again := fr2.Refresh(reg2, card) // joins the queued fetch
	close(block)
	if res := wait(t, first); string(res.Value.Data) != `{"items":[{"title":"2"}]}` {
		t.Fatalf("in-flight fetch = %s", res.Value.Data)
	}
	res := wait(t, refreshed)
	if string(res.Value.Data) != `{"items":[{"title":"3"}]}` {
		t.Fatalf("Refresh returned %s, want a fetch started after it", res.Value.Data)
	}
	if res2 := wait(t, again); string(res2.Value.Data) != `{"items":[{"title":"3"}]}` {
		t.Fatalf("second Refresh = %s", res2.Value.Data)
	}
	if got := n.Load(); got != 3 {
		t.Fatalf("%d fetches, want 2", got-1)
	}
}

// slowActor asks for its own action deadline.
type slowActor struct {
	actorFake
	d time.Duration
}

func (s slowActor) ActionDeadline() time.Duration { return s.d }

func TestActDeadlinePerActor(t *testing.T) {
	tests := []struct {
		name string
		d    time.Duration // 0: no ActionDeadline method
		want time.Duration
	}{
		{"default", 0, actDeadline},
		{"longer", 30 * time.Second, 30 * time.Second},
		{"capped", 10 * time.Minute, MaxActionDeadline},
		{"zero keeps the default", -1, actDeadline},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var left time.Duration
			var clientTimeout time.Duration
			fr, reg, a := newActFetcher(t, func(ctx context.Context, _ Card, _, _ string, env Env) error {
				dl, _ := ctx.Deadline()
				left = time.Until(dl)
				clientTimeout = env.HTTP.Timeout
				return nil
			}, nil)
			var actor Actor = a
			if tt.d != 0 {
				actor = slowActor{actorFake: a, d: max(tt.d, 0)}
			}
			if info := fr.Act(t.Context(), reg, card, actor, "x", "toggle"); info != nil {
				t.Fatalf("Act = %+v", info)
			}
			if left > tt.want || left < tt.want-2*time.Second {
				t.Errorf("deadline in %v, want about %v", left, tt.want)
			}
			if clientTimeout < tt.want {
				t.Errorf("client timeout %v shorter than the deadline %v", clientTimeout, tt.want)
			}
		})
	}
}

// The action deadline also bounds the wait for a fetch slot.
func TestActDeadlineCoversTheSlotWait(t *testing.T) {
	var acted atomic.Bool
	fr, reg, a := newActFetcher(t, func(context.Context, Card, string, string, Env) error { acted.Store(true); return nil }, nil)
	fr.actDeadline = 50 * time.Millisecond
	for range cap(fr.sem) {
		fr.sem <- struct{}{}
	}
	start := time.Now()
	info := fr.Act(t.Context(), reg, card, a, "x", "toggle")
	if info == nil || info.Code != CodeUpstreamTimeout {
		t.Fatalf("Act with every slot taken = %+v, want upstream_timeout", info)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Act waited %v for a slot", d)
	}
	if acted.Load() {
		t.Error("the action ran without a slot")
	}
}

// optInActor is connActor with the ActOptIn policy.
type optInActor struct{ connActor }

func (optInActor) ActionPolicy() ActionPolicy { return ActOptIn }

func TestRegistryMarksActionSwitch(t *testing.T) {
	m := connManifest()
	m.Connection.ActionSwitch = true // declared: ignored
	read := connManifest()
	read.ID, read.Cards[0].Type = "read", "read.card"
	write := connManifest()
	write.ID, write.Cards[0].Type = "write", "write.card"
	opt := connManifest()
	opt.ID, opt.Cards[0].Type = "opt", "opt.card"
	plug := connManifest()
	plug.ID, plug.Cards[0].Type = "plug", "plug.card"
	plug.Connection.ActionSwitch = true
	reg, err := NewRegistryWithPlugins(
		[]Integration{connFake{m: m}, connFake{m: read}, connActor{connFake: connFake{m: write}}, optInActor{connActor{connFake: connFake{m: opt}}}},
		[]Integration{optInActor{connActor{connFake: connFake{m: plug}}}})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, m := range reg.Manifests() {
		got[m.ID] = m.Connection.ActionSwitch
	}
	want := map[string]bool{"demo": false, "read": false, "write": false, "opt": true, "plug": false}
	if !maps.Equal(got, want) {
		t.Fatalf("actionSwitch = %v, want %v", got, want)
	}
}

func TestRegistryRefusesOptInWithoutConnection(t *testing.T) {
	m := goodManifest()
	m.ID, m.Cards[0].Type = "opt", "opt.card"
	if _, err := NewRegistry(optInActor{connActor{connFake: connFake{m: m}}}); err == nil {
		t.Fatal("built-in ActOptIn actor without a connection registered")
	}
	// A plugin cannot act, so it is not refused (it just gets no switch).
	if _, err := NewRegistryWithPlugins(nil, []Integration{optInActor{connActor{connFake: connFake{m: m}}}}); err != nil {
		t.Fatalf("plugin refused: %v", err)
	}
}
