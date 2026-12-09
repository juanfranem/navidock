package feed

import (
	"net/url"
	"strings"
	"testing"
)

func images(f Feed) []string {
	var out []string
	for _, it := range f.Items {
		out = append(out, it.Image)
	}
	return out
}

func TestRSSImages(t *testing.T) {
	f := mustParse(t, "rss2-media.xml", "https://news.example.org/feeds/rss.xml")
	want := []string{
		"https://cdn.example.org/thumb-a.jpg",     // media:thumbnail beats media:content and enclosure
		"https://cdn.example.org/content-b.jpg",   // media:content medium="image" beats the enclosure; the video is skipped
		"https://cdn.example.org/content-c.png",   // media:content with an image/* type
		"https://cdn.example.org/thumb-d.jpg",     // inside one media:group; a nested group is not read
		"https://cdn.example.org/enclosure-e.jpg", // enclosure with an image type, any case
		"",                                    // enclosure audio
		"https://news.example.org/img/g.jpg",  // relative to the feed address
		"",                                    // http is not kept
		"",                                    // javascript: and data: URLs
		"",                                    // another namespace
		"https://cdn.example.org/first-k.jpg", // the first candidate of the best kind
		"",                                    // nothing offered
		"https://cdn.example.org/enclosure-m.jpg", // port 8080 thumbnail and IP content are refused, the valid enclosure stays
	}
	got := images(f)
	if len(got) != len(want) {
		t.Fatalf("%d items, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d (%s) image = %q, want %q", i, f.Items[i].Title, got[i], want[i])
		}
	}
}

func TestAtomImages(t *testing.T) {
	f := mustParse(t, "atom-enclosure.xml", "https://blog.example.org/feed.atom")
	want := []string{
		"https://blog.example.org/media/1.jpg",
		"https://cdn.example.org/thumb-2.jpg",
		"",
		"https://cdn.example.org/4.jpg",
		"",
	}
	got := images(f)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("images = %q, want %q", got, want)
	}
	// An enclosure link is not the entry's address.
	if u := f.Items[0].URL; u != "https://blog.example.org/posts/1" {
		t.Errorf("url = %q", u)
	}
}

// The existing feeds carry no pictures; the channel image and Atom logo are
// not item pictures.
func TestNoImagesInPlainFeeds(t *testing.T) {
	for _, name := range []string{"rss2.xml", "atom.xml"} {
		for _, img := range images(mustParse(t, name, "https://example.org/f")) {
			if img != "" {
				t.Errorf("%s: image %q", name, img)
			}
		}
	}
	for i, img := range images(mustParse(t, "rss2-media.xml", "https://news.example.org/f")) {
		if img == "https://news.example.org/logo.png" {
			t.Errorf("item %d got the channel logo", i)
		}
	}
}

func TestImageHostileShapes(t *testing.T) {
	var attrs strings.Builder
	for i := range 300 {
		attrs.WriteString(` a` + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + `="1"`)
	}
	body := `<rss version="2.0" xmlns:media="http://search.yahoo.com/mrss/"><channel><item><title>T</title>` +
		`<media:thumbnail url="https://cdn.example.org/t.jpg"` + attrs.String() + `/></item></channel></rss>`
	base, _ := url.Parse("https://example.org/f")
	if _, err := Parse([]byte(body), base); err == nil {
		t.Error("a media:thumbnail with 300 attributes was accepted")
	}
}
