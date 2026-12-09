package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/config"
	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/homeassistant"
	"github.com/juanfranem/navidock/internal/secrets"
)

const camToken = "eyJhbGciOiJIUzI1NiJ9.eyJpc3MiOiJuYXZpZG9jay10ZXN0In0.c2lnbmF0dXJlLW5vdC1yZWFs"

// camHA is a Home Assistant with one camera; it records every request.
type camHA struct {
	srv *httptest.Server

	mu   sync.Mutex
	reqs []string
	auth []string
}

func newCamHA(t *testing.T) *camHA {
	t.Helper()
	f := &camHA{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reqs = append(f.reqs, r.URL.RequestURI())
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		f.mu.Unlock()
		switch r.URL.Path {
		case "/api/states/camera.porch":
			_, _ = w.Write([]byte(`{"entity_id":"camera.porch","state":"idle","attributes":{"friendly_name":"Porch camera"}}`))
		case "/api/states/light.kitchen":
			_, _ = w.Write([]byte(`{"entity_id":"light.kitchen","state":"on","attributes":{"friendly_name":"Kitchen"}}`))
		case "/api/camera_proxy/camera.porch":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(testJPEG)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// proxyRequests are the camera_proxy requests seen.
func (f *camHA) proxyRequests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, r := range f.reqs {
		if strings.HasPrefix(r, "/api/camera_proxy/") {
			out = append(out, r)
		}
	}
	return out
}

func haCameraServer(t *testing.T, ha *camHA, gate Gate, now func() time.Time) http.Handler {
	t.Helper()
	reg, err := integration.NewRegistry(homeassistant.New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	store, err := config.Load(t.TempDir(), config.WithIntegrations(cat))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := config.Decode(strings.NewReader(fmt.Sprintf(`{"version":%d,"connections":[`+
		`{"id":"k1","integration":"homeassistant","name":"HA","options":{"url":%q}}],`+
		`"boards":[{"id":"b1","slug":"home","title":"Home","sections":[{"id":"s1","title":"","span":2,"cards":[`+
		`{"id":"cam","type":"homeassistant.camera","w":2,"h":2,"options":{"connection":"k1","entity":"camera.porch"}},`+
		`{"id":"ent","type":"homeassistant.entities","w":2,"h":2,"options":{"connection":"k1","entities":["light.kitchen"]}}]}]}]}`,
		config.CurrentVersion, ha.srv.URL)))
	if err != nil {
		t.Fatal(err)
	}
	_, etag := store.Get()
	if _, _, err = store.Replace(etag, doc); err != nil {
		t.Fatal(err)
	}
	sec := secrets.NewMemory()
	if err := sec.Set("k1", "homeassistant", ha.srv.URL, false, camToken); err != nil {
		t.Fatal(err)
	}
	fetcher := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: sec, Now: now})
	return New(Options{Version: "t", Static: builtUI, Config: store, Integrations: cat, Values: fetcher, Secrets: sec, Gate: gate})
}

// M13a1 AC5/ADR 0061 Q6: the Home Assistant camera is signed-in only. A guest
// gets no value, no options and no picture, and Home Assistant gets no
// request for the camera; the entities card of the same integration stays
// public.
func TestHomeAssistantCameraIsSignedInOnly(t *testing.T) {
	guest := &fakeGate{deny: map[Access]bool{AccessWrite: true}}
	t.Run("guest", func(t *testing.T) {
		ha := newCamHA(t)
		h := haCameraServer(t, ha, guest, nil)

		res := getWith(t, h, "/api/cards/cam/image?target=camera.porch", map[string]string{"Sec-Fetch-Site": "same-origin"})
		if res.Code != http.StatusUnauthorized {
			t.Errorf("image: status %d, want 401: %s", res.Code, res.Body)
		}
		if strings.Contains(res.Body.String(), "camera.porch") || strings.HasPrefix(res.Header().Get("Content-Type"), "image/") {
			t.Errorf("image body leaks: %q", res.Body)
		}

		vals := do(t, h, http.MethodGet, "/api/values?cards=cam,ent")
		var got map[string]integration.Result
		if err := json.Unmarshal(vals.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if r := got["cam"]; r.Value != nil || r.Error == nil || r.Error.Code != integration.CodeSignInRequired {
			t.Errorf("camera value = %+v, want sign_in_required", r)
		}
		if strings.Contains(vals.Body.String(), "Porch camera") {
			t.Errorf("guest values leak the camera name: %s", vals.Body)
		}
		if r := got["ent"]; r.Value == nil || r.Error != nil {
			t.Errorf("entities card = %+v, want a value", r)
		}

		doc, _ := getDoc(t, h)
		if got := cardOptions(doc, "cam"); got != `{}` {
			t.Errorf("guest camera options = %s, want {}", got)
		}
		if got := cardOptions(doc, "ent"); !strings.Contains(got, "light.kitchen") {
			t.Errorf("guest entities options = %s, want kept", got)
		}

		if got := ha.proxyRequests(); len(got) != 0 {
			t.Errorf("Home Assistant got camera requests for a guest: %v", got)
		}
		ha.mu.Lock()
		for _, r := range ha.reqs {
			if strings.Contains(r, "camera.") {
				t.Errorf("Home Assistant got %q for a guest", r)
			}
		}
		ha.mu.Unlock()
	})

	t.Run("signed in", func(t *testing.T) {
		ha := newCamHA(t)
		h := haCameraServer(t, ha, &fakeGate{}, nil)
		res := getWith(t, h, "/api/cards/cam/image?target=camera.porch", map[string]string{"Sec-Fetch-Site": "same-origin"})
		if res.Code != http.StatusOK || res.Body.String() != string(testJPEG) {
			t.Fatalf("status %d: %q", res.Code, res.Body)
		}
		for k, v := range map[string]string{
			"Content-Type": "image/jpeg", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff",
			"Content-Security-Policy": "default-src 'none'", "Content-Disposition": "inline",
		} {
			if got := res.Header().Get(k); got != v {
				t.Errorf("%s = %q, want %q", k, got, v)
			}
		}
		if got := ha.proxyRequests(); len(got) != 1 || got[0] != "/api/camera_proxy/camera.porch?width=854&height=480" {
			t.Errorf("upstream requests = %v", got)
		}
		ha.mu.Lock()
		for _, a := range ha.auth {
			if a != "Bearer "+camToken {
				t.Errorf("Authorization = %q", a)
			}
		}
		ha.mu.Unlock()
		// The browser never sees the token, nor the upstream address.
		if strings.Contains(fmt.Sprint(res.Header()), camToken) || strings.Contains(res.Body.String(), camToken) {
			t.Error("response carries the token")
		}

		vals := do(t, h, http.MethodGet, "/api/values?cards=cam")
		if !strings.Contains(vals.Body.String(), `"target":"camera.porch"`) || strings.Contains(vals.Body.String(), camToken) {
			t.Errorf("values = %s", vals.Body)
		}

		// Only the saved entity, and never through the entities card.
		for _, path := range []string{
			"/api/cards/cam/image?target=camera.garage",
			"/api/cards/cam/image?target=light.kitchen",
			"/api/cards/ent/image?target=camera.porch",
			"/api/cards/ent/image?target=light.kitchen",
		} {
			if res := do(t, h, http.MethodGet, path); res.Code != http.StatusNotFound {
				t.Errorf("%s: status %d, want 404", path, res.Code)
			}
		}
		if got := ha.proxyRequests(); len(got) != 1 {
			t.Errorf("refused targets reached Home Assistant: %v", got)
		}
	})

	t.Run("login off", func(t *testing.T) {
		ha := newCamHA(t)
		h := haCameraServer(t, ha, nil, nil)
		if res := do(t, h, http.MethodGet, "/api/cards/cam/image?target=camera.porch"); res.Code != http.StatusOK {
			t.Errorf("image: status %d: %s", res.Code, res.Body)
		}
		vals := do(t, h, http.MethodGet, "/api/values?cards=cam")
		if !strings.Contains(vals.Body.String(), "Porch camera") {
			t.Errorf("values = %s", vals.Body)
		}
	})
}

// M13a1 AC5: Home Assistant cameras are not live (ADR 0048 only honours
// live=1 for a LiveImager): live=1 keeps the 5 s cache, so two requests 2 s
// apart make one upstream request.
func TestHomeAssistantCameraIsNotLive(t *testing.T) {
	ha := newCamHA(t)
	var mu sync.Mutex
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	h := haCameraServer(t, ha, &fakeGate{}, clock)
	for i, advance := range []time.Duration{0, 2 * time.Second} {
		mu.Lock()
		now = now.Add(advance)
		mu.Unlock()
		res := getWith(t, h, fmt.Sprintf("/api/cards/cam/image?target=camera.porch&live=1&v=%d", i), map[string]string{"Sec-Fetch-Site": "same-origin"})
		if res.Code != http.StatusOK {
			t.Fatalf("request %d: status %d: %s", i, res.Code, res.Body)
		}
	}
	if got := ha.proxyRequests(); len(got) != 1 {
		t.Errorf("%d upstream requests for two live requests 2 s apart, want 1: %v", len(got), got)
	}
}
