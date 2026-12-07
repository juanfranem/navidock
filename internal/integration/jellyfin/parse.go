package jellyfin

import (
	"encoding/json"
	"errors"
	"net/url"
)

// item holds the BaseItemDto fields the card uses (OpenAPI 12.4.0); other
// fields are ignored.
type item struct {
	Name string `json:"Name"`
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
// upstream order.
func parseItems(body []byte, _ *url.URL, limit int) (listData, error) {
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
		if it.Name == "" {
			continue
		}
		out.Items = append(out.Items, listItem{Title: it.Name})
	}
	return out, nil
}
