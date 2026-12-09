package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/secrets"
)

var testJPEG = []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00\xFF\xD9")

// camFake is a private built-in integration with images (ADR 0047):
// "cam.snap" is one camera (view image), "cam.events" a list whose items
// reference their images: one, or events of them when events > 0.
type camFake struct {
	events int
	// public: guests may see its cards (ADR 0033 Q7 = B); the default is private.
	public bool
}

func (c camFake) Manifest() integration.Manifest {
	texts := map[string]string{"conn": "Cam", "url": "URL", "tok": "Token", "snap": "Snap", "events": "Events", "camera": "Camera", "connection": "Connection"}
	conn := []integration.Field{{Key: "connection", Type: integration.FieldConnection, LabelKey: "connection", Required: true}}
	return integration.Manifest{
		ID: "cam", Version: "1.0.0", Contract: integration.ContractVersion, Private: !c.public,
		Connection: &integration.ConnectionSpec{
			LabelKey: "conn", URLField: "url",
			Fields: []integration.Field{{Key: "url", Type: integration.FieldURL, LabelKey: "url", Required: true}},
			Secret: &integration.SecretSpec{LabelKey: "tok", In: integration.SecretInHeader, Name: "Authorization", Prefix: "Bearer ", Optional: true},
		},
		Cards: []integration.CardSpec{
			{Type: "cam.snap", LabelKey: "snap", View: "image", TTL: time.Hour, W: 2, H: 2, Fields: append([]integration.Field{
				{Key: "camera", Type: integration.FieldText, LabelKey: "camera", Required: true},
			}, conn...)},
			{Type: "cam.events", LabelKey: "events", View: "list", TTL: time.Hour, W: 2, H: 2, Fields: conn},
		},
		I18n: map[string]map[string]string{"en": texts, "es": texts},
	}
}

func camera(card integration.Card) string {
	var o struct {
		Camera string `json:"camera"`
	}
	_ = json.Unmarshal(card.Options, &o)
	return o.Camera
}

func (c camFake) Fetch(_ context.Context, card integration.Card, _ integration.Env) (integration.Value, error) {
	if card.Type == "cam.snap" {
		return integration.Value{Data: json.RawMessage(fmt.Sprintf(`{"target":%q}`, camera(card)))}, nil
	}
	if c.events == 0 {
		return integration.Value{Data: json.RawMessage(`{"items":[{"title":"person","image":"card-image:evt-1"}]}`)}, nil
	}
	items := make([]string, c.events)
	for i := range items {
		items[i] = fmt.Sprintf(`{"title":"person","image":"card-image:e%d"}`, i)
	}
	return integration.Value{Data: json.RawMessage(`{"items":[` + strings.Join(items, ",") + `]}`)}, nil
}

func (camFake) ImageTargets(card integration.Card, last *integration.Value) []string {
	if card.Type == "cam.snap" {
		return []string{camera(card)}
	}
	if last == nil {
		return nil
	}
	var d struct {
		Items []struct {
			Image string `json:"image"`
		} `json:"items"`
	}
	_ = json.Unmarshal(last.Data, &d)
	var out []string
	for _, it := range d.Items {
		if t, ok := strings.CutPrefix(it.Image, "card-image:"); ok {
			out = append(out, t)
		}
	}
	return out
}

// LiveTarget: the camera snapshot is live, event thumbnails are not.
func (camFake) LiveTarget(card integration.Card, _ string) bool { return card.Type == "cam.snap" }

func (camFake) ImageURL(card integration.Card, target string) (*url.URL, error) {
	var o struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(card.Connection.Options, &o); err != nil {
		return nil, err
	}
	u, err := url.Parse(o.URL)
	if err != nil {
		return nil, err
	}
	return u.JoinPath("img", target), nil
}

// camServer serves a board with a camera card, an events card and a link
// card, the cam connection pointing at upstream, behind gate.
func camServer(t *testing.T, upstream string, gate Gate) http.Handler {
	t.Helper()
	h, _ := camServerWith(t, camFake{}, upstream, gate)
	return h
}

// camServerWith is camServer with a given fake, also returning the fetcher.
func camServerWith(t *testing.T, cam camFake, upstream string, gate Gate) (http.Handler, *integration.Fetcher) {
	t.Helper()
	return camServerAt(t, cam, upstream, gate, nil)
}

