package homeassistant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// cameraCard is a saved homeassistant.camera card; options go through the
// field schema as the config store does.
func cameraCard(t *testing.T, rawURL, entity string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	raw, _ := json.Marshal(map[string]any{"connection": "c1", "entity": entity})
	canon, err := integration.CanonicalOptions(New().Manifest().Cards[1].Fields, raw)
	if err != nil {
		t.Fatal(err)
	}
	return integration.Card{Type: "homeassistant.camera", Options: canon, Connection: &c}
}

// camHA is a Home Assistant with camera states and camera_proxy images.
type camHA struct {
	srv *httptest.Server

	mu   sync.Mutex
	seen []*http.Request
	// states maps an entity id to a status and body; an unknown id is a 404.
	states map[string]camAnswer
	// images maps an entity id to the camera_proxy answer; unknown is a 404.
	images map[string]camAnswer
}

type camAnswer struct {
	status int
	ctype  string
	body   []byte
}

func newCamHA(t *testing.T) *camHA {
	t.Helper()
	ok := func(name string) camAnswer { return camAnswer{200, "application/json", fixture(t, name)} }
	h := &camHA{
		states: map[string]camAnswer{
			"camera.porch":  ok("camera-state.json"),
			"camera.garage": ok("camera-unavailable.json"),
			"camera.shed":   ok("camera-no-name.json"),
		},
		images: map[string]camAnswer{
			"camera.porch": {200, "image/jpeg", fixture(t, "camera.jpg")},
		},
	}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		h.seen = append(h.seen, r.Clone(context.Background()))
		h.mu.Unlock()
		if got := r.Header.Get("Authorization"); got != wantAuth {
			t.Errorf("%s: Authorization = %q, want the bearer token", r.URL.Path, got)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/ha")
		var a camAnswer
		var found bool
		h.mu.Lock()
		if id, ok := strings.CutPrefix(p, "/api/states/"); ok {
			a, found = h.states[id]
		} else if id, ok := strings.CutPrefix(p, "/api/camera_proxy/"); ok {
			a, found = h.images[id]
		}
		h.mu.Unlock()
		if !found {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if a.ctype != "" {
			w.Header().Set("Content-Type", a.ctype)
		}
		w.WriteHeader(a.status)
		_, _ = w.Write(a.body)
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *camHA) requests() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, r := range h.seen {
		out = append(out, r.Method+" "+r.URL.RequestURI())
	}
	return out
}

func (h *camHA) set(f func(h *camHA)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f(h)
}

// AC2: the camera card type.
func TestCameraCardManifest(t *testing.T) {
	ha := New()
	m := ha.Manifest()
	if m.Version != "1.2.0" || m.Private {
		t.Errorf("manifest = %s private=%v, want 1.2.0 and public", m.Version, m.Private)
	}
	if len(m.Cards) != 3 || m.Cards[0].Private || m.Cards[2].Private {
		t.Fatalf("cards = %+v: the entities card must stay public", m.Cards)
	}
	spec := m.Cards[1]
	if spec.Type != "homeassistant.camera" || spec.View != "image" || spec.Stat || !spec.Private ||
		spec.TTL != 10*time.Minute || spec.W != 2 || spec.H != 2 {
		t.Errorf("card = %+v", spec)
	}
	fields := map[string]integration.Field{}
	for _, f := range spec.Fields {
		fields[f.Key] = f
	}
	if f := fields["connection"]; f.Type != integration.FieldConnection || !f.Required {
		t.Errorf("connection field = %+v", f)
	}
	if f := fields["entity"]; f.Type != integration.FieldText || !f.Required || f.MaxLength != 64 || f.HelpKey != "cameraHelp" {
		t.Errorf("entity field = %+v", f)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{"cameraCard", "camera", "cameraHelp"} {
			if m.I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
	if spec.LabelKey != "cameraCard" || fields["entity"].LabelKey != "camera" {
		t.Errorf("label keys = %q, %q", spec.LabelKey, fields["entity"].LabelKey)
	}
	if _, err := integration.NewRegistry(ha); err != nil {
		t.Fatal(err)
	}

	long := "camera." + strings.Repeat("a", 58) // 65 bytes
	tests := []struct {
		entity string
		ok     bool
	}{
		{"camera.porch", true},
		{"camera.front_door_2", true},
		{"camera." + strings.Repeat("a", 57), true}, // 64 bytes
		{long, false},
		{"light.kitchen", false},
		{"camera.", false},
		{"camera.Porch", false},
		{"camera.por-ch", false},
		{"camera.porch/../x", false},
		{"camera.porch?x=1", false},
		{"Camera.porch", false},
		{" camera.porch", false},
		{"camera.porch\n", false},
		{"../api", false},
		{"camera.cámara", false},
	}
	for _, tt := range tests {
		raw, _ := json.Marshal(map[string]string{"connection": "c1", "entity": tt.entity})
		got := integration.CheckCardOptions(spec, ha, raw, "options")
		if (len(got) == 0) != tt.ok {
			t.Errorf("%q: problems %+v", tt.entity, got)
		}
		if tt.ok && !integration.ImageTargetPattern.MatchString(tt.entity) {
			t.Errorf("%q passes the card but is not an image target", tt.entity)
		}
	}
	raw := json.RawMessage(`{"connection":"c1","entity":"light.kitchen"}`)
	if got := integration.CheckCardOptions(spec, ha, raw, "options"); !reflect.DeepEqual(got,
		[]integration.Problem{{Path: "options.entity", Code: "invalid_format"}}) {
		t.Errorf("problems = %+v", got)
	}
	// The entities card still takes any entity id.
	raw = json.RawMessage(`{"connection":"c1","entities":["camera.porch","light.kitchen"]}`)
	if got := integration.CheckCardOptions(m.Cards[0], ha, raw, "options"); len(got) != 0 {
		t.Errorf("entities card problems = %+v", got)
	}
}

// AC3: one GET of the state object, and nothing else.
func TestCameraFetch(t *testing.T) {
	tests := []struct {
		name   string
		entity string
		edit   func(h *camHA)
		want   string // value data
		code   string
		status int
	}{
		{name: "named camera", entity: "camera.porch", want: `{"target":"camera.porch","alt":"Porch camera"}`},
		{name: "unavailable still gives the value", entity: "camera.garage", want: `{"target":"camera.garage","alt":"Garage camera"}`},
		{name: "no friendly name", entity: "camera.shed", want: `{"target":"camera.shed","alt":"camera.shed"}`},
		{name: "not found", entity: "camera.gone", code: integration.CodeUpstreamStatus, status: 404},
		{name: "refused token", entity: "camera.porch", code: integration.CodeUpstreamUnauthorized,
			edit: func(h *camHA) { h.states["camera.porch"] = camAnswer{status: 401} }},
		{name: "forbidden", entity: "camera.porch", code: integration.CodeUpstreamUnauthorized,
			edit: func(h *camHA) { h.states["camera.porch"] = camAnswer{status: 403} }},
		{name: "malformed", entity: "camera.porch", code: integration.CodeInvalidResponse,
			edit: func(h *camHA) { h.states["camera.porch"] = camAnswer{200, "application/json", []byte(`{"entity_id":`)} }},
		{name: "no state", entity: "camera.porch", code: integration.CodeInvalidResponse,
			edit: func(h *camHA) {
				h.states["camera.porch"] = camAnswer{200, "application/json", fixture(t, "no-state.json")}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ha := newCamHA(t)
			if tt.edit != nil {
				ha.set(tt.edit)
			}
			val, err := New().Fetch(t.Context(), cameraCard(t, ha.srv.URL+"/ha/", tt.entity), env())
			if tt.code != "" {
				if c, st := code(err); c != tt.code || (tt.status != 0 && st != tt.status) {
					t.Errorf("error = %v (code %q status %d), want %q %d", err, c, st, tt.code, tt.status)
				}
			} else {
				if err != nil || string(val.Data) != tt.want || val.Stat != nil {
					t.Fatalf("value = %s stat %v, err %v, want %s", val.Data, val.Stat, err, tt.want)
				}
			}
			reqs := ha.requests()
			if want := []string{"GET /ha/api/states/" + tt.entity}; !slices.Equal(reqs, want) {
				t.Errorf("requests = %v, want %v", reqs, want)
			}
		})
	}
}

// AC3: the entities card is unchanged, and a camera card with a bad entity
// asks for nothing.
func TestCameraFetchRefusesBadEntity(t *testing.T) {
	ha := newCamHA(t)
	for _, entity := range []string{"light.kitchen", "camera.a/b", ""} {
		c := cameraCard(t, ha.srv.URL, "camera.porch")
		c.Options, _ = json.Marshal(map[string]any{"connection": "c1", "entity": entity})
		if _, err := New().Fetch(t.Context(), c, env()); err == nil {
			t.Errorf("entity %q fetched", entity)
		} else if c, _ := code(err); c != integration.CodeNotConfigured {
			t.Errorf("entity %q: code %q", entity, c)
		}
	}
	if n := len(ha.requests()); n != 0 {
		t.Errorf("%d requests: %v", n, ha.requests())
	}
}

// AC3 through the host: the value checker keeps alt at 100 characters.
func TestCameraAltIsCut(t *testing.T) {
	ha := newCamHA(t)
	long := strings.Repeat("é", 150)
	st := map[string]any{"entity_id": "camera.porch", "state": "idle", "attributes": map[string]any{"friendly_name": long}}
	body, _ := json.Marshal(st)
	ha.set(func(h *camHA) { h.states["camera.porch"] = camAnswer{200, "application/json", body} })
	c := cameraCard(t, ha.srv.URL, "camera.porch")
	r := fetchThroughHost(t, c, tokenFor(t, ha.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	var v struct{ Target, Alt string }
	if err := json.Unmarshal(r.Value.Data, &v); err != nil {
		t.Fatal(err)
	}
	if v.Target != "camera.porch" || len([]rune(v.Alt)) > 100 || v.Alt == "" {
		t.Errorf("value = %+v", v)
	}
}

// AC4: targets and URLs.
func TestCameraImageTargetsAndURL(t *testing.T) {
	var im integration.Imager = New()
	cam := cameraCard(t, "http://ha.lan:8123/ha/", "camera.porch")
	if got := im.ImageTargets(cam, nil); !slices.Equal(got, []string{"camera.porch"}) {
		t.Errorf("targets = %v", got)
	}
	// The last value never adds targets.
	last := &integration.Value{Data: json.RawMessage(`{"target":"camera.other","alt":"x"}`)}
	if got := im.ImageTargets(cam, last); !slices.Equal(got, []string{"camera.porch"}) {
		t.Errorf("targets with a last value = %v", got)
	}
	// Any other card type has none, whatever its options hold.
	ent := card(t, "http://ha.lan:8123", "camera.porch")
	if got := im.ImageTargets(ent, last); len(got) != 0 {
		t.Errorf("entities card targets = %v", got)
	}
	other := integration.Card{Type: "homeassistant.nope", Options: cam.Options, Connection: cam.Connection}
	if got := im.ImageTargets(other, last); len(got) != 0 {
		t.Errorf("unknown type targets = %v", got)
	}
	// A saved entity that is not a camera is no target.
	bad := cam
	bad.Options = json.RawMessage(`{"connection":"c1","entity":"light.kitchen"}`)
	if got := im.ImageTargets(bad, nil); len(got) != 0 {
		t.Errorf("non-camera targets = %v", got)
	}

	u, err := im.ImageURL(cam, "camera.porch")
	if err != nil || u.String() != "http://ha.lan:8123/ha/api/camera_proxy/camera.porch?width=854&height=480" {
		t.Errorf("URL = %v, %v", u, err)
	}
	u, err = im.ImageURL(cameraCard(t, "https://ha.example.org", "camera.porch"), "camera.porch")
	if err != nil || u.String() != "https://ha.example.org/api/camera_proxy/camera.porch?width=854&height=480" {
		t.Errorf("URL = %v, %v", u, err)
	}
	// Defence in depth: only a camera entity becomes a URL, on the
	// connection's origin.
	for _, target := range []string{"..", "a/b", "", "x?y", "light.kitchen", "camera.", "camera.a/../b"} {
		if _, err := im.ImageURL(cam, target); err == nil {
			t.Errorf("URL for %q", target)
		}
	}
	if _, err := im.ImageURL(ent, "camera.porch"); err == nil {
		t.Error("URL for an entities card")
	}
	if _, err := im.ImageURL(integration.Card{Type: cam.Type, Options: cam.Options}, "camera.porch"); err == nil {
		t.Error("URL without a connection")
	}
}

// AC4 through the host: the token is injected, the checks of ADR 0047 apply
// and only the saved entity is asked for.
func TestCameraImagesThroughTheFetcher(t *testing.T) {
	ha := newCamHA(t)
	ha.set(func(h *camHA) {
		h.images["camera.png"] = camAnswer{200, "image/png", fixture(t, "camera.png")}
		h.images["camera.webp"] = camAnswer{200, "image/webp", fixture(t, "camera.webp")}
		h.images["camera.svg"] = camAnswer{200, "image/svg+xml", fixture(t, "camera.svg")}
		h.images["camera.html"] = camAnswer{200, "text/html", fixture(t, "camera-error.html")}
		h.images["camera.off"] = camAnswer{status: 503}
		h.images["camera.denied"] = camAnswer{status: 401}
	})
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	cat := integration.NewCatalog(reg)
	tests := []struct {
		entity string
		typ    string
		code   string
	}{
		{"camera.porch", "image/jpeg", ""},
		{"camera.png", "image/png", ""},
		{"camera.webp", "image/webp", ""},
		{"camera.svg", "", integration.CodeUnsupportedImage},
		{"camera.html", "", integration.CodeUnsupportedImage},
		{"camera.off", "", integration.CodeUpstreamStatus},
		{"camera.denied", "", integration.CodeUpstreamUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.entity, func(t *testing.T) {
			cam := cameraCard(t, ha.srv.URL+"/ha", tt.entity)
			src := tokenFor(t, ha.srv.URL+"/ha")
			cam.Connection.SecretRev = "1"
			f := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: src})
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			img, info := f.Image(ctx, reg, cam, tt.entity)
			if tt.code != "" {
				if info == nil || info.Code != tt.code {
					t.Fatalf("info = %+v, want %s", info, tt.code)
				}
				return
			}
			if info != nil || img.Type != tt.typ || len(img.Body) == 0 {
				t.Fatalf("image = %s %d bytes, info %+v", img.Type, len(img.Body), info)
			}
		})
	}

	// A target other than the saved entity is not_found, with no request.
	before := len(ha.requests())
	cam := cameraCard(t, ha.srv.URL+"/ha", "camera.porch")
	cam.Connection.SecretRev = "1"
	f := integration.NewFetcher(cat, integration.FetcherOptions{UserAgent: "t", Secrets: tokenFor(t, ha.srv.URL+"/ha")})
	for _, target := range []string{"camera.garage", "camera.png", "light.kitchen", "../api/config"} {
		if _, info := f.Image(t.Context(), reg, cam, target); info == nil || info.Code != integration.CodeNotFound {
			t.Errorf("%s: info = %+v, want not_found", target, info)
		}
	}
	ent := card(t, ha.srv.URL+"/ha", "camera.porch")
	if _, info := f.Image(t.Context(), reg, ent, "camera.porch"); info == nil || info.Code != integration.CodeNotFound {
		t.Errorf("entities card: info = %+v, want not_found", info)
	}
	if got := ha.requests(); len(got) != before {
		t.Errorf("requests for refused targets: %v", got[before:])
	}

	// Every image request is a GET of camera_proxy with the snapshot size.
	for _, r := range ha.requests() {
		if !strings.HasPrefix(r, "GET /ha/api/camera_proxy/camera.") || !strings.HasSuffix(r, "?width=854&height=480") {
			t.Errorf("request %q", r)
		}
	}
}

// AC5: no LiveImager, so live=1 takes the normal path.
func TestCameraHasNoLiveImager(t *testing.T) {
	var ha any = New()
	if _, ok := ha.(integration.LiveImager); ok {
		t.Error("homeassistant implements LiveImager")
	}
}
