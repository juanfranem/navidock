package feed

import (
	"encoding/xml"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// mediaNS is the Media RSS namespace (https://www.rssboard.org/media-rss).
const mediaNS = "http://search.yahoo.com/mrss/"

// Kinds of picture, best first (M13d1): media:thumbnail, then a media:content
// that is an image, then an image enclosure.
const (
	imgThumbnail = iota + 1
	imgContent
	imgEnclosure
)

// imagePick keeps the best picture offered by one item or entry: the first of
// the best kind. Only attributes are read, never the element's content, and
// the address is only copied: nothing here fetches it.
type imagePick struct {
	kind int
	url  string
}

// add keeps ref, resolved against base, if it passes the remote image rule
// (integration.IsRemoteImageURL: https, a public DNS name, no odd port) and is
// a better kind than what is kept. A picture the rule refuses never hides a
// lower-ranked one that passes it.
func (p *imagePick) add(kind int, base *url.URL, ref string) {
	if p.kind != 0 && p.kind <= kind {
		return
	}
	if u := resolve(base, ref); integration.IsRemoteImageURL(u) {
		p.kind, p.url = kind, u
	}
}

// isImageType reports whether a MIME type is image/*.
func isImageType(t string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(t)), "image/")
}

// media reads a Media RSS element directly under an item or entry: a
// thumbnail, an image content, or one group of them (a group inside a group is
// skipped). Anything else of the namespace is skipped. It consumes el.
func (p *imagePick) media(dec *xml.Decoder, el xml.StartElement, base *url.URL, inGroup bool) error {
	if el.Name.Space != mediaNS {
		return dec.Skip()
	}
	switch el.Name.Local {
	case "thumbnail":
		p.add(imgThumbnail, base, attr(el, "url"))
	case "content":
		if strings.EqualFold(strings.TrimSpace(attr(el, "medium")), "image") || isImageType(attr(el, "type")) {
			p.add(imgContent, base, attr(el, "url"))
		}
	case "group":
		if !inGroup {
			return children(dec, func(c xml.StartElement) error { return p.media(dec, c, base, true) })
		}
	}
	return dec.Skip()
}
