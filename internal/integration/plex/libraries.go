package plex

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxLibraries is the counts view's item limit (ADR 0024).
const maxLibraries = 20

// libraries is the server's visible libraries and what each holds: GET
// /library/sections/all, then one count per library (a request for no items,
// whose answer still has totalSize), at most workers at a time. A library
// whose count fails is left out; when none can be counted, the first error is
// returned.
func libraries(ctx context.Context, env integration.Env, base *url.URL) (integration.Value, error) {
	secs, err := sections(ctx, env, base)
	if err != nil {
		return integration.Value{}, err
	}
	secs = secs[:min(len(secs), maxLibraries)]
	type result struct {
		n   int64
		err error
	}
	results := make([]result, len(secs))
	each(ctx, len(secs), func(i int) {
		results[i].n, results[i].err = count(ctx, env, base, secs[i])
	})
	if err := ctx.Err(); err != nil {
		return integration.Value{}, err
	}
	data := integration.CountsData{Items: []integration.CountItem{}}
	for i, r := range results {
		if r.err == nil {
			data.Items = append(data.Items, integration.CountItem{Label: secs[i].Title, Value: r.n})
		}
	}
	if len(data.Items) == 0 && len(results) > 0 {
		return integration.Value{}, results[0].err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}

// count is totalSize of library s: a whole number ≥ 0.
func count(ctx context.Context, env integration.Env, base *url.URL, s section) (int64, error) {
	var mc struct {
		TotalSize *int64 `json:"totalSize"`
	}
	if err := get(ctx, env, base.JoinPath("library", "sections", string(s.Key), "all"), &window{0, 0}, &mc); err != nil {
		return 0, err
	}
	if mc.TotalSize == nil || *mc.TotalSize < 0 {
		return 0, invalid(errors.New("no totalSize"))
	}
	return *mc.TotalSize, nil
}