// camServerAt is camServerWith with the fetcher's clock (nil: real time).
func camServerAt(t *testing.T, cam camFake, upstream string, gate Gate, now func() time.Time) (http.Handler, *integration.Fetcher) {
	t.Helper()
	reg, err := integration.NewRegistry(cam)
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"cam","name":"NVR","options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":2,"cards":[`+
		`{"id":"snap","type":"cam.snap","w":2,"h":2,"options":{"connection":"k1","camera":"front"}},`+
		`{"id":"evts","type":"cam.events","w":2,"h":2,"options":{"connection":"k1"}},`+
		`{"id":"link","type":"link","w":1,"h":1,"options":{"label":"X","url":"https://x.example"}}]}]}]}`, config.CurrentVersion, upstream)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec, Now: now})
	return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate}), fetcher
}

func getWith(t *testing.T, h http.Handler, path string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	req.Host = "localhost"
	for k, v := range header {
		req.Header.Set(k, v)
	}
	h.ServeHTTP(rec, req)
	return rec
}

// AC4: a signed-in caller gets the image with the strict headers.
func TestImageRouteServesTheImage(t *testing.T) {
	var paths []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Set-Cookie", "frigate=1")
		w.Header().Set("X-Upstream", "yes")
		_, _ = w.Write(testJPEG)
	}))
	defer up.Close()
	h := camServer(t, up.URL, &fakeGate{})

	res := getWith(t, h, "/api/cards/snap/image?target=front&v=3", map[string]string{"Sec-Fetch-Site": "same-origin"})
	if res.Code != http.StatusOK || res.Body.String() != string(testJPEG) {
		t.Fatalf("status %d: %q", res.Code, res.Body)
	}
	want := map[string]string{
		"Content-Type":            "image/jpeg",
		"Content-Length":          strconv.Itoa(len(testJPEG)),
		"Content-Disposition":     "inline",
		"Cache-Control":           "no-store",
		"Content-Security-Policy": "default-src 'none'",
		"X-Content-Type-Options":  "nosniff",
		"Set-Cookie":              "",
		"X-Upstream":              "",
	}
	for k, v := range want {
		if got := res.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if len(paths) != 1 || paths[0] != "/img/front" {
		t.Errorf("upstream saw %v", paths)
	}

	// An event thumbnail is offered once the list was fetched.
	if res := do(t, h, http.MethodGet, "/api/cards/evts/image?target=evt-1"); res.Code != http.StatusNotFound {
		t.Errorf("before a value: status %d", res.Code)
	}
	if res := do(t, h, http.MethodGet, "/api/values?cards=evts"); res.Code != http.StatusOK {
		t.Fatal(res.Code)
	}
	if res := do(t, h, http.MethodGet, "/api/cards/evts/image?target=evt-1"); res.Code != http.StatusOK || res.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("after a value: status %d %s", res.Code, res.Body)
	}
}

// M6e AC2: live=1 asks for a frame fetched < 2 s ago (ADR 0048); any other
// value, or none, keeps the 5 s cache.
func TestImageRouteLive(t *testing.T) {
	var n atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		_, _ = w.Write(testJPEG)
	}))
	defer up.Close()
	var mu sync.Mutex
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	advance := func(d time.Duration) { mu.Lock(); defer mu.Unlock(); now = now.Add(d) }
	h, _ := camServerAt(t, camFake{}, up.URL, &fakeGate{}, clock)
	steps := []struct {
		advance time.Duration
		query   string
		want    int32
	}{
		{0, "", 1},
		{3 * time.Second, "&v=1", 1},
		{0, "&live=1&v=2", 2},
		{time.Second, "&live=1&v=3", 2},
		{2 * time.Second, "&live=yes", 2},
		{0, "&live=true&v=4", 2},
		{0, "&live=1&v=5", 3},
	}
	for i, st := range steps {
		advance(st.advance)
		res := getWith(t, h, "/api/cards/snap/image?target=front"+st.query, map[string]string{"Sec-Fetch-Site": "same-origin"})
		if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "image/jpeg" || res.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("step %d: status %d %q", i, res.Code, res.Body)
		}
		if got := n.Load(); got != st.want {
			t.Fatalf("step %d (%s): %d upstream requests, want %d", i, st.query, got, st.want)
		}
	}
	// Live requests are refused like any other: cross-site, unknown target.
	if res := getWith(t, h, "/api/cards/snap/image?target=front&live=1", map[string]string{"Sec-Fetch-Site": "cross-site"}); res.Code != http.StatusForbidden {
		t.Errorf("cross-site live: %d", res.Code)
	}
	if res := getWith(t, h, "/api/cards/snap/image?target=back&live=1", nil); res.Code != http.StatusNotFound {
		t.Errorf("other camera live: %d", res.Code)
	}
	if n.Load() != 3 {
		t.Errorf("refusals reached upstream: %d", n.Load())
	}

	// An event thumbnail is not live: live=1 keeps the 5 s cache.
	if res := do(t, h, http.MethodGet, "/api/values?cards=evts"); res.Code != http.StatusOK {
		t.Fatal(res.Code)
	}
	for i := range 2 {
		res := getWith(t, h, fmt.Sprintf("/api/cards/evts/image?target=evt-1&live=1&v=%d", i), nil)
		if res.Code != http.StatusOK {
			t.Fatalf("thumbnail: %d %s", res.Code, res.Body)
		}
		advance(3 * time.Second)
	}
	if n.Load() != 4 {
		t.Errorf("live=1 on a thumbnail: %d upstream requests, want 4 (one fetch)", n.Load())
	}
}

// AC4: refusals, none of which reaches the upstream.
func TestImageRouteRefusals(t *testing.T) {
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write(testJPEG)
	}))
	defer up.Close()
	long := strings.Repeat("a", 129)
	tests := []struct {
		name   string
		gate   Gate
		method string
		path   string
		header map[string]string
		status int
		code   string
	}{
		{"guest", &fakeGate{deny: map[Access]bool{AccessWrite: true}}, "GET", "/api/cards/snap/image?target=front", nil, 401, "unauthenticated"},
		{"guest allowed to read", &fakeGate{deny: map[Access]bool{AccessWrite: true}}, "GET", "/api/cards/evts/image?target=evt-1", nil, 401, "unauthenticated"},
		{"POST", nil, "POST", "/api/cards/snap/image?target=front", map[string]string{"Sec-Fetch-Site": "same-origin"}, 405, "method_not_allowed"},
		{"cross-site", nil, "GET", "/api/cards/snap/image?target=front", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403, "cross_origin"},
		{"same-site", nil, "GET", "/api/cards/snap/image?target=front", map[string]string{"Sec-Fetch-Site": "same-site"}, 403, "cross_origin"},
		{"no target", nil, "GET", "/api/cards/snap/image", nil, 400, "bad_request"},
		{"target too long", nil, "GET", "/api/cards/snap/image?target=" + long, nil, 400, "bad_request"},
		{"unknown card", nil, "GET", "/api/cards/nope/image?target=front", nil, 404, "not_found"},
		{"link card", nil, "GET", "/api/cards/link/image?target=front", nil, 404, "not_found"},
		{"another camera", nil, "GET", "/api/cards/snap/image?target=back", nil, 404, "not_found"},
		{"traversal", nil, "GET", "/api/cards/snap/image?target=..%2Ffront", nil, 404, "not_found"},
		{"an event never listed", nil, "GET", "/api/cards/evts/image?target=evt-2", nil, 404, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := camServer(t, up.URL, tt.gate)
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil)
			req.Host = "localhost"
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			h.ServeHTTP(rec, req)
			var body struct {
				Error string `json:"error"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if rec.Code != tt.status || body.Error != tt.code {
				t.Errorf("got %d %q, want %d %q", rec.Code, body.Error, tt.status, tt.code)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Errorf("Content-Type %q", ct)
			}
		})
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d upstream requests", n)
	}
}

