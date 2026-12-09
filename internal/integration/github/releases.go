package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxTagRunes     = 64
	maxSummaryRunes = 120
	failedSource    = "—"
)

// release is the part of GitHub's release object the card uses; every field
// is untrusted text.
type release struct {
	Tag         string `json:"tag_name"`
	Name        string `json:"name"`
	PublishedAt string `json:"published_at"`
}

type row struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Source  string `json:"source"`
	Time    string `json:"time,omitempty"`
	Summary string `json:"summary,omitempty"`
	Level   string `json:"level,omitempty"`
}

// clean drops control characters and cuts s to max runes.
func clean(s string, limit int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > limit {
		s = strings.TrimSpace(string(r[:limit]))
	}
	return s
}

// parseRelease decodes one answer; a release with no tag is not usable.
func parseRelease(body []byte) (release, error) {
	var r release
	if err := json.Unmarshal(body, &r); err != nil {
		return r, &integration.Error{Code: integration.CodeInvalidResponse, Err: err}
	}
	if clean(r.Tag, maxTagRunes) == "" {
		return r, &integration.Error{Code: integration.CodeInvalidResponse, Err: errors.New("release without a tag")}
	}
	return r, nil
}

// latest asks GitHub for the latest release of owner/repo. The path is built
// from validated names only.
func (g GitHub) latest(ctx context.Context, env integration.Env, owner, repo string) (release, error) {
	u := g.base.JoinPath("repos", owner, repo, "releases", "latest")
	body, err := g.get(ctx, env, u.String())
	if err != nil {
		return release{}, err
	}
	return parseRelease(body)
}

// get makes one GET to GitHub and returns the capped body of a 2xx answer.
func (GitHub) get(ctx context.Context, env integration.Env, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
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

// Fetch implements integration.Integration: one request per repository, a few
// at a time. A repository that fails is a warning row; only when all fail does
// the card fail, with the first error.
func (g GitHub) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	if err := json.Unmarshal(card.Options, &o); err != nil || len(o.Repos) == 0 || len(o.Repos) > maxRepos ||
		len(g.ValidateOptions("", card.Options, "")) > 0 {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	rows := make([]row, len(o.Repos))
	errs := make([]error, len(o.Repos))
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for i, name := range o.Repos {
		owner, repo, _ := splitRepo(name)
		rows[i] = row{Title: name, URL: webBase + "/" + owner + "/" + repo + "/releases/latest"}
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				errs[i] = ctx.Err()
				return
			}
			rel, err := g.latest(ctx, env, owner, repo)
			if err != nil {
				errs[i] = err
				return
			}
			tag := clean(rel.Tag, maxTagRunes)
			rows[i].Source = tag
			rows[i].Time = cleanTime(rel.PublishedAt)
			if name := clean(rel.Name, maxSummaryRunes); name != tag {
				rows[i].Summary = name
			}
		}()
	}
	wg.Wait()

	failed := 0
	var first error
	for i, err := range errs {
		if err == nil {
			continue
		}
		failed++
		if first == nil {
			first = err
		}
		rows[i].Source, rows[i].Level = failedSource, "warning"
	}
	if failed == len(rows) {
		return integration.Value{}, first
	}
	if err := ctx.Err(); err != nil {
		return integration.Value{}, err
	}
	raw, err := json.Marshal(struct {
		Items []row `json:"items"`
	}{rows})
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

func cleanTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// TestConnection implements integration.ConnectionTester: GET /rate_limit
// does not count against the limit and answers 401 for a bad token.
func (g GitHub) TestConnection(ctx context.Context, _ integration.Connection, env integration.Env) error {
	body, err := g.get(ctx, env, g.base.JoinPath("rate_limit").String())
	if err != nil {
		return err
	}
	var d struct {
		Resources json.RawMessage `json:"resources"`
	}
	if json.Unmarshal(body, &d) != nil || len(d.Resources) == 0 {
		return &integration.Error{Code: integration.CodeInvalidResponse, Err: errors.New("not a rate limit answer")}
	}
	return nil
}
