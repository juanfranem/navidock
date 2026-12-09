// Package feed reads RSS 2.0 and Atom 1.0 documents for the integrations that
// show feeds (news, youtube), keeping only what a card shows as plain text
// with http/https links (M4e, ADR 0040).
package feed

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

const (
	atomNS = "http://www.w3.org/2005/Atom"
	// maxItemsPerFeed bounds what one source keeps; a card shows at most 50.
	maxItemsPerFeed = 100
	// maxTextBytes bounds the raw text kept of one element (a description
	// with long markup); the view keeps far less.
	maxTextBytes = 64 << 10
	// maxAttrs bounds the attributes of one tag: encoding/xml holds every
	// attribute of a tag at once, so one tag with thousands would cost far
	// more memory than the body.
	maxAttrs = 256
	// maxDepth bounds element nesting for the same reason: the decoder keeps
	// one entry per open element. Feeds nest a handful of levels.
	maxDepth = 64
)

// Feed is one parsed document.
type Feed struct {
	Title string
	Items []Item
}

// Item is one entry. Published is RSS pubDate or Atom published, Updated is
// Atom updated; each is zero when the feed gives none that parses. URL is an
// absolute http/https URL or empty. Image is the address of a picture the
// item offers (media:thumbnail, an image media:content or an image enclosure),
// an absolute https URL or empty; it is only copied from the feed, and the
// card's checker decides whether it is shown (ADR 0067).
type Item struct {
	Title, URL, Summary, Image string
	Published, Updated         time.Time
}

var errNotFeed = errors.New("not an RSS 2.0 or Atom 1.0 feed")

// Parse reads an RSS 2.0 or Atom 1.0 document. base is the URL the body came
// from, for relative links. The document is read as a stream and only the
// elements a card shows are kept, so a hostile body cannot make the parser
// hold much more than the body itself. DTDs are never expanded (encoding/xml
// does not), HTML named entities are accepted and only the encodings textenc
// knows are.
func Parse(body []byte, base *url.URL) (Feed, error) {
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	if err := checkShape(body); err != nil {
		return Feed{}, err
	}
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = true
	dec.Entity = xml.HTMLEntity
	dec.CharsetReader = textenc.Reader
	for {
		tok, err := dec.Token()
		if err != nil {
			return Feed{}, err
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch {
		case start.Name.Space == "" && start.Name.Local == "rss":
			return parseRSS(dec, start, base)
		case start.Name.Space == atomNS && start.Name.Local == "feed":
			return parseAtom(dec, base)
		}
		return Feed{}, errNotFeed
	}
}

// checkShape refuses, before parsing, the two shapes encoding/xml would hold
// in memory all at once: a tag with more than maxAttrs attributes and
// elements nested deeper than maxDepth. It reads tags the way XML does:
// quoted attribute values may contain '>', and comments, CDATA sections,
// processing instructions and declarations are not tags. Anything malformed
// is left for the decoder to refuse.
func checkShape(b []byte) error {
	depth := 0
	for i := 0; i < len(b); i++ {
		if b[i] != '<' {
			continue
		}
		rest := b[i:]
		var skip int
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			skip = indexAfter(rest, "-->")
		case bytes.HasPrefix(rest, []byte("<![CDATA[")):
			skip = indexAfter(rest, "]]>")
		case bytes.HasPrefix(rest, []byte("<?")):
			skip = indexAfter(rest, "?>")
		case bytes.HasPrefix(rest, []byte("<!")):
			var err error
			if skip, err = declEnd(rest); err != nil {
				return err
			}
		case bytes.HasPrefix(rest, []byte("</")):
			depth--
			skip = indexAfter(rest, ">")
		default:
			attrs, end, selfClosing := scanTag(rest)
			if attrs > maxAttrs {
				return fmt.Errorf("a tag with more than %d attributes", maxAttrs)
			}
			if !selfClosing {
				if depth++; depth > maxDepth {
					return fmt.Errorf("elements nested deeper than %d", maxDepth)
				}
			}
			skip = end
		}
		if skip < 0 {
			return nil
		}
		i += skip - 1
	}
	return nil
}

// indexAfter returns the index just past the first sep in b, or -1.
func indexAfter(b []byte, sep string) int {
	if i := bytes.Index(b, []byte(sep)); i >= 0 {
		return i + len(sep)
	}
	return -1
}

