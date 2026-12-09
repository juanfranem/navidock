package jellyfin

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

func postersCard(t *testing.T, rawURL, options string) integration.Card {
	t.Helper()
	c := card(t, rawURL, options)
	c.Type = "jellyfin.latest-posters"
	return c
}

func postersOf(t *testing.T, v integration.Value) []posterItem {
	t.Helper()
	var d posterData
	if err := json.Unmarshal(v.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Items
}

// AC5: the card of the covers grid.
func TestPostersManifest(t *testing.T) {
	m := New().Manifest()
	spec := m.Cards[1]
	if spec.Type != "jellyfin.latest-posters" || spec.LabelKey != "latestPosters" || spec.View != "posters" || spec.Stat ||
		spec.TTL != 10*time.Minute || spec.W != 4 || spec.H != 4 {
		t.Errorf("card = %+v", spec)
	}
	// The same fields as jellyfin.latest, but 12 items by default.
	want := append([]integration.Field(nil), m.Cards[0].Fields...)
	want[2].Default = json.RawMessage("12")
	if !reflect.DeepEqual(spec.Fields, want) {
		t.Errorf("fields differ from jellyfin.latest:\n%+v\n%+v", spec.Fields, want)
	}
	if string(m.Cards[0].Fields[2].Default) != "10" {
		t.Errorf("jellyfin.latest default limit = %s, must stay 10", m.Cards[0].Fields[2].Default)
	}
	for _, loc := range []string{"en", "es"} {
		if m.I18n[loc]["latestPosters"] == "" {
			t.Errorf("%s: no latestPosters", loc)
		}
	}
	if m.Cards[0].View != "list" {
		t.Errorf("jellyfin.latest view = %s, must stay a list", m.Cards[0].View)
	}
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := reg.Lookup("jellyfin.latest-posters"); !ok {
		t.Error("card not registered")
	}
	for _, tt := range []struct {
		opts string
		ok   bool
	}{
		{`{"connection":"c1"}`, true},
		{`{"connection":"c1","kind":"movies","limit":20}`, true},
		{`{"connection":"c1","kind":"books"}`, false},
		{`{"connection":"c1","limit":21}`, false},
		{`{"kind":"all"}`, false},
	} {
		if got := integration.CheckCardOptions(spec, New(), json.RawMessage(tt.opts), "o"); (len(got) == 0) != tt.ok {
			t.Errorf("%s: problems = %v, want ok %v", tt.opts, got, tt.ok)
		}
	}
}

// AC5: the request of jellyfin.latest plus the image tags of the primary image.
func TestPostersRequest(t *testing.T) {
	for _, path := range []string{"", "/jellyfin"} {
		u := newUpstream(t)
		raw := u.srv.URL + path
		r := fetchThroughHost(t, postersCard(t, raw, `{"connection":"c1","kind":"movies","limit":3}`), keyFor(t, raw))
		if r.Error != nil || r.Value == nil {
			t.Fatalf("result = %+v", r)
		}
		reqs := u.requests()
		if len(reqs) != 1 {
			t.Fatalf("requests = %+v, want 1", reqs)
		}
		want := url.Values{
			"recursive": {"true"}, "sortBy": {"DateCreated"}, "sortOrder": {"Descending"}, "isMissing": {"false"},
			"fields": {"DateCreated"}, "enableTotalRecordCount": {"false"},
			"includeItemTypes": {"Movie"}, "limit": {"3"},
			"enableImageTypes": {"Primary"}, "imageTypeLimit": {"1"},
		}
		got := reqs[0]
		if got.method != http.MethodGet || got.path != path+"/Items" || got.auth != wantAuth || got.accept != "application/json" ||
			!reflect.DeepEqual(got.query, want) {
			t.Errorf("request = %+v", got)
		}
	}
}

// A card saved without a limit asks for 12 items, not 10.
func TestPostersDefaultLimit(t *testing.T) {
	u := newUpstream(t)
	if _, err := New().Fetch(context.Background(), postersCard(t, u.srv.URL, `{"connection":"c1"}`), env()); err != nil {
		t.Fatal(err)
	}
	if got := u.requests()[0].query.Get("limit"); got != "12" {
		t.Errorf("limit = %q, want 12", got)
	}
}

// AC5: movie, episode (the series' poster), album (square) and the rest.
func TestPostersMapping(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), postersCard(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	got := postersOf(t, v)
	for i := range got {
		got[i].URL = "" // links: as jellyfin.latest, TestLinks
	}
	want := []posterItem{
		{Title: "The Lantern Keeper", Subtitle: "2025", Time: "2026-12-06T21:15:42Z", Shape: "poster",
			Image: "card-image:a1b2c3d4e5f60718293a4b5c6d7e8f90"},
		{Title: "Harbor Lights", Subtitle: "S02E05 · The Fog Bell", Time: "2026-12-06T20:00:00Z", Shape: "poster",
			Image: "card-image:11111111111111111111111111111111"}, // the series, not the episode
		{Title: "Harbor Lights", Subtitle: "Behind the Lights", Time: "2026-12-05T10:30:00Z", Shape: "poster"}, // no SeriesId
		{Title: "Quiet Tides", Subtitle: "The Paper Moons", Time: "2026-12-04T07:00:00Z", Shape: "square",
			Image: "card-image:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}, // id normalised to lower case
		{Title: "Lantern Collection"}, // a BoxSet: no cover, no shape
		// the item without a name is skipped
		{Title: "Paper Planets", Time: "2026-12-02T12:00:00Z", Shape: "poster"}, // not an id: no image
	}
	if !reflect.DeepEqual(got, want) {
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(want)
		t.Errorf("items =\n%s\nwant\n%s", gj, wj)
	}
	checked, err := integration.CheckValue("posters", false, v)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	if string(checked.Data) != string(v.Data) {
		t.Errorf("CheckValue changed the value:\n%s\n%s", v.Data, checked.Data)
	}

	// Titles, subtitles, times and links are those of jellyfin.latest.
	list, err := New().Fetch(context.Background(), card(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	full, lst := postersOf(t, v), listOf(t, list)
	if len(full) != len(lst) {
		t.Fatalf("%d posters, %d list items", len(full), len(lst))
	}
	for i := range lst {
		if full[i].Title != lst[i].Title || full[i].Subtitle != lst[i].Source || full[i].Time != lst[i].Time || full[i].URL != lst[i].URL {
			t.Errorf("item %d: %+v vs %+v", i, full[i], lst[i])
		}
	}

	v, err = New().Fetch(context.Background(), postersCard(t, u.srv.URL, `{"connection":"c1","limit":2}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if got := postersOf(t, v); len(got) != 2 {
		t.Errorf("limit 2: %d items", len(got))
	}
}

// jellyfin.latest never mentions images: its value is the same as before.
func TestLatestHasNoCovers(t *testing.T) {
	u := newUpstream(t)
	v, err := New().Fetch(context.Background(), card(t, u.srv.URL, `{"connection":"c1"}`), env())
	if err != nil {
		t.Fatal(err)
	}
	if s := string(v.Data); strings.Contains(s, "image") || strings.Contains(s, "shape") {
		t.Errorf("jellyfin.latest value has images: %s", s)
	}
}

func TestPostersErrors(t *testing.T) {
	for _, tt := range append(errorCases, errCase{"no Items array", http.StatusOK, "items-no-array.json", nil, integration.CodeInvalidResponse, 0}) {
		t.Run(tt.name, func(t *testing.T) {
			u := newUpstream(t)
			u.set(func(u *upstream) { u.status, u.items, u.body = tt.status, tt.fixture, tt.body })
			_, err := New().Fetch(context.Background(), postersCard(t, u.srv.URL, `{"connection":"c1"}`), env())
			if c, s := code(err); c != tt.code || s != tt.upCode {
				t.Errorf("err = %v (%s %d), want %s %d", err, c, s, tt.code, tt.upCode)
			}
		})
	}
}

func TestCover(t *testing.T) {
	tag := map[string]string{"Primary": "t"}
	tests := []struct {
		name       string
		in         item
		wantTarget string
		wantShape  string
	}{
		{"movie", item{Type: "Movie", ID: "A1B2C3D4E5F60718293A4B5C6D7E8F90", ImageTags: tag}, "a1b2c3d4e5f60718293a4b5c6d7e8f90", "poster"},
		{"movie, UUID form", item{Type: "Movie", ID: "3F2504E0-4F89-11D3-9A0C-0305E82C3301", ImageTags: tag}, "3f2504e04f8911d39a0c0305e82c3301", "poster"},
		{"movie without a tag", item{Type: "Movie", ID: "a1b2c3d4e5f60718293a4b5c6d7e8f90"}, "", "poster"},
		{"movie with another image type only", item{Type: "Movie", ID: "a1b2c3d4e5f60718293a4b5c6d7e8f90", ImageTags: map[string]string{"Thumb": "t"}}, "", "poster"},
		{"movie with an empty tag", item{Type: "Movie", ID: "a1b2c3d4e5f60718293a4b5c6d7e8f90", ImageTags: map[string]string{"Primary": ""}}, "", "poster"},
		{"movie with a bad id", item{Type: "Movie", ID: "../../evil", ImageTags: tag}, "", "poster"},
		{"movie with a short id", item{Type: "Movie", ID: "a1b2c3", ImageTags: tag}, "", "poster"},
		{"episode: the series", item{Type: "Episode", ID: "0123456789abcdef0123456789abcdef", ImageTags: tag,
			SeriesID: "11111111111111111111111111111111", SeriesPrimaryImageTag: "s"}, "11111111111111111111111111111111", "poster"},
		{"episode without the series tag", item{Type: "Episode", ID: "0123456789abcdef0123456789abcdef", ImageTags: tag,
			SeriesID: "11111111111111111111111111111111"}, "", "poster"},
		{"episode without the series id", item{Type: "Episode", SeriesPrimaryImageTag: "s"}, "", "poster"},
		{"album", item{Type: "MusicAlbum", ID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", ImageTags: tag}, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "square"},
		{"track: the album", item{Type: "Audio", ID: "cccccccccccccccccccccccccccccccc", ImageTags: tag,
			AlbumID: "9F1C2D3E-4A5B-6C7D-8E9F-0A1B2C3D4E5F", AlbumPrimaryImageTag: "a"}, "9f1c2d3e4a5b6c7d8e9f0a1b2c3d4e5f", "square"},
		{"track without the album tag", item{Type: "Audio", ID: "cccccccccccccccccccccccccccccccc", ImageTags: tag,
			AlbumID: "9f1c2d3e4a5b6c7d8e9f0a1b2c3d4e5f"}, "", "square"},
		{"other type", item{Type: "BoxSet", ID: "cccccccccccccccccccccccccccccccc", ImageTags: tag}, "", ""},
	}
	for _, tt := range tests {
		target, shape := cover(tt.in)
		if target != tt.wantTarget || shape != tt.wantShape {
			t.Errorf("%s: cover = %q %q, want %q %q", tt.name, target, shape, tt.wantTarget, tt.wantShape)
		}
		if target != "" && !imageTarget.MatchString(target) {
			t.Errorf("%s: target %q is not an image target", tt.name, target)
		}
	}
}

func valueOf(data string) *integration.Value { return &integration.Value{Data: json.RawMessage(data)} }

// AC7: the targets are those the last value references and the pattern allows.
func TestImageTargets(t *testing.T) {
	const a, b = "a1b2c3d4e5f60718293a4b5c6d7e8f90", "11111111111111111111111111111111"
	value := valueOf(`{"items":[{"title":"x","image":"card-image:` + a + `"},{"title":"y"},` +
		`{"title":"z","image":"card-image:` + b + `"},{"title":"dup","image":"card-image:` + a + `"},` +
		`{"title":"upper","image":"card-image:A1B2C3D4E5F60718293A4B5C6D7E8F90"},` +
		`{"title":"short","image":"card-image:abc"},{"title":"path","image":"card-image:../../x"},` +
		`{"title":"remote","image":"https://x.example/a.jpg"},{"title":"yt","image":"https://i.ytimg.com/vi/abcdefghijk/mqdefault.jpg"}]}`)
	tests := []struct {
		name, cardType string
		last           *integration.Value
		want           []string
	}{
		{"posters", "jellyfin.latest-posters", value, []string{a, b}},
		{"now playing", "jellyfin.now-playing", value, []string{a, b}},
		{"no value yet", "jellyfin.latest-posters", nil, nil},
		{"a text list has no covers", "jellyfin.latest", value, nil},
		{"libraries have no covers", "jellyfin.libraries", value, nil},
		{"unknown type", "jellyfin.other", value, nil},
		{"not JSON", "jellyfin.latest-posters", valueOf(`[`), nil},
		{"no items", "jellyfin.latest-posters", valueOf(`{}`), nil},
	}
	for _, tt := range tests {
		c := integration.Card{Type: tt.cardType}
		if got := New().ImageTargets(c, tt.last); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: targets = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestImageURL(t *testing.T) {
	const id = "a1b2c3d4e5f60718293a4b5c6d7e8f90"
	for _, path := range []string{"", "/jellyfin", "/jellyfin/"} {
		c := card(t, "https://media.example.com:8920"+path+"?x=1#y", `{"connection":"c1"}`)
		u, err := New().ImageURL(c, id)
		if err != nil {
			t.Fatal(err)
		}
		want := "https://media.example.com:8920" + strings.TrimSuffix(path, "/") + "/Items/" + id + "/Images/Primary?maxHeight=360&quality=85"
		if u.String() != want {
			t.Errorf("%q: URL = %s, want %s", path, u, want)
		}
		if o, _ := integration.Origin(u); o != c.Connection.Origin {
			t.Errorf("%q: origin %s, connection %s", path, o, c.Connection.Origin)
		}
	}
	c := card(t, "http://media.lan:8096", `{"connection":"c1"}`)
	for _, bad := range []string{"", "abc", strings.ToUpper(id), id + "0", "../../etc/passwd", id[:30] + "/x", id[:31] + "?", "card-image:" + id} {
		if u, err := New().ImageURL(c, bad); err == nil {
			t.Errorf("target %q accepted: %s", bad, u)
		}
	}
	if _, err := New().ImageURL(integration.Card{}, id); err == nil {
		t.Error("a card without a connection got a URL")
	}
}

func TestEveryCoverIsArtwork(t *testing.T) {
	var _ integration.ArtworkImager = New()
	var _ integration.Imager = New()
	if !New().ArtworkTarget(integration.Card{Type: "jellyfin.now-playing"}, "a1b2c3d4e5f60718293a4b5c6d7e8f90") {
		t.Error("a cover is not artwork")
	}
}

// AC7, through the host: only targets of the last value are fetched, from
// Jellyfin's image endpoint, with the key and the size, once an hour.
func TestImagesThroughTheHost(t *testing.T) {
	for _, path := range []string{"", "/jellyfin"} {
		u := newUpstream(t)
		raw := u.srv.URL + path
		c := postersCard(t, raw, `{"connection":"c1"}`)
		reg, err := integration.NewRegistry(New())
		if err != nil {
			t.Fatal(err)
		}
		now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
		f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{
			UserAgent: "NaviDock/test", Secrets: keyFor(t, raw), Now: func() time.Time { return now },
		})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		image := func(target string) (integration.Image, *integration.ErrorInfo) { return f.Image(ctx, reg, c, target) }
		imageRequests := func() []request {
			var out []request
			for _, r := range u.requests() {
				if strings.Contains(r.path, "/Images/") {
					out = append(out, r)
				}
			}
			return out
		}

		const movie = "a1b2c3d4e5f60718293a4b5c6d7e8f90"
		// Nothing is offered before the card has a value.
		if _, info := image(movie); info == nil || info.Code != integration.CodeNotFound {
			t.Fatalf("before a value: %+v", info)
		}
		if res, ok := f.Start(c).Wait(ctx); !ok || res.Error != nil {
			t.Fatalf("fetch: %+v %v", res, ok)
		}
		before := len(u.requests())

		// A target the value does not reference: not_found and no request.
		for _, target := range []string{"cccccccccccccccccccccccccccccccc", "../../etc/passwd", "a1b2c3d4e5f60718293a4b5c6d7e8f9"} {
			if _, info := image(target); info == nil || info.Code != integration.CodeNotFound {
				t.Errorf("target %q: %+v", target, info)
			}
		}
		if len(u.requests()) != before {
			t.Fatalf("refused targets reached Jellyfin: %+v", u.requests()[before:])
		}

		img, info := image(movie)
		if info != nil || img.Type != "image/jpeg" || string(img.Body) != string(testJPEG) {
			t.Fatalf("image = %s %q, %+v", img.Type, img.Body, info)
		}
		reqs := imageRequests()
		if len(reqs) != 1 {
			t.Fatalf("image requests = %+v, want 1", reqs)
		}
		got := reqs[0]
		if got.method != http.MethodGet || got.path != path+"/Items/"+movie+"/Images/Primary" || got.auth != wantAuth ||
			!reflect.DeepEqual(got.query, url.Values{"maxHeight": {"360"}, "quality": {"85"}}) {
			t.Errorf("request = %+v", got)
		}

		// The series' poster is another target; the album cover too.
		if _, info := image("11111111111111111111111111111111"); info != nil {
			t.Fatalf("series poster: %+v", info)
		}
		if _, info := image("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"); info != nil {
			t.Fatalf("album cover: %+v", info)
		}
		if len(imageRequests()) != 3 {
			t.Fatalf("image requests = %d, want 3", len(imageRequests()))
		}

		// Within the hour: no new request; after it, one.
		now = now.Add(59 * time.Minute)
		if _, info := image(movie); info != nil {
			t.Fatal(info)
		}
		if len(imageRequests()) != 3 {
			t.Fatalf("within the hour: %d image requests, want 3", len(imageRequests()))
		}
		now = now.Add(time.Minute)
		if _, info := image(movie); info != nil {
			t.Fatal(info)
		}
		if len(imageRequests()) != 4 {
			t.Fatalf("after the hour: %d image requests, want 4", len(imageRequests()))
		}
	}
}

// A text list has no covers: the route finds nothing to serve.
func TestLatestListOffersNoImages(t *testing.T) {
	u := newUpstream(t)
	c := card(t, u.srv.URL, `{"connection":"c1"}`)
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	f := integration.NewFetcher(integration.NewCatalog(reg), integration.FetcherOptions{UserAgent: "NaviDock/test", Secrets: keyFor(t, u.srv.URL)})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if res, ok := f.Start(c).Wait(ctx); !ok || res.Error != nil {
		t.Fatalf("fetch: %+v %v", res, ok)
	}
	n := len(u.requests())
	if _, info := f.Image(ctx, reg, c, "a1b2c3d4e5f60718293a4b5c6d7e8f90"); info == nil || info.Code != integration.CodeNotFound {
		t.Errorf("image of a text list: %+v", info)
	}
	if len(u.requests()) != n {
		t.Error("a request was sent")
	}
}
