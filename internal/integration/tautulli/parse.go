package tautulli

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// num holds a number Tautulli sends as a string or as a number, or leaves
// empty or null.
type num string

func (n *num) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		*n = ""
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		*n = num(strings.TrimSpace(str))
		return nil
	}
	if s == "true" || s == "false" || strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
		return errors.New("not a number")
	}
	*n = num(s)
	return nil
}

// float returns the value, ok false when it is empty or not a finite number.
func (n num) float() (float64, bool) {
	f, err := strconv.ParseFloat(string(n), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// key is a rating key: digits only, 1 to 10, not starting with 0; "" if it
// is anything else.
func (n num) key() string {
	if keyPattern.MatchString(string(n)) {
		return string(n)
	}
	return ""
}

var keyPattern = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)

// unixTime reads Unix seconds as RFC 3339 in UTC, "" if it cannot (or is 0).
func (n num) unixTime() string {
	f, ok := n.float()
	if !ok || f <= 0 || f > 1e11 {
		return ""
	}
	return time.Unix(int64(f), 0).UTC().Format(time.RFC3339)
}

func round(f float64) int64 { return int64(math.Round(f)) }

// Shapes of a cover (ADR 0064).
const (
	shapePoster = "poster"
	shapeSquare = "square"
)

// imageRef starts a card image reference (ADR 0047); posters are `rk-<id>`,
// square covers `rks-<id>`.
const imageRef = "card-image:"

// coverTarget is the image target of a cover owner: "" without a valid key.
func coverTarget(owner num, shape string) string {
	id := owner.key()
	if id == "" {
		return ""
	}
	if shape == shapeSquare {
		return "rks-" + id
	}
	return "rk-" + id
}

// infoLink opens a rating key in Tautulli's web UI, "" for anything that is
// not a key: only the connection's own address and a checked key make a link.
func infoLink(base *url.URL, rk num) string {
	id := rk.key()
	if base == nil || id == "" {
		return ""
	}
	return base.String() + "/info?rating_key=" + id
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

// --- activity ---------------------------------------------------------------

type activityData struct {
	StreamCount num        `json:"stream_count"`
	Sessions    *[]session `json:"sessions"`
}

type session struct {
	FullTitle    string `json:"full_title"`
	Title        string `json:"title"`
	MediaType    string `json:"media_type"`
	State        string `json:"state"`
	ProgressPct  num    `json:"progress_percent"`
	ViewOffset   num    `json:"view_offset"`
	Duration     num    `json:"duration"`
	Product      string `json:"product"`
	Player       string `json:"player"`
	FriendlyName string `json:"friendly_name"`
	RatingKey    num    `json:"rating_key"`
	ParentRating num    `json:"parent_rating_key"`
	GrandRating  num    `json:"grandparent_rating_key"`
}

// progressData is the progress view's value (ADR 0024).
type progressData struct {
	Items []progressItem `json:"items"`
}

type progressItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Progress *int64 `json:"progress,omitempty"`
	State    string `json:"state,omitempty"`
	ETA      string `json:"eta,omitempty"`
	Image    string `json:"image,omitempty"`
	Shape    string `json:"shape,omitempty"`
}

// maxSessions is the progress view's item limit.
const maxSessions = 50

// maxLeft bounds the time left that gets an eta (a week).
const maxLeft = 7 * 24 * time.Hour

// parseActivity maps get_activity to progress items, in upstream order, and
// the stream count of the stat. Without showUsers, user and player names are
// left out of the value entirely; without covers there is no image key.
func parseActivity(d activityData, base *url.URL, showUsers, covers bool, now time.Time) (progressData, int, error) {
	if d.Sessions == nil {
		return progressData{}, 0, invalid(errors.New("no sessions array"))
	}
	out := progressData{Items: []progressItem{}}
	for _, s := range *d.Sessions {
		if len(out.Items) == maxSessions {
			break
		}
		if pi, ok := toProgressItem(s, showUsers, covers, now); ok {
			out.Items = append(out.Items, pi)
		}
	}
	count := len(out.Items)
	if f, ok := d.StreamCount.float(); ok && f >= 0 && f <= 1e6 {
		count = int(f)
	}
	return out, count, nil
}

func toProgressItem(s session, showUsers, covers bool, now time.Time) (pi progressItem, ok bool) {
	pi.Title = strings.TrimSpace(s.FullTitle)
	if pi.Title == "" {
		pi.Title = strings.TrimSpace(s.Title)
	}
	if pi.Title == "" {
		return progressItem{}, false
	}
	pi.Subtitle = strings.TrimSpace(s.Product)
	if showUsers {
		if who := joinNonEmpty(" · ", s.FriendlyName, s.Player); who != "" {
			pi.Subtitle = who
		}
	}
	switch s.State {
	case "paused":
		pi.State = "paused"
	case "playing", "buffering":
		pi.State = "active"
	}
	if f, ok := s.ProgressPct.float(); ok {
		p := min(max(round(f), 0), 100)
		pi.Progress = &p
	}
	if s.State == "playing" {
		dur, dok := s.Duration.float()
		off, _ := s.ViewOffset.float()
		if left := time.Duration(dur-max(off, 0)) * time.Millisecond; dok && dur > 0 && dur < 1e12 && left > 0 && left <= maxLeft {
			pi.ETA = now.Add(left).UTC().Format(time.RFC3339)
		}
	}
	if covers {
		owner, shape := s.RatingKey, shapePoster
		switch s.MediaType {
		case "episode":
			owner = s.GrandRating
		case "track":
			owner, shape = s.ParentRating, shapeSquare
		}
		if t := coverTarget(owner, shape); t != "" {
			pi.Image, pi.Shape = imageRef+t, shape
		}
	}
	return pi, true
}

// --- history ----------------------------------------------------------------

type historyData struct {
	Data *[]historyRow `json:"data"`
}

type historyRow struct {
	FullTitle       string `json:"full_title"`
	Title           string `json:"title"`
	Date            num    `json:"date"`
	Stopped         num    `json:"stopped"`
	PercentComplete num    `json:"percent_complete"`
	FriendlyName    string `json:"friendly_name"`
	RatingKey       num    `json:"rating_key"`
}

type listData struct {
	Items []listItem `json:"items"`
}

type listItem struct {
	Title   string `json:"title"`
	URL     string `json:"url,omitempty"`
	Source  string `json:"source,omitempty"`
	Time    string `json:"time,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// parseHistory maps get_history rows to at most limit list items. The user's
// name is only in the value with showUsers.
func parseHistory(d historyData, base *url.URL, limit int, showUsers bool) (listData, error) {
	if d.Data == nil {
		return listData{}, invalid(errors.New("no data array"))
	}
	out := listData{Items: []listItem{}}
	for _, r := range *d.Data {
		if len(out.Items) == limit {
			break
		}
		title := strings.TrimSpace(r.FullTitle)
		if title == "" {
			title = strings.TrimSpace(r.Title)
		}
		if title == "" {
			continue
		}
		li := listItem{Title: title, URL: infoLink(base, r.RatingKey)}
		if li.Time = r.Stopped.unixTime(); li.Time == "" {
			li.Time = r.Date.unixTime()
		}
		if f, ok := r.PercentComplete.float(); ok {
			li.Source = strconv.FormatInt(min(max(round(f), 0), 100), 10) + "%"
		}
		if showUsers {
			li.Summary = strings.TrimSpace(r.FriendlyName)
		}
		out.Items = append(out.Items, li)
	}
	return out, nil
}

// --- recently added ---------------------------------------------------------

type addedData struct {
	RecentlyAdded *[]addedRow `json:"recently_added"`
}

type addedRow struct {
	Title        string `json:"title"`
	ParentTitle  string `json:"parent_title"`
	GrandTitle   string `json:"grandparent_title"`
	MediaType    string `json:"media_type"`
	AddedAt      num    `json:"added_at"`
	Year         num    `json:"year"`
	RatingKey    num    `json:"rating_key"`
	ParentRating num    `json:"parent_rating_key"`
	GrandRating  num    `json:"grandparent_rating_key"`
}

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

// parseAdded maps get_recently_added to at most limit poster items.
func parseAdded(d addedData, base *url.URL, limit int) (posterData, error) {
	if d.RecentlyAdded == nil {
		return posterData{}, invalid(errors.New("no recently_added array"))
	}
	out := posterData{Items: []posterItem{}}
	for _, r := range *d.RecentlyAdded {
		if len(out.Items) == limit {
			break
		}
		if pi, ok := toPosterItem(r, base); ok {
			out.Items = append(out.Items, pi)
		}
	}
	return out, nil
}

func toPosterItem(r addedRow, base *url.URL) (pi posterItem, ok bool) {
	title, subtitle := strings.TrimSpace(r.Title), ""
	if y, yok := r.Year.float(); yok && y > 0 && y < 10000 {
		subtitle = strconv.Itoa(int(y))
	}
	owner, shape := r.RatingKey, shapePoster
	switch r.MediaType {
	case "episode":
		// The show's poster and name; the episode is the subtitle.
		subtitle = title
		if g := strings.TrimSpace(r.GrandTitle); g != "" {
			title = g
		}
		owner = r.GrandRating
	case "season":
		subtitle = title
		if p := strings.TrimSpace(r.ParentTitle); p != "" {
			title = p
		}
	case "album":
		subtitle, shape = strings.TrimSpace(r.ParentTitle), shapeSquare
	case "track":
		subtitle, shape = strings.TrimSpace(r.GrandTitle), shapeSquare
		owner = r.ParentRating
	case "artist":
		shape = shapeSquare
	case "movie", "show":
	default:
		// An unknown type keeps its text and link, without a cover or shape.
		shape, owner = "", ""
	}
	if title == "" {
		return posterItem{}, false
	}
	pi = posterItem{Title: title, Subtitle: subtitle, Time: r.AddedAt.unixTime(), URL: infoLink(base, r.RatingKey), Shape: shape}
	if t := coverTarget(owner, shape); t != "" {
		pi.Image = imageRef + t
	}
	return pi, true
}
