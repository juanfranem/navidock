package emby

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/nowplaying"
)

// ticksPerSecond is Emby's time unit: 100 ns.
const ticksPerSecond = 10_000_000

// maxLeftTicks bounds the time left that gets an eta (a week): longer is not
// a real stream, and it keeps the time arithmetic far from overflow.
const maxLeftTicks = 7 * 24 * 3600 * ticksPerSecond

// maxSessions is the progress view's item limit.
const maxSessions = 50

// session holds the SessionInfo fields the now playing card uses (Emby REST
// API docs); other fields are ignored.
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
}

type nowPlayingOptions struct {
	ShowUsers bool `json:"showUsers"`
}

// nowPlaying is the server's sessions that play something (ADR 0025
// Decision 2): GET /emby/Sessions with the key alone, no user needed.
func nowPlaying(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o nowPlayingOptions
	err := json.Unmarshal(card.Options, &o)
	base, berr := baseURL(card.Connection)
	if err != nil || berr != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(err, berr)}
	}
	d, err := readSessions(ctx, env, base, o.ShowUsers)
	if err != nil {
		return integration.Value{}, err
	}
	data, err := json.Marshal(d)
	if err != nil {
		return integration.Value{}, err
	}
	// The stat label stays empty: the UI shows the card's name (ADR 0024).
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(len(d.Items))}}, nil
}

// readSessions asks for the sessions and maps them to progress items.
func readSessions(ctx context.Context, env integration.Env, base *url.URL, showUsers bool) (progressData, error) {
	u := api(base, "Sessions")
	u.RawQuery = url.Values{"ActiveWithinSeconds": {"960"}}.Encode()
	body, err := get(ctx, env, u.String())
	if err != nil {
		return progressData{}, err
	}
	now := time.Now
	if env.Now != nil {
		now = env.Now
	}
	return parseSessions(body, base, showUsers, now())
}

// Read returns what the server is playing for the merged now-playing card
// (M18d). It sends the request of the emby.now-playing card on env.HTTP.
func Read(ctx context.Context, conn *integration.Connection, env integration.Env, showUsers bool) ([]nowplaying.Session, error) {
	base, err := baseURL(conn)
	if err != nil {
		return nil, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	d, err := readSessions(ctx, env, base, showUsers)
	if err != nil {
		return nil, err
	}
	out := make([]nowplaying.Session, len(d.Items))
	for i, it := range d.Items {
		out[i] = nowplaying.Session{Title: it.Title, Subtitle: it.Subtitle, Summary: it.Summary,
			URL: it.URL, Progress: it.Progress, State: it.State, ETA: it.ETA}
	}
	return out, nil
}

// parseSessions maps the SessionInfo array of GET /Sessions to progress
// items, in upstream order; sessions that play nothing are skipped. Without
// showUsers, user and device names are left out of the value entirely
// (ADR 0025 Decision 3).
func parseSessions(body []byte, base *url.URL, showUsers bool, now time.Time) (progressData, error) {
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
		if pi, ok := toProgressItem(s, base, showUsers, now); ok {
			out.Items = append(out.Items, pi)
		}
	}
	return out, nil
}

// toProgressItem maps one session; ok is false when it plays nothing with a
// name.
func toProgressItem(s session, base *url.URL, showUsers bool, now time.Time) (pi progressItem, ok bool) {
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
