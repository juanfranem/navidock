// Package news is the built-in "News" integration: one card that merges the
// newest items of up to ten RSS 2.0 or Atom 1.0 feeds (M4e). Items are plain
// text with http/https links only (ADR 0019 Q5 = A), and may carry the https
// picture the feed offers, which viewers' browsers load (ADR 0067); the server
// never requests it.
package news

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/juanfranem/navidock/internal/integration"
	"github.com/juanfranem/navidock/internal/integration/feed"
)

const (
	maxSources      = 10
	defaultLimit    = 10
	maxBodyBytes    = 2 << 20
	parallelSources = 2
	recentWindow    = 24 * time.Hour
	// valueBudget keeps the value under the fetcher's 64 KiB cap with room
	// for the JSON around the items.
	valueBudget = 60 << 10
)

// Limits of the list view (integration.CheckValue cuts to the same).
const (
	maxTitle   = 300
	maxSummary = 500
	maxSource  = 100
)

// item is one entry of the merged list; time is the entry's updated time,
// else its published time, zero when the feed gives neither.
type item struct {
	title, url, summary, source, image string
	time                               time.Time
}

// News implements integration.Integration.
type News struct{}

// New returns the news integration.
func New() News { return News{} }

// Manifest implements integration.Integration.
func (News) Manifest() integration.Manifest {
	one, fifty := 1, 50
	return integration.Manifest{
		ID: "news", Version: "1.1.0", Contract: integration.ContractVersion, Category: integration.CategoryInfo,
		Cards: []integration.CardSpec{{
			Type: "news.feed", LabelKey: "card", View: "list", Stat: true, RemoteImages: true,
			TTL: 15 * time.Minute, W: 2, H: 3,
			Fields: []integration.Field{
				{Key: "sources", Type: integration.FieldList, Items: integration.FieldURL, MaxItems: maxSources,
					LabelKey: "sources", HelpKey: "sourcesHelp", Required: true},
				{Key: "limit", Type: integration.FieldNumber, LabelKey: "limit", Min: &one, Max: &fifty,
					Default: json.RawMessage(strconv.Itoa(defaultLimit))},
			},
		}},
		I18n: map[string]map[string]string{
			"en": {
				"card":        "News",
				"sources":     "Feed addresses",
				"sourcesHelp": "RSS or Atom feeds, one per line. Up to 10.",
				"limit":       "Items shown",
			},
			"es": {
				"card":        "Noticias",
				"sources":     "Direcciones de los feeds",
				"sourcesHelp": "Feeds RSS o Atom, uno por línea. Hasta 10.",
				"limit":       "Noticias mostradas",
			},
		},
	}
}

type options struct {
	Sources []string `json:"sources"`
	Limit   int      `json:"limit"`
}

// Fetch implements integration.Integration: every source is fetched (two at a
// time), the items merged, de-duplicated, sorted newest first and cut to the
// limit. One working source is enough; if none works, the first one's error
// is returned.
func (News) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	if err := json.Unmarshal(card.Options, &o); err != nil || len(o.Sources) == 0 {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	if o.Limit <= 0 {
		o.Limit = defaultLimit
	}
	feeds := make([]feed.Feed, len(o.Sources))
	errs := make([]error, len(o.Sources))
	sem := make(chan struct{}, parallelSources)
	var wg sync.WaitGroup
	for i, src := range o.Sources {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			feeds[i], errs[i] = fetchFeed(ctx, env, src)
		}()
	}
	wg.Wait()

	var ok []feed.Feed
	for i, f := range feeds {
		if errs[i] == nil {
			ok = append(ok, f)
		}
	}
	if len(ok) == 0 {
		return integration.Value{}, errs[0]
	}
	items := merge(ok)
	stat := &integration.Stat{Value: strconv.Itoa(countRecent(items, env.Now()))}
	if len(o.Sources) == 1 {
		stat.Label = cut(ok[0].Title, maxSource)
	}
	data, err := listData(items[:min(len(items), o.Limit)])
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Stat: stat, Data: data}, nil
}

