package images

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	ghcrPageSize = 1000
	ghcrMaxPages = 10
)

// ghcrTags reads the tags of a public GHCR image: an anonymous pull token from
// the fixed origin, then the OCI tag list, following pages by building the
// next URL itself (never from Link or WWW-Authenticate). The token lives in
// this function only and goes to the GHCR origin only. It returns at most one
// tag, the newest version seen across the pages.
func (g Images) ghcrTags(ctx context.Context, env integration.Env, path string) ([]tag, error) {
	base, err := url.Parse(g.ghcr)
	if err != nil {
		return nil, err
	}
	tu := base.JoinPath("token")
	tu.RawQuery = url.Values{"scope": {"repository:" + path + ":pull"}, "service": {"ghcr.io"}}.Encode()
	body, err := get(ctx, env, tu.String(), "")
	if err != nil {
		return nil, err
	}
	var tk struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &tk); err != nil {
		return nil, invalid(err)
	}
	if tk.Token == "" {
		return nil, invalid(errors.New("no token"))
	}

	lu := base.JoinPath(append([]string{"v2"}, append(strings.Split(path, "/"), "tags", "list")...)...)
	var best version
	found := false
	last := ""
	for page := 0; page < ghcrMaxPages; page++ {
		q := url.Values{"n": {"1000"}}
		if last != "" {
			q.Set("last", last)
		}
		u := *lu
		u.RawQuery = q.Encode()
		body, err := get(ctx, env, u.String(), tk.Token)
		if err != nil {
			return nil, err
		}
		var d struct {
			Tags []string `json:"tags"`
		}
		if err := json.Unmarshal(body, &d); err != nil {
			return nil, invalid(err)
		}
		// Keep only the best candidate so far (ADR 0075), not every tag.
		for _, n := range d.Tags {
			v, ok := parseVersion(tag{name: n})
			if ok && (!found || better(v, best)) {
				best, found = v, true
			}
		}
		if len(d.Tags) < ghcrPageSize {
			break
		}
		last = d.Tags[len(d.Tags)-1]
	}
	if !found {
		return nil, nil
	}
	return []tag{best.tag}, nil
}
