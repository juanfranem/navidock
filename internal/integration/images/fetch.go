package images

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	maxTagRunes  = 64
	failedSource = "—"
)

type row struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Source string `json:"source"`
	Time   string `json:"time,omitempty"`
	Level  string `json:"level,omitempty"`
}

// clean drops control characters and cuts s to limit runes.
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

// tags reads the tags of one image from its registry.
func (g Images) tags(ctx context.Context, env integration.Env, e entry) ([]tag, error) {
	if e.registry == registryGHCR {
		return g.ghcrTags(ctx, env, e.path)
	}
	return g.hubTags(ctx, env, e.path)
}

// Fetch implements integration.Integration: the newest version tag of every
// image, a few at a time. An image that fails is a warning row; only when all
// fail does the card fail, with the first error.
func (g Images) Fetch(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	var o options
	if err := json.Unmarshal(card.Options, &o); err != nil || len(o.Images) == 0 || len(o.Images) > maxImages ||
		len(g.ValidateOptions("", card.Options, "")) > 0 {
		return integration.Value{}, &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	rows := make([]row, len(o.Images))
	errs := make([]error, len(o.Images))
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for i, name := range o.Images {
		e, _ := parseEntry(name)
		rows[i] = row{Title: clean(name, maxRefBytes), URL: e.link()}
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
			tags, err := g.tags(ctx, env, e)
			if err != nil {
				errs[i] = err
				return
			}
			best, ok := newest(tags)
			if !ok {
				errs[i] = &integration.Error{Code: integration.CodeInvalidResponse, Err: errors.New("no version tag")}
				return
			}
			rows[i].Source = clean(best.name, maxTagRunes)
			if !best.pushed.IsZero() {
				rows[i].Time = best.pushed.Format(time.RFC3339)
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
