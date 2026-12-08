package youtube

import (
	"net/url"
	"regexp"
	"strings"
)

// Feed kinds: the query parameter of /feeds/videos.xml that names the feed.
const (
	kindChannel  = "channel_id"
	kindPlaylist = "playlist_id"
)

var (
	channelIDPattern  = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)
	playlistIDPattern = regexp.MustCompile(`^(PL|UU|OL)[A-Za-z0-9_-]{10,64}$`)
	videoIDPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	youtubeHosts      = map[string]bool{"youtube.com": true, "www.youtube.com": true, "m.youtube.com": true}
)

// entry is one feed of a card: a channel or a playlist id.
type entry struct{ kind, id string }

// parseEntry reads one line of the channels option: a channel id, a playlist
// id, or a youtube.com channel, playlist or feed address. Handles (@name),
// /c/ and /user/ addresses are refused: only the Data API or the channel's
// page can turn them into an id.
func parseEntry(s string) (entry, bool) {
	s = strings.TrimSpace(s)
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
