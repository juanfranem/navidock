package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

var now = time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)

// Ids the test upstream answers in a special way (valid formats, invented).
const (
	id404      = "UCnavidockStatusCode404x"
	id429      = "UCnavidockStatusCode429x"
	id500      = "UCnavidockStatusCode500x"
	idHTML     = "UCnavidockHtmlResponse01"
	idNotAtom  = "UCnavidockNotAtomXml0001"
	idTooLarge = "UCnavidockTooLargeBody01"
	idUndated  = "UCnavidockUndatedEntry01"
	idBadIDs   = "UCnavidockBadVideoIds001"
)

const undatedFeed = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns:yt="http://www.youtube.com/xml/schemas/2015" xmlns="http://www.w3.org/2005/Atom">
 <title>Undated Corner</title>
 <entry><title>No date at all</title><link rel="alternate" href="https://www.youtube.com/watch?v=vidU0000001"/></entry>
 <entry><title>Shorts only in the query</title><link rel="alternate" href="https://www.youtube.com/watch?v=vidU0000002&amp;from=/shorts/x"/>
  <published>2026-01-01T00:00:00+00:00</published></entry>
</feed>
`

// badIDsFeed has links whose video id the thumbnail rule refuses (M7e).
const badIDsFeed = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
 <title>Odd Links</title>
 <entry><title>Ten characters</title><link rel="alternate" href="https://www.youtube.com/watch?v=vidB000001"/>
  <published>2026-12-07T10:00:00+00:00</published></entry>
 <entry><title>Odd host</title><link rel="alternate" href="https://videos.example/watch?v=vidB0000002"/>
  <published>2026-12-06T10:00:00+00:00</published></entry>
</feed>
`

func env() integration.Env {
	client := outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	return integration.Env{HTTP: client, UserAgent: "NaviDock-test", Now: func() time.Time { return now }}
}

// upstream is a fake www.youtube.com: it serves the fixtures by feed id and
// records every request and the peak number in flight.
type upstream struct {
	*httptest.Server
	mu       sync.Mutex
	requests []*http.Request
	running  atomic.Int32
	peak     atomic.Int32
	delay    time.Duration
	// off is another host, where the consent redirect of a handle page goes.
	off     *httptest.Server
	offHits atomic.Int32
}

func newUpstream(t *testing.T) *upstream {
	t.Helper()
	u := &upstream{}
	u.off = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		u.offHits.Add(1)
		b, _ := os.ReadFile("testdata/consent.html")
		_, _ = w.Write(b)
	}))
	t.Cleanup(u.off.Close)
	files := map[string]string{chanA: "channel.xml", chanB: "channel-b.xml", playlist: "playlist.xml", idHTML: "not-a-feed.html", idNotAtom: "not-atom.xml"}
	u.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := u.running.Add(1)
		for {
			p := u.peak.Load()
			if n <= p || u.peak.CompareAndSwap(p, n) {
				break
			}
		}
		u.mu.Lock()
		u.requests = append(u.requests, r)
		u.mu.Unlock()
		time.Sleep(u.delay)
		// Counted out before the answer is written: the client may start its
		// next request as soon as it has the body, before this handler returns.
		u.running.Add(-1)
		if strings.HasPrefix(r.URL.Path, "/@") {
			u.servePage(t, w, r)
			return
		}
		if r.URL.Path != "/feeds/videos.xml" {
			http.NotFound(w, r)
			return
		}
		id := r.URL.Query().Get("channel_id") + r.URL.Query().Get("playlist_id")
		switch id {
		case id404:
			http.NotFound(w, r)
			return
		case id429:
			w.WriteHeader(http.StatusTooManyRequests)
			return
		case id500:
			w.WriteHeader(http.StatusInternalServerError)
			return
		case idTooLarge:
			_, _ = w.Write([]byte(`<feed xmlns="http://www.w3.org/2005/Atom"><title>`))
			_, _ = w.Write([]byte(strings.Repeat("a", maxBodyBytes)))
			return
		case idUndated:
			_, _ = w.Write([]byte(undatedFeed))
			return
		case idBadIDs:
			_, _ = w.Write([]byte(badIDsFeed))
			return
		}
		name, ok := files[id]
		if !ok {
			if !strings.HasPrefix(id, "UCnavidockParallel") {
				http.NotFound(w, r)
				return
			}
			name = "channel.xml"
		}
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "text/xml; charset=UTF-8")
		_, _ = w.Write(b)
	}))
	t.Cleanup(u.Close)
	return u
}