// fetchFeed downloads and parses one source, with a client of its own: the
// sources are unrelated URLs the user typed, so a public one must not stop a
// LAN one in the same card; each still cannot redirect from a public address
// to a local one (ADR 0019 Q3 = B).
func fetchFeed(ctx context.Context, env integration.Env, src string) (feed.Feed, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return feed.Feed{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, text/xml;q=0.8, */*;q=0.1")
	client := env.HTTP
	if env.NewHTTP != nil {
		client = env.NewHTTP()
	}
	resp, err := client.Do(req)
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

// merge joins the feeds in source order: items without a title are skipped,
// duplicates (same link, else same title and source) keep their first copy,
// then dated items come newest first and undated ones after, in feed order.
func merge(feeds []feed.Feed) []item {
	seen := map[string]bool{}
	var items []item
	for _, f := range feeds {
		source := cut(f.Title, maxSource)
		for _, fi := range f.Items {
			it := item{title: cut(fi.Title, maxTitle), url: fi.URL, summary: fi.Summary, source: source, time: fi.Updated}
			if it.time.IsZero() {
				it.time = fi.Published
			}
			if it.title == "" {
				continue
			}
			// Only pictures the card's checker will keep are sent, so the
			// size budget counts nothing else (ADR 0067).
			if integration.IsRemoteImageURL(fi.Image) {
				it.image = fi.Image
			}
			key := "u\x00" + it.url
			if it.url == "" {
				key = "t\x00" + it.title + "\x00" + it.source
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			it.summary = cut(it.summary, maxSummary)
			items = append(items, it)
		}
	}
	slices.SortStableFunc(items, func(a, b item) int {
		switch {
		case a.time.IsZero() && b.time.IsZero():
			return 0
		case a.time.IsZero():
			return 1
		case b.time.IsZero():
			return -1
		}
		return b.time.Compare(a.time)
	})
	return items
}

// countRecent counts the items dated within the last 24 hours; a clock a bit
// ahead on the feed's side still counts as recent.
func countRecent(items []item, now time.Time) int {
	n := 0
	for _, it := range items {
		if !it.time.IsZero() && it.time.After(now.Add(-recentWindow)) {
			n++
		}
	}
	return n
}

type listItem struct {
	Title   string `json:"title"`
	URL     string `json:"url,omitempty"`
	Source  string `json:"source,omitempty"`
	Time    string `json:"time,omitempty"`
	Summary string `json:"summary,omitempty"`
	Image   string `json:"image,omitempty"`
}

// listData encodes the list view. If long summaries and pictures would take
// the value over the fetcher's size cap, summaries go first, then pictures
// from the last item, then items from the end.
func listData(items []item) (json.RawMessage, error) {
	out := make([]listItem, len(items))
	for i, it := range items {
		out[i] = listItem{Title: it.title, URL: it.url, Source: it.source, Summary: it.summary, Image: it.image}
		if !it.time.IsZero() {
			out[i].Time = it.time.UTC().Format(time.RFC3339)
		}
	}
	encode := func() (json.RawMessage, error) {
		return json.Marshal(struct {
			Items []listItem `json:"items"`
		}{out})
	}
	data, err := encode()
	for i := len(out) - 1; err == nil && len(data) > valueBudget && i >= 0; i-- {
		out[i].Summary = ""
		data, err = encode()
	}
	for i := len(out) - 1; err == nil && len(data) > valueBudget && i >= 0; i-- {
		out[i].Image = ""
		data, err = encode()
	}
	for err == nil && len(data) > valueBudget && len(out) > 0 {
		out = out[:len(out)-1]
		data, err = encode()
	}
	if err != nil {
		return nil, errors.Join(errors.New("encode news items"), err)
	}
	return data, nil
}

// cut shortens s to n runes.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
