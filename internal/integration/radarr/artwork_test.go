package radarr

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/arr"
)

// coverKeys matches the image and shape keys of an item in a marshalled value.
var coverKeys = regexp.MustCompile(`,"(image|shape)":"[^"]*"`)

func valueOf(data string) *integration.Value { return &integration.Value{Data: json.RawMessage(data)} }

// AC2: with covers off the value has no image key at all; saved cards without
// the option behave as on.
func TestCoversOption(t *testing.T) {
	u := newUpstream(t)
	for _, typ := range []string{"radarr.queue", "radarr.calendar"} {
		on, err := direct(t, card(t, typ, u.srv.URL, `{"connection":"c1","covers":true}`))
		if err != nil {
			t.Fatal(err)
		}
		saved, err := direct(t, card(t, typ, u.srv.URL, `{"connection":"c1"}`))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(on.Data), `"image":"card-image:movie-`) || string(saved.Data) != string(on.Data) {
			t.Errorf("%s: covers on = %s\nsaved card = %s", typ, on.Data, saved.Data)
		}
		off, err := direct(t, card(t, typ, u.srv.URL, `{"connection":"c1","covers":false}`))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(off.Data), `"image"`) || strings.Contains(string(off.Data), `"shape"`) {
			t.Errorf("%s: covers off still has images: %s", typ, off.Data)
		}
		// Only the cover differs.
		if stripped := coverKeys.ReplaceAllString(string(on.Data), ""); stripped != string(off.Data) {
			t.Errorf("%s: covers off changed more than the covers:\n%s\n%s", typ, stripped, off.Data)
		}
	}
}

func TestCoverManifest(t *testing.T) {
	m := New().Manifest()
	if m.Version != "1.1.0" {
		t.Errorf("version = %s", m.Version)
	}
	for _, c := range m.Cards {
		var covers *integration.Field
		for i, f := range c.Fields {
			if f.Key == "covers" {
				covers = &c.Fields[i]
			}
		}
		want := c.Type == "radarr.queue" || c.Type == "radarr.calendar"
		if (covers != nil) != want {
			t.Errorf("%s: covers option = %v, want %v", c.Type, covers != nil, want)
		}
		if covers != nil && (covers.Type != integration.FieldBoolean || string(covers.Default) != "true") {
			t.Errorf("%s: covers = %+v", c.Type, covers)
		}
	}
	for _, lang := range []string{"en", "es"} {
		for _, k := range []string{"covers", "coversHelp", "wanted", "wantedHelp", "disk", "diskHelp", "missing", "cutoffUnmet"} {
			if strings.TrimSpace(m.I18n[lang][k]) == "" {
				t.Errorf("%s: no text for %q", lang, k)
			}
		}
	}
	if m.I18n["en"]["wanted"] != "Radarr: wanted" || m.I18n["en"]["disk"] != "Radarr: disk space" || m.I18n["es"]["cutoffUnmet"] != "Calidad por mejorar" {
		t.Errorf("texts = %q %q %q", m.I18n["en"]["wanted"], m.I18n["en"]["disk"], m.I18n["es"]["cutoffUnmet"])
	}
	if c := m.Cards[3]; c.Type != "radarr.wanted" || c.W != 2 || c.H != 1 {
		t.Errorf("wanted = %+v", c)
	}
}

// AC3: only the movie the last value references are targets.
func TestImageTargets(t *testing.T) {
	value := valueOf(`{"items":[{"title":"a","image":"card-image:movie-1"},{"title":"b"},{"title":"c","image":"card-image:movie-20"},` +
		`{"title":"x","image":"card-image:series-3"},{"title":"y","image":"card-image:movie-0"},{"title":"z","image":"card-image:movie-1/../2"}]}`)
	for _, tt := range []struct {
		typ  string
		last *integration.Value
		want []string
	}{
		{"radarr.queue", value, []string{"movie-1", "movie-20"}},
		{"radarr.calendar", value, []string{"movie-1", "movie-20"}},
		{"radarr.health", value, nil},
		{"radarr.wanted", value, nil},
		{"radarr.disk", value, nil},
		{"radarr.other", value, nil},
		{"radarr.queue", nil, nil},
	} {
		if got := New().ImageTargets(integration.Card{Type: tt.typ}, tt.last); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: targets = %v, want %v", tt.typ, got, tt.want)
		}
	}
}

