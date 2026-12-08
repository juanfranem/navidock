# 0043 — Card actions (the host contract for changing things upstream)

Status: accepted (architecture). Built first in M6b (Home Assistant), reused by M7d (Unraid). The security rules it implements were answered by the maintainer in [#60](https://github.com/juanfranem/navidock/issues/60): [ADR 0033](0033-m6-security-decisions.md) Q2 = B, Q3 = A (Home Assistant) and [M7 Q4 = B](../specs/m7a-youtube-channels.md#open-security-decisions-m7) (Unraid). This ADR does not reopen them.

## Context
Until now integrations only read: `Fetch` returns a value the host draws (ADR 0014, 0017), cached per card (ADR 0016), with secrets injected by the host only to the bound origin (ADR 0023). Two milestones need the reverse direction:
- **M6b** — switch Home Assistant entities: `POST /api/services/<domain>/<service>` with `{"entity_id": …}` ([HA REST API](https://contributors.home-assistant.io/core/internals/rest-api/): 200 with the list of changed states; 400/401/404/405 for client errors, 500 when the action fails, 503 while HA shuts down). Allowed: the card's saved entities only; `toggle`/`turn_on`/`turn_off` for `switch`, `light`, `input_boolean`, `fan`; `turn_on` for `scene`, `script`; `press` for `button`/`input_button`; no service data; everything else refused; the browser never names an HA service. Who: the write class (anyone while login is off, signed-in users while it is on, never guests). CSRF check, ≤ 1 action/s per card, logged with the user name.
- **M7d** — start/stop/restart Unraid containers and VMs through GraphQL mutations (ADR 0041). Who: signed-in users with write access **only while login is on**; hidden with login off. Confirmation for stop/restart; action names from a fixed list; the target id taken from the last fetched value, never typed.

So the policy differs per integration, the target source differs (saved options vs last value), and both need the same plumbing: a route, a Go interface, validation, rate limiting, audit logging, cache refresh and UI controls. Prior art: Homarr's HA *Entity State* widget toggles one entity through its server-side integration; Home Assistant's own entities card shows a switch per toggleable row and a "Run"/"Activate"/"Press" button for scripts, scenes and buttons.

Code today: routes are registered with an access class (`public` / `protected` / `writeOnly`, `internal/server/access.go`); `writeOnly` refuses guests while login is on and allows everyone while it is off (`authGate`). `http.CrossOriginProtection` guards every non-GET `/api/` request (ADR 0005). The signed-in user of a request is its session cookie or a trusted proxy header (`authHandlers.caller`). `cardIndex` (values handler) maps saved card ids to the `integration.Card` to fetch, with the connection resolved and the secret's revision bound. `Fetcher` owns the semaphore (4), deadlines, outbound client and secret transport.

## Decision 1 — One generic route, host action vocabulary
Options:
1. **`POST /api/cards/{cardId}/action` with `{target, action}`**, `action` from a closed host vocabulary; each integration maps a host action to its own upstream call. *Chosen.*
2. **Per-integration routes** (`/api/homeassistant/…`, `/api/unraid/…`). Each re-implements access, CSRF, rate limiting, logging; the per-integration routes drift.
3. **Generic route passing the upstream operation** (`{service: "light.turn_off"}`, `{mutation: "docker.stop"}`). Simplest for integrations, but the browser names upstream operations, which Q2 forbids, and the allow-list would have to parse them.

Host vocabulary (Go constants in `internal/integration`, mirrored in TS): `toggle`, `turn_on`, `turn_off`, `activate`, `run`, `press`, `start`, `stop`, `restart`. Adding a name is an additive host change (Go list, TS list, `en`/`es` labels). Each name has a fixed UI treatment in the host: `stop` and `restart` **need confirmation**; the others do not. (`activate` and `run` are what HA's own UI calls `scene.turn_on` and `script.turn_on`; the HA integration maps them to those services, so the allow-list of Q2 is unchanged.)

Request: `Content-Type: application/json`, strict decoding, body ≤ 1 KiB:
```json
{ "target": "light.kitchen", "action": "turn_off" }
```
`target` is 1–255 characters, opaque to the host (an entity id, a container id); `action` must be in the vocabulary. No other fields: service data, brightness, ids of other cards are impossible to send.

Response:
- **200 `{"ok": true, "result": <card result>}`** — the upstream accepted the action. `result` has the shape of one entry of `GET /api/values` (Decision 4) when the refresh finished in time; omitted otherwise.
- **200 `{"ok": false, "error": {"code": "…", "status": 500}}`** — NaviDock sent the action and the upstream refused or failed, with the integration error codes of ADR 0017 (`upstream_unreachable`, `upstream_timeout`, `upstream_status` + `status`, `upstream_unauthorized`, `upstream_rate_limited`, `invalid_response`, `blocked_address`). Same "the request reached the upstream" convention as `POST /api/connections/{id}/test`.
- 4xx with `{"error": code}` — NaviDock refused before calling anything:

| Status | `error` | When |
|---|---|---|
| 400 | `invalid_json` / `bad_request` | body not strict JSON of the shape above, missing or empty `target`/`action`, `target` > 255 |
| 401 | `unauthenticated` | login on and no signed-in user (guests included) |
| 403 | `cross_origin` | CSRF check (existing middleware) |
| 403 | `login_required` | the integration's policy needs login on and login is off |
| 403 | `action_not_allowed` | unknown action name, card not actionable, target/action not offered for this card (one code for all, no oracle) |
| 404 | `not_found` | no saved card with that id, or a link card |
| 405 | `method_not_allowed` | not POST |
| 409 | `missing_secret` / `invalid_options` / `not_installed` / `plugin_error` | the card cannot be fetched either (same code its values entry shows) |
| 413 | `too_large` | body > 1 KiB |
| 415 | `unsupported_media_type` | not JSON |
| 429 | `rate_limited` | another action on this card < 1 s ago; `Retry-After: 1` |

## Decision 2 — Go contract: `integration.Actor`, built-ins only
Options:
1. **An optional Go interface on the integration**, checked like `ConnectionTester`. *Chosen.*
2. **Actions declared in the JSON manifest** (target pattern, action → HTTP request template). Would let declarative plugins act (ADR 0022), but the manifest would then describe upstream write requests — the "running third-party plugin code" class of decision the maintainer has not been asked about, and nothing in the roadmap needs it.
3. **A separate action registry in `internal/server`** keyed by integration id. Splits one integration's knowledge across two packages.

```go
// ActionPolicy says who may act on an integration's cards (ADR 0043).
type ActionPolicy int

const (
	// ActWrite is the write class: anyone while login is off, signed-in
	// users while it is on, never guests (Home Assistant, ADR 0033 Q3 = A).
	ActWrite ActionPolicy = iota
	// ActSignedIn needs login on and a signed-in user; with login off the
	// card offers no actions (Unraid, M7 Q4 = B).
	ActSignedIn
)

// ActionTarget is one thing on a card an action may change and the host
// actions it allows.
type ActionTarget struct {
	ID      string
	Actions []string
}

// Actor is implemented by built-in integrations whose cards can change
// something upstream. The host checks every request against Actions before
// calling Act.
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
```
- `Registry.Actor(cardType) (Actor, bool)` returns the actor **only for built-in integrations** (the registry records which entries came from `builtins`); a plugin implementation that happens to satisfy the interface is ignored. No manifest or contract-version change: actions are invisible to `GET /api/integrations`.
- Each integration picks where targets come from: **Home Assistant** from the card's saved `entities` option only (Q2 = B), ignoring `last`; **Unraid** from the ids in `last` (Q4 = B), so a target is only actionable once it has been seen, and the offered actions may depend on its last state (start when stopped; stop/restart when running).
- `Act` re-checks its own allow-list (defence in depth) and never builds an upstream operation from anything but `(target, action)`; targets go into paths path-escaped (HA) or into GraphQL variables (Unraid), never into a query string.

`Fetcher` gains:
- `Act(ctx, reg, card, actor, target, action) *ErrorInfo` — the rules of a fetch: the shared semaphore, a **10 s** deadline, the outbound client of the card's connection, the secret bound and injected exactly as for `Fetch` (`missing_secret` before any request), panics recovered as `invalid_response`; nil on success.
- `Last(reg, card) *Value` — the cached value of the card (stale or not) without fetching.
- `Refresh(reg, card) Pending` — invalidates the card's cache entry and returns a fetch that **starts after the call** (if a fetch begun earlier is still running, its result is stored but does not satisfy `Refresh`; a new one follows it). Identical cards share the key (ADR 0016), so they are all refreshed.

## Decision 3 — Server flow, access, rate limit, logging
`t.writeOnly("/api/cards/{cardId}/action", …)`: guests never reach the handler; the CSRF middleware runs before it. The handler, in order:
1. POST only; `readJSON`-style strict decode capped at 1 KiB.
2. Look up the card in the **same `cardIndex` instance** the values handler uses (shared so both see the same saved document, registry and secret generation): unknown or link card → 404; a card with an index code → 409 with that code.
3. `reg.Actor(card.Type)`; none → 403 `action_not_allowed`.
4. Policy, re-evaluated after reading the body (login may have changed): `ActWrite` → allowed when login is off, else needs a caller (session or trusted proxy header); `ActSignedIn` → 403 `login_required` when login is off, 401 when on without a caller.
5. `action` in the vocabulary and `(target, action)` in `actor.Actions(card, fetcher.Last(reg, card))` → else 403 `action_not_allowed`. **No upstream request** is sent for any refusal.
6. Rate limit: at most one action per **card id** per second, checked and recorded atomically just before the upstream call → else 429 (not logged, so a flood cannot flood the log). The limiter is an in-memory map pruned of entries older than 1 s; nothing persisted.
7. `fetcher.Act(r.Context(), …)`; on error → 200 `ok: false`.
8. On success, `fetcher.Refresh` and wait **≤ 3 s** for it → 200 `ok: true` with `result` if it finished.

Audit log (`slog.Info("card action", …)`), one line per request that passed steps 1–4, i.e. successes, upstream failures and `action_not_allowed` refusals: `card` (id), `integration`, `target`, `action`, `user` (session or proxy name; `-` while login is off), `via` (`session`/`proxy`/`none`), `ip` (client IP through the trusted-proxy rules), `result` (`ok` or the error code). Never the secret, the upstream URL or upstream bodies.

## Decision 4 — How the UI learns what it may do
Options:
1. **Per-request `actions` on each `GET /api/values` entry**: `{"value": …, "actions": {"light.kitchen": ["turn_on", "turn_off", "toggle"]}}`, computed by the host from `actor.Actions(card, value)` and **left out when the caller's policy check (Decision 3 step 4) fails**. *Chosen.* The cache stays shared (actions are added to the response, not cached); guests, and everyone on Unraid cards while login is off, get no `actions`, so controls are simply absent.
2. **Integrations put actions inside the view data** (`items[].actions`). The value is cached for all users and comes from the integration, so it cannot know the caller; and the view would carry a security decision.
3. **UI infers from the view** (`kind: "toggle"` → switch). Breaks the rule that the server decides, and would show controls the server then refuses (guests, login off).

`actions` is a map target → non-empty list of vocabulary names, omitted when empty; the TS values validator keeps only known names and string keys ≤ 255. Responses are already `Cache-Control: no-store`.

## Decision 5 — UI affordances and texts
- **`entities` view (M6b):** a row whose `id` has actions and `status: "ok"`:
  - `kind: "toggle"` with `turn_on`/`turn_off`: the on/off pill becomes a `<button role="switch" aria-checked>` named by the row name. Clicking sends the **explicit** action for the shown state (`turn_off` when shown on, `turn_on` when off; `toggle` only when `on` is absent), so a double click or a stale view never flips twice.
  - `activate`, `run`, `press`: a small text button at the row end ("Activate"/"Run"/"Press").
  - `unavailable`/`not_found` rows, the `stat` variant, cards in list sections (ADR 0010) and edit mode show no controls.
- **`status` view (M7d):** rows need an optional opaque `id` (1–255) added to the item shape of [ADR 0042](0042-status-view.md) (additive). A row with actions gets small buttons ("Start", "Stop", "Restart"); `stop`/`restart` open a confirmation dialog ("Stop plex?" — Cancel / Stop) before sending. Confirmation is a UX guard against mis-clicks, not a security control; the server does not ask for it.
- **While a request runs:** the control shows busy (`aria-busy`, disabled); every control of that card stays disabled until 1 s after the response, so the UI does not hit the rate limit. The value is not flipped optimistically: `result` replaces the card's value when present, otherwise the next poll does.
- **Errors:** a short message under the row, cleared on the next value or after 5 s: `ok: false` codes reuse the card error texts (ADR 0017); `rate_limited`, `action_not_allowed`, `login_required` and `unauthenticated` get their own texts (the last one also reloads the session, which shows the login button).
- **i18n (`en`/`es`):** `actions.turn_on` "Turn on"/"Encender", `actions.turn_off` "Turn off"/"Apagar", `actions.toggle` "Toggle"/"Alternar", `actions.activate` "Activate"/"Activar", `actions.run` "Run"/"Ejecutar", `actions.press` "Press"/"Pulsar", `actions.start` "Start"/"Iniciar", `actions.stop` "Stop"/"Detener", `actions.restart` "Restart"/"Reiniciar"; `actions.confirm.stop` "Stop {name}?"/"¿Detener {name}?", `actions.confirm.restart` "Restart {name}?"/"¿Reiniciar {name}?"; `actions.error.rate_limited` "Too fast, try again in a second"/"Demasiado rápido, inténtalo en un segundo", `actions.error.action_not_allowed` "This action is not allowed"/"Esta acción no está permitida", `actions.error.login_required` "Turn on login to use this action"/"Activa el inicio de sesión para usar esta acción", `actions.error.unauthenticated` "Sign in to use this action"/"Inicia sesión para usar esta acción".

## Consequences
- One route, one interface, one limiter and one log format for every integration that changes things; M7d adds an `Actor` to `unraid`, the `status` item `id`, and the buttons + confirm dialog, without touching the route.
- The browser only ever sends `(card id, target, host action)`; which upstream operation runs is decided in Go by built-in code. Plugins cannot act; opening that would be a new security decision.
- `GET /api/values` responses now depend on the caller (actions present or not); the shared cache is unchanged.
- The per-card limit means two different lights on one card cannot be switched within the same second; the UI's 1 s cool-down makes this visible rather than an error. Accepted by Q3.
- Actions add at most one upstream request plus one refresh per card per second, through the same 4-slot semaphore as fetches; nothing runs while nobody clicks.

## Amendments
- **M6b review — refusal log limit.** `action_not_allowed` refusals are still logged, but at most one line per card id per second (a second in-memory limiter like the action one, independent of it), because their `target` is text the client chose and an unlimited flood of refused requests would otherwise grow the log without bound. Refusals do not use up the card's action budget.
- **M6b review — no redirects on actions.** The client of an action follows no redirect: a 307/308 would resend the POST, with the secret, to another path. Any 3xx answer to an action is `upstream_status` with that status.
- **M7d — Unraid actor.** Targets are the ids of the last value only; `docker` rows offer `start` (stopped) or `stop` (running), `vms` rows the same (`stop` = `vm.stop`, which shuts the guest down and forces it off after about 10 s; the confirmation shows a manifest note `<card type>.confirm.<action>` saying so); paused, error and unknown rows offer nothing. **No `restart`**: `DockerMutations.restart` only exists since Unraid API 4.36.0 (July 2026) and older 7.2 servers reject it; Unraid's `vm.reboot` gives up without restarting when the guest is slow to shut down; stop-then-start would leave the target stopped when the start fails. **Action deadline:** an actor may implement the optional `ActionDeadliner` (`ActionDeadline() time.Duration`, capped at 45 s; default 10 s) and its action's client then waits that long for the answer; Unraid asks for 30 s because `docker.stop` (`t=10`, then a state poll) and `vm.stop` answer only once done. The deadline includes the wait for a fetch slot, and deadline + the route's 3 s refresh wait stay under the server's 60 s WriteTimeout (a test in `cmd/navidock` ties them). The `status` item `id` is 1–255 bytes of `[A-Za-z0-9._:-]` starting with a letter or digit, unique per value (later duplicates lose it), never on the summary; `Act` checks the id rule and the card type / action table again before sending a constant mutation with the id as a GraphQL variable. A GraphQL error other than a refused key is `invalid_response`. See the [M7d spec](../specs/m7d-unraid-actions.md).
