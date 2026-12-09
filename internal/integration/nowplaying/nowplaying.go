// Package nowplaying is the shared shape of what a media server is playing
// right now (M18d). The jellyfin, plex and emby packages export a Read that
// returns it, built on the request and parser of their own now-playing cards,
// and the merged nowplayingcard integration reads it. It is not an
// integration.
package nowplaying

// Session is one thing a server is playing, as the `progress` view shows it.
// Without showUsers the subtitle holds no user or device name.
type Session struct {
	Title    string
	Subtitle string
	Summary  string
	URL      string
	Progress *int64
	State    string
	ETA      string
}
