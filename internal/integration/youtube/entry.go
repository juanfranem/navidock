package youtube

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Feed kinds: the query parameter of /feeds/videos.xml that names the feed.
const (
	kindChannel  = "channel_id"
	kindPlaylist = "playlist_id"
	// kindHandle is not a feed kind: the entry holds a lower-cased @handle
	// (without the @) that the resolver turns into a kindChannel entry.
	kindHandle = "handle"

	maxHandleRunes = 30
)

var (
	channelIDPattern  = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
	playlistIDPattern = regexp.MustCompile(`^(PL|UU|OL)[A-Za-z0-9_-]{10,64}$`)
	videoIDPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	youtubeHosts      = map[string]bool{"youtube.com": true, "www.youtube.com": true, "m.youtube.com": true}
	// handlePattern: starts with a letter or digit; ends with a letter, digit
	// or combining mark (Hindi, Thai and Tamil words end in vowel signs);
	// letters, digits, marks and "_", "-", ".", "·" between. The length (1-30
	// runes) is checked apart.
	handlePattern = regexp.MustCompile(`^[\p{L}\p{N}](?:[\p{L}\p{N}\p{M}_.\x{B7}-]*[\p{L}\p{N}\p{M}])?$`)
)

// entry is one feed of a card: a channel or a playlist id, or a handle still
// to be resolved to a channel id.
type entry struct{ kind, id string }

// parseEntry reads one line of the channels option: a channel id, a playlist
// id, an @handle, or a youtube.com channel, @handle, playlist or feed address.
// /c/ and /user/ addresses are refused: only the Data API can turn them into
// an id.
func parseEntry(s string) (entry, bool) {
	s = strings.TrimSpace(s)
	if h, ok := strings.CutPrefix(s, "@"); ok {
		return handleEntry(h)
	}
	if e, ok := idEntry(kindChannel, s); ok {
		return e, true
	}
	if e, ok := idEntry(kindPlaylist, s); ok {
		return e, true
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.User != nil || !youtubeHosts[strings.ToLower(u.Host)] {
		return entry{}, false
	}
	q := u.Query()
	switch {
	case strings.HasPrefix(u.Path, "/@"):
		h, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/@"), "/")
		return handleEntry(h)
	case strings.HasPrefix(u.Path, "/channel/"):
		id, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/channel/"), "/")
		return idEntry(kindChannel, id)
	case u.Path == "/playlist":
		return idEntry(kindPlaylist, q.Get("list"))
	case u.Path == "/feeds/videos.xml" && q.Has(kindChannel):
		return idEntry(kindChannel, q.Get(kindChannel))
	case u.Path == "/feeds/videos.xml":
		return idEntry(kindPlaylist, q.Get(kindPlaylist))
	}
	return entry{}, false
}

// handleEntry checks h (without the @) and lower-cases it: handles are not
// case-sensitive, so @Foo and @foo are one entry.
func handleEntry(h string) (entry, bool) {
	if n := utf8.RuneCountInString(h); n < 1 || n > maxHandleRunes || !handlePattern.MatchString(h) {
		return entry{}, false
	}
	return entry{kindHandle, strings.ToLower(h)}, true
}

// idEntry checks id against the pattern of kind.
func idEntry(kind, id string) (entry, bool) {
	p := channelIDPattern
	if kind == kindPlaylist {
		p = playlistIDPattern
	}
	if !p.MatchString(id) {
		return entry{}, false
	}
	return entry{kind, id}, true
}
