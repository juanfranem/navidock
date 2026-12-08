package frigate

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

// jpeg is a tiny body with JPEG's first bytes; only those are checked.
var jpeg = []byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00\xFF\xD9")

func cameraCard(t *testing.T, rawURL, camera string) integration.Card {
	t.Helper()
	c := conn(t, rawURL)
	raw, _ := json.Marshal(map[string]any{"connection": "c1", "camera": camera})
	canon, err := integration.CanonicalOptions(New().Manifest().Cards[1].Fields, raw)
	if err != nil {
		t.Fatal(err)
	}
	return integration.Card{Type: "frigate.camera", Options: canon, Connection: &c}
}

// AC6: the camera card's manifest and options.
func TestCameraCardManifest(t *testing.T) {
	f := New()
	spec := f.Manifest().Cards[1]
	if spec.Type != "frigate.camera" || spec.View != "image" || spec.Stat || spec.TTL != 10*time.Minute || spec.W != 2 || spec.H != 2 {
		t.Errorf("card = %+v", spec)
	}
	fields := map[string]integration.Field{}
	for _, fl := range spec.Fields {
		fields[fl.Key] = fl
	}
	if fl := fields["connection"]; fl.Type != integration.FieldConnection || !fl.Required {
		t.Errorf("connection field = %+v", fl)
	}
	if fl := fields["camera"]; fl.Type != integration.FieldText || !fl.Required || fl.MaxLength != 64 || fl.HelpKey == "" {
		t.Errorf("camera field = %+v", fl)
	}
	for _, loc := range []string{"en", "es"} {
		for _, k := range []string{spec.LabelKey, "camera", "cameraHelp"} {
			if f.Manifest().I18n[loc][k] == "" {
				t.Errorf("%s: no %s", loc, k)
			}
		}
	}
	tests := []struct {
		opts string
		ok   bool
	}{
		{`{"connection":"c1","camera":"front_door"}`, true},
		{`{"connection":"c1","camera":"Back-Yard2"}`, true},
		{`{"connection":"c1"}`, false},
		{`{"connection":"c1","camera":""}`, false},
		{`{"connection":"c1","camera":"front door"}`, false},
		{`{"connection":"c1","camera":"../api"}`, false},
		{`{"connection":"c1","camera":"a/b"}`, false},
		// Valid for Frigate, but not an image target: refused at save.
		{`{"connection":"c1","camera":"_garage"}`, false},
		{`{"connection":"c1","camera":"-garage"}`, false},
		{`{"connection":"c1","camera":"cámara"}`, false},
		{`{"connection":"c1","camera":"` + strings.Repeat("a", 65) + `"}`, false},
	}
	for _, tt := range tests {
		got := integration.CheckCardOptions(spec, f, json.RawMessage(tt.opts), "o")
		if (len(got) == 0) != tt.ok {
			t.Errorf("%s: problems %+v", tt.opts, got)
		}
	}
	if got := integration.CheckCardOptions(spec, f, json.RawMessage(`{"connection":"c1","camera":"a b"}`), "o"); !reflect.DeepEqual(got,
		[]integration.Problem{{Path: "o.camera", Code: "invalid_format"}}) {
		t.Errorf("problems = %+v", got)
	}
}

// AC6: the camera card's value names the camera, with no request.
func TestCameraFetchSendsNothing(t *testing.T) {
	u := newUpstream(t, nil)
	r := fetch(t, cameraCard(t, u.srv.URL, "front_door"), nil)
	if r.Error != nil || r.Value == nil || string(r.Value.Data) != `{"target":"front_door","alt":"front_door"}` {
		t.Fatalf("result = %+v", r)
	}
	if n := len(u.requests()); n != 0 {
		t.Errorf("%d requests", n)
	}
}

