package arr

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// QueueRecord holds the QueueResource fields every app shares (ADR 0027);
// the app-specific embedded item (series and episode, movie, artist and
// album) is read by the app's Describe from the raw record.
type QueueRecord struct {
	Title                   string   `json:"title"`
	Size                    *float64 `json:"size"`
	Sizeleft                *float64 `json:"sizeleft"`
	EstimatedCompletionTime string   `json:"estimatedCompletionTime"`
	Status                  string   `json:"status"`
	TrackedDownloadStatus   string   `json:"trackedDownloadStatus"`
	TrackedDownloadState    string   `json:"trackedDownloadState"`
	StatusMessages          []struct {
		Messages []string `json:"messages"`
	} `json:"statusMessages"`
	ErrorMessage   string `json:"errorMessage"`
	DownloadClient string `json:"downloadClient"`
}

// Description is what an app says about one queue record: its title (""
// keeps the release title), subtitle and link, and optionally the cover: a
// card image reference (see CardImage) and its shape.
type Description struct {
	Title, Subtitle, URL string
	Image, Shape         string
}

// Describe maps the raw record of one app; base is the connection's address,
// for links.
type Describe func(raw json.RawMessage, base *url.URL) Description

// Queue reads the first page of <api>/queue, pageSize = limit, plus the
// app's query (e.g. includeSeries=true), as a `progress` value; stat = the
// number of records in the whole queue (totalRecords).
func (c Client) Queue(ctx context.Context, limit int, query url.Values, describe Describe) (integration.Value, error) {
	q := url.Values{}
	for k, v := range query {
		q[k] = v
	}
	q.Set("page", "1")
	q.Set("pageSize", strconv.Itoa(limit))
	body, err := c.Get(ctx, "queue", q)
	if err != nil {
		return integration.Value{}, err
	}
	d, total, err := parseQueue(body, limit, c.Base, describe)
	if err != nil {
		return integration.Value{}, err
	}
	// The stat label stays empty: the UI shows the card's name (ADR 0024).
	return value(d, &integration.Stat{Value: strconv.FormatInt(total, 10)})
}

func parseQueue(body []byte, limit int, base *url.URL, describe Describe) (ProgressData, int64, error) {
	var page struct {
		TotalRecords *int64             `json:"totalRecords"`
		Records      *[]json.RawMessage `json:"records"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return ProgressData{}, 0, Invalid(err)
	}
	if page.Records == nil {
		return ProgressData{}, 0, Invalid(errors.New("no records array"))
	}
	out := ProgressData{Items: []ProgressItem{}}
	for _, raw := range *page.Records {
		if len(out.Items) == min(limit, maxItems) {
			break
		}
		var r QueueRecord
		if err := json.Unmarshal(raw, &r); err != nil {
			return ProgressData{}, 0, Invalid(err)
		}
		if it, ok := queueItem(r, describe(raw, base)); ok {
			out.Items = append(out.Items, it)
		}
	}
	total := int64(len(*page.Records))
	if page.TotalRecords != nil && *page.TotalRecords >= total {
		total = *page.TotalRecords
	}
	return out, total, nil
}

// queueItem maps one record; ok is false when it has no title at all.
func queueItem(r QueueRecord, d Description) (ProgressItem, bool) {
	it := ProgressItem{Title: d.Title, Subtitle: d.Subtitle, URL: d.URL, Image: d.Image, Shape: d.Shape}
	if strings.TrimSpace(it.Title) == "" {
		it.Title = r.Title
	}
	if strings.TrimSpace(it.Title) == "" {
		return ProgressItem{}, false
	}
	it.State = QueueState(r)
	if r.Size != nil && r.Sizeleft != nil && *r.Size > 0 {
		p := int64(math.Round(100 * (*r.Size - *r.Sizeleft) / *r.Size))
		p = min(max(p, 0), 100)
		it.Progress = &p
	}
	if it.State == "active" {
		it.ETA = Time(r.EstimatedCompletionTime)
	}
	it.Summary = summary(r)
	return it, true
}

// QueueState maps a record onto the `progress` states (ADR 0024); the first
// match wins: errors, warnings, paused, queued, done, active. Anything else
// has no state. Lidarr's downloadFailed, downloadFailedPending and
// importFailed are errors too.
func QueueState(r QueueRecord) string {
	status := strings.ToLower(r.Status)
	tracked := strings.ToLower(r.TrackedDownloadStatus)
	state := strings.ToLower(r.TrackedDownloadState)
	switch {
	case status == "failed" || tracked == "error" || state == "failed" || state == "failedpending":
		return "error"
	// Lidarr's v1 names for its failed states (M5e).
	case state == "downloadfailed" || state == "downloadfailedpending" || state == "importfailed":
		return "error"
	case status == "warning" || status == "downloadclientunavailable" || tracked == "warning" || state == "importblocked":
		return "warning"
	case status == "paused":
		return "paused"
	case status == "queued" || status == "delay":
		return "queued"
	case status == "completed" || state == "importpending" || state == "importing" || state == "imported":
		return "done"
	case status == "downloading":
		return "active"
	}
	return ""
}

// summary is the error message and the status messages, without repeats.
func summary(r QueueRecord) string {
	var parts []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		for _, p := range parts {
			if p == s {
				return
			}
		}
		if s != "" {
			parts = append(parts, s)
		}
	}
	add(r.ErrorMessage)
	for _, m := range r.StatusMessages {
		for _, s := range m.Messages {
			add(s)
		}
	}
	return strings.Join(parts, " · ")
}
