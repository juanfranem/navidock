package news

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/outbound"
)

var now = time.Date(2003, 12, 14, 20, 0, 0, 0, time.UTC)

func env() integration.Env {
	newClient := func() *http.Client {
		return outbound.NewClient(outbound.Options{Timeout: 5 * time.Second, MaxRedirects: 3, NoLocalAfterPublic: true})
	}
	return integration.Env{HTTP: newClient(), NewHTTP: newClient, UserAgent: "NaviDock-test", Now: func() time.Time { return now }}
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// serve serves testdata files by path ("/rss2.xml").
func serve(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func card(t *testing.T, sources []string, limit int) integration.Card {
	t.Helper()
	opts := map[string]any{"sources": sources}
	if limit > 0 {
		opts["limit"] = limit
	}
	b, err := json.Marshal(opts)
	if err != nil {
		t.Fatal(err)
	}
	return integration.Card{Type: "news.feed", Options: b}
}

func fetch(t *testing.T, c integration.Card) (integration.Value, []listItem) {
	t.Helper()
	v, err := New().Fetch(context.Background(), c, env())
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	// What the host serves is what the card's checker keeps: nothing the
	// integration sent is dropped, images included.
	spec := New().Manifest().Cards[0]
	checked, err := integration.CheckCardValue(spec, v, nil)
	if err != nil {
		t.Fatalf("CheckCardValue: %v", err)
	}
	var sent, kept struct{ Items []listItem }
	if err := json.Unmarshal(v.Data, &sent); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(checked.Data, &kept); err != nil {
		t.Fatal(err)
	}
	for i := range sent.Items {
		if sent.Items[i].Image != kept.Items[i].Image {
			t.Fatalf("item %d: image %q sent, %q kept by the checker", i, sent.Items[i].Image, kept.Items[i].Image)
		}
	}
	var data struct{ Items []listItem }
	if err := json.Unmarshal(v.Data, &data); err != nil {
		t.Fatal(err)
	}
	return v, data.Items
}

func TestManifestIsValid(t *testing.T) {
	reg, err := integration.NewRegistry(New())
	if err != nil {
		t.Fatal(err)
	}
	spec, _, ok := reg.Lookup("news.feed")
	if !ok || spec.View != "list" || !spec.Stat || spec.TTL != 15*time.Minute || spec.W != 2 || spec.H != 3 {
		t.Fatalf("spec = %+v", spec)
	}
	// The only built-in card type that may carry remote images (ADR 0067).
	if !spec.RemoteImages || New().Manifest().Version != "1.1.0" {
		t.Fatalf("remoteImages = %v, version %s", spec.RemoteImages, New().Manifest().Version)
	}
	cases := []struct {
		name, opts string
		problems   int
	}{
		{"one source", `{"sources":["https://example.org/feed"]}`, 0},
		{"no sources", `{}`, 1},
		{"limit too high", `{"sources":["https://example.org/feed"],"limit":51}`, 1},
		{"not a url", `{"sources":["feed"]}`, 1},
		{"too many", `{"sources":[` + strings.TrimSuffix(strings.Repeat(`"https://e.org/f",`, 11), ",") + `]}`, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := integration.ValidateOptions(spec.Fields, json.RawMessage(c.opts), "o"); len(got) != c.problems {
				t.Fatalf("problems = %v", got)
			}
		})
	}
}

func TestRSS(t *testing.T) {
	srv := serve(t)
	v, items := fetch(t, card(t, []string{srv.URL + "/rss2.xml"}, 0))
	want := []listItem{
		{Title: "Star City", URL: "http://liftoff.msfc.nasa.gov/news/2003/news-starcity.asp", Source: "Liftoff News", Time: "2003-06-03T09:39:21Z",
			Summary: "How do Americans get ready to work with Russians aboard the International Space Station? They take a crash course in culture, language and protocol at Russia's Star City."},
		{Title: "The Engine That Does More", URL: "http://liftoff.msfc.nasa.gov/2003/05/27.html#item571", Source: "Liftoff News", Time: "2003-05-27T12:37:32Z",
			Summary: "Before man travels to Mars, NASA hopes to design new engines."},
		{Title: "Astronauts' Dirty Laundry", Source: "Liftoff News", Time: "2003-05-20T12:56:02Z",
			Summary: "Compared to earlier spacecraft, the International Space Station has many luxuries."},
		{Title: "No date here", URL: srv.URL + "/relative/item", Source: "Liftoff News"},
	}
	assertItems(t, items, want)
	if v.Stat == nil || v.Stat.Value != "0" || v.Stat.Label != "Liftoff News" {
		t.Fatalf("stat = %+v", v.Stat)
	}
}

func TestAtom(t *testing.T) {
	srv := serve(t)
	v, items := fetch(t, card(t, []string{srv.URL + "/atom.xml"}, 0))
	want := []listItem{
		{Title: "Robots win again", URL: "https://example.org/robots-win", Source: "Example Feed", Time: "2003-12-14T14:00:00Z",
			Summary: "First paragraph. Second one."},
		{Title: "Atom-Powered Robots Run Amok", URL: srv.URL + "/2003/12/13/atom03", Source: "Example Feed", Time: "2003-12-13T18:30:02Z",
			Summary: "Some text."},
		{Title: "Plain <not a tag> title", URL: "http://example.org/plain", Source: "Example Feed", Summary: "Line one line two"},
	}
	assertItems(t, items, want)
	if v.Stat == nil || v.Stat.Value != "1" {
		t.Fatalf("stat = %+v", v.Stat)
	}
}

func assertItems(t *testing.T, got, want []listItem) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d items: %+v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d:\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

func TestEncodings(t *testing.T) {
	srv := serve(t)
	for _, name := range []string{"rss2-utf8bom.xml", "rss2-latin1.xml", "rss2-cp1252.xml"} {
		t.Run(name, func(t *testing.T) {
			_, items := fetch(t, card(t, []string{srv.URL + "/" + name}, 0))
			if len(items) != 1 || items[0].Title != "Café y más" || items[0].Source != "Noticias de España" ||
				!strings.HasSuffix(items[0].Summary, "Niños\u201d en el cañón") && items[0].Summary != "Niños en el cañón" {
				t.Fatalf("items = %+v", items)
			}
		})
	}
	t.Run("windows-1252 quotes", func(t *testing.T) {
		_, items := fetch(t, card(t, []string{srv.URL + "/rss2-cp1252.xml"}, 0))
		if items[0].Summary != "\u201cNiños\u201d en el cañón" {
			t.Fatalf("summary = %q", items[0].Summary)
		}
	})
	t.Run("html entities", func(t *testing.T) {
		_, items := fetch(t, card(t, []string{srv.URL + "/html-entities.xml"}, 0))
		if items[0].Title != "Café — news…" || items[0].Source != "Entities & more" {
			t.Fatalf("items = %+v", items)
		}
	})
}

func TestInvalidFeeds(t *testing.T) {
	srv := serve(t)
	for _, name := range []string{"rss2-sjis.xml", "rss1-rdf.xml", "rss091.xml", "not-a-feed.html", "invalid.xml", "xxe.xml"} {
		t.Run(name, func(t *testing.T) {
			_, err := New().Fetch(context.Background(), card(t, []string{srv.URL + "/" + name}, 0), env())
			assertCode(t, err, integration.CodeInvalidResponse)
		})
	}
	t.Run("too large", func(t *testing.T) {
		big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>`))
			_, _ = w.Write([]byte(strings.Repeat("a", maxBodyBytes)))
		}))
		defer big.Close()
		_, err := New().Fetch(context.Background(), card(t, []string{big.URL}, 0), env())
		assertCode(t, err, integration.CodeInvalidResponse)
	})
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	var e *integration.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("err = %v, want code %s", err, code)
	}
}

func TestStatusCodes(t *testing.T) {
	cases := []struct {
		status int
		code   string
	}{
		{401, integration.CodeUpstreamUnauthorized},
		{403, integration.CodeUpstreamUnauthorized},
		{429, integration.CodeUpstreamRateLimited},
		{404, integration.CodeUpstreamStatus},
		{500, integration.CodeUpstreamStatus},
	}
	for _, c := range cases {
		t.Run(fmt.Sprint(c.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(c.status) }))
			defer srv.Close()
			_, err := New().Fetch(context.Background(), card(t, []string{srv.URL}, 0), env())
			assertCode(t, err, c.code)
		})
	}
}

func TestRedirects(t *testing.T) {
	srv := serve(t)
	hop := httptest.NewServer(http.RedirectHandler(srv.URL+"/rss2.xml", http.StatusFound))
	defer hop.Close()
	t.Run("followed, relative links against the final URL", func(t *testing.T) {
		_, items := fetch(t, card(t, []string{hop.URL}, 0))
		if len(items) != 4 || items[3].URL != srv.URL+"/relative/item" {
			t.Fatalf("items = %+v", items)
		}
	})
	t.Run("public feed redirecting to a local address", func(t *testing.T) {
		restore := outbound.SetPublicForTest(strings.TrimPrefix(hop.URL, "http://"))
		defer restore()
		_, err := New().Fetch(context.Background(), card(t, []string{hop.URL}, 0), env())
		if !errors.Is(err, outbound.ErrBlocked) {
			t.Fatalf("err = %v, want outbound.ErrBlocked (blocked_address)", err)
		}
	})
}

func TestSeveralSources(t *testing.T) {
	srv := serve(t)
	t.Run("merged, de-duplicated, sorted, cut", func(t *testing.T) {
		v, items := fetch(t, card(t, []string{srv.URL + "/atom.xml", srv.URL + "/rss2.xml", srv.URL + "/atom.xml"}, 5))
		titles := make([]string, len(items))
		for i, it := range items {
			titles[i] = it.Title
		}
		want := "Robots win again|Atom-Powered Robots Run Amok|Star City|The Engine That Does More|Astronauts' Dirty Laundry"
		if got := strings.Join(titles, "|"); got != want {
			t.Fatalf("titles = %s", got)
		}
		if v.Stat.Value != "1" || v.Stat.Label != "" {
			t.Fatalf("stat = %+v", v.Stat)
		}
	})
	t.Run("one failing source is skipped", func(t *testing.T) {
		_, items := fetch(t, card(t, []string{srv.URL + "/missing.xml", srv.URL + "/atom.xml"}, 0))
		if len(items) != 3 {
			t.Fatalf("items = %+v", items)
		}
	})
	t.Run("all failing returns the first error", func(t *testing.T) {
		_, err := New().Fetch(context.Background(), card(t, []string{srv.URL + "/not-a-feed.html", srv.URL + "/missing.xml"}, 0), env())
		assertCode(t, err, integration.CodeInvalidResponse)
	})
	t.Run("at most two at a time", func(t *testing.T) {
		var running, peak atomic.Int32
		slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			n := running.Add(1)
			defer running.Add(-1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			_, _ = w.Write(fixture(t, "rss2.xml"))
		}))
		defer slow.Close()
		sources := make([]string, maxSources)
		for i := range sources {
			sources[i] = fmt.Sprintf("%s/%d", slow.URL, i)
		}
		fetch(t, card(t, sources, 0))
		if p := peak.Load(); p > parallelSources {
			t.Fatalf("peak concurrency = %d", p)
		}
	})
}

func TestValueStaysUnderTheCap(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<rss version="2.0"><channel><title>Big</title>`)
	for i := range 50 {
		fmt.Fprintf(&b, `<item><title>%d %s</title><link>https://example.org/%d/%s</link><description>%s</description></item>`,
			i, strings.Repeat("界", 290), i, strings.Repeat("p", 1900), strings.Repeat("語", 500))
	}
	b.WriteString(`</channel></rss>`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(b.String())) }))
	defer srv.Close()
	v, items := fetch(t, card(t, []string{srv.URL}, 50))
	if len(v.Data) > valueBudget || len(items) == 0 || items[0].Summary != "" && len(items) == 50 {
		t.Fatalf("value is %d bytes with %d items", len(v.Data), len(items))
	}
}