func card(t *testing.T, opts map[string]any) integration.Card {
	t.Helper()
	b, err := json.Marshal(opts)
	if err != nil {
		t.Fatal(err)
	}
	return integration.Card{Type: "youtube.videos", Options: b}
}

func fetch(t *testing.T, u *upstream, opts map[string]any) (integration.Value, []listItem) {
	t.Helper()
	v, err := newWithBase(u.URL).Fetch(context.Background(), card(t, opts), env())
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	// What the host serves is what CheckValue keeps, unchanged.
	checked, err := integration.CheckValue("list", true, v)
	if err != nil {
		t.Fatalf("CheckValue: %v", err)
	}
	a, _ := json.Marshal(v)
	b, _ := json.Marshal(checked)
	if string(a) != string(b) {
		t.Fatalf("CheckValue changed the value:\n%s\n%s", a, b)
	}
	var data struct{ Items []listItem }
	if err := json.Unmarshal(v.Data, &data); err != nil {
		t.Fatal(err)
	}
	return v, data.Items
}

func titles(items []listItem) string {
	s := make([]string, len(items))
	for i, it := range items {
		s[i] = it.Title
	}
	return strings.Join(s, "|")
}

// assertCode checks err's code and returns its upstream status.
func assertCode(t *testing.T, err error, code string) int {
	t.Helper()
	var e *integration.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("err = %v, want code %s", err, code)
	}
	return e.Status
}

func TestNewUsesYouTube(t *testing.T) {
	if New().base != "https://www.youtube.com" {
		t.Fatalf("base = %q", New().base)
	}
}

// AC4: only GET /feeds/videos.xml with one query parameter, each feed once.
func TestRequests(t *testing.T) {
	u := newUpstream(t)
	fetch(t, u, map[string]any{"channels": []string{
		chanA,
		"https://www.youtube.com/channel/" + chanA + "/videos",
		"https://www.youtube.com/playlist?list=" + playlist,
		" https://m.youtube.com/feeds/videos.xml?channel_id=" + chanA + "&x=1",
		playlist,
	}})
	var got []string
	for _, r := range u.requests {
		if r.Method != http.MethodGet || r.URL.Path != "/feeds/videos.xml" || len(r.URL.Query()) != 1 {
			t.Errorf("request %s %s", r.Method, r.URL)
		}
		got = append(got, r.URL.RawQuery)
	}
	slices.Sort(got)
	want := []string{"channel_id=" + chanA, "playlist_id=" + playlist}
	if !slices.Equal(got, want) {
		t.Fatalf("queries = %v, want %v", got, want)
	}
}

func TestAtMostFourAtATime(t *testing.T) {
	u := newUpstream(t)
	u.delay = 20 * time.Millisecond
	channels := make([]string, 12)
	for i := range channels {
		channels[i] = fmt.Sprintf("UCnavidockParallel%06d", i)
	}
	fetch(t, u, map[string]any{"channels": channels})
	if len(u.requests) != 12 {
		t.Fatalf("%d requests", len(u.requests))
	}
	if p := u.peak.Load(); p > parallelFeeds {
		t.Fatalf("peak concurrency = %d", p)
	}
}

// feedRequests lists the feed queries the upstream got, sorted.
func (u *upstream) feedQueries() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	var got []string
	for _, r := range u.requests {
		if r.URL.Path == "/feeds/videos.xml" {
			got = append(got, r.URL.RawQuery)
		}
	}
	slices.Sort(got)
	return got
}

// M13d2 AC4: a handle becomes a channel feed; the page is read once and the
// feed once, even when the card names the same channel several ways.
func TestHandleBecomesAFeed(t *testing.T) {
	u := newUpstream(t)
	y := newWithBase(u.URL)
	v, err := y.Fetch(context.Background(), card(t, map[string]any{"channels": []string{"@Navidock"}, "hideShorts": false}), env())
	if err != nil {
		t.Fatal(err)
	}
	var data struct{ Items []listItem }
	if err := json.Unmarshal(v.Data, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Items) != 5 || data.Items[0].Title != "Building a tiny homelab" || v.Stat.Label != "Fictional Workshop" {
		t.Fatalf("items = %+v, stat = %+v", data.Items, v.Stat)
	}
	if got := u.feedQueries(); !slices.Equal(got, []string{"channel_id=" + chanA}) || len(u.pageRequests()) != 1 {
		t.Fatalf("feeds = %v, pages = %d", got, len(u.pageRequests()))
	}
	// A second fetch of the card sends only the feed request (AC3).
	if _, err := y.Fetch(context.Background(), card(t, map[string]any{"channels": []string{"@navidock"}}), env()); err != nil {
		t.Fatal(err)
	}
	if got := u.feedQueries(); len(got) != 2 || len(u.pageRequests()) != 1 {
		t.Fatalf("feeds = %v, pages = %d", got, len(u.pageRequests()))
	}
}

