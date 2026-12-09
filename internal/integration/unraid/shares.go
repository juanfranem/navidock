package unraid

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/juanfranem/navidock/internal/integration"
)

// sharesQuery is the constant read query of the shares card (M13b1).
const sharesQuery = `query { shares { name free used size } }`

const (
	maxShares    = 50
	maxShareName = 100
)

// sharesData is the part of the answer this file reads (schema: Share; sizes
// are BigInt in KB, sent as numbers or strings).
type sharesData struct {
	Shares *[]struct {
		Name string          `json:"name"`
		Free json.RawMessage `json:"free"`
		Used json.RawMessage `json:"used"`
	} `json:"shares"`
}

// fetchShares is the `unraid.shares` card: one row per share with its used
// space; the stat is the number of shares.
func fetchShares(ctx context.Context, env integration.Env, base *url.URL) (integration.Value, error) {
	var data sharesData
	if err := query(ctx, env, base, sharesQuery, &data, permShares, func() bool { return data.Shares != nil }); err != nil {
		return integration.Value{}, err
	}
	rows := []integration.StatusRow{}
	for _, s := range *data.Shares {
		name := strings.TrimSpace(s.Name)
		if name == "" || utf8.RuneCountInString(name) > maxShareName {
			continue
		}
		row := integration.StatusRow{Name: name, State: "ok"}
		used, okU := kilobytes(s.Used)
		free, okF := kilobytes(s.Free)
		if okU && okF && used+free > 0 && used+free <= 1<<53 {
			row.Usage = &integration.Usage{Used: used, Total: used + free}
		}
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, func(a, b integration.StatusRow) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	// The stat counts every share; the list shows the first 50.
	count := len(rows)
	if count > maxShares {
		rows = rows[:maxShares]
	}
	return statusValue(integration.StatusData{Items: rows}, &integration.Stat{Value: strconv.Itoa(count)})
}
