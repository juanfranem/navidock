package images

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// get makes one GET and returns the capped body of a 2xx answer. bearer, when
// not empty, is sent as Authorization (GHCR only).
func get(ctx context.Context, env integration.Env, target, bearer string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return nil, serr
	}
	return integration.ReadBody(resp, maxBodyBytes)
}

func invalid(err error) error {
	return &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
}

// hubTags reads the first page (100 most recently updated tags) of a Docker
// Hub repository, anonymously.
func (g Images) hubTags(ctx context.Context, env integration.Env, path string) ([]tag, error) {
	base, err := url.Parse(g.hub)
	if err != nil {
		return nil, err
	}
	ns, name, _ := strings.Cut(path, "/")
	u := base.JoinPath("v2", "namespaces", ns, "repositories", name, "tags")
	u.RawQuery = "page_size=100"
	body, err := get(ctx, env, u.String(), "")
	if err != nil {
		return nil, err
	}
	var d struct {
		Results []struct {
			Name        string `json:"name"`
			LastUpdated string `json:"last_updated"`
			LastPushed  string `json:"tag_last_pushed"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &d); err != nil {
		return nil, invalid(err)
	}
	tags := make([]tag, 0, len(d.Results))
	for _, r := range d.Results {
		t := parseTime(r.LastPushed)
		if t.IsZero() {
			t = parseTime(r.LastUpdated)
		}
		tags = append(tags, tag{name: r.Name, pushed: t})
	}
	return tags, nil
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}
