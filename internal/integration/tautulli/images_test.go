package tautulli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

func valueOf(data string) *integration.Value { return &integration.Value{Data: json.RawMessage(data)} }

// AC6: the targets are those the last value references and the pattern allows.
func TestImageTargets(t *testing.T) {
	value := valueOf(`{"items":[{"title":"a","image":"card-image:rk-1001"},{"title":"b"},` +
		`{"title":"c","image":"card-image:rks-3002"},{"title":"dup","image":"card-image:rk-1001"},` +
		`{"title":"zero","image":"card-image:rk-0"},{"title":"lead","image":"card-image:rk-01"},` +
		`{"title":"long","image":"card-image:rk-12345678901"},{"title":"path","image":"card-image:rk-../../x"},` +
		`{"title":"other","image":"card-image:cam"},{"title":"nopfx","image":"rk-5"},` +
		`{"title":"remote","image":"https://x.example/a.jpg"}]}`)
	tests := []struct {
		name, cardType string
		last           *integration.Value
		want           []string
	}{
		{"activity", "tautulli.activity", value, []string{"rk-1001", "rks-3002"}},
		{"recently added", "tautulli.recently-added", value, []string{"rk-1001", "rks-3002"}},
		{"no value yet", "tautulli.recently-added", nil, nil},
		{"history has no covers", "tautulli.history", value, nil},
		{"unknown type", "tautulli.other", value, nil},
		{"not JSON", "tautulli.activity", valueOf(`[`), nil},
		{"no items", "tautulli.activity", valueOf(`{}`), nil},
	}
	for _, tt := range tests {
		if got := New().ImageTargets(integration.Card{Type: tt.cardType}, tt.last); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: targets = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestImageURL(t *testing.T) {
	for _, path := range []string{"", "/tautulli", "/tautulli/"} {
		c := card(t, "tautulli.activity", "https://plex.example.com:8181"+path+"?x=1&apikey=nope#y", `{"connection":"c1"}`)
		for target, wantQuery := range map[string]url.Values{
			"rk-1001": {"cmd": {"pms_image_proxy"}, "rating_key": {"1001"}, "width": {"240"}, "height": {"360"}, "img_format": {"jpg"}, "fallback": {"poster"}},
			"rks-77":  {"cmd": {"pms_image_proxy"}, "rating_key": {"77"}, "width": {"300"}, "height": {"300"}, "img_format": {"jpg"}, "fallback": {"cover"}},
		} {
			u, err := New().ImageURL(c, target)
			if err != nil {
				t.Fatal(err)
			}
			if got, _, _ := strings.Cut(u.String(), "?"); got != "https://plex.example.com:8181"+strings.TrimSuffix(path, "/")+"/api/v2" {
				t.Errorf("%q %s: URL = %s", path, target, u)
			}
			if !reflect.DeepEqual(u.Query(), wantQuery) {
				t.Errorf("%q %s: query = %v, want %v", path, target, u.Query(), wantQuery)
			}
			// Nothing of the connection's query, and never the img parameter.
			if u.Query().Has("img") || u.Query().Has("apikey") || u.Fragment != "" || u.User != nil {
				t.Errorf("URL = %s", u)
			}
			if o, _ := integration.Origin(u); o != c.Connection.Origin {
				t.Errorf("origin %s, connection %s", o, c.Connection.Origin)
			}
		}
	}
	c := card(t, "tautulli.activity", "http://plex.lan:8181", `{"connection":"c1"}`)
	for _, bad := range []string{"", "rk-", "rk-0", "rk-01", "rk-12345678901", "rk-1/../2", "rk-1&img=http://evil", "rk-1 ", "RK-1", "rkx-1",
		"1001", "card-image:rk-1", "rk--1", "rk-1?x", "../../etc/passwd"} {
		if u, err := New().ImageURL(c, bad); err == nil {
			t.Errorf("target %q accepted: %s", bad, u)
		}
	}
	if _, err := New().ImageURL(integration.Card{}, "rk-1"); err == nil {
		t.Error("a card without a connection got a URL")
	}
}

func TestEveryCoverIsArtwork(t *testing.T) {
	var _ integration.ArtworkImager = New()
	var _ integration.Imager = New()
	for _, target := range []string{"rk-1", "rks-1"} {
		if !New().ArtworkTarget(integration.Card{Type: "tautulli.activity"}, target) {
			t.Errorf("%s is not artwork", target)
		}
	}
}

// AC6, through the host: only targets of the last value are fetched, from
// pms_image_proxy, with the key in the header.
func TestImagesThroughTheHost(t *testing.T) {
	for _, path := range []string{"", "/tautulli"} {
		u := newUpstream(t)
		raw := u.srv.URL + path
		c := card(t, "tautulli.recently-added", raw, `{"connection":"c1"}`)
		now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
		reg, f := newFetcher(t, keyFor(t, raw), func() time.Time { return now })
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		image := func(target string) (integration.Image, *integration.ErrorInfo) { return f.Image(ctx, reg, c, target) }
		imageRequests := func() []request {
			var out []request
			for _, r := range u.requests() {
				if r.query.Get("cmd") == "pms_image_proxy" {
					out = append(out, r)
				}
			}
			return out
		}

		// Nothing is offered before the card has a value.
		if _, info := image("rk-1001"); info == nil || info.Code != integration.CodeNotFound {
			t.Fatalf("before a value: %+v", info)
		}
		if res, ok := f.Start(c).Wait(ctx); !ok || res.Error != nil {
			t.Fatalf("fetch: %+v %v", res, ok)
		}
		before := len(u.requests())

		// A target the value does not reference, or the pattern refuses:
		// not_found and no request.
		for _, target := range []string{"rk-9999", "rks-1001", "rk-1001&img=http://evil.example/x", "../../etc/passwd", "rk-01", ""} {
			if _, info := image(target); info == nil || info.Code != integration.CodeNotFound {
				t.Errorf("target %q: %+v", target, info)
			}
		}
		if len(u.requests()) != before {
			t.Fatalf("refused targets reached Tautulli: %+v", u.requests()[before:])
		}

		img, info := image("rk-1001")
		if info != nil || img.Type != "image/jpeg" || string(img.Body) != string(fixture(t, "cover.jpg")) {
			t.Fatalf("image = %s %d bytes, %+v", img.Type, len(img.Body), info)
		}
		reqs := imageRequests()
		if len(reqs) != 1 {
			t.Fatalf("image requests = %+v, want 1", reqs)
		}
		got := reqs[0]
		wantQuery := url.Values{"cmd": {"pms_image_proxy"}, "rating_key": {"1001"}, "width": {"240"}, "height": {"360"},
			"img_format": {"jpg"}, "fallback": {"poster"}}
		if got.method != http.MethodGet || got.path != path+"/api/v2" || got.key != testKey || !reflect.DeepEqual(got.query, wantQuery) {
			t.Errorf("request = %+v", got)
		}
		// The album is another target, square.
		if _, info := image("rks-3002"); info != nil {
			t.Fatalf("album cover: %+v", info)
		}
		if last := imageRequests()[1]; last.query.Get("width") != "300" || last.query.Get("fallback") != "cover" {
			t.Errorf("square request = %+v", last)
		}

		// Within the hour: no new request; after it, one.
		now = now.Add(59 * time.Minute)
		if _, info := image("rk-1001"); info != nil {
			t.Fatal(info)
		}
		if len(imageRequests()) != 2 {
			t.Fatalf("within the hour: %d image requests, want 2", len(imageRequests()))
		}
		now = now.Add(time.Minute)
		if _, info := image("rk-1001"); info != nil {
			t.Fatal(info)
		}
		if len(imageRequests()) != 3 {
			t.Fatalf("after the hour: %d image requests, want 3", len(imageRequests()))
		}
	}
}

// A history card has no covers: the route finds nothing to serve.
func TestHistoryOffersNoImages(t *testing.T) {
	u := newUpstream(t)
	c := card(t, "tautulli.history", u.srv.URL, `{"connection":"c1"}`)
	reg, f := newFetcher(t, keyFor(t, u.srv.URL), nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if res, ok := f.Start(c).Wait(ctx); !ok || res.Error != nil {
		t.Fatalf("fetch: %+v %v", res, ok)
	}
	n := len(u.requests())
	if _, info := f.Image(ctx, reg, c, "rk-1001"); info == nil || info.Code != integration.CodeNotFound {
		t.Errorf("image of a history card: %+v", info)
	}
	if len(u.requests()) != n {
		t.Error("a request was sent")
	}
}

// AC7: guests get sign_in_required and nothing is fetched for them.
func TestPrivateForGuests(t *testing.T) {
	m := New().Manifest()
	if !m.Private {
		t.Fatal("tautulli is not private")
	}
	for _, cs := range m.Cards {
		if !integration.PrivateCard(m, cs) {
			t.Errorf("%s is not private", cs.Type)
		}
	}
}