// AC4: upstream failures map to 415 and 502.
func TestImageRouteUpstreamErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   int
		code   string
		up     int
	}{
		{"svg", 200, `<svg xmlns="http://www.w3.org/2000/svg"/>`, 415, "unsupported_image", 0},
		{"unauthorized", 401, "no", 502, "upstream_unauthorized", 401},
		{"server error", 500, "x", 502, "upstream_status", 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer up.Close()
			h := camServer(t, up.URL, nil)
			res := do(t, h, http.MethodGet, "/api/cards/snap/image?target=front")
			var body struct {
				Error  string `json:"error"`
				Status int    `json:"status"`
			}
			_ = json.Unmarshal(res.Body.Bytes(), &body)
			if res.Code != tt.want || body.Error != tt.code || body.Status != tt.up {
				t.Errorf("got %d %+v", res.Code, body)
			}
			if strings.Contains(res.Body.String(), "svg") || res.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("body %q, Cache-Control %q", res.Body, res.Header().Get("Cache-Control"))
			}
		})
	}
}

// AC4/AC9: the pages' CSP keeps img-src to the same origin and data: URLs.
func TestImageRoutePageCSPUnchanged(t *testing.T) {
	h := camServer(t, "http://127.0.0.1:1", nil)
	csp := do(t, h, http.MethodGet, "/").Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "img-src 'self' data: http: https:;") {
		t.Errorf("CSP %q", csp)
	}
}