// AC6/AC7: targets come from the saved camera and the last value only, and
// URLs from Frigate's documented endpoints under the connection's address.
func TestImageTargetsAndURLs(t *testing.T) {
	f := New()
	cam := cameraCard(t, "http://nvr.lan:5000/frigate/", "front_door")
	if got := f.ImageTargets(cam, nil); !slices.Equal(got, []string{"front_door"}) {
		t.Errorf("camera targets = %v", got)
	}
	u, err := f.ImageURL(cam, "front_door")
	if err != nil || u.String() != "http://nvr.lan:5000/frigate/api/front_door/latest.jpg?height=480" {
		t.Errorf("camera URL = %v, %v", u, err)
	}

	events := card(t, "https://nvr.lan:8971", nil)
	if got := f.ImageTargets(events, nil); len(got) != 0 {
		t.Errorf("targets without a value = %v", got)
	}
	last := &integration.Value{Data: json.RawMessage(`{"items":[` +
		`{"title":"person","image":"card-image:1796719800.512345-abc123"},` +
		`{"title":"car"},` +
		`{"title":"x","image":"https://i.ytimg.com/vi/vidA0000001/mqdefault.jpg"},` +
		`{"title":"zebra","image":"card-image:1796680000.25-ghi789"}]}`)}
	if got := f.ImageTargets(events, last); !slices.Equal(got, []string{"1796719800.512345-abc123", "1796680000.25-ghi789"}) {
		t.Errorf("event targets = %v", got)
	}
	if got := f.ImageTargets(events, &integration.Value{Data: json.RawMessage(`nonsense`)}); len(got) != 0 {
		t.Errorf("targets of a bad value = %v", got)
	}
	u, err = f.ImageURL(events, "1796719800.512345-abc123")
	if err != nil || u.String() != "https://nvr.lan:8971/api/events/1796719800.512345-abc123/thumbnail.jpg" {
		t.Errorf("event URL = %v, %v", u, err)
	}
	// Defence in depth: a target the pattern refuses never becomes a URL.
	for _, bad := range []string{"..", "a/b", "", "x?y"} {
		if _, err := f.ImageURL(events, bad); err == nil {
			t.Errorf("URL for %q", bad)
		}
	}
	other := integration.Card{Type: "frigate.nope", Options: cam.Options, Connection: cam.Connection}
	if got := f.ImageTargets(other, last); len(got) != 0 {
		t.Errorf("other type targets = %v", got)
	}
}

// AC6/AC7 through the host: the snapshot and a thumbnail are fetched from
// Frigate with the saved token, and an event not in the value is refused.
func TestImagesThroughTheFetcher(t *testing.T) {
	var mu sync.Mutex
	var seen []*http.Request
	events := fixture(t, "events.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Clone(context.Background()))
		mu.Unlock()
		switch r.URL.Path {
		case "/api/events":
			_, _ = w.Write(events)
		case "/api/front_door/latest.jpg", "/api/events/1796719800.512345-abc123/thumbnail.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpeg)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	cam := cameraCard(t, srv.URL, "front_door")
	src := secrets{"c1": {Integration: "frigate", Origin: cam.Connection.Origin, Value: testToken, Rev: "r1"}}
	cam.Connection.SecretRev = "r1"
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "t", Secrets: src, Now: func() time.Time { return now }})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	img, info := f.Image(ctx, reg, cam, "front_door")
	if info != nil || img.Type != "image/jpeg" || string(img.Body) != string(jpeg) {
		t.Fatalf("snapshot: %+v %v", info, img.Type)
	}
	if _, info := f.Image(ctx, reg, cam, "back_yard"); info == nil || info.Code != integration.CodeNotFound {
		t.Errorf("another camera: %+v", info)
	}

	ev := card(t, srv.URL, nil)
	ev.Connection.SecretRev = "r1"
	if _, info := f.Image(ctx, reg, ev, "1796719800.512345-abc123"); info == nil || info.Code != integration.CodeNotFound {
		t.Errorf("thumbnail before the list was fetched: %+v", info)
	}
	if _, ok := f.Start(ev).Wait(ctx); !ok {
		t.Fatal("fetch did not finish")
	}
	if img, info := f.Image(ctx, reg, ev, "1796719800.512345-abc123"); info != nil || img.Type != "image/jpeg" {
		t.Errorf("thumbnail: %+v", info)
	}
	if _, info := f.Image(ctx, reg, ev, "1796716200.000001-def456"); info == nil || info.Code != integration.CodeNotFound {
		t.Errorf("event not in the value: %+v", info)
	}

	mu.Lock()
	defer mu.Unlock()
	var paths []string
	for _, r := range seen {
		paths = append(paths, r.URL.RequestURI())
		if a := r.Header.Get("Authorization"); a != "Bearer "+testToken {
			t.Errorf("%s: Authorization = %q", r.URL, a)
		}
	}
	if len(paths) != 3 || paths[0] != "/api/front_door/latest.jpg?height=480" ||
		!strings.HasPrefix(paths[1], "/api/events?") || paths[2] != "/api/events/1796719800.512345-abc123/thumbnail.jpg" {
		t.Errorf("requests = %v", paths)
	}
}

// M6e: only camera snapshots are live (ADR 0048); event thumbnails keep the
// normal image cache.
func TestLiveTarget(t *testing.T) {
	var li integration.LiveImager = New()
	if !li.LiveTarget(cameraCard(t, "http://frigate.lan:5000", "front_door"), "front_door") {
		t.Error("camera snapshot not live")
	}
	if li.LiveTarget(card(t, "http://frigate.lan:5000", nil), "1796719800.512345-abc123") {
		t.Error("event thumbnail live")
	}
}
