package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/juanfranem/navidock/internal/integration"
)

// ADR 0064 Decision 7: a guest's values carry no card image references.
func TestGuestValueDropsCardImages(t *testing.T) {
	yt := "https://i.ytimg.com/vi/abcdefghijk/mqdefault.jpg"
	cases := []struct{ name, data, want string }{
		{
			name: "list, progress and posters items",
			data: `{"items":[{"title":"a","image":"card-image:4f1c","shape":"poster"},{"title":"b","image":"card-image:9a0b"}]}`,
			want: `{"items":[{"title":"a","shape":"poster"},{"title":"b"}]}`,
		},
		{
			name: "a YouTube thumbnail stays",
			data: `{"items":[{"title":"a","image":"` + yt + `"},{"title":"b","image":"card-image:x1"}]}`,
			want: `{"items":[{"title":"a","image":"` + yt + `"},{"title":"b"}]}`,
		},
		{
			name: "at any depth",
			data: `{"summary":{"name":"s","image":"card-image:a1"},"items":[{"title":"x","extra":[{"image":"card-image:a2"}]}]}`,
			want: `{"summary":{"name":"s"},"items":[{"title":"x","extra":[{}]}]}`,
		},
		{
			name: "an image view's target is not a reference",
			data: `{"target":"front","alt":"Front door"}`,
			want: `{"target":"front","alt":"Front door"}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := &integration.Value{Data: json.RawMessage(c.data)}
			before := string(in.Data)
			got := dropCardImages(in)
			assertJSONEqual(t, got.Data, c.want)
			if string(in.Data) != before {
				t.Errorf("input modified: %s", in.Data)
			}
		})
	}
}

// The references go once, before the per-connection rewrite, so a card with no
// connection, or one whose origin has no host, loses them too; the stat stays.
func TestGuestsGetNoCardImagesWithoutAConnection(t *testing.T) {
	in := &integration.Value{
		Stat: &integration.Stat{Label: "x", Value: "1"},
		Data: json.RawMessage(`{"items":[{"title":"a","image":"card-image:a1"}]}`),
	}
	out := dropCardImages(in)
	assertJSONEqual(t, out.Data, `{"items":[{"title":"a"}]}`)
	if out.Stat == nil || out.Stat.Value != "1" {
		t.Errorf("stat lost: %+v", out.Stat)
	}
	// An empty origin makes guestValue return its input untouched: the
	// references must already be gone.
	out = guestValue(out, "", "")
	assertJSONEqual(t, out.Data, `{"items":[{"title":"a"}]}`)
	if dropCardImages(nil) != nil {
		t.Error("nil value not kept")
	}
}

// The image route and the guest rewrite together (ADR 0061 Q4 = A): guests
// get the cards without covers and cannot reach the route; signed-in users
// keep the references and the images; with login off everyone does.
func TestGuestsGetNoCoversButSignedInUsersDo(t *testing.T) {
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write(testJPEG)
	}))
	defer up.Close()
	const image = "/api/cards/evts/image?target=evt-1"
	hasRef := func(t *testing.T, h http.Handler) bool {
		t.Helper()
		res := do(t, h, http.MethodGet, "/api/values?cards=evts")
		var got map[string]integration.Result
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &got) != nil || got["evts"].Value == nil {
			t.Fatalf("values: %d %s", res.Code, res.Body)
		}
		var d struct {
			Items []struct{ Title, Image string }
		}
		if err := json.Unmarshal(got["evts"].Value.Data, &d); err != nil || len(d.Items) != 1 || d.Items[0].Title != "person" {
			t.Fatalf("data %s: %v", got["evts"].Value.Data, err)
		}
		return d.Items[0].Image == "card-image:evt-1"
	}

	gate := &fakeGate{deny: map[Access]bool{AccessWrite: true}}
	h, _ := camServerWith(t, camFake{public: true}, up.URL, gate)
	if hasRef(t, h) {
		t.Error("a guest got a card image reference")
	}
	if res := do(t, h, http.MethodGet, image); res.Code != http.StatusUnauthorized {
		t.Errorf("guest image route: %d, want 401", res.Code)
	}
	if hits.Load() != 0 {
		t.Errorf("a guest reached the upstream: %d requests", hits.Load())
	}
	// The cached value is untouched: a signed-in caller right after gets the
	// reference, and the route serves its target.
	gate.deny = nil
	if !hasRef(t, h) {
		t.Error("signed-in user lost the card image reference")
	}
	if res := do(t, h, http.MethodGet, image); res.Code != http.StatusOK || res.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("signed-in image route: %d %s", res.Code, res.Body)
	}

	// Login off: no gate, everyone has write access.
	open, _ := camServerWith(t, camFake{public: true}, up.URL, nil)
	if !hasRef(t, open) {
		t.Error("with login off the reference is dropped")
	}
	if res := do(t, open, http.MethodGet, image); res.Code != http.StatusOK {
		t.Errorf("login off image route: %d", res.Code)
	}
}
