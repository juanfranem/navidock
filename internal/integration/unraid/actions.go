package unraid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/juanfranem/navidock/internal/integration"
)

// mutation is the GraphQL operation a host action runs on a card type: a
// constant document taking the target as the $id variable, and where its
// answer is (data.<group>.<field>).
type mutation struct {
	group, field, query string
}

// mutations is the allow-list of M7d (ADR 0043, M7 Q4 = B), from Unraid's
// schema (DockerMutations, VmMutations). Containers have no restart:
// DockerMutations.restart needs Unraid API 4.36+ (ADR 0043 M7d amendment).
var mutations = map[string]map[string]mutation{
	"unraid.docker": {
		integration.ActionStart: {"docker", "start", `mutation ($id: PrefixedID!) { docker { start(id: $id) { id } } }`},
		integration.ActionStop:  {"docker", "stop", `mutation ($id: PrefixedID!) { docker { stop(id: $id) { id } } }`},
	},
	"unraid.vms": {
		integration.ActionStart:   {"vm", "start", `mutation ($id: PrefixedID!) { vm { start(id: $id) } }`},
		integration.ActionStop:    {"vm", "stop", `mutation ($id: PrefixedID!) { vm { stop(id: $id) } }`},
		integration.ActionRestart: {"vm", "reboot", `mutation ($id: PrefixedID!) { vm { reboot(id: $id) } }`},
	},
}

// stateActions are the actions a row offers by its last state, per card
// type; other states (paused, error, unknown) offer nothing.
var stateActions = map[string]map[string][]string{
	"unraid.docker": {
		"running": {integration.ActionStop},
		"stopped": {integration.ActionStart},
	},
	"unraid.vms": {
		"running": {integration.ActionStop, integration.ActionRestart},
		"stopped": {integration.ActionStart},
	},
}

// ActionPolicy implements integration.Actor: signed-in users only, and
// nobody while login is off (M7 Q4 = B).
func (Unraid) ActionPolicy() integration.ActionPolicy { return integration.ActSignedIn }

// Actions implements integration.Actor: the rows of the card's last value
// that have an id, with the actions their last state allows. The saved
// options name no target.
func (Unraid) Actions(card integration.Card, last *integration.Value) []integration.ActionTarget {
	offers := stateActions[card.Type]
	if offers == nil || last == nil {
		return nil
	}
	var d integration.StatusData
	if json.Unmarshal(last.Data, &d) != nil {
		return nil
	}
	var out []integration.ActionTarget
	for _, r := range d.Items {
		if acts := offers[r.State]; len(acts) > 0 && integration.StatusIDPattern.MatchString(r.ID) {
			out = append(out, integration.ActionTarget{ID: r.ID, Actions: acts})
		}
	}
	return out
}

// Act implements integration.Actor: one POST of the constant mutation for
// (card type, action) with the target as the $id variable. The pair and the
// id form are checked again (defence in depth) before any request.
func (Unraid) Act(ctx context.Context, card integration.Card, target, action string, env integration.Env) error {
	m, ok := mutations[card.Type][action]
	if !ok || !integration.StatusIDPattern.MatchString(target) {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: fmt.Errorf("action %q on %q is not allowed", action, target)}
	}
	base, err := baseURL(card.Connection)
	if err != nil {
		return &integration.Error{Code: integration.CodeNotConfigured, Err: err}
	}
	var data map[string]map[string]json.RawMessage
	errs, err := postVars(ctx, env, base, m.query, map[string]string{"id": target}, &data)
	if err != nil {
		return err
	}
	if done(m, data[m.group][m.field]) {
		return nil
	}
	if err := keyRefused(errs); err != nil {
		return err
	}
	if len(errs) == 0 {
		return invalid(errors.New("the server did not confirm the action"))
	}
	return noData(errs)
}

// done reports whether a mutation's answer confirms it: the container
// (docker) or true (vm).
func done(m mutation, raw json.RawMessage) bool {
	if m.group == "vm" {
		return string(raw) == "true"
	}
	var c struct {
		ID *string `json:"id"`
	}
	return len(raw) > 0 && json.Unmarshal(raw, &c) == nil && c.ID != nil
}