// camRequired is camFake whose connection needs a secret.
type camRequired struct{ camFake }

func (c camRequired) Manifest() integration.Manifest {
	m := c.camFake.Manifest()
	s := *m.Connection.Secret
	s.Optional = false
	m.Connection.Secret = &s
	return m
}

// AC4: a card that cannot be fetched gets 409 with its index code, and
// nothing reaches the upstream.
func TestImageRouteCardCodes(t *testing.T) {
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write(testJPEG)
	}))
	defer up.Close()
	// Saved while no integration is installed, so the stored options are
	// not checked (as for a plugin card); the registry arrives afterwards.
	cat := integration.NewCatalog(nil)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"cam","name":"NVR","options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":2,"cards":[`+
		`{"id":"snap","type":"cam.snap","w":2,"h":2,"options":{"connection":"k1","camera":"front"}},`+
		`{"id":"bad","type":"cam.snap","w":2,"h":2,"options":{"connection":"k1","camera":"front","bogus":1}}]}]}]}`, config.CurrentVersion, up.URL)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	reg, err := integration.NewRegistry(camRequired{})
	if err != nil {
		t.Fatal(err)
	}
	cat.Swap(reg)
	sec := secrets.NewMemory()
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec})
	h := New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec})
	for path, code := range map[string]string{
		"/api/cards/snap/image?target=front": integration.CodeMissingSecret,
		"/api/cards/bad/image?target=front":  integration.CodeInvalidOptions,
	} {
		res := do(t, h, http.MethodGet, path)
		var body struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(res.Body.Bytes(), &body)
		if res.Code != http.StatusConflict || body.Error != code {
			t.Errorf("%s: got %d %q, want 409 %q", path, res.Code, body.Error, code)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d upstream requests", n)
	}
}

// AC4: with the image cache full of running fetches, another image is
// refused with 503 busy and Retry-After, without waiting.
func TestImageRouteBusy(t *testing.T) {
	const full = 32 // maxImageEntries in internal/integration
	release := make(chan struct{})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write(testJPEG)
	}))
	defer up.Close()
	h, fetcher := camServerWith(t, camFake{events: full + 1}, up.URL, &fakeGate{})
	if res := do(t, h, http.MethodGet, "/api/values?cards=evts"); res.Code != http.StatusOK {
		t.Fatal(res.Code)
	}

	var wg sync.WaitGroup
	defer wg.Wait()
	defer close(release) // release is only ever closed: no send can race it
	for i := range full {
		wg.Go(func() {
			if res := do(t, h, http.MethodGet, fmt.Sprintf("/api/cards/evts/image?target=e%d", i)); res.Code != http.StatusOK {
				t.Errorf("e%d: status %d %s", i, res.Code, res.Body)
			}
		})
	}
	for fetcher.ImageEntries() < full {
		time.Sleep(time.Millisecond)
	}
	res := do(t, h, http.MethodGet, fmt.Sprintf("/api/cards/evts/image?target=e%d", full))
	if res.Code != http.StatusServiceUnavailable || strings.TrimSpace(res.Body.String()) != `{"error":"busy"}` {
		t.Errorf("status %d: %s", res.Code, res.Body)
	}
	if got := res.Header().Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After = %q, want 1", got)
	}
}
