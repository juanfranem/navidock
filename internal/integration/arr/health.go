package arr

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// maxItems is the item limit of the views (ADR 0017, ADR 0024).
const maxItems = 50

// healthLevels maps a HealthCheckResult onto a list level (ADR 0024);
// "ok" results are not listed.
var healthLevels = map[string]string{"notice": "info", "warning": "warning", "error": "error"}

// health holds the HealthResource fields the card uses.
type health struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	WikiURL string `json:"wikiUrl"`
}

// Health reads <api>/health as a `list` with levels: title = message, link
// = wikiUrl; stat = the number of warnings and errors.
func (c Client) Health(ctx context.Context) (integration.Value, error) {
	body, err := c.Get(ctx, "health", nil)
	if err != nil {
		return integration.Value{}, err
	}
	d, issues, err := parseHealth(body)
	if err != nil {
		return integration.Value{}, err
	}
	// The stat label stays empty: the UI shows the card's name (ADR 0024).
	return value(d, &integration.Stat{Value: strconv.Itoa(issues)})
}

func parseHealth(body []byte) (ListData, int, error) {
	var checks *[]health
	if err := json.Unmarshal(body, &checks); err != nil {
		return ListData{}, 0, Invalid(err)
	}
	if checks == nil {
		return ListData{}, 0, Invalid(errors.New("no health array"))
	}
	out := ListData{Items: []ListItem{}}
	issues := 0
	for _, h := range *checks {
		kind := strings.ToLower(h.Type)
		msg := strings.TrimSpace(h.Message)
		if kind == "ok" || msg == "" {
			continue
		}
		level := healthLevels[kind]
		if level == "warning" || level == "error" {
			issues++
		}
		if len(out.Items) < maxItems {
			it := ListItem{Title: msg, Level: level}
			// Only http(s) links, so the value is what CheckValue keeps.
			if integration.IsWebURL(h.WikiURL) {
				it.URL = h.WikiURL
			}
			out.Items = append(out.Items, it)
		}
	}
	return out, issues, nil
}