// M13d1 AC3: items carry the feed's picture when the remote image rule accepts
// it; IP addresses, localhost, other ports, http and user info are not sent.
func TestImages(t *testing.T) {
	srv := serve(t)
	_, items := fetch(t, card(t, []string{srv.URL + "/rss2-images.xml"}, 50))
	want := map[string]string{
		"Good thumbnail":           "https://cdn.example.org/images/1.jpg?w=96",
		"Image enclosure":          "https://cdn.example.org:443/2.png",
		"IPv4 address host":        "",
		"IPv6 address host":        "",
		"Localhost":                "",
		"Other port":               "",
		"Plain http":               "",
		"User info":                "",
		"Relative to an http feed": "",
		"No picture":               "",
	}
	if len(items) != len(want) {
		t.Fatalf("%d items, want %d", len(items), len(want))
	}
	for _, it := range items {
		if w, ok := want[it.Title]; !ok || it.Image != w {
			t.Errorf("%q: image %q, want %q", it.Title, it.Image, w)
		}
	}
}

// Over the value budget summaries go first, then images from the last item,
// then items (M13d1 AC3).
func TestValueBudgetDropsSummariesThenImagesThenItems(t *testing.T) {
	build := func(n, summaryLen int) []item {
		var items []item
		for i := range n {
			items = append(items, item{
				title: fmt.Sprintf("Item %d", i), url: fmt.Sprintf("https://news.example.org/%d", i),
				summary: strings.Repeat("s", summaryLen),
				image:   "https://cdn.example.org/" + strings.Repeat("a", 1900) + fmt.Sprint(i),
			})
		}
		return items
	}
	type out struct{ Items []listItem }
	decode := func(raw json.RawMessage) out {
		var o out
		if err := json.Unmarshal(raw, &o); err != nil {
			t.Fatal(err)
		}
		return o
	}

	t.Run("fits: everything is kept", func(t *testing.T) {
		raw, err := listData(build(10, 500))
		if err != nil {
			t.Fatal(err)
		}
		o := decode(raw)
		if len(o.Items) != 10 || o.Items[9].Summary == "" || o.Items[9].Image == "" {
			t.Fatalf("items = %+v", o.Items)
		}
	})
	t.Run("summaries go first", func(t *testing.T) {
		// 25 items of ~2.4 KB: only the summaries put it over the budget.
		raw, err := listData(build(25, 500))
		if err != nil {
			t.Fatal(err)
		}
		o := decode(raw)
		if len(raw) > valueBudget || len(o.Items) != 25 {
			t.Fatalf("%d bytes, %d items", len(raw), len(o.Items))
		}
		for i, it := range o.Items {
			if it.Image == "" {
				t.Errorf("item %d lost its image before every summary was gone", i)
			}
		}
		if o.Items[24].Summary != "" {
			t.Error("the last summary was kept")
		}
	})
	t.Run("then images from the last item", func(t *testing.T) {
		raw, err := listData(build(50, 500))
		if err != nil {
			t.Fatal(err)
		}
		o := decode(raw)
		if len(raw) > valueBudget || len(o.Items) != 50 {
			t.Fatalf("%d bytes, %d items; want all 50 items", len(raw), len(o.Items))
		}
		if o.Items[0].Image == "" || o.Items[49].Image != "" {
			t.Errorf("first image %q, last image %q", o.Items[0].Image, o.Items[49].Image)
		}
		seenGap := false
		for i, it := range o.Items {
			if it.Summary != "" {
				t.Errorf("item %d kept its summary", i)
			}
			if it.Image == "" {
				seenGap = true
			} else if seenGap {
				t.Errorf("item %d has an image after one without", i)
			}
		}
	})
	t.Run("then items", func(t *testing.T) {
		long := build(50, 500)
		for i := range long {
			long[i].title = strings.Repeat("界", 300)
			long[i].url = "https://news.example.org/" + strings.Repeat("u", 1900)
		}
		raw, err := listData(long)
		if err != nil {
			t.Fatal(err)
		}
		o := decode(raw)
		if len(raw) > valueBudget || len(o.Items) == 0 || len(o.Items) >= 50 {
			t.Fatalf("%d bytes, %d items", len(raw), len(o.Items))
		}
	})
}

