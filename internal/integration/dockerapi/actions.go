package dockerapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/juanfranem/navidock/internal/integration"
)

// stateActions are the actions a row offers by its status state (M17e): a
// running or unhealthy/restarting container can be stopped or restarted, a
// stopped one started; paused, dead and unknown ones offer nothing.
var stateActions = map[string][]string{
	"running": {integration.ActionStop, integration.ActionRestart},
	"warning": {integration.ActionStop, integration.ActionRestart},
	"stopped": {integration.ActionStart},
}

// Targets returns the container rows of a card's last value that carry a
// container Id, with the actions their state allows. Pure: no I/O.
func Targets(last *integration.Value) []integration.ActionTarget {
	if last == nil {
		return nil
	}
	var d integration.StatusData
	if json.Unmarshal(last.Data, &d) != nil {
		return nil
	}
	var out []integration.ActionTarget
	for _, r := range d.Items {
		if acts := stateActions[r.State]; len(acts) > 0 && idPattern.MatchString(r.ID) {
			out = append(out, integration.ActionTarget{ID: r.ID, Actions: acts})
		}
	}
	return out
}

// Verb maps a host action onto the Docker Engine path verb, only for a
// container Id of 12–64 hex characters; nothing else ever reaches a path.
func Verb(target, action string) (string, bool) {
	if !idPattern.MatchString(target) {
		return "", false
	}
	switch action {
	case integration.ActionStart, integration.ActionStop, integration.ActionRestart:
		return action, true
	}
	return "", false
}

// Post sends the one `POST` of a container action to u (built by the caller
// from a validated Id and verb, empty body) and reads the answer. The Engine
// answers 204, or 304 when the container is already in the asked state: both
// are success. With permission set, a 403 is a proxy that does not allow
// writes (missing_permission naming it).
func Post(ctx context.Context, env integration.Env, u *url.URL, permission string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := env.HTTP.Do(req)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotModified {
		_ = resp.Body.Close()
		return nil
	}
	if resp.StatusCode == http.StatusForbidden && permission != "" {
		_ = resp.Body.Close()
		return &integration.Error{
			Code: integration.CodeMissingPermission, Permission: permission, Status: resp.StatusCode,
			Err: errors.New("the proxy refused the write"),
		}
	}
	if serr := integration.StatusError(resp.StatusCode); serr != nil {
		_ = resp.Body.Close()
		return serr
	}
	_, err = integration.ReadBody(resp, 64<<10)
	return err
}
