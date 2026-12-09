package audiobookshelf

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxLatestLibraries bounds the libraries asked per fetch.
const maxLatestLibraries = 10

// item holds the minified library item fields the cards use (Audiobookshelf
// API docs); other fields are ignored.
type item struct {
	ID      string `json:"id"`
	AddedAt int64  `json:"addedAt"`
	Media   struct {
		Metadata struct {
			Title      string `json:"title"`
			AuthorName string `json:"authorName"`
			Author     string `json:"author"`
		} `json:"metadata"`
	} `json:"media"`
	RecentEpisode *struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"recentEpisode"`
}

func (it item) author() string {
	m := it.Media.Metadata
	if a := strings.TrimSpace(m.AuthorName); a != "" {
		return a
	}
	return strings.TrimSpace(m.Author)
}

type listData struct {
	Items []listItem `json:"items"`
}

type listItem struct {
	Title  string `json:"title"`
	URL    string `json:"url,omitempty"`
	Source string `json:"source,omitempty"`
	Time   string `json:"time,omitempty"`
}

type latestOptions struct {
	Limit int `json:"limit"`
}

// latest is the newest items of every library, newest first: GET /api/libraries
// then one items query per library. A library that fails is left out; when
// all fail, the first error is returned.
func latest(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o latestOptions
	err := json.Unmarshal(card.Options, &o)
	base, berr := baseURL(card.Connection)
	if o.Limit == 0 {
		o.Limit = defaultLimit
	}
	if err != nil || berr != nil || o.Limit < 1 || o.Limit > maxLimit {
		return integration.Value{}, notConfigured(err, berr)
	}
	libs, err := listLibraries(ctx, env, base, maxLatestLibraries)
	if err != nil {
		return integration.Value{}, err
	}
	res, errs := perLibrary(ctx, libs, func(l library) ([]item, error) {
		u := api(base, "libraries", l.ID, "items")
		u.RawQuery = url.Values{
			"sort": {"addedAt"}, "desc": {"1"}, "minified": {"1"}, "limit": {strconv.Itoa(o.Limit)},
		}.Encode()
		body, err := get(ctx, env, u)
		if err != nil {
			return nil, err
		}
		var r struct {
			Results *[]item `json:"results"`
		}
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, invalid(err)
		}
		if r.Results == nil {
			return nil, invalid(errors.New("no results array"))
		}
		return *r.Results, nil
	})
	if err := ctx.Err(); err != nil {
		return integration.Value{}, err
	}
	var all []item
	failed := 0
	for i := range libs {
		if errs[i] != nil {
			failed++
			continue
		}
		all = append(all, res[i]...)
	}
	if failed == len(libs) && failed > 0 {
		return integration.Value{}, errs[0]
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].AddedAt > all[j].AddedAt })
	out := listData{Items: []listItem{}}
	for _, it := range all {
		if len(out.Items) == o.Limit {
			break
		}
		if li, ok := toListItem(it, base); ok {
			out.Items = append(out.Items, li)
		}
	}
	data, err := json.Marshal(out)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data}, nil
}

func toListItem(it item, base *url.URL) (listItem, bool) {
	title := strings.TrimSpace(it.Media.Metadata.Title)
	if title == "" {
		return listItem{}, false
	}
	li := listItem{Title: title, URL: link(base, it.ID), Source: it.author()}
	if it.AddedAt > 0 {
		li.Time = time.UnixMilli(it.AddedAt).UTC().Format(time.RFC3339)
	}
	return li, true
}
