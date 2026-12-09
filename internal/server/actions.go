package server

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/juanfranem/navidock/internal/auth"
	"github.com/juanfranem/navidock/internal/config"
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

// who names the caller of r for the audit log: the session user or proxy
// user while login is on, "-" and "none" otherwise.
func (a actionAccess) who(r *http.Request) (name, via string) {
	if a.svc != nil && a.svc.Settings().Enabled {
		if name, via, ok := (authHandlers{svc: a.svc, proxy: a.proxy}).caller(r); ok {
			return name, via
		}
	}
	return "-", "none"
}

// logActionSwitches logs one "connection actions" line per connection whose
// allowActions differs between the stored document before and the one just
// saved: turned on or off, added or removed with it on (ADR 0073 Decision 4).
// A connection that keeps the switch on but now points elsewhere (another
// integration or other options) is logged too, so the log never reads as if
// the switch was opened for the old service. Never the secret or the URL.
func logActionSwitches(r *http.Request, before []byte, after config.Document, who func(*http.Request) (name, via, ip string)) {
	var old config.Document
	_ = json.Unmarshal(before, &old)
	was := map[string]config.Connection{}
	for _, c := range old.Connections {
		was[c.ID] = c
	}
	now := map[string]bool{}
	var name, via, ip string
	resolved := false
	log := func(c config.Connection, allowed bool) {
		if !resolved {
			name, via, ip = who(r)
			resolved = true
		}
		slog.Info("connection actions", "connection", c.ID, "integration", c.Integration, "allowed", allowed, "user", name, "via", via, "ip", ip)
	}
	for _, c := range after.Connections {
		now[c.ID] = true
		prev := was[c.ID]
		moved := prev.Integration != c.Integration || !bytes.Equal(prev.Options, c.Options)
		if prev.AllowActions != c.AllowActions || (c.AllowActions && moved) {
			log(c, c.AllowActions)
		}
	}
	for _, c := range old.Connections {
		if !now[c.ID] && c.AllowActions {
			log(c, false)
		}
	}
}

// clearActionSwitches switches every connection's "Allow actions" off in one
// config save. It runs when login goes from off to on (issue #165, ADR 0073
// addendum): while login was off anyone could have set the switches, so none
// is trusted afterwards. The caller holds writes, so no PUT /api/config
// interleaves. It returns the connections that had it on and a func that
// puts the previous document back (used when enabling login then fails).
func clearActionSwitches(store *config.Store) (cleared []config.Connection, restore func() error, err error) {
	body, etag := store.Get()
	doc, err := config.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	for i, c := range doc.Connections {
		if c.AllowActions {
			cleared = append(cleared, c)
			doc.Connections[i].AllowActions = false
		}
	}
	if len(cleared) == 0 {
		return nil, func() error { return nil }, nil
	}
	if _, _, err := store.Replace(etag, doc); err != nil {
		return nil, nil, err
	}
	restore = func() error {
		old, err := config.Decode(bytes.NewReader(body))
		if err != nil {
			return err
		}
		_, etag := store.Get()
		_, _, err = store.Replace(etag, old)
		return err
	}
	return cleared, restore, nil
}

// logClearedSwitches writes the audit line of each switch clearActionSwitches
// turned off, naming the admin who turned login on.
func logClearedSwitches(cleared []config.Connection, name, via, ip string) {
	for _, c := range cleared {
		slog.Info("connection actions", "connection", c.ID, "integration", c.Integration, "allowed", false, "reason", "login_on", "user", name, "via", via, "ip", ip)
	}
}

// actionsEnabled is the second gate of an ActOptIn card (ADR 0073 Decision 3,
// step 4b): the "Allow actions" switch of its single connection is on. A card
// without a single connection has no switch to read and cannot act, and so
// does one that also names other connections (ADR 0060): one switch must not
// gate actions through several services. The other
// policies never read the switch. Fail closed: absent means off.
func actionsEnabled(policy integration.ActionPolicy, c indexedCard) bool {
	if policy != integration.ActOptIn {
		return true
	}
	return c.allowActions && c.card.Connection != nil && len(c.card.Connections) == 0
}

// connectionID is the id of the card's single connection, "-" without one.
func connectionID(c indexedCard) string {
	if c.card.Connection == nil {
		return "-"
	}
	return c.card.Connection.ID
}

// actionsFor is the "actions" of card's values entry for r's caller: nil
// when the card cannot act or the caller may not. mayAct caches the policy
// checks of one request.
func actionsFor(r *http.Request, reg *integration.Registry, ic indexedCard, last *integration.Value, access actionAccess, mayAct map[integration.ActionPolicy]bool) map[string][]string {
	card := ic.card
	actor, ok := reg.Actor(card.Type)
	if !ok {
		return nil
	}
	p := actor.ActionPolicy()
	if !actionsEnabled(p, ic) {
		return nil
	}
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
		slog.Info("card action", "card", id, "integration", integrationID, "connection", connectionID(c), "target", body.Target, "action", body.Action,
			"user", name, "via", via, "ip", h.proxies.clientIP(r), "result", result)
	}
	// ADR 0073 step 4b: after the policy, so a guest learns nothing about the
	// switch; before the allow-list, the rate limit and the upstream.
	if !actionsEnabled(actor.ActionPolicy(), c) {
		if h.refusals.allow(id) {
			audit("actions_disabled")
		}
		writeError(w, http.StatusForbidden, "actions_disabled", nil)
		return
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
