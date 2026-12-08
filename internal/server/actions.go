package server

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/integration"
)

// Card action limits (ADR 0043 Decision 1 and 3).
const (
	maxActionBody = 1 << 10
	// actionInterval is the least time between two actions on one card.
	actionInterval = time.Second
	// ActionRefreshWait is how long an action waits for the card's new value
	// after integration.MaxActionDeadline at most (cmd/navidock checks both
	// fit the HTTP server's WriteTimeout).
	ActionRefreshWait = 3 * time.Second
)

// actionAccess decides who may act on a card (ADR 0043 Decision 3 step 4,
// ADR 0033 Q3 = A for the write class).
type actionAccess struct {
	svc   *auth.Service // nil: login is off
	proxy headerAuth
}

// check returns the caller of r and how they were recognized when they may
// act under policy, or the refusal's status and code.
func (a actionAccess) check(r *http.Request, policy integration.ActionPolicy) (name, via string, status int, code string) {
	if a.svc == nil || !a.svc.Settings().Enabled {
		if policy == integration.ActWrite {
			return "-", "none", 0, ""
		}
		return "", "", http.StatusForbidden, "login_required"
	}
	if name, via, ok := (authHandlers{svc: a.svc, proxy: a.proxy}).caller(r); ok {
		return name, via, 0, ""
	}
	return "", "", http.StatusUnauthorized, "unauthenticated"
}

// actionsFor is the "actions" of card's values entry for r's caller: nil
// when the card cannot act or the caller may not. mayAct caches the policy
// checks of one request.
func actionsFor(r *http.Request, reg *integration.Registry, card integration.Card, last *integration.Value, access actionAccess, mayAct map[integration.ActionPolicy]bool) map[string][]string {
	actor, ok := reg.Actor(card.Type)
	if !ok {
		return nil
	}
	p := actor.ActionPolicy()
	allowed, seen := mayAct[p]
	if !seen {
		_, _, _, code := access.check(r, p)
		allowed = code == ""
		mayAct[p] = allowed
	}
	if !allowed {
		return nil
	}
	return integration.ActionMap(actor.Actions(card, last))
}

// actionLimiter allows one action per card id per actionInterval, in
// memory only; entries older than the interval are pruned.
type actionLimiter struct {
	mu   sync.Mutex
	now  func() time.Time
	last map[string]time.Time
}

func newActionLimiter(now func() time.Time) *actionLimiter {
	if now == nil {
		now = time.Now
	}
	return &actionLimiter{now: now, last: map[string]time.Time{}}
}

// allow checks and records an action on card id atomically.
func (l *actionLimiter) allow(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for k, t := range l.last {
		if now.Sub(t) >= actionInterval || now.Before(t) {
			delete(l.last, k)
		}
	}
	if _, busy := l.last[id]; busy {
		return false
	}
	l.last[id] = now
	return true
}

// actionHandler serves POST /api/cards/{cardId}/action (ADR 0043).
type actionHandler struct {
	cards   *cardIndex
	fetcher *integration.Fetcher
	access  actionAccess
	proxies TrustedProxies
	limiter *actionLimiter
	// refusals limits the audit lines of action_not_allowed refusals to one
	// per card per second, so a flood of refused requests (with targets the
	// client chose) cannot grow the log without bound (ADR 0043 amendment).
	refusals *actionLimiter
}

type actionResponse struct {
	OK     bool        `json:"ok"`
	Result *valueEntry `json:"result,omitempty"`
	Error  *testError  `json:"error,omitempty"`
}

func (h *actionHandler) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	var body struct {
		Target string `json:"target"`
		Action string `json:"action"`
	}
	if !readJSONLimit(w, r, &body, maxActionBody) {
		return
	}
	if body.Target == "" || body.Action == "" || len(body.Target) > integration.MaxActionTarget {
		writeError(w, http.StatusBadRequest, "bad_request", nil)
		return
	}
	id := r.PathValue("cardId")
	index, reg := h.cards.get()
	c, ok := index[id]
	switch {
	case !ok: // unknown, or a link card
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	case c.code != "":
		writeError(w, http.StatusConflict, c.code, nil)
		return
	}
	actor, ok := reg.Actor(c.card.Type)
	if !ok {
		writeError(w, http.StatusForbidden, "action_not_allowed", nil)
		return
	}
	// Checked after reading the body: login may have changed since the gate.
	name, via, status, code := h.access.check(r, actor.ActionPolicy())
	switch {
	case status == http.StatusUnauthorized:
		writeUnauthenticated(w)
		return
	case code != "":
		writeError(w, status, code, nil)
		return
	}
	integrationID, _, _ := integration.SplitType(c.card.Type)
	audit := func(result string) {
		// Never the secret, the upstream URL or upstream bodies.
		slog.Info("card action", "card", id, "integration", integrationID, "target", body.Target, "action", body.Action,
			"user", name, "via", via, "ip", h.proxies.clientIP(r), "result", result)
	}
	targets := actor.Actions(c.card, h.fetcher.Last(reg, c.card))
	if !integration.IsAction(body.Action) || !slices.Contains(integration.AllowedActions(targets, body.Target), body.Action) {
		if h.refusals.allow(id) {
			audit("action_not_allowed")
		}
		writeError(w, http.StatusForbidden, "action_not_allowed", nil)
		return
	}
	if !h.limiter.allow(id) {
		// Not logged, so a flood cannot flood the log.
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, "rate_limited", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if info := h.fetcher.Act(r.Context(), reg, c.card, actor, body.Target, body.Action); info != nil {
		audit(info.Code)
		e := &testError{Code: info.Code}
		if info.Code == integration.CodeUpstreamStatus {
			e.Status = info.Status
		}
		writeJSON(w, http.StatusOK, actionResponse{Error: e})
		return
	}
	audit("ok")
	ctx, cancel := context.WithTimeout(r.Context(), ActionRefreshWait)
	defer cancel()
	res := actionResponse{OK: true}
	if v, ok := h.fetcher.Refresh(reg, c.card).Wait(ctx); ok {
		res.Result = &valueEntry{Result: v, Actions: integration.ActionMap(actor.Actions(c.card, v.Value))}
	}
	writeJSON(w, http.StatusOK, res)
}