func TestHandleAndItsChannelAreOneFeed(t *testing.T) {
	u := newUpstream(t)
	fetch(t, u, map[string]any{"channels": []string{
		"@navidock", chanA, "https://www.youtube.com/@NAVIDOCK/videos", "@" + hExt, chanB, playlist,
	}})
	want := []string{"channel_id=" + chanA, "channel_id=" + chanB, "playlist_id=" + playlist}
	if got := u.feedQueries(); !slices.Equal(got, want) {
		t.Fatalf("feeds = %v, want %v", got, want)
	}
	if n := len(u.pageRequests()); n != 2 {
		t.Fatalf("%d page requests", n)
	}
}

// One failing handle does not hide the others; the first entry's error shows
// only when every entry fails.
func TestHandleErrors(t *testing.T) {
	u := newUpstream(t)
	_, items := fetch(t, u, map[string]any{"channels": []string{"@" + h404, "@" + hNone, chanB, "@" + h500}})
	if len(items) == 0 {
		t.Fatal("no items")
	}
	y := func(opts ...string) error {
		_, err := newWithBase(u.URL).Fetch(context.Background(), card(t, map[string]any{"channels": opts}), env())
		return err
	}
	if st := assertCode(t, y("@"+h404, id429), integration.CodeUpstreamStatus); st != 404 {
		t.Errorf("status = %d", st)
	}
	assertCode(t, y(id429, "@"+h404), integration.CodeUpstreamRateLimited)
	assertCode(t, y("@"+hNone, "@"+h404), integration.CodeInvalidResponse)
	assertCode(t, y("@"+hConsent), integration.CodeInvalidResponse)
	if n := u.offHits.Load(); n != 0 {
		t.Fatalf("the other host got %d requests", n)
	}
}

// Resolutions and feeds share the four slots.
func TestHandlesAtMostFourAtATime(t *testing.T) {
	u := newUpstream(t)
	u.delay = 20 * time.Millisecond
	channels := make([]string, 12)
	for i := range channels {
		channels[i] = fmt.Sprintf("@navidock-par%02d", i)
	}
	channels = append(channels, "UCnavidockParallel000001", "UCnavidockParallel000002")
	fetch(t, u, map[string]any{"channels": channels})
	if n := len(u.pageRequests()); n != 12 {
		t.Fatalf("%d page requests", n)
	}
	if p := u.peak.Load(); p > parallelFeeds || p < 2 {
		t.Fatalf("peak concurrency = %d", p)
	}
}

// A handle that resolves to a channel of the card does not make a second feed
// even when the channel id comes first.
func TestHandleAfterItsChannelID(t *testing.T) {
	u := newUpstream(t)
	fetch(t, u, map[string]any{"channels": []string{chanA, "@navidock"}})
	if got := u.feedQueries(); !slices.Equal(got, []string{"channel_id=" + chanA}) {
		t.Fatalf("feeds = %v", got)
	}
}

// AC5: one channel, every field; ordering is by published, not updated.
func TestChannelItems(t *testing.T) {
	u := newUpstream(t)
	_, items := fetch(t, u, map[string]any{"channels": []string{chanA}, "hideShorts": false})
	src := "Fictional Workshop"
	want := []listItem{
		{Title: "Building a tiny homelab", URL: "https://www.youtube.com/watch?v=vidA0000001", Image: thumb("vidA0000001"), Source: src, Time: "2026-12-07T10:00:00Z"},
		{Title: "Quick tip: label your cables", URL: "https://www.youtube.com/shorts/vidA0000002", Image: thumb("vidA0000002"), Source: src, Time: "2026-12-07T08:00:00Z"},
		{Title: "Rack rebuild, part 2", URL: "https://www.youtube.com/watch?v=vidA0000003", Image: thumb("vidA0000003"), Source: src, Time: "2026-12-05T12:00:00Z"},
		{Title: "Is this fan too loud?", URL: "https://www.youtube.com/shorts/vidA0000004", Image: thumb("vidA0000004"), Source: src, Time: "2026-12-04T09:00:00Z"},
		{Title: "Rack rebuild, part 1", URL: "https://www.youtube.com/watch?v=vidA0000005", Image: thumb("vidA0000005"), Source: src, Time: "2026-11-20T12:00:00Z"},
	}
	if !slices.Equal(items, want) {
		t.Fatalf("items:\n got %+v\nwant %+v", items, want)
	}
}

