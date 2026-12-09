package navidrome

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxSessions is the progress view's item limit.
const maxSessions = 50

type progressData struct {
	Items []progressItem `json:"items"`
}

type progressItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Summary  string `json:"summary,omitempty"`
	URL      string `json:"url,omitempty"`
	State    string `json:"state,omitempty"`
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

type nowPlayingOptions struct {
	ShowUsers bool `json:"showUsers"`
}

// nowPlaying is what the server's users play: `getNowPlaying`. Subsonic does
// not report a position, so items have no progress bar. Without showUsers the
// user name is left out of the value entirely.
func nowPlaying(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o nowPlayingOptions
	err := json.Unmarshal(card.Options, &o)
	base, berr := baseURL(card.Connection)
	if err != nil || berr != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(err, berr)}
	}
	var r struct {
		NowPlaying struct {
			Entry []struct {
				Title      string `json:"title"`
				Album      string `json:"album"`
				Artist     string `json:"artist"`
				AlbumID    string `json:"albumId"`
				Username   string `json:"username"`
				PlayerName string `json:"playerName"`
			} `json:"entry"`
		} `json:"nowPlaying"`
	}
	if err := call(ctx, env, base, "getNowPlaying", nil, maxBodyBytes, &r); err != nil {
		return integration.Value{}, err
	}
	d := progressData{Items: []progressItem{}}
	for _, e := range r.NowPlaying.Entry {
		if len(d.Items) == maxSessions {
			break
		}
		if strings.TrimSpace(e.Title) == "" {
			continue
		}
		it := progressItem{
			Title:    e.Title,
			Subtitle: strings.TrimSpace(e.PlayerName),
			Summary:  joinNonEmpty(" · ", e.Artist, e.Album),
			URL:      albumLink(base, e.AlbumID),
			State:    "active",
		}
		if o.ShowUsers {
			if who := joinNonEmpty(" · ", e.Username, e.PlayerName); who != "" {
				it.Subtitle = who
			}
		}
		d.Items = append(d.Items, it)
	}
	data, err := json.Marshal(d)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data, Stat: &integration.Stat{Value: strconv.Itoa(len(d.Items))}}, nil
}

// library is how much the server holds: songs from `getScanStatus`, artists
// and (the sum of their album counts) albums from `getArtists`.
func library(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var scan struct {
		ScanStatus *struct {
			Count *int64 `json:"count"`
		} `json:"scanStatus"`
	}
	if err := call(ctx, env, base, "getScanStatus", nil, maxBodyBytes, &scan); err != nil {
		return integration.Value{}, err
	}
	if scan.ScanStatus == nil || scan.ScanStatus.Count == nil || *scan.ScanStatus.Count < 0 {
		return integration.Value{}, invalid(errors.New("no scan count"))
	}
	var arts struct {
		Artists *struct {
			Index []struct {
				Artist []struct {
					AlbumCount int64 `json:"albumCount"`
				} `json:"artist"`
			} `json:"index"`
		} `json:"artists"`
	}
	if err := call(ctx, env, base, "getArtists", nil, maxArtistsBody, &arts); err != nil {
		return integration.Value{}, err
	}
	if arts.Artists == nil {
		return integration.Value{}, invalid(errors.New("no artists object"))
	}
	var artists, albums int64
	for _, ix := range arts.Artists.Index {
		for _, a := range ix.Artist {
			artists++
			albums += max(a.AlbumCount, 0)
		}
	}
	data, err := json.Marshal(integration.CountsData{Items: []integration.CountItem{
		{LabelKey: "artists", Value: artists},
		{LabelKey: "albums", Value: albums},
		{LabelKey: "songs", Value: *scan.ScanStatus.Count},
	}})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data}, nil
}

type recentOptions struct {
	Limit int `json:"limit"`
}

// recent is the newest albums: `getAlbumList2?type=newest`.
func recent(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o recentOptions
	err := json.Unmarshal(card.Options, &o)
	base, berr := baseURL(card.Connection)
	if o.Limit == 0 {
		o.Limit = defaultLimit
	}
	if err != nil || berr != nil || o.Limit < 1 || o.Limit > maxLimit {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: errors.Join(err, berr)}
	}
	var r struct {
		AlbumList2 *struct {
			Album []struct {
				ID      string `json:"id"`
				Name    string `json:"name"`
				Artist  string `json:"artist"`
				Created string `json:"created"`
			} `json:"album"`
		} `json:"albumList2"`
	}
	params := url.Values{"type": {"newest"}, "size": {strconv.Itoa(o.Limit)}}
	if err := call(ctx, env, base, "getAlbumList2", params, maxBodyBytes, &r); err != nil {
		return integration.Value{}, err
	}
	if r.AlbumList2 == nil {
		return integration.Value{}, invalid(errors.New("no albumList2 object"))
	}
	d := listData{Items: []listItem{}}
	for _, a := range r.AlbumList2.Album {
		if len(d.Items) == o.Limit {
			break
		}
		if strings.TrimSpace(a.Name) == "" {
			continue
		}
		d.Items = append(d.Items, listItem{
			Title: a.Name, URL: albumLink(base, a.ID), Source: strings.TrimSpace(a.Artist), Time: utcTime(a.Created),
		})
	}
	data, err := json.Marshal(d)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data}, nil
}
