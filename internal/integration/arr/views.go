package arr

import (
	"sort"
	"time"
)

// ListItem is one item of the `list` view (ADR 0017, ADR 0024).
type ListItem struct {
	Title   string `json:"title"`
	URL     string `json:"url,omitempty"`
	Source  string `json:"source,omitempty"`
	Time    string `json:"time,omitempty"`
	Summary string `json:"summary,omitempty"`
	Level   string `json:"level,omitempty"`
	// Image is a card image reference and Shape its proportions (ADR 0064).
	Image string `json:"image,omitempty"`
	Shape string `json:"shape,omitempty"`
}

// ListData is the `list` view's data.
type ListData struct {
	Items []ListItem `json:"items"`
}

// ProgressItem is one item of the `progress` view (ADR 0024).
type ProgressItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Summary  string `json:"summary,omitempty"`
	URL      string `json:"url,omitempty"`
	Progress *int64 `json:"progress,omitempty"`
	State    string `json:"state,omitempty"`
	ETA      string `json:"eta,omitempty"`
	Image    string `json:"image,omitempty"`
	Shape    string `json:"shape,omitempty"`
}

// ProgressData is the `progress` view's data.
type ProgressData struct {
	Items []ProgressItem `json:"items"`
}

// Time reads an API time (RFC 3339, with up to 7 fractional digits) as
// RFC 3339 in UTC, or "" if it cannot.
func Time(s string) string {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// SortByTime orders items by Time (RFC 3339 in UTC from Time, so the text
// order is the time order), keeping the upstream order of equal times.
func SortByTime(items []ListItem) {
	sort.SliceStable(items, func(i, j int) bool { return items[i].Time < items[j].Time })
}