// thumb is the thumbnail URL the server builds for a video id (M7e).
func thumb(id string) string { return "https://i.ytimg.com/vi/" + id + "/mqdefault.jpg" }

// M7e AC2/AC3: the thumbnail comes from a validated video id in the link;
// anything else gives no image.
func TestThumbnail(t *testing.T) {
	tests := []struct{ link, want string }{
		{"https://www.youtube.com/watch?v=vidA0000001", thumb("vidA0000001")},
		{"https://youtube.com/watch?v=a-Z_09bcdEF&t=10", thumb("a-Z_09bcdEF")},
		{"http://m.youtube.com/watch?feature=x&v=vidA0000001", thumb("vidA0000001")},
		{"https://www.youtube.com/shorts/vidA0000002", thumb("vidA0000002")},
		{"https://WWW.YouTube.com/shorts/vidA0000002/", thumb("vidA0000002")},
		{"https://www.youtube.com/watch?v=vidA000001", ""},   // 10 characters
		{"https://www.youtube.com/watch?v=vidA00000001", ""}, // 12 characters
		{"https://www.youtube.com/watch?v=vidA%2E00001", ""}, // a dot
		{"https://www.youtube.com/watch?v=../../x/abcd", ""},
		{"https://www.youtube.com/shorts/vidA000000/2", ""},
		{"https://www.youtube.com/watch", ""},
		{"https://www.youtube.com/playlist?v=vidA0000001", ""},
		{"https://youtu.be/vidA0000001", ""},
		{"https://evil.example/watch?v=vidA0000001", ""},
		{"https://www.youtube.com.evil.example/watch?v=vidA0000001", ""},
		{"https://user@www.youtube.com/watch?v=vidA0000001", ""},
		{"https://www.youtube.com:8443/watch?v=vidA0000001", ""},
		{"ftp://www.youtube.com/watch?v=vidA0000001", ""},
		{"", ""},
		{"%zz", ""},
	}
	for _, tt := range tests {
		if got := thumbnail(tt.link); got != tt.want {
			t.Errorf("thumbnail(%q) = %q, want %q", tt.link, got, tt.want)
		}
	}
}

// M7e AC3: an item whose link has no valid id keeps its text, without image.
func TestNoImageForInvalidID(t *testing.T) {
	u := newUpstream(t)
	_, items := fetch(t, u, map[string]any{"channels": []string{idBadIDs}})
	if titles(items) != "Ten characters|Odd host" {
		t.Fatalf("titles = %s", titles(items))
	}
	for _, it := range items {
		if it.Image != "" {
			t.Fatalf("item with an invalid id got an image: %+v", it)
		}
	}
}

func TestPlaylist(t *testing.T) {
	u := newUpstream(t)
	v, items := fetch(t, u, map[string]any{"channels": []string{playlist}})
	if titles(items) != "Rack series: planning|Rack series: parts" || items[0].Source != "Rack series" {
		t.Fatalf("items = %+v", items)
	}
	if v.Stat.Value != "0" || v.Stat.Label != "Rack series" {
		t.Fatalf("stat = %+v", v.Stat)
	}
}

// AC5: merged, de-duplicated by URL (first feed wins), newest first, cut.
func TestMerge(t *testing.T) {
	u := newUpstream(t)
	_, items := fetch(t, u, map[string]any{"channels": []string{chanA, chanB}})
	want := "Building a tiny homelab|Seed trays for winter|Rack rebuild, part 2|Rack rebuild, part 1|Compost update"
	if got := titles(items); got != want {
		t.Fatalf("titles = %s", got)
	}
	_, items = fetch(t, u, map[string]any{"channels": []string{chanA, chanB}, "limit": 2})
	if got := titles(items); got != "Building a tiny homelab|Seed trays for winter" {
		t.Fatalf("titles = %s", got)
	}
	_, items = fetch(t, u, map[string]any{"channels": []string{idUndated, chanB}})
	if got := titles(items); got != "Seed trays for winter|Guest spot: rack rebuild|Compost update|Shorts only in the query|No date at all" {
		t.Fatalf("undated last; titles = %s", got)
	}
	if items[4].Time != "" {
		t.Fatalf("undated item = %+v", items[4])
	}
}

