package news

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration/textenc"
)

const atomNS = "http://www.w3.org/2005/Atom"

// feed is one parsed source.
type feed struct {
	title string
	items []item
}

// item is one entry; time is zero when the feed gives none that parses.
type item struct {
	title, url, summary, source string
	time                        time.Time
}

// node is any child element; only the ones in the feed's own namespace are
// read, so <itunes:title> or <media:title> never replace the real title.
type node struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Text    string     `xml:",chardata"`
	Inner   string     `xml:",innerxml"`
}

func (n node) attr(name string) string {
	for _, a := range n.Attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// first returns the first child named local in namespace space.
func first(nodes []node, space, local string) (node, bool) {
	for _, n := range nodes {
		if n.XMLName.Space == space && n.XMLName.Local == local {
			return n, true
		}
	}
	return node{}, false
}

var errNotFeed = errors.New("not an RSS 2.0 or Atom 1.0 feed")

// parse reads an RSS 2.0 or Atom 1.0 document. base is the URL the body came
// from, for relative links. DTDs are never expanded (encoding/xml does not),
// HTML named entities are accepted and only the encodings textenc knows are.
func parse(body []byte, base *url.URL) (feed, error) {
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = true
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = textenc.Reader
	for {
		tok, err := dec.Token()
		if err != nil {
			return feed{}, err
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch {
		case start.Name.Space == "" && start.Name.Local == "rss":
			return parseRSS(dec, start, base)
		case start.Name.Space == atomNS && start.Name.Local == "feed":
			return parseAtom(dec, start, base)
		}
		return feed{}, errNotFeed
	}
}

func parseRSS(dec *xml.Decoder, start xml.StartElement, base *url.URL) (feed, error) {
	if v := (node{Attrs: start.Attr}).attr("version"); !strings.HasPrefix(v, "2.") {
		return feed{}, fmt.Errorf("RSS version %q: %w", v, errNotFeed)
	}
	var doc struct {
		Channel struct {
			Children []node `xml:",any"`
			Items    []struct {
				Children []node `xml:",any"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err := dec.DecodeElement(&doc, &start); err != nil {
		return feed{}, err
	}
	title, _ := first(doc.Channel.Children, "", "title")
	f := feed{title: htmlToText(title.Text)}
	for _, raw := range doc.Channel.Items {
		get := func(local string) (node, bool) { return first(raw.Children, "", local) }
		var it item
		if n, ok := get("title"); ok {
			it.title = htmlToText(n.Text)
		}
		if n, ok := get("link"); ok {
			it.url = resolve(base, n.Text)
		}
		if n, ok := get("guid"); ok && it.url == "" && n.attr("isPermaLink") != "false" {
			it.url = absoluteWeb(n.Text)
		}
		if n, ok := get("pubDate"); ok {
			it.time, _ = parseRSSDate(n.Text)
		}
		if n, ok := get("description"); ok {
			it.summary = htmlToText(n.Text)
		}
		f.items = append(f.items, it)
	}
	return f, nil
}

func parseAtom(dec *xml.Decoder, start xml.StartElement, base *url.URL) (feed, error) {
	var doc struct {
		Children []node `xml:",any"`
		Entries  []struct {
			Children []node `xml:",any"`
		} `xml:"http://www.w3.org/2005/Atom entry"`
	}
	if err := dec.DecodeElement(&doc, &start); err != nil {
		return feed{}, err
	}
	f := feed{}
	if n, ok := first(doc.Children, atomNS, "title"); ok {
		f.title = atomText(n)
	}
	for _, raw := range doc.Entries {
		get := func(local string) (node, bool) { return first(raw.Children, atomNS, local) }
		var it item
		if n, ok := get("title"); ok {
			it.title = atomText(n)
		}
		for _, n := range raw.Children {
			if n.XMLName.Space == atomNS && n.XMLName.Local == "link" {
				if rel := n.attr("rel"); rel == "" || rel == "alternate" {
					it.url = resolve(base, n.attr("href"))
					break
				}
			}
		}
		for _, local := range []string{"updated", "published"} {
			if n, ok := get(local); ok {
				if t, err := time.Parse(time.RFC3339, strings.TrimSpace(n.Text)); err == nil {
					it.time = t
					break
				}
			}
		}
		for _, local := range []string{"summary", "content"} {
			if n, ok := get(local); ok {
				if it.summary = atomText(n); it.summary != "" {
					break
				}
			}
		}
		f.items = append(f.items, it)
	}
	return f, nil
}

// atomText reads an Atom text construct (RFC 4287 §3.1): "text" is plain,
// "html" is escaped HTML, "xhtml" is a <div> of markup.
func atomText(n node) string {
	switch n.attr("type") {
	case "html":
		return htmlToText(n.Text)
	case "xhtml":
		return htmlToText(n.Inner)
	}
	return strings.Join(strings.Fields(n.Text), " ")
}

// resolve returns ref resolved against base when the result is an http or
// https URL, else "".
func resolve(base *url.URL, ref string) string {
	u, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return u.String()
}

// absoluteWeb returns s if it is already an absolute http or https URL.
func absoluteWeb(s string) string { return resolve(nil, s) }

// rfc822Zones are the named zones of RFC 822 §5.1; military letters are
// unreliable (RFC 1123 §5.2.14) and not accepted.
var rfc822Zones = map[string]string{
	"UT": "+0000", "GMT": "+0000", "Z": "+0000",
	"EST": "-0500", "EDT": "-0400", "CST": "-0600", "CDT": "-0500",
	"MST": "-0700", "MDT": "-0600", "PST": "-0800", "PDT": "-0700",
}

var rssLayouts = []string{
	"2 Jan 2006 15:04:05 -0700",
	"2 Jan 2006 15:04 -0700",
	"2 Jan 06 15:04:05 -0700",
	"2 Jan 06 15:04 -0700",
}

// parseRSSDate reads an RFC 822/1123 date: optional weekday, 2- or 4-digit
// year, optional seconds, numeric or named zone. Feeds that write RFC 3339
// instead are read too.
func parseRSSDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if i := strings.IndexByte(s, ','); i >= 0 {
		s = s[i+1:]
	}
	f := strings.Fields(s)
	if len(f) != 5 {
		return time.Time{}, false
	}
	if z, ok := rfc822Zones[strings.ToUpper(f[4])]; ok {
		f[4] = z
	}
	s = strings.Join(f, " ")
	for _, layout := range rssLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
