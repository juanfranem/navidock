// Package youtube is the built-in "YouTube" integration: the newest videos of
// the channels and playlists a card lists, read from YouTube's public feeds
// with no key (M7a, ADR 0040). Items are plain text with links (ADR 0019
// Q5 = A), plus a thumbnail URL built from the video id (M7e, Q1 = B) that
// the browser loads only while remote images are allowed.
package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/feed"
)

const (
	defaultBase   = "https://www.youtube.com"
	feedPath      = "/feeds/videos.xml"
	maxChannels   = 50
	defaultLimit  = 15
	maxBodyBytes  = 1 << 20
	parallelFeeds = 4
	recentWindow  = 24 * time.Hour
)

// Limits of the list view (integration.CheckValue cuts to the same).
const (
	maxTitle  = 300
	maxSource = 100
)

// YouTube implements integration.Integration and OptionsValidator.
type YouTube struct {
	base string
	// cache holds the channel ids of resolved @handles (M13d2); copies of the
	// value share it.
	cache *handleCache
}

// New returns the YouTube integration for the real service.
func New() YouTube { return newWithBase(defaultBase) }

// newWithBase points the integration at another server (tests only); user
// text never chooses the host.
func newWithBase(base string) YouTube { return YouTube{base: base, cache: newHandleCache()} }

// Manifest implements integration.Integration.
func (YouTube) Manifest() integration.Manifest {
	one, fifty := 1, 50
	return integration.Manifest{
		ID: "youtube", Version: "1.1.0", Contract: integration.ContractVersion, Category: integration.CategoryInfo,
		Cards: []integration.CardSpec{{
			Type: "youtube.videos", LabelKey: "card", View: "list", Stat: true,
			TTL: 30 * time.Minute, W: 2, H: 4,
			Fields: []integration.Field{
				{Key: "channels", Type: integration.FieldList, Items: integration.FieldText, MaxItems: maxChannels,
					LabelKey: "channels", HelpKey: "channelsHelp", Required: true, Import: integration.ImportYouTubeTakeout},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &fifty,
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
				{Key: "hideShorts", Type: integration.FieldBoolean, LabelKey: "hideShorts",
					Default: json.RawMessage("true")},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"card":         "YouTube",
				"channels":     "Channels",
				"channelsHelp": "One per line, up to 50: a channel @handle (@name), a channel ID (it starts with UC), a channel address (youtube.com/@name or youtube.com/channel/…) or a playlist. NaviDock looks up a @handle on the channel's YouTube page once a week; if that fails, use the channel ID: open the channel page, click its description, then \"Share channel\" → \"Copy channel ID\".",
				"limit":        "Videos shown",
				"hideShorts":   "Hide Shorts",
			},
			"es": {
				"card":         "YouTube",
				"channels":     "Canales",
				"channelsHelp": "Uno por línea, hasta 50: el @nombre de un canal (@nombre), su ID (empieza por UC), la dirección del canal (youtube.com/@nombre o youtube.com/channel/…) o una lista de reproducción. NaviDock busca el @nombre en la página del canal en YouTube una vez por semana; si falla, usa el ID del canal: abre la página del canal, pulsa en su descripción y luego en «Compartir canal» → «Copiar ID del canal».",
				"limit":        "Vídeos mostrados",
				"hideShorts":   "Ocultar Shorts",
			},
		},
	}
}

type options struct {
	Channels   []string `json:"channels"`
	Limit      int      `json:"limit"`
	HideShorts *bool    `json:"hideShorts"`
}

// ValidateOptions implements integration.OptionsValidator: every entry must
// name a channel or playlist feed.
func (YouTube) ValidateOptions(_ string, raw json.RawMessage, path string) []integration.Problem {
	var o options
	if json.Unmarshal(raw, &o) != nil {
		return []integration.Problem{{Path: path, Code: "invalid_format"}}
	}
	var problems []integration.Problem
	for i, s := range o.Channels {
		if _, ok := parseEntry(s); !ok {
			problems = append(problems, integration.Problem{Path: fmt.Sprintf("%s.channels[%d]", path, i), Code: "invalid_format"})
		}
	}
	return problems
}

// Fetch implements integration.Integration: every distinct feed is fetched
// (four at a time), the videos merged, de-duplicated, sorted by publication,
// Shorts dropped if asked, and cut to the limit. One working feed is enough;
// if none works, the first entry's error is returned.
func (y YouTube) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	if err := json.Unmarshal(card.Options, &o); err != nil || len(o.Channels) == 0 {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	if o.Limit <= 0 {
		o.Limit = defaultLimit
	}
	hideShorts := o.HideShorts == nil || *o.HideShorts

	// The valid entries, without duplicates, in card order.
	var entries []entry
	for _, s := range o.Channels {
		if e, ok := parseEntry(s); ok && !slices.Contains(entries, e) {
			entries = append(entries, e)
		}
	}
	// Handles become channel entries first (the cache answers most of them),
	// then the feeds are fetched; both take turns at the same four slots.
	resolved := slices.Clone(entries)
	errs := make([]error, len(entries))
	var handles []int
	for i, e := range entries {
		if e.kind == kindHandle {
			handles = append(handles, i)
		}
	}
	parallel(ctx, len(handles), func(n int) error {
		i := handles[n]
		id, err := y.resolve(ctx, env, entries[i].id)
		resolved[i] = entry{kindChannel, id}
		return err
	}, func(n int, err error) { errs[handles[n]] = err })

	// A handle and the channel it names are one feed.
	var feeds []entry
	feedOf := make([]int, len(entries))
	for i, e := range resolved {
		if errs[i] != nil {
			continue
		}
		j := slices.Index(feeds, e)
		if j < 0 {
			j, feeds = len(feeds), append(feeds, e)
		}
		feedOf[i] = j
	}
	results := make([]feed.Feed, len(feeds))
	feedErrs := make([]error, len(feeds))
	parallel(ctx, len(feeds), func(j int) (err error) {
		results[j], err = y.fetchFeed(ctx, env, feeds[j])
		return err
	}, func(j int, err error) { feedErrs[j] = err })

	var ok []feed.Feed
	for j := range feeds {
		if feedErrs[j] == nil {
			ok = append(ok, results[j])
		}
	}
	if len(ok) == 0 {
		if len(entries) == 0 {
			return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.New("not a channel or playlist")}
		}
		// Every entry failed: show the first valid entry's real error.
		if errs[0] != nil {
			return integration.Value{}, errs[0]
		}
		return integration.Value{}, feedErrs[feedOf[0]]
	}
	items := merge(ok, hideShorts)
	stat := &integration.Stat{Value: strconv.Itoa(countRecent(items, env.Now()))}
	if len(o.Channels) == 1 {
		stat.Label = cut(ok[0].Title, maxSource)
	}
	data, err := json.Marshal(struct {
		Items []listItem `json:"items"`
	}{items[:min(len(items), o.Limit)]})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Stat: stat, Data: data}, nil
}