// AC6: Shorts are dropped before the limit; the path decides, not the URL.
func TestShorts(t *testing.T) {
	u := newUpstream(t)
	cases := []struct {
		name string
		opts map[string]any
		want string
	}{
		{"hidden by default", map[string]any{"channels": []string{chanA}, "limit": 3},
			"Building a tiny homelab|Rack rebuild, part 2|Rack rebuild, part 1"},
		{"hidden", map[string]any{"channels": []string{chanA}, "limit": 3, "hideShorts": true},
			"Building a tiny homelab|Rack rebuild, part 2|Rack rebuild, part 1"},
		{"kept", map[string]any{"channels": []string{chanA}, "limit": 3, "hideShorts": false},
			"Building a tiny homelab|Quick tip: label your cables|Rack rebuild, part 2"},
		{"query is not the path", map[string]any{"channels": []string{idUndated}},
			"Shorts only in the query|No date at all"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, items := fetch(t, u, c.opts); titles(items) != c.want {
				t.Fatalf("titles = %s", titles(items))
			}
		})
	}
}

// AC7: status mapping, invalid bodies, partial and total failure.
func TestErrors(t *testing.T) {
	u := newUpstream(t)
	cases := []struct {
		id, code string
		status   int
	}{
		{id404, integration.CodeUpstreamStatus, 404},
		{id429, integration.CodeUpstreamRateLimited, 429},
		{id500, integration.CodeUpstreamStatus, 500},
		{idHTML, integration.CodeInvalidResponse, 0},
		{idNotAtom, integration.CodeInvalidResponse, 0},
		{idTooLarge, integration.CodeInvalidResponse, 0},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			_, err := newWithBase(u.URL).Fetch(context.Background(), card(t, map[string]any{"channels": []string{c.id}}), env())
			if status := assertCode(t, err, c.code); status != c.status {
				t.Fatalf("status = %d", status)
			}
		})
	}
	t.Run("one failing feed does not hide the others", func(t *testing.T) {
		v, items := fetch(t, u, map[string]any{"channels": []string{id404, chanA, idHTML}})
		if len(items) != 3 || v.Stat.Label != "" {
			t.Fatalf("items = %+v, stat = %+v", items, v.Stat)
		}
	})
	t.Run("all failing returns the first entry's error", func(t *testing.T) {
		_, err := newWithBase(u.URL).Fetch(context.Background(), card(t, map[string]any{"channels": []string{idHTML, id429}}), env())
		assertCode(t, err, integration.CodeInvalidResponse)
	})
	t.Run("an invalid first entry does not hide the real error", func(t *testing.T) {
		_, err := newWithBase(u.URL).Fetch(context.Background(), card(t, map[string]any{"channels": []string{"https://www.youtube.com/c/someone", id429}}), env())
		assertCode(t, err, integration.CodeUpstreamRateLimited)
	})
	t.Run("no valid entry, no request", func(t *testing.T) {
		fresh := newUpstream(t)
		_, err := newWithBase(fresh.URL).Fetch(context.Background(), card(t, map[string]any{"channels": []string{"https://www.youtube.com/user/someone"}}), env())
		assertCode(t, err, integration.CodeNotConfigured)
		if len(fresh.requests) != 0 {
			t.Fatalf("%d requests", len(fresh.requests))
		}
	})
}

// AC8: videos of the last 24 hours, after the Shorts filter, before the limit.
func TestStat(t *testing.T) {
	u := newUpstream(t)
	cases := []struct {
		name         string
		opts         map[string]any
		value, label string
	}{
		{"shorts hidden", map[string]any{"channels": []string{chanA}}, "1", "Fictional Workshop"},
		{"shorts kept, limit 1", map[string]any{"channels": []string{chanA}, "hideShorts": false, "limit": 1}, "2", "Fictional Workshop"},
		{"two channels", map[string]any{"channels": []string{chanA, chanB}}, "1", ""},
		{"one entry twice is two entries", map[string]any{"channels": []string{chanA, "https://www.youtube.com/channel/" + chanA}}, "1", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, _ := fetch(t, u, c.opts)
			if v.Stat == nil || v.Stat.Value != c.value || v.Stat.Label != c.label || v.Stat.Unit != "" {
				t.Fatalf("stat = %+v", v.Stat)
			}
		})
	}
}
