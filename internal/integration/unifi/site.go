package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

const defaultSiteRef = "default"

type site struct {
	ID                string `json:"id"`
	InternalReference string `json:"internalReference"`
	Name              string `json:"name"`
}

// resolveSite lists the sites and returns the id of the one the card names:
// matched case-insensitively against internalReference, then name. An empty
// option means the only site, else the one whose internalReference is
// "default". The id is checked to be a UUID before it can reach a path.
func resolveSite(ctx context.Context, env integration.Env, base *url.URL, want string) (string, error) {
	body, err := get(ctx, env, base, url.Values{"limit": {"200"}}, "sites")
	if err != nil {
		return "", err
	}
	var list struct {
		Data []site `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return "", invalid(err)
	}
	want = strings.TrimSpace(want)
	var found *site
	switch {
	case want == "" && len(list.Data) == 1:
		found = &list.Data[0]
	case want == "":
		found = pick(list.Data, func(s site) bool { return strings.EqualFold(s.InternalReference, defaultSiteRef) })
	default:
		found = pick(list.Data, func(s site) bool { return strings.EqualFold(s.InternalReference, want) })
		if found == nil {
			found = pick(list.Data, func(s site) bool { return strings.EqualFold(strings.TrimSpace(s.Name), want) })
		}
	}
	if found == nil {
		return "", invalid(errors.New("no site matches; check the site name"))
	}
	if !uuidPattern.MatchString(found.ID) {
		return "", invalid(errors.New("the site id is not a UUID"))
	}
	return found.ID, nil
}

func pick(sites []site, ok func(site) bool) *site {
	for i := range sites {
		if ok(sites[i]) {
			return &sites[i]
		}
	}
	return nil
}
