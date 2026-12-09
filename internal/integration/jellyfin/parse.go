package jellyfin

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// item holds the BaseItemDto fields the card uses (OpenAPI 12.4.0); other
// fields are ignored.
type item struct {
	Name              string   `json:"Name"`
	ID                string   `json:"Id"`
	ServerID          string   `json:"ServerId"`
	Type              string   `json:"Type"`
	SeriesName        string   `json:"SeriesName"`
	ParentIndexNumber *int     `json:"ParentIndexNumber"`
	IndexNumber       *int     `json:"IndexNumber"`
	ProductionYear    *int     `json:"ProductionYear"`
	AlbumArtist       string   `json:"AlbumArtist"`
	Artists           []string `json:"Artists"`
	DateCreated       string   `json:"DateCreated"`
	// RunTimeTicks is the length in ticks (10⁷ per second); absent for
	// live TV.
	RunTimeTicks *int64 `json:"RunTimeTicks"`
	// Image fields (ADR 0064): the primary image tag of the item, and the
	// owner and tag of its series (episodes) or album (tracks) image.
	ImageTags             map[string]string `json:"ImageTags"`
	SeriesID              string            `json:"SeriesId"`
	SeriesPrimaryImageTag string            `json:"SeriesPrimaryImageTag"`
	AlbumID               string            `json:"AlbumId"`
	AlbumPrimaryImageTag  string            `json:"AlbumPrimaryImageTag"`
}

// listData is the list view's value.
type listData struct {
	Items []listItem `json:"items"`
}

type listItem struct {
	Title  string `json:"title"`
	URL    string `json:"url,omitempty"`
	Source string `json:"source,omitempty"`
	Time   string `json:"time,omitempty"`
}

