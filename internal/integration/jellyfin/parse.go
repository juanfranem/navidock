package jellyfin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// item holds the BaseItemDto fields the card uses (OpenAPI 12.4.0); other
// fields are ignored.
type item struct {
	Name              string `json:"Name"`
	ID                string `json:"Id"`
	ServerID          string `json:"ServerId"`
	Type              string `json:"Type"`
	SeriesName        string `json:"SeriesName"`
	ParentIndexNumber *int   `json:"ParentIndexNumber"`
	IndexNumber       *int   `json:"IndexNumber"`
	ProductionYear    *int   `json:"ProductionYear"`
	AlbumArtist       string `json:"AlbumArtist"`
	DateCreated       string `json:"DateCreated"`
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
