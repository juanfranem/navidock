package audiobookshelf

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxLibraries is the counts view's item limit (ADR 0024).
const maxLibraries = 20

// libraries is the server's libraries and what each holds: GET /api/libraries,
// then one items query per library asking for one item to read `total`. A
// library whose count fails is left out; when none can be counted, the first
// error is returned.
func libraries(ctx context.Context, card integration.Card, env integration.Env) (integration.Value, error) {
	base, err := baseURL(card.Connection)
	if err != nil {
		return integration.Value{}, notConfigured(err)
	}
	libs, err := listLibraries(ctx, env, base, maxLibraries)
	if err != nil {
		return integration.Value{}, err
	}
	res, errs := perLibrary(ctx, libs, func(l library) (int64, error) {
		u := api(base, "libraries", l.ID, "items")
		// limit=0 means "all" upstream: ask for one.
		u.RawQuery = url.Values{"limit": {"1"}, "minified": {"1"}}.Encode()
		body, err := get(ctx, env, u)
		if err != nil {
			return 0, err
		}
		var r struct {
			Total *int64 `json:"total"`
		}
		if err := json.Unmarshal(body, &r); err != nil {
			return 0, invalid(err)
		}
		if r.Total == nil || *r.Total < 0 {
			return 0, invalid(errors.New("no total"))
		}
		return *r.Total, nil
	})
	if err := ctx.Err(); err != nil {
		return integration.Value{}, err
	}
	data := integration.CountsData{Items: []integration.CountItem{}}
	for i, l := range libs {
		if errs[i] == nil {
			data.Items = append(data.Items, integration.CountItem{Label: l.Name, Value: res[i]})
		}
	}
	if len(data.Items) == 0 && len(libs) > 0 {
		return integration.Value{}, errs[0]
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: raw}, nil
}