func TestImageURL(t *testing.T) {
	for _, path := range []string{"", "/radarr", "/radarr/"} {
		c := card(t, "radarr.queue", "https://tv.example.com:8989"+path+"?x=1#y", `{"connection":"c1"}`)
		u, err := New().ImageURL(c, "movie-12")
		if err != nil {
			t.Fatal(err)
		}
		want := "https://tv.example.com:8989" + strings.TrimSuffix(path, "/") + "/api/v3/mediacover/12/poster-500.jpg"
		if u.String() != want {
			t.Errorf("%q: URL = %s, want %s", path, u, want)
		}
		if o, _ := integration.Origin(u); o != c.Connection.Origin {
			t.Errorf("origin %s, connection %s", o, c.Connection.Origin)
		}
	}
	c := card(t, "radarr.queue", "http://tv.lan:8989", `{"connection":"c1"}`)
	for _, bad := range []string{"", "movie-", "movie-0", "movie-012", "movie-10000000000", "series-1", "album-1", "12",
		"movie-1/../x", "movie-1?x=1", "Series-1", "card-image:movie-1"} {
		if u, err := New().ImageURL(c, bad); err == nil {
			t.Errorf("target %q accepted: %s", bad, u)
		}
	}
	if _, err := New().ImageURL(integration.Card{}, "movie-1"); err == nil {
		t.Error("a card without a connection got a URL")
	}
	var _ integration.Imager = New()
	var _ integration.ArtworkImager = New()
	if !New().ArtworkTarget(integration.Card{Type: "radarr.queue"}, "movie-1") {
		t.Error("a poster is not artwork")
	}
}

// AC3 and AC5, through the host: only referenced posters are fetched, from
// Radarr's own mediacover path with the key, once an hour; the remote image
// server named by the fixtures is never asked.
func TestPostersThroughTheHost(t *testing.T) {
	for _, path := range []string{"", "/radarr"} {
		u := newUpstream(t)
		raw := u.srv.URL + path
		now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
		reg, err := integration.NewRegistry(New())
		if err != nil {
			t.Fatal(err)
		}
		f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
			UserAgent: "NaviDock/test", Secrets: keyFor(t, u.srv.URL), Now: func() time.Time { return now },
		})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		queue := card(t, "radarr.queue", raw, `{"connection":"c1"}`)
		image := func(c integration.Card, target string) (integration.Image, *integration.ErrorInfo) {
			return f.Image(ctx, reg, c, target)
		}
		posterRequests := func() []request {
			var out []request
			for _, r := range u.requests() {
				if strings.Contains(r.path, "/mediacover/") {
					out = append(out, r)
				}
			}
			return out
		}

		// Nothing is offered before the card has a value.
		if _, info := image(queue, "movie-1"); info == nil || info.Code != integration.CodeNotFound {
			t.Fatalf("before a value: %+v", info)
		}
		if res, ok := f.Start(queue).Wait(ctx); !ok || res.Error != nil {
			t.Fatalf("fetch: %+v %v", res, ok)
		}
		before := len(u.requests())

		// A target the value does not reference: not_found, no request.
		for _, target := range []string{"movie-99", "movie-1/../x", "series-1", "movie-0", "../../etc/passwd"} {
			if _, info := image(queue, target); info == nil || info.Code != integration.CodeNotFound {
				t.Errorf("target %q: %+v", target, info)
			}
		}
		if len(u.requests()) != before {
			t.Fatalf("refused targets reached Radarr: %+v", u.requests()[before:])
		}

		img, info := image(queue, "movie-1")
		if info != nil || img.Type != "image/jpeg" || string(img.Body) != string(testJPEG) {
			t.Fatalf("image = %s %q, %+v", img.Type, img.Body, info)
		}
		reqs := posterRequests()
		if len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != path+"/api/v3/mediacover/1/poster-500.jpg" ||
			reqs[0].key != testKey || !reflect.DeepEqual(reqs[0].query, url.Values{}) {
			t.Fatalf("poster requests = %+v", reqs)
		}

		// Within the hour: no new request; after it, one.
		now = now.Add(59 * time.Minute)
		if _, info := image(queue, "movie-1"); info != nil || len(posterRequests()) != 1 {
			t.Fatalf("within the hour: %+v, %d requests", info, len(posterRequests()))
		}
		now = now.Add(time.Minute)
		if _, info := image(queue, "movie-1"); info != nil || len(posterRequests()) != 2 {
			t.Fatalf("after the hour: %+v, %d requests", info, len(posterRequests()))
		}

		// The calendar's posters are served the same way.
		cal := card(t, "radarr.calendar", raw, `{"connection":"c1"}`)
		if res, ok := f.Start(cal).Wait(ctx); !ok || res.Error != nil {
			t.Fatalf("calendar: %+v %v", res, ok)
		}
		if _, info := image(cal, "movie-5"); info != nil {
			t.Fatalf("calendar poster: %+v", info)
		}

		// Q5 = A: no card value carries an address the app reported, and the
		// remote image server was never asked.
		for _, c := range []integration.Card{queue, cal} {
			v, err := direct(t, c)
			if err != nil {
				t.Fatal(err)
			}
			if s := string(v.Data); strings.Contains(s, u.remote.URL) || strings.Contains(s, "remoteUrl") || strings.Contains(s, "MediaCover") ||
				strings.Contains(s, ".jpg") {
				t.Errorf("%s: value carries an image address: %s", c.Type, s)
			}
		}
		if n := u.remoteAsked.Load(); n != 0 {
			t.Errorf("the remote image server got %d requests", n)
		}
	}
}

