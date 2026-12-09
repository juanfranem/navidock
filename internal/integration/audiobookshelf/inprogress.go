package audiobookshelf

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxInProgress is the progress view's item limit.
const maxInProgress = 20

type progressData struct {
	Items []progressItem `json:"items"`
}

type progressItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Summary  string `json:"summary,omitempty"`
	URL      string `json:"url,omitempty"`
	Progress *int64 `json:"progress,omitempty"`
}

// mediaProgress is a user's progress on one item or episode.
type mediaProgress struct {
	LibraryItemID string  `json:"libraryItemId"`
	EpisodeID     string  `json:"episodeId"`
	Progress      float64 `json:"progress"`
	IsFinished    bool    `json:"isFinished"`
}

// inProgress is what the token's user is listening to: GET
// /api/me/items-in-progress for the items and GET /api/me for the progress.
func inProgress(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, notConfigured(err)
	}
	itemsBody, err := get(ctx, env, api(base, "me", "items-in-progress"))
	if err != nil {
		return integration.Value{}, err
	}
	meBody, err := get(ctx, env, api(base, "me"))
	if err != nil {
		return integration.Value{}, err
	}
	d, err := parseInProgress(itemsBody, meBody, base)
	if err != nil {
		return integration.Value{}, err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

func parseInProgress(itemsBody, meBody []byte, base *url.URL) (progressData, error) {
	var ir struct {
		LibraryItems *[]item `json:"libraryItems"`
	}
	if err := json.Unmarshal(itemsBody, &ir); err != nil {
		return progressData{}, invalid(err)
	}
	if ir.LibraryItems == nil {
		return progressData{}, invalid(errors.New("no libraryItems array"))
	}
	var me struct {
		MediaProgress []mediaProgress `json:"mediaProgress"`
	}
	if err := json.Unmarshal(meBody, &me); err != nil {
		return progressData{}, invalid(err)
	}
	prog := map[string]mediaProgress{}
	for _, p := range me.MediaProgress {
		prog[p.LibraryItemID+"|"+p.EpisodeID] = p
	}
	out := progressData{Items: []progressItem{}}
	for _, it := range *ir.LibraryItems {
		if len(out.Items) == maxInProgress {
			break
		}
		title := strings.TrimSpace(it.Media.Metadata.Title)
		if title == "" {
			continue
		}
		pi := progressItem{Title: title, Subtitle: it.author(), URL: link(base, it.ID)}
		key := it.ID + "|"
		if it.RecentEpisode != nil {
			pi.Summary = it.RecentEpisode.Title
			key = it.ID + "|" + it.RecentEpisode.ID
		}
		if p, ok := prog[key]; ok {
			if p.IsFinished {
				continue
			}
			v := int64(math.Floor(min(max(p.Progress, 0), 1) * 100))
			pi.Progress = &v
		}
		out.Items = append(out.Items, pi)
	}
	return out, nil
}