// scanTag reads the start tag at the beginning of b: its attribute count
// (the '=' outside quoted values), the index just past its '>' (-1 if it
// never ends) and whether it closes itself.
func scanTag(b []byte) (attrs, end int, selfClosing bool) {
	var quote byte
	for j := 1; j < len(b); j++ {
		switch c := b[j]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '=':
			attrs++
		case c == '>':
			return attrs, j + 1, b[j-1] == '/'
		}
	}
	return attrs, -1, false
}

// errInternalSubset refuses a declaration with an internal subset or nested
// markup (<!DOCTYPE x [ … ]>, <!DOCTYPE x <!-- … -->>). Feeds have no use
// for either, DTDs are never expanded, and where such a declaration ends is
// read differently by encoding/xml and by a simple scan, which would let a
// body hide from checkShape.
var errInternalSubset = errors.New("a declaration with an internal subset or nested markup")

// declEnd returns the index just past a <!…> declaration, ending it at the
// first '>' outside quotes as encoding/xml does, or -1. A '[' or a '<'
// outside quotes in it is refused.
func declEnd(b []byte) (int, error) {
	var quote byte
	for j := 2; j < len(b); j++ {
		switch c := b[j]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[', c == '<':
			// Without '[' or a nested '<' (comments, markup) a declaration is
			// text and quoted strings, so it ends at the first '>' outside
			// quotes both here and in encoding/xml.
			return 0, errInternalSubset
		case c == '>':
			return j + 1, nil
		}
	}
	return -1, nil
}

// children calls fn for every child element of the element just opened, up
// to its end. fn must consume the child: read it or dec.Skip().
func children(dec *xml.Decoder, fn func(xml.StartElement) error) error {
	for {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if err := fn(t); err != nil {
				return err
			}
		case xml.EndElement:
			return nil
		}
	}
}

// readText returns the character data of the element just opened (CDATA
// included), skipping child elements and keeping at most maxTextBytes.
func readText(dec *xml.Decoder) (string, error) {
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			appendCapped(&b, t)
		case xml.StartElement:
			if err := dec.Skip(); err != nil {
				return "", err
			}
		case xml.EndElement:
			return b.String(), nil
		}
	}
}

// readMarkupText returns the text of the markup inside the element just
// opened (Atom xhtml), with a space for each block element, keeping at most
// maxTextBytes.
func readMarkupText(dec *xml.Decoder) (string, error) {
	var b strings.Builder
	depth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			appendCapped(&b, t)
		case xml.StartElement:
			if name := strings.ToLower(t.Name.Local); name == "script" || name == "style" {
				if err := dec.Skip(); err != nil {
					return "", err
				}
				continue
			}
			depth++
			if breakTags[strings.ToLower(t.Name.Local)] {
				appendCapped(&b, []byte(" "))
			}
		case xml.EndElement:
			if depth == 0 {
				return b.String(), nil
			}
			depth--
			if breakTags[strings.ToLower(t.Name.Local)] {
				appendCapped(&b, []byte(" "))
			}
		}
	}
}

func appendCapped(b *strings.Builder, p []byte) {
	if room := maxTextBytes - b.Len(); room > 0 {
		b.Write(p[:min(len(p), room)])
	}
}