// AC3: a card that offers no covers serves none.
func TestOtherCardsOfferNoImages(t *testing.T) {
	u := newUpstream(t)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: keyFor(t, u.srv.URL)})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, typ := range []string{"radarr.health", "radarr.wanted", "radarr.disk"} {
		c := card(t, typ, u.srv.URL, `{"connection":"c1"}`)
		if res, ok := f.Start(c).Wait(ctx); !ok || res.Error != nil {
			t.Fatalf("%s: %+v %v", typ, res, ok)
		}
		n := len(u.requests())
		if _, info := f.Image(ctx, reg, c, "movie-1"); info == nil || info.Code != integration.CodeNotFound {
			t.Errorf("%s: image = %+v", typ, info)
		}
		if len(u.requests()) != n {
			t.Errorf("%s: a request was sent", typ)
		}
	}
}

// AC6: the wanted card.
func TestWanted(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "radarr.wanted", u.srv.URL+"/radarr", `{"connection":"c1"}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	reqs := u.requests()
	if len(reqs) != 2 || reqs[0].path != "/radarr/api/v3/wanted/missing" || reqs[1].path != "/radarr/api/v3/wanted/cutoff" {
		t.Fatalf("requests = %+v", reqs)
	}
	for _, q := range reqs {
		if q.method != http.MethodGet || q.key != testKey || q.query.Get("page") != "1" || q.query.Get("pageSize") != "1" || q.query.Get("monitored") != "true" {
			t.Errorf("request = %+v", q)
		}
	}
	if r.Value.Stat == nil || r.Value.Stat.Value != "1234" {
		t.Errorf("stat = %+v", r.Value.Stat)
	}
	var d integration.CountsData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	base := u.srv.URL + "/radarr"
	want := []integration.CountItem{
		{LabelKey: "missing", Value: 1234, URL: base + "/wanted/missing"},
		{LabelKey: "cutoffUnmet", Value: 56, URL: base + "/wanted/cutoffunmet"},
	}
	if !reflect.DeepEqual(d.Items, want) {
		t.Errorf("items = %+v", d.Items)
	}
	sameAsChecked(t, card(t, "radarr.wanted", u.srv.URL+"/radarr", `{"connection":"c1"}`), r.Value)
}

// AC7: the disk space card; Radarr's root folders have no total, so diskspace
// is read once.
func TestDisk(t *testing.T) {
	u := newUpstream(t)
	r := fetch(t, card(t, "radarr.disk", u.srv.URL, `{"connection":"c1"}`), keyFor(t, u.srv.URL))
	if r.Error != nil || r.Value == nil {
		t.Fatalf("result = %+v", r)
	}
	if reqs := u.requests(); len(reqs) != 2 || reqs[0].path != "/api/v3/rootfolder" || reqs[1].path != "/api/v3/diskspace" {
		t.Fatalf("requests = %+v", reqs)
	}
	if r.Value.Stat != nil {
		t.Errorf("stat = %+v", r.Value.Stat)
	}
	var d integration.StatusData
	if err := json.Unmarshal(r.Value.Data, &d); err != nil {
		t.Fatal(err)
	}
	const gib = 1 << 30
	states := []string{}
	for _, it := range d.Items {
		states = append(states, it.Name+"="+it.State)
	}
	want := []string{"/data/movies=ok", "/data2/movies=ok", "/database=ok", `D:\Media\Films=warning`, `d:\Music=ok`,
		`\\nas\share\tv=ok`, "relative/path=ok", `E:\Gone=error`}
	if !reflect.DeepEqual(states, want) {
		t.Errorf("rows = %v, want %v", states, want)
	}
	if u := d.Items[0].Usage; u == nil || u.Used != 600*gib || u.Total != 2000*gib {
		t.Errorf("usage = %+v", u)
	}
	sameAsChecked(t, card(t, "radarr.disk", u.srv.URL, `{"connection":"c1"}`), r.Value)
}

// arr.Description and the calendar mapping carry the shape only with an image.
func TestNoSeriesIDNoCover(t *testing.T) {
	raw := json.RawMessage(`{"movie":{"title":"S","titleSlug":"s"},"movieId":0}`)
	if d := describe(raw, nil); d.Image != "" || d.Shape != "" {
		t.Errorf("description = %+v", d)
	}
	start := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	items, err := CalendarItems([]json.RawMessage{json.RawMessage(
		`{"id":"12","title":"S","inCinemas":"2026-12-09T00:00:00Z"}`)}, nil, "any", start, start.Add(48*time.Hour))
	if err != nil || len(items) != 1 || items[0].Image != "" || items[0].Shape != "" {
		t.Errorf("items = %+v, %v", items, err)
	}
	var _ arr.ListItem = items[0]
}
