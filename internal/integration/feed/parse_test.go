package feed

import (
	"net/url"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustParse(t *testing.T, name, base string) Feed {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(fixture(t, name), u)
	if err != nil {
		t.Fatalf("Parse(%s): %v", name, err)
	}
	return f
}

func rfc3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// Atom keeps published and updated apart; each caller picks its order.
func TestAtomPublishedAndUpdated(t *testing.T) {
	f := mustParse(t, "atom.xml", "https://example.org/feeds/atom.xml")
	if f.Title != "Example Feed" || len(f.Items) != 3 {
		t.Fatalf("feed = %+v", f)
	}
	want := []struct{ title, url, summary, published, updated string }{
		{"Atom-Powered Robots Run Amok", "https://example.org/2003/12/13/atom03", "Some text.", "2003-12-01T09:00:00Z", "2003-12-13T18:30:02Z"},
		{"Robots win again", "https://example.org/robots-win", "First paragraph. Second one.", "2003-12-14T14:00:00Z", ""},
		{"Plain <not a tag> title", "http://example.org/plain", "Line one line two", "", ""},
	}
	for i, w := range want {
		it := f.Items[i]
		got := struct{ title, url, summary, published, updated string }{it.Title, it.URL, it.Summary, rfc3339(it.Published), rfc3339(it.Updated)}
		if got != w {
			t.Errorf("item %d:\n got %+v\nwant %+v", i, got, w)
		}
	}
}

// RSS has only pubDate, which is the published time.
func TestRSSPubDateIsPublished(t *testing.T) {
	f := mustParse(t, "rss2.xml", "https://example.org/rss.xml")
	if f.Title != "Liftoff News" || len(f.Items) != 5 {
		t.Fatalf("feed = %+v", f)
	}
	it := f.Items[0]
	if it.Title != "Star City" || rfc3339(it.Published) != "2003-06-03T09:39:21Z" || !it.Updated.IsZero() {
		t.Fatalf("item = %+v", it)
	}
	if f.Items[3].URL != "https://example.org/relative/item" {
		t.Fatalf("relative link = %q", f.Items[3].URL)
	}
}

func TestEncodings(t *testing.T) {
	for _, name := range []string{"rss2-utf8bom.xml", "rss2-latin1.xml", "rss2-cp1252.xml"} {
		t.Run(name, func(t *testing.T) {
			f := mustParse(t, name, "https://example.org/")
			if f.Title != "Noticias de España" || len(f.Items) != 1 || f.Items[0].Title != "Café y más" {
				t.Fatalf("feed = %+v", f)
			}
		})
	}
}

// Unknown encodings, other formats, malformed XML and DTDs are refused.
func TestInvalidDocuments(t *testing.T) {
	for _, name := range []string{"rss2-sjis.xml", "rss1-rdf.xml", "rss091.xml", "not-a-feed.html", "invalid.xml", "xxe.xml"} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(fixture(t, name), nil); err == nil {
				t.Fatal("parsed")
			}
		})
	}
}

func TestParseRSSDate(t *testing.T) {
	cases := map[string]string{
		"Tue, 03 Jun 2003 09:39:21 GMT":  "2003-06-03T09:39:21Z",
		"Tue, 3 Jun 2003 09:39:21 +0200": "2003-06-03T07:39:21Z",
		"03 Jun 2003 09:39 PST":          "2003-06-03T17:39:00Z",
		"Sat, 07 Sep 02 00:00:01 EDT":    "2002-09-07T04:00:01Z",
		"wed, 07 sep 2022 10:00:00 ut":   "2022-09-07T10:00:00Z",
		"2024-01-02T03:04:05+01:00":      "2024-01-02T02:04:05Z",
		"03 Jun 2003 09:39:21 A":         "",
		"03 Jun 2003":                    "",
		"yesterday":                      "",
	}
	for in, want := range cases {
		got, ok := parseRSSDate(in)
		s := ""
		if ok {
			s = got.UTC().Format(time.RFC3339)
		}
		if s != want {
			t.Errorf("%q = %q, want %q", in, s, want)
		}
	}
}