func attr(el xml.StartElement, name string) string {
	for _, a := range el.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func parseRSS(dec *xml.Decoder, start xml.StartElement, base *url.URL) (Feed, error) {
	if v := attr(start, "version"); !strings.HasPrefix(v, "2.") {
		return Feed{}, fmt.Errorf("RSS version %q: %w", v, errNotFeed)
	}
	var f Feed
	haveTitle := false
	err := children(dec, func(el xml.StartElement) error {
		if el.Name.Space != "" || el.Name.Local != "channel" {
			return dec.Skip()
		}
		return children(dec, func(el xml.StartElement) error {
			switch {
			case el.Name.Space != "":
			case el.Name.Local == "title" && !haveTitle:
				s, err := readText(dec)
				f.Title, haveTitle = htmlToText(s), true
				return err
			case el.Name.Local == "item" && len(f.Items) < maxItemsPerFeed:
				it, err := rssItem(dec, base)
				f.Items = append(f.Items, it)
				return err
			}
			return dec.Skip()
		})
	})
	return f, err
}

func rssItem(dec *xml.Decoder, base *url.URL) (Item, error) {
	var it Item
	var link, guid string
	var pic imagePick
	permaLink := true
	seen := map[string]bool{}
	err := children(dec, func(el xml.StartElement) error {
		local := el.Name.Local
		switch {
		case el.Name.Space != "":
			return pic.media(dec, el, base, false)
		case local == "enclosure":
			if isImageType(attr(el, "type")) {
				pic.add(imgEnclosure, base, attr(el, "url"))
			}
			return dec.Skip()
		case seen[local]:
			return dec.Skip()
		case local != "title" && local != "link" && local != "guid" && local != "pubDate" && local != "description":
			return dec.Skip()
		}
		seen[local] = true
		s, err := readText(dec)
		switch local {
		case "title":
			it.Title = htmlToText(s)
		case "link":
			link = s
		case "guid":
			guid, permaLink = s, attr(el, "isPermaLink") != "false"
		case "pubDate":
			it.Published, _ = parseRSSDate(s)
		case "description":
			it.Summary = htmlToText(s)
		}
		return err
	})
	it.URL = resolve(base, link)
	it.Image = pic.url
	if it.URL == "" && permaLink {
		it.URL = absoluteWeb(guid)
	}
	return it, err
}

func parseAtom(dec *xml.Decoder, base *url.URL) (Feed, error) {
	var f Feed
	haveTitle := false
	err := children(dec, func(el xml.StartElement) error {
		switch {
		case el.Name.Space != atomNS:
		case el.Name.Local == "title" && !haveTitle:
			s, err := atomText(dec, el)
			f.Title, haveTitle = s, true
			return err
		case el.Name.Local == "entry" && len(f.Items) < maxItemsPerFeed:
			it, err := atomEntry(dec, base)
			f.Items = append(f.Items, it)
			return err
		}
		return dec.Skip()
	})
	return f, err
}

func atomEntry(dec *xml.Decoder, base *url.URL) (Item, error) {
	var it Item
	var updated, published, summary, content string
	var pic imagePick
	seen := map[string]bool{}
	err := children(dec, func(el xml.StartElement) error {
		local := el.Name.Local
		if el.Name.Space != atomNS {
			return pic.media(dec, el, base, false)
		}
		if local == "link" {
			switch rel := attr(el, "rel"); {
			case rel == "enclosure":
				if isImageType(attr(el, "type")) {
					pic.add(imgEnclosure, base, attr(el, "href"))
				}
			case it.URL == "" && (rel == "" || rel == "alternate"):
				it.URL = resolve(base, attr(el, "href"))
			}
			return dec.Skip()
		}
		if seen[local] {
			return dec.Skip()
		}
		seen[local] = true
		var s string
		var err error
		switch local {
		case "title", "summary", "content":
			s, err = atomText(dec, el)
		case "updated", "published":
			s, err = readText(dec)
		default:
			return dec.Skip()
		}
		switch local {
		case "title":
			it.Title = s
		case "summary":
			summary = s
		case "content":
			content = s
		case "updated":
			updated = s
		case "published":
			published = s
		}
		return err
	})
	it.Updated = atomDate(updated)
	it.Published = atomDate(published)
	it.Image = pic.url
	it.Summary = summary
	if it.Summary == "" {
		it.Summary = content
	}
	return it, err
}

// atomDate reads an RFC 3339 date (Atom date construct), or zero.
func atomDate(s string) time.Time {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
	if err != nil {
		return time.Time{}
	}
	return t
}

// atomText reads an Atom text construct (RFC 4287 §3.1): "text" is plain,
// "html" is escaped HTML, "xhtml" is a <div> of markup whose text is kept.
func atomText(dec *xml.Decoder, el xml.StartElement) (string, error) {
	switch attr(el, "type") {
	case "html":
		s, err := readText(dec)
		return htmlToText(s), err
	case "xhtml":
		s, err := readMarkupText(dec)
		return strings.Join(strings.Fields(s), " "), err
	}
	s, err := readText(dec)
	return strings.Join(strings.Fields(s), " "), err
}

// resolve returns ref resolved against base when the result is an http or
// https URL, else "". An empty ref is "": resolving it would give the feed's
// own address.
func resolve(base *url.URL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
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
