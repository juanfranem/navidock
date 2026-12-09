package integration

import (
	"context"
	"slices"
	"time"
)

// The host action vocabulary (ADR 0043 Decision 1): the only action names
// the browser may send. Each integration maps them to its own upstream
// operation; the browser never names one. Mirrored in web/src/lib/api/actions.ts.
const (
	ActionToggle   = "toggle"
	ActionTurnOn   = "turn_on"
	ActionTurnOff  = "turn_off"
	ActionActivate = "activate"
	ActionRun      = "run"
	ActionPress    = "press"
	ActionStart    = "start"
	ActionStop     = "stop"
	ActionRestart  = "restart"
	// M17b: downloads. The "All" names act on the client's whole queue.
	ActionPause     = "pause"
	ActionResume    = "resume"
	ActionPauseAll  = "pauseAll"
	ActionResumeAll = "resumeAll"
	// M17c: DNS blocking. One name per duration; the host builds the request.
	ActionPause5m        = "pause5m"
	ActionPause30m       = "pause30m"
	ActionPauseIndef     = "pauseIndef"
	ActionResumeBlocking = "resumeBlocking"
	// M17d: media requests (Seerr).
	ActionApprove = "approve"
	ActionDecline = "decline"
)

var actionNames = []string{
	ActionToggle, ActionTurnOn, ActionTurnOff, ActionActivate, ActionRun, ActionPress,
	ActionStart, ActionStop, ActionRestart,
	ActionPause, ActionResume, ActionPauseAll, ActionResumeAll,
	ActionPause5m, ActionPause30m, ActionPauseIndef, ActionResumeBlocking,
	ActionApprove, ActionDecline,
}

// ActionNames returns the host action vocabulary.
func ActionNames() []string { return slices.Clone(actionNames) }

// IsAction reports whether name is in the host action vocabulary.
func IsAction(name string) bool { return slices.Contains(actionNames, name) }

// ActionPolicy says who may act on an integration's cards (ADR 0043).
type ActionPolicy int

const (
	// ActWrite is the write class: anyone while login is off, signed-in
	// users while it is on, never guests (Home Assistant, ADR 0033 Q3 = A).
	ActWrite ActionPolicy = iota
	// ActSignedIn needs login on and a signed-in user; with login off the
	// card offers no actions (Unraid, M7 Q4 = B).
	ActSignedIn
	// ActOptIn needs login on, a signed-in user and the "Allow actions"
	// switch of the card's connection (ADR 0073, #157 Q1 = A, Q2 = A).
	ActOptIn
)

// ActionTarget is one thing on a card an action may change and the host
// actions it allows.
type ActionTarget struct {
	ID      string
	Actions []string
}

// Actor is implemented by built-in integrations whose cards can change
// something upstream. The host checks every request against Actions before
// calling Act. Plugins never act: the registry ignores the interface on them.
type Actor interface {
	ActionPolicy() ActionPolicy
	// Actions returns the targets of card and their allowed actions, from
	// the card's saved options and/or last, the card's last fetched value
	// (nil if none). Pure: no I/O. A card type without actions returns nil.
	Actions(card Card, last *Value) []ActionTarget
	// Act performs action on target, both already checked against Actions.
	// All network access goes through env.HTTP (outbound rules, secret
	// injected by the host). It returns *Error codes like Fetch.
	Act(ctx context.Context, card Card, target, action string, env Env) error
}

// ActionDeadliner is implemented by an Actor whose upstream answers an
// action only once it is done and may take longer than the 10 s default
// (Unraid stopping a container, ADR 0043 M7d amendment). The host caps it.
type ActionDeadliner interface {
	ActionDeadline() time.Duration
}

// AllowedActions returns the actions targets offers for target, keeping
// only names of the host vocabulary.
func AllowedActions(targets []ActionTarget, target string) []string {
	for _, t := range targets {
		if t.ID == target {
			return slices.DeleteFunc(slices.Clone(t.Actions), func(a string) bool { return !IsAction(a) })
		}
	}
	return nil
}

// ActionMap turns targets into the "actions" of a values entry (ADR 0043
// Decision 4): target → its vocabulary actions, targets without any left
// out; nil when empty.
func ActionMap(targets []ActionTarget) map[string][]string {
	var out map[string][]string
	for _, t := range targets {
		if t.ID == "" || len(t.ID) > MaxActionTarget {
			continue
		}
		if acts := AllowedActions([]ActionTarget{t}, t.ID); len(acts) > 0 {
			if out == nil {
				out = map[string][]string{}
			}
			if _, dup := out[t.ID]; !dup {
				out[t.ID] = acts
			}
		}
	}
	return out
}

// MaxActionTarget is the longest target id an action may name.
const MaxActionTarget = 255
