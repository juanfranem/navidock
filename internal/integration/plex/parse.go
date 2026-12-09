package plex

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// metadata holds the Metadata fields of /status/sessions and of a library
// listing the cards use (PMS API docs); other fields, such as the avatar
// address of a user, are never read.
type metadata struct {
	RatingKey        flexString `json:"ratingKey"`
	Type             string     `json:"type"`
	Title            string     `json:"title"`
	Year             int        `json:"year"`
	AddedAt          int64      `json:"addedAt"`
	Thumb            string     `json:"thumb"`
	GrandparentTitle string     `json:"grandparentTitle"`
	GrandparentThumb string     `json:"grandparentThumb"`
	ParentTitle      string     `json:"parentTitle"`
	ParentThumb      string     `json:"parentThumb"`
	ParentIndex      *int       `json:"parentIndex"`
	Index            *int       `json:"index"`
	// ViewOffset and Duration are in milliseconds.
	ViewOffset *int64 `json:"viewOffset"`
	Duration   *int64 `json:"duration"`
	User       struct {
		Title string `json:"title"`
	} `json:"User"`
	Player struct {
		State   string `json:"state"`
		Product string `json:"product"`
		Title   string `json:"title"`
	} `json:"Player"`
}

// Shapes of a cover (ADR 0064).
const (
	shapePoster = "poster"
	shapeSquare = "square"
)

// imageRef starts an item's card image reference (ADR 0047).
const imageRef = "card-image:"

// thumbPath is the only form of cover path that is used: the server's own
// metadata thumb, with its numeric stamp. Anything else (absolute URLs,
// /:/resources/…) gives no image.
var thumbPath = regexp.MustCompile(`^/library/metadata/([1-9][0-9]{0,9})/thumb/([0-9]{1,12})$`)

// imageTarget is what an image target looks like: p- (poster) or s- (square),
// the rating key and the stamp.
var imageTarget = regexp.MustCompile(`^[ps]-[1-9][0-9]{0,9}-[0-9]{1,12}$`)

// cover returns the image target of an item and its shape: the thumb of the
// item itself (movies, albums), of its show (episodes) or of its album
// (tracks). The target is "" when there is none or its path is not the
// expected form. Upstream image addresses are never used.
func cover(m metadata) (target, shape string) {
	var thumb string
	switch m.Type {
	case "movie":
		thumb, shape = m.Thumb, shapePoster
	case "episode":
		thumb, shape = m.GrandparentThumb, shapePoster
	case "album":
		thumb, shape = m.Thumb, shapeSquare
	case "track":
		thumb, shape = m.ParentThumb, shapeSquare
	default:
		return "", ""
	}
	sub := thumbPath.FindStringSubmatch(thumb)
	if sub == nil {
		return "", shape
	}
	prefix := "p"
	if shape == shapeSquare {
		prefix = "s"
	}
	return prefix + "-" + sub[1] + "-" + sub[2], shape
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

// parseSessions maps the sessions of GET /status/sessions to progress items,
// in upstream order. Without showUsers, user and device names are left out of
// the value entirely (only the app's product name is kept); without covers
// there is no image key at all.
func parseSessions(list []metadata, showUsers, covers bool, now time.Time) progressData {
	out := progressData{Items: []progressItem{}}
	for _, m := range list {
		if len(out.Items) == maxSessions {
			break
		}
		if pi, ok := toProgressItem(m, showUsers, covers, now); ok {
			out.Items = append(out.Items, pi)
		}
	}
	return out
}

func toProgressItem(m metadata, showUsers, covers bool, now time.Time) (pi progressItem, ok bool) {
	var parts []string
	switch m.Type {
	case "episode":
		pi.Title = m.GrandparentTitle
		if pi.Title == "" {
			pi.Title = m.Title
		}
		if m.ParentIndex != nil && m.Index != nil {
			parts = append(parts, fmt.Sprintf("S%02dE%02d · %s", *m.ParentIndex, *m.Index, m.Title))
		} else {
			parts = append(parts, m.Title)
		}
	case "track":
		pi.Title = m.Title
		parts = append(parts, m.GrandparentTitle)
	default:
		pi.Title = m.Title
	}
	if strings.TrimSpace(pi.Title) == "" {
		return progressItem{}, false
	}
	if showUsers {
		parts = append(parts, m.User.Title, m.Player.Title)
	} else {
		parts = append(parts, m.Player.Product)
	}
	pi.Subtitle = joinNonEmpty(" · ", parts...)
	if covers {
		if target, shape := cover(m); target != "" {
			pi.Image, pi.Shape = imageRef+target, shape
		}
	}
	pi.State = "active"
	if m.Player.State == "paused" {
		pi.State = "paused"
	}
	if m.Duration != nil && *m.Duration > 0 {
		dur := *m.Duration
		var pos int64
		if m.ViewOffset != nil {
			pos = min(max(*m.ViewOffset, 0), dur)
		}
		// Floats: an absurd duration from the upstream cannot overflow.
		p := int64(math.Round(float64(pos) * 100 / float64(dur)))
		pi.Progress = &p
		if left := time.Duration(dur-pos) * time.Millisecond; m.Player.State == "playing" && left > 0 && left <= maxLeft {
			pi.ETA = now.Add(left).UTC().Format(time.RFC3339)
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

// posterData is the posters view's value (ADR 0064).
type posterData struct {
	Items []posterItem `json:"items"`
}

type posterItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Time     string `json:"time,omitempty"`
	Image    string `json:"image,omitempty"`
	Shape    string `json:"shape,omitempty"`
}

// toPosterItem maps one newly added item; ok is false for a type the card does
// not show or an item without a title. added is its addedAt, for the merge.
func toPosterItem(m metadata) (pi posterItem, added int64, ok bool) {
	switch m.Type {
	case "movie":
		pi.Title = m.Title
		if m.Year > 0 {
			pi.Subtitle = fmt.Sprint(m.Year)
		}
	case "episode":
		pi.Title = m.GrandparentTitle
		if pi.Title == "" {
			pi.Title = m.Title
		}
		if m.ParentIndex != nil && m.Index != nil {
			pi.Subtitle = fmt.Sprintf("S%02dE%02d", *m.ParentIndex, *m.Index)
		}
	case "album":
		pi.Title, pi.Subtitle = m.Title, m.ParentTitle
	default:
		return posterItem{}, 0, false
	}
	if strings.TrimSpace(pi.Title) == "" {
		return posterItem{}, 0, false
	}
	if m.AddedAt > 0 {
		pi.Time = time.Unix(m.AddedAt, 0).UTC().Format(time.RFC3339)
	}
	target, shape := cover(m)
	pi.Shape = shape
	if target != "" {
		pi.Image = imageRef + target
	}
	return pi, m.AddedAt, true
}
