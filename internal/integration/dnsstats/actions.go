package dnsstats

import (
	"time"

	"github.com/juanfranem/navidock/internal/integration"
)

// BlockingTarget is the one action target of a DNS "blocked" card (M17c).
const BlockingTarget = "blocking"

// Change is what an action asks of the DNS server: blocking on or off, and
// for how long when off (zero means until resumed).
type Change struct {
	Enabled bool
	For     time.Duration
}

// BlockingTargets is the target of a "blocked" card: the four blocking
// actions whenever the card has a last value, nothing without one. Pure.
func BlockingTargets(last *integration.Value) []integration.ActionTarget {
	if last == nil {
		return nil
	}
	return []integration.ActionTarget{{ID: BlockingTarget, Actions: []string{
		integration.ActionPause5m, integration.ActionPause30m,
		integration.ActionPauseIndef, integration.ActionResumeBlocking,
	}}}
}

// BlockingChange maps a target and a host action to the change it means. The
// durations are fixed here; the browser only names one action. ok is false
// for any other target or action, so nothing is sent for it.
func BlockingChange(target, action string) (c Change, ok bool) {
	if target != BlockingTarget {
		return Change{}, false
	}
	switch action {
	case integration.ActionPause5m:
		return Change{For: 5 * time.Minute}, true
	case integration.ActionPause30m:
		return Change{For: 30 * time.Minute}, true
	case integration.ActionPauseIndef:
		return Change{}, true
	case integration.ActionResumeBlocking:
		return Change{Enabled: true}, true
	}
	return Change{}, false
}
