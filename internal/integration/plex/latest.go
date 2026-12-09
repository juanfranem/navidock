package plex

import (
	"context"
	"encoding/json"
	"net/url"
	"sort"
	"strconv"

	"github.com/juanfranem/navidock/internal/integration"
)

// kindTarget is one kind of item of a library type: the section type it comes
// from and the Plex `type` number that asks for it (1 movie, 4 episode,
// 9 album).
type kindTarget struct {
	section string
	typeNum int
}

var (
	movies = kindTarget{"movie", 1}
	shows  = kindTarget{"show", 4}
	music  = kindTarget{"artist", 9}
)

// kindTypes is what each `kind` option asks for.
var kindTypes = map[string][]kindTarget{
	"all":    {movies, shows, music},
	"movies": {movies},
	"shows":  {shows},
	"music":  {music},
}

// latest is the newest items of the matching, visible libraries (ADR 0064):
// one request per library, at most workers at a time, merged newest first and
// cut to limit. A library that fails is left out; when none can be read, the
// first error is returned.
func latest(ctx context.Context, env integration.Env, base *url.URL, kind string, limit int) (integration.Value, error) {
	secs, err := sections(ctx, env, base)
	if err != nil {
		return integration.Value{}, err
	}
	type job struct {
		key     string
		typeNum int
	}
	var jobs []job
	for _, s := range secs[:min(len(secs), maxLibraries)] {
		for _, k := range kindTypes[kind] {
			if s.Type == k.section {
				jobs = append(jobs, job{string(s.Key), k.typeNum})
			}
		}
	}
	type result struct {
		items []metadata
		err   error
	}
	results := make([]result, len(jobs))
	each(ctx, len(jobs), func(i int) {
		u := base.JoinPath("library", "sections", jobs[i].key, "all")
		u.RawQuery = url.Values{"sort": {"addedAt:desc"}, "type": {strconv.Itoa(jobs[i].typeNum)}}.Encode()
		var mc struct {
			Metadata []metadata `json:"Metadata"`
		}
		results[i].err = get(ctx, env, u, &window{0, limit}, &mc)
		results[i].items = mc.Metadata
	})
	if err := ctx.Err(); err != nil {
		return integration.Value{}, err
	}
	type entry struct {
		item  posterItem
		added int64
	}
	var all []entry
	var firstErr error
	ok := 0
	for _, r := range results {
		if r.err != nil {
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		ok++
		for _, m := range r.items {
			if pi, added, good := toPosterItem(m); good {
				all = append(all, entry{pi, added})
			}
		}
	}
	if ok == 0 && firstErr != nil {
		return integration.Value{}, firstErr
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].added > all[j].added })
	out := posterData{Items: []posterItem{}}
	for _, e := range all {
		if len(out.Items) == limit {
			break
		}
		out.Items = append(out.Items, e.item)
	}
	data, err := json.Marshal(out)
	if err != nil {
		return integration.Value{}, err
	}
	return integration.Value{Data: data}, nil
}
