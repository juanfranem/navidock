package jellyfin

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"

	"github.com/juanfranem/navidock/internal/integration"
)

const (
	// maxLibraries is the counts view's item limit (ADR 0024).
	maxLibraries = 20
	// countWorkers bounds the count requests in flight per fetch.
	countWorkers = 2
)

// libraryTypes is what a library of each CollectionType (OpenAPI 12.4.0)
// counts; other types, and libraries without one ("mixed"), count every
// item that is not a folder.
var libraryTypes = map[string]string{
	"movies":      "Movie",
	"tvshows":     "Series",
	"music":       "MusicAlbum",
	"musicvideos": "MusicVideo",
	"books":       "Book,AudioBook",
	"boxsets":     "BoxSet",
	"photos":      "Photo",
	"homevideos":  "Video,Photo",
}

// folder holds the BaseItemDto fields of a library the card uses.
type folder struct {
	Name           string `json:"Name"`
	ID             string `json:"Id"`
	CollectionType string `json:"CollectionType"`
}

// libraries is the server's libraries and what each holds (ADR 0025
// Decision 2): GET /Library/MediaFolders, then one count per library, at
// most countWorkers at a time. A library whose count fails is left out;
// when none can be counted, the first library's error is returned.
func libraries(ctx context.Context, env integration.Env, base *url.URL) (integration.Value, error) {
	u := base.JoinPath("Library", "MediaFolders")
	u.RawQuery = url.Values{"isHidden": {"false"}}.Encode()
	body, err := get(ctx, env, u.String())
	if err != nil {
		return integration.Value{}, err
	}
	folders, err := parseFolders(body)
	if err != nil {
		return integration.Value{}, err
	}
	type result struct {
		n   int64
		err error
	}
	results := make([]result, len(folders))
	sem := make(chan struct{}, countWorkers)
	var wg sync.WaitGroup
	for i, f := range folders {
		sem <- struct{}{}
		if err := ctx.Err(); err != nil {
			<-sem
			for j := i; j < len(results); j++ {
				results[j].err = err
			}
			break
		}
		wg.Go(func() {
			defer func() { <-sem }()
			results[i].n, results[i].err = count(ctx, env, base, f)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return integration.Value{}, err
	}
	data := integration.CountsData{Items: []integration.CountItem{}}
	for i, r := range results {
		if r.err == nil {
			data.Items = append(data.Items, integration.CountItem{Label: folders[i].Name, Value: r.n})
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

// parseFolders reads a BaseItemDtoQueryResult of libraries: the first
// maxLibraries with a name and a valid id, in upstream order.
func parseFolders(body []byte) ([]folder, error) {
	var r struct {
		Items *[]folder `json:"Items"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, invalid(err)
	}
	if r.Items == nil {
		return nil, invalid(errors.New("no Items array"))
	}
	var out []folder
	for _, f := range *r.Items {
		if len(out) == maxLibraries {
			break
		}
		f.Name = strings.TrimSpace(f.Name)
		if f.Name != "" && itemID.MatchString(f.ID) {
			out = append(out, f)
		}
	}
	return out, nil
}

// countQuery is the GET /Items query counting the items of library f,
// without fetching any (limit 0).
func countQuery(f folder) string {
	q := url.Values{
		"parentId":               {f.ID},
		"recursive":              {"true"},
		"limit":                  {"0"},
		"enableTotalRecordCount": {"true"},
	}
	if types, ok := libraryTypes[f.CollectionType]; ok {
		q.Set("includeItemTypes", types)
	} else {
		q.Set("isFolder", "false")
	}
	return q.Encode()
}

// count is TotalRecordCount of library f: a whole number ≥ 0.
func count(ctx context.Context, env integration.Env, base *url.URL, f folder) (int64, error) {
	u := base.JoinPath("Items")
	u.RawQuery = countQuery(f)
	body, err := get(ctx, env, u.String())
	if err != nil {
		return 0, err
	}
	var r struct {
		Total *int64 `json:"TotalRecordCount"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return 0, invalid(err)
	}
	if r.Total == nil || *r.Total < 0 {
		return 0, invalid(errors.New("no TotalRecordCount"))
	}
	return *r.Total, nil
}