func TestHTMLToText(t *testing.T) {
	cases := map[string]string{
		"plain":                                  "plain",
		"a <b>bold</b> word":                     "a bold word",
		"one<br>two<br/>three<p>four</p>":        "one two three four",
		"x<script>alert('<p>')</script>y":        "xy",
		"x<STYLE type='a>b'>p{}</Style>y":        "xy",
		"a < b and c > d":                        "a < b and c > d",
		"&lt;tag&gt; &amp;amp; &eacute; &#8364;": "<tag> &amp; é €",
		"keep <!-- a comment --> going":          "keep going",
		"<a href=\"x>y\">link</a>":               "link",
		"cut <unterminated":                      "cut",
		"  lots \n\t of   space ":                "lots of space",
		"x<script>never closed":                  "x",
		"İ<script>x</SCRİPT>after</script>y":     "İy",
	}
	for in, want := range cases {
		if got := htmlToText(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	base, _ := url.Parse("https://example.org/feeds/main.xml")
	cases := map[string]string{
		"/a":                     "https://example.org/a",
		"b":                      "https://example.org/feeds/b",
		"http://other.example/c": "http://other.example/c",
		"javascript:alert(1)":    "",
		"mailto:a@example.org":   "",
		"//cdn.example/d":        "https://cdn.example/d",
		"":                       "",
		" \t ":                   "",
	}
	for in, want := range cases {
		if got := resolve(base, in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

// A hostile body stays cheap to parse: the parser keeps only what a card
// shows (at most maxItemsPerFeed items), and the shapes encoding/xml would
// hold all at once (thousands of attributes on a tag, deep nesting) are
// refused before parsing. The heap is sampled during the parse, so the peak
// is bounded, not only what is left after it.
func TestParseMemoryIsBounded(t *testing.T) {
	const size = 2 << 20
	// Bodies are built inside their subtest, so only one is in memory, and
	// the collector runs at its default pace whatever GOGC the run has.
	defer debug.SetGCPercent(debug.SetGCPercent(100))
	pad := func(prefix, unit, suffix string) func() []byte {
		return func() []byte {
			n := (size - len(prefix) - len(suffix)) / len(unit)
			return []byte(prefix + strings.Repeat(unit, n) + suffix)
		}
	}
	rss := `<rss version="2.0"><channel><title>T</title><item><title>x</title>`
	xhtml := `<feed xmlns="http://www.w3.org/2005/Atom"><entry><title>e</title><content type="xhtml"><div>`
	cases := []struct {
		name    string
		body    func() []byte
		refused bool
	}{
		{"empty elements in one item", pad(rss, `<a/>`, `</item></channel></rss>`), false},
		{"empty items", pad(`<rss version="2.0"><channel><title>T</title>`, `<item/>`, `</channel></rss>`), false},
		{"atom entries", pad(`<feed xmlns="http://www.w3.org/2005/Atom"><title>T</title>`, `<entry><title>e</title></entry>`, `</feed>`), false},
		{"wide xhtml", pad(xhtml, `<p>x</p>`, `</div></content></entry></feed>`), false},
		{"equals signs in CDATA", pad(rss+`<description><![CDATA[`, `a=1 `, `]]></description></item></channel></rss>`), false},
		{"many attributes", pad(`<rss version="2.0"><channel><title a="1"`, ` a="1"`, `>T</title></channel></rss>`), true},
		{"many attributes hiding behind quoted >", pad(rss+`<a`, ` b=">"`, `/></item></channel></rss>`), true},
		{"deep nesting", pad(rss, `<a>`, ``), true},
		{"deep xhtml", pad(xhtml, `<a>`, ``), true},
		{"deep nesting behind an unclosed DOCTYPE bracket", pad(`<!DOCTYPE x [>`+rss, `<a>`, `]>`), true},
		{"many attributes behind an unclosed DOCTYPE bracket", pad(`<!DOCTYPE x [>`+rss+`<a`, ` b=">"`, `/></item></channel></rss>`), true},
		{"deep nesting behind a comment in a DOCTYPE", pad(`<!DOCTYPE x <!-- ' -->>`+rss, `<a>`, `'>`), true},
		{"many attributes behind a comment in a DOCTYPE", pad(`<!DOCTYPE x <!-- ' -->>`+rss+`<a`, ` b="1"`, `/><b>'></b></item></channel></rss>`), true},
		{"markup in a DOCTYPE", pad(`<!DOCTYPE x <y> >`+rss, `<a/>`, `</item></channel></rss>`), true},
		{"plain DOCTYPE", pad(`<!DOCTYPE rss SYSTEM "x">`+rss, `<a/>`, `</item></channel></rss>`), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := c.body()
			runtime.GC()
			var before runtime.MemStats
			runtime.ReadMemStats(&before)
			var peak atomic.Uint64
			done := make(chan struct{})
			go func() {
				var m runtime.MemStats
				for {
					select {
					case <-done:
						return
					case <-time.After(time.Millisecond):
						runtime.ReadMemStats(&m)
						if m.HeapAlloc > peak.Load() {
							peak.Store(m.HeapAlloc)
						}
					}
				}
			}()
			f, err := Parse(body, nil)
			close(done)
			if (err != nil) != c.refused {
				t.Fatalf("err = %v, want refused: %v", err, c.refused)
			}
			if len(f.Items) > maxItemsPerFeed {
				t.Fatalf("kept %d items", len(f.Items))
			}
			if grew := int64(peak.Load()) - int64(before.HeapAlloc); grew > 24<<20 {
				t.Fatalf("heap peaked %d MiB above the start", grew>>20)
			}
			runtime.KeepAlive(f)
		})
	}
}

// Script and style text inside Atom xhtml never reaches the card.
func TestXHTMLDropsScriptAndStyle(t *testing.T) {
	body := `<feed xmlns="http://www.w3.org/2005/Atom"><title>T</title><entry><title>A</title>
		<content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><p>Hi</p><style>p{color:red}</style><script>track()</script><p>there</p></div></content>
		</entry></feed>`
	f, err := Parse([]byte(body), nil)
	if err != nil || len(f.Items) != 1 || f.Items[0].Summary != "Hi there" {
		t.Fatalf("got %+v, %v", f.Items, err)
	}
}