// parallel runs do for 0..n-1, at most parallelFeeds at a time, and hands each
// error (nil included) to done; a cancelled ctx fails the ones not started.
// done is called from the worker, once per index, each index apart.
func parallel(ctx context.Context, n int, do func(i int) error, done func(i int, err error)) {
	sem := make(chan struct{}, parallelFeeds)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				done(i, ctx.Err())
				return
			}
			defer func() { <-sem }()
			done(i, do(i))
		}()
	}
	wg.Wait()
}

// fetchFeed downloads and parses one feed. The address is built here from a
// validated id: user text is never used as a URL.
func (y YouTube) fetchFeed(ctx context.Context, env integration.Env, e entry) (feed.Feed, error) {
	u := y.base + feedPath + "?" + url.Values{e.kind: {e.id}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return feed.Feed{}, err
	}
	req.Header.Set("Accept", "application/atom+xml, application/xml;q=0.9, text/xml;q=0.8")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return feed.Feed{}, err
	}
	if err := integration.StatusError(resp.StatusCode); err != nil {
		_ = resp.Body.Close()
		return feed.Feed{}, err
	}
	body, err := integration.ReadBody(resp, maxBodyBytes)
	if err != nil {
		return feed.Feed{}, err
	}
	f, err := feed.Parse(body, resp.Request.URL)
	if err != nil {
		return feed.Feed{}, &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
	}
	return f, nil
}

// listItem is one video of the list view.
type listItem struct {
	Title  string `json:"title"`
	URL    string `json:"url,omitempty"`
	Source string `json:"source,omitempty"`
	Time   string `json:"time,omitempty"`
	Image  string `json:"image,omitempty"`

	published time.Time
}

// merge joins the feeds in entry order: videos without a title are skipped,
// Shorts too if asked, duplicates (same link) keep their first copy, then
// dated videos come newest first by publication (YouTube moves "updated" when
// a video's statistics change) and undated ones after, in feed order.
func merge(feeds []feed.Feed, hideShorts bool) []listItem {
	seen := map[string]bool{}
	var items []listItem
	for _, f := range feeds {
		source := cut(f.Title, maxSource)
		for _, fi := range f.Items {
			it := listItem{Title: cut(fi.Title, maxTitle), URL: fi.URL, Source: source, Image: thumbnail(fi.URL), published: fi.Published}
			if it.published.IsZero() {
				it.published = fi.Updated
			}
			if !it.published.IsZero() {
				it.Time = it.published.UTC().Format(time.RFC3339)
			}
			key := "u\x00" + it.URL
			if it.URL == "" {
				key = "t\x00" + it.Title + "\x00" + it.Source
			}
			if it.Title == "" || hideShorts && isShort(it.URL) || seen[key] {
				continue
			}
			seen[key] = true
			items = append(items, it)
		}
	}
	slices.SortStableFunc(items, func(a, b listItem) int {
		switch {
		case a.published.IsZero() && b.published.IsZero():
			return 0
		case a.published.IsZero():
			return 1
		case b.published.IsZero():
			return -1
		}
		return b.published.Compare(a.published)
	})
	return items
}

// isShort reports whether a video link is a Short (/shorts/<id>).
func isShort(link string) bool {
	u, err := url.Parse(link)
	return err == nil && strings.HasPrefix(u.Path, "/shorts/")
}

// thumbnail returns the thumbnail URL of a video link (/watch?v=<id> or
// /shorts/<id> on a YouTube host), or "" when the link has no valid id. The
// URL is a fixed prefix and suffix around the validated id (M7e, Q1 = B).
func thumbnail(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.User != nil || !youtubeHosts[strings.ToLower(u.Host)] {
		return ""
	}
	var id string
	switch {
	case u.Path == "/watch":
		id = u.Query().Get("v")
	case strings.HasPrefix(u.Path, "/shorts/"):
		id = strings.TrimSuffix(strings.TrimPrefix(u.Path, "/shorts/"), "/")
	}
	if !videoIDPattern.MatchString(id) {
		return ""
	}
	return "https://i.ytimg.com/vi/" + id + "/mqdefault.jpg"
}

// countRecent counts the videos published within the last 24 hours.
func countRecent(items []listItem, now time.Time) int {
	n := 0
	for _, it := range items {
		if !it.published.IsZero() && it.published.After(now.Add(-recentWindow)) {
			n++
		}
	}
	return n
}

// cut shortens s to n runes.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