// An empty link is no link: it would resolve to the feed's own address, and
// every such item would then look like a duplicate of the first.
func TestEmptyLinks(t *testing.T) {
	cases := map[string]string{
		"rss": `<rss version="2.0"><channel><title>T</title>
			<item><title>A</title><link/><guid>https://x.example/a</guid></item>
			<item><title>B</title><link>  </link><guid>https://x.example/b</guid></item>
			<item><title>C</title><link></link></item></channel></rss>`,
		"atom": `<feed xmlns="http://www.w3.org/2005/Atom"><title>T</title>
			<entry><title>A</title><link rel="alternate"/><link href="https://x.example/a"/></entry>
			<entry><title>B</title><link href=""/><link rel="alternate" href="https://x.example/b"/></entry>
			<entry><title>C</title><link href=" "/></entry></feed>`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
			defer srv.Close()
			_, items := fetch(t, card(t, []string{srv.URL + "/feed.xml"}, 0))
			want := []listItem{
				{Title: "A", URL: "https://x.example/a", Source: "T"},
				{Title: "B", URL: "https://x.example/b", Source: "T"},
				{Title: "C", Source: "T"},
			}
			assertItems(t, items, want)
		})
	}
}

// A public feed and a LAN feed in one card both work: each source has its
// own client, so the "no local after public" rule follows one URL at a time.
func TestPublicAndLocalSourcesInOneCard(t *testing.T) {
	public := serve(t)
	local := serve(t)
	restore := outbound.SetPublicForTest(strings.TrimPrefix(public.URL, "http://"))
	defer restore()
	for range 5 { // the two sources run in parallel; repeat to catch ordering
		_, items := fetch(t, card(t, []string{public.URL + "/rss2.xml", local.URL + "/atom.xml"}, 50))
		if len(items) != 7 {
			t.Fatalf("got %d items, want 4 + 3: %+v", len(items), items)
		}
	}
}