// parseItems maps a BaseItemDtoQueryResult to at most limit list items, in
// upstream order; base is the server's address, for links.
func parseItems(body []byte, base *url.URL, limit int) (listData, error) {
	var r struct {
		Items *[]item `json:"Items"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return listData{}, invalid(err)
	}
	if r.Items == nil {
		return listData{}, invalid(errors.New("no Items array"))
	}
	out := listData{Items: []listItem{}}
	for _, it := range *r.Items {
		if len(out.Items) == limit {
			break
		}
		if li, ok := toListItem(it, base); ok {
			out.Items = append(out.Items, li)
		}
	}
	return out, nil
}

// itemID is a Jellyfin item id: 32 hex digits, or a hyphenated UUID.
var itemID = regexp.MustCompile(`^(?:[0-9A-Fa-f]{32}|[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12})$`)

// link opens the item in Jellyfin's web client, or is "" when the id is not
// one: only the server's own address and a checked id make up a link.
func link(base *url.URL, it item) string {
	if base == nil || !itemID.MatchString(it.ID) {
		return ""
	}
	s := base.String() + "/web/#/details?id=" + it.ID
	if it.ServerID != "" {
		s += "&serverId=" + url.QueryEscape(it.ServerID)
	}
	return s
}

// toListItem maps one item; ok is false for an item without a name.
func toListItem(it item, base *url.URL) (li listItem, ok bool) {
	if strings.TrimSpace(it.Name) == "" {
		return listItem{}, false
	}
	li.Title = it.Name
	li.URL = link(base, it)
	switch it.Type {
	case "Movie":
		if it.ProductionYear != nil {
			li.Source = strconv.Itoa(*it.ProductionYear)
		}
	case "Episode":
		if it.SeriesName != "" {
			li.Title = it.SeriesName
		}
		li.Source = it.Name
		if it.ParentIndexNumber != nil && it.IndexNumber != nil {
			li.Source = fmt.Sprintf("S%02dE%02d · %s", *it.ParentIndexNumber, *it.IndexNumber, it.Name)
		}
	case "MusicAlbum":
		li.Source = it.AlbumArtist
	}
	li.Time = parseTime(it.DateCreated)
	return li, true
}

// Shapes of a cover (ADR 0064): movies and series have 2:3 posters, albums
// square covers.
const (
	shapePoster = "poster"
	shapeSquare = "square"
)

// imageRef starts an item's card image reference (ADR 0047).
const imageRef = "card-image:"

// imageTarget is what an image target looks like: an item id as 32 lowercase
// hex digits (ADR 0064 Decision 5).
var imageTarget = regexp.MustCompile(`^[0-9a-f]{32}$`)

// imageOwner normalises an item id to 32 lowercase hex digits, the form of an
// image target; ok is false for anything that is not an id.
func imageOwner(id string) (string, bool) {
	if !itemID.MatchString(id) {
		return "", false
	}
	return strings.ToLower(strings.ReplaceAll(id, "-", "")), true
}

// shapeOf is the cover shape of an item type, "" for types without covers.
func shapeOf(typ string) string {
	switch typ {
	case "Movie", "Episode":
		return shapePoster
	case "MusicAlbum", "Audio":
		return shapeSquare
	}
	return ""
}

// cover returns the image target of an item and its shape: the item's own
// primary image (movies, albums), its series' (episodes) or its album's
// (tracks), only when the matching image tag says it exists. The target is ""
// when there is no cover. Upstream image URLs are never used.
func cover(it item) (target, shape string) {
	var owner, tag string
	switch it.Type {
	case "Movie", "MusicAlbum":
		owner, tag = it.ID, it.ImageTags["Primary"]
	case "Episode":
		owner, tag = it.SeriesID, it.SeriesPrimaryImageTag
	case "Audio":
		owner, tag = it.AlbumID, it.AlbumPrimaryImageTag
	}
	if tag == "" {
		return "", shapeOf(it.Type)
	}
	id, ok := imageOwner(owner)
	if !ok {
		return "", shapeOf(it.Type)
	}
	return id, shapeOf(it.Type)
}

// posterData is the posters view's value (ADR 0064).
type posterData struct {
	Items []posterItem `json:"items"`
}

type posterItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Time     string `json:"time,omitempty"`
	URL      string `json:"url,omitempty"`
	Image    string `json:"image,omitempty"`
	Shape    string `json:"shape,omitempty"`
}

// parsePosters maps a BaseItemDtoQueryResult to at most limit poster items,
// in upstream order, with the same titles, subtitles, times and links as
// parseItems.
func parsePosters(body []byte, base *url.URL, limit int) (posterData, error) {
	var r struct {
		Items *[]item `json:"Items"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return posterData{}, invalid(err)
	}
	if r.Items == nil {
		return posterData{}, invalid(errors.New("no Items array"))
	}
	out := posterData{Items: []posterItem{}}
	for _, it := range *r.Items {
		if len(out.Items) == limit {
			break
		}
		li, ok := toListItem(it, base)
		if !ok {
			continue
		}
		pi := posterItem{Title: li.Title, Subtitle: li.Source, Time: li.Time, URL: li.URL}
		target, shape := cover(it)
		pi.Shape = shape
		if target != "" {
			pi.Image = imageRef + target
		}
		out.Items = append(out.Items, pi)
	}
	return out, nil
}

// ticksPerSecond is Jellyfin's time unit: 100 ns.
const ticksPerSecond = 10_000_000

// maxLeftTicks bounds the time left that gets an eta (a week): longer is
// not a real stream, and it keeps the time arithmetic far from overflow.
const maxLeftTicks = 7 * 24 * 3600 * ticksPerSecond

// session holds the SessionInfoDto fields the now playing card uses
// (OpenAPI 12.4.0); other fields are ignored.
type session struct {
	PlayState      playState `json:"PlayState"`
	UserName       string    `json:"UserName"`
	Client         string    `json:"Client"`
	DeviceName     string    `json:"DeviceName"`
	NowPlayingItem *item     `json:"NowPlayingItem"`
}

// playState holds the PlayerStateInfo fields the card uses.
type playState struct {
	PositionTicks *int64 `json:"PositionTicks"`
	IsPaused      bool   `json:"IsPaused"`
}

// progressData is the progress view's value (ADR 0024).
type progressData struct {
	Items []progressItem `json:"items"`
}

type progressItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Summary  string `json:"summary,omitempty"`
	URL      string `json:"url,omitempty"`
	Progress *int64 `json:"progress,omitempty"`
	State    string `json:"state,omitempty"`
	ETA      string `json:"eta,omitempty"`
	// Image and Shape: the cover of the row (ADR 0064), only with covers on
	// and an image that exists.
	Image string `json:"image,omitempty"`
	Shape string `json:"shape,omitempty"`
}

// maxSessions is the progress view's item limit.
const maxSessions = 50

// parseSessions maps the SessionInfoDto array of GET /Sessions to progress
// items, in upstream order; sessions that play nothing are skipped. Without
// showUsers, user and device names are left out of the value entirely
// (ADR 0025 Decision 3). With covers, items carry the image reference of
// their poster or album cover (ADR 0064); without, no image key at all.
func parseSessions(body []byte, base *url.URL, showUsers, covers bool, now time.Time) (progressData, error) {
	var sessions *[]session
	if err := json.Unmarshal(body, &sessions); err != nil {
		return progressData{}, invalid(err)
	}
	if sessions == nil {
		return progressData{}, invalid(errors.New("no sessions array"))
	}
	out := progressData{Items: []progressItem{}}
	for _, s := range *sessions {
		if len(out.Items) == maxSessions {
			break
		}
		if pi, ok := toProgressItem(s, base, showUsers, covers, now); ok {
			out.Items = append(out.Items, pi)
		}
	}
	return out, nil
}

// toProgressItem maps one session; ok is false when it plays nothing with
// a name.
func toProgressItem(s session, base *url.URL, showUsers, covers bool, now time.Time) (pi progressItem, ok bool) {
	it := s.NowPlayingItem
	if it == nil || strings.TrimSpace(it.Name) == "" {
		return progressItem{}, false
	}
	pi.Title = it.Name
	switch it.Type {
	case "Movie":
		if it.ProductionYear != nil {
			pi.Summary = strconv.Itoa(*it.ProductionYear)
		}
	case "Episode":
		pi.Summary = it.Name
		if it.SeriesName != "" {
			pi.Title = it.SeriesName + " · " + it.Name
			if it.ParentIndexNumber != nil && it.IndexNumber != nil {
				pi.Title = fmt.Sprintf("%s · S%02dE%02d", it.SeriesName, *it.ParentIndexNumber, *it.IndexNumber)
			}
		}
	case "Audio":
		pi.Summary = strings.Join(it.Artists, ", ")
		if pi.Summary == "" {
			pi.Summary = it.AlbumArtist
		}
	}
	pi.Subtitle = s.Client
	if showUsers {
		if who := joinNonEmpty(" · ", s.UserName, s.DeviceName); who != "" {
			pi.Subtitle = who
		}
	}
	pi.URL = link(base, *it)
	if covers {
		if target, shape := cover(*it); target != "" {
			pi.Image, pi.Shape = imageRef+target, shape
		}
	}
	pi.State = "active"
	if s.PlayState.IsPaused {
		pi.State = "paused"
	}
	if it.RunTimeTicks != nil && *it.RunTimeTicks > 0 {
		run := *it.RunTimeTicks
		var pos int64
		if s.PlayState.PositionTicks != nil {
			pos = min(max(*s.PlayState.PositionTicks, 0), run)
		}
		// Floats: an absurd runtime from the upstream cannot overflow.
		p := int64(math.Floor(float64(pos) * 100 / float64(run)))
		pi.Progress = &p
		if left := run - pos; left > 0 && left <= maxLeftTicks && !s.PlayState.IsPaused {
			ends := now.Add(time.Duration(left) * (time.Second / ticksPerSecond))
			pi.ETA = ends.UTC().Format(time.RFC3339)
		}
	}
	return pi, true
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

// parseTime reads Jellyfin's DateCreated (up to 7 fractional digits, UTC
// when it has no zone) as RFC 3339 in UTC, or "" if it cannot.
func parseTime(s string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return ""
}
