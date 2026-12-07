# M4b — Integrations: fetching, cache & values API (server)

Design: [ADR 0016](../adr/0016-integration-polling-and-cache.md) (on-demand fetching, cache), [ADR 0017](../adr/0017-integration-values-and-stat-variant.md) (value shapes), [ADR 0018](../adr/0018-integration-network-and-access.md) (host client, route class). Builds on M4a. Depends on none of the open questions in [ADR 0019](../adr/0019-m4-security-decisions.md): the outbound option Q3 decides is a `Fetcher` field left at its current default (link-status rules) until #35 is answered.

## Goal
The server can fetch, check and cache the value of an integration card when the dashboard asks for it, and serve it at `GET /api/values`. Still no built-in integration, so users see no change; everything is tested with a fake integration against `httptest`.

## Scope
- In: `integration.CheckValue` (view shapes `list`, `forecast` and the `stat` summary: plain-text cleaning, limits, http/https URLs only, condition vocabulary); `integration.ReadBody`; `integration.Fetcher` (cache, single-flight, concurrency, deadline, back-off, `Retain`); `GET /api/values?cards=`; route-table entry; wiring in `cmd/navidock`.
- Out: UI and polling (M4c); connections and secrets (M4d); real integrations (M4e, M4f); persistence across restarts (ADR 0016: memory only).

## Acceptance criteria
- [ ] AC1 (Go): `CheckValue(view, stat bool, v Value) (Value, error)` returns a cleaned copy or an `*Error` with code `invalid_value`. `list`: ≤ 50 items, `title` 1–300 runes, `source` ≤ 100, `summary` ≤ 500 (longer text is truncated, not refused), `url` kept only if absolute http/https with a host (otherwise dropped), `time` RFC 3339 or dropped. `forecast`: `place` ≤ 100, 1–7 `days` with `date` `YYYY-MM-DD`, `condition` from the vocabulary of ADR 0017, `min`/`max` integers in [-90, 70], optional `precipProb` 0–100. All strings: control characters other than `\n` removed, trimmed. `stat` (only when the card spec allows it, otherwise dropped): `value` 1–16, `unit` ≤ 8, `label` ≤ 100, optional `condition`. Unknown keys in `data` → `invalid_value`. Table tests.
- [ ] AC2 (Go): `ReadBody(resp, max)` returns at most `max` bytes and `*Error{Code: "invalid_response"}` when the body is larger; it always closes the body.
- [ ] AC3 (Go): `Fetcher.Start(card)` → `Pending` and `Pending.Wait(ctx)` (same model as `status.Checker`): a value fresher than the card's TTL is served from memory without calling the integration; at most one fetch per key runs at a time (N concurrent starts → 1 call); at most 4 fetches run at once (a 5th waits); each fetch gets a context with a 20 s deadline and an `Env` whose `HTTP` client is built from `outbound.NewClient` (10 s per phase, 3 redirects) and whose requests carry the NaviDock `User-Agent` (asserted on an `httptest` server). The key is SHA-256 of type + canonical options.
- [ ] AC4 (Go): stale-while-revalidate: past the TTL, `Start` returns the cached value at once marked `stale` and starts one background refresh; the refreshed value replaces it.
- [ ] AC5 (Go): errors: a failed fetch keeps the previous value and records `{code, at}`; an error that is not an `*Error` becomes `upstream_unreachable` (`context.DeadlineExceeded` → `upstream_timeout`); a value failing `CheckValue` or larger than 64 KiB serialised → `invalid_value`; after the n-th consecutive error the next attempt waits `min(TTL, 5 min · 2^(n-1))` (fake clock), and a success resets the count. A panic in `Fetch` is recovered as `invalid_value`.
- [ ] AC6 (Go): `Retain(keys)` drops entries whose key is not in the set.
- [ ] AC7 (Go): `GET /api/values?cards=a,b` looks the ids up in the stored config (only integration cards; link and unknown ids left out), waits up to 10 s, and answers `200` `{id: {"value": {…}|null, "fetchedAt": "…"|null, "stale": bool, "error": null|{"code","at","status"?}}}` with `Cache-Control: no-store`. More than 200 ids → `400 too_many`. Other methods → `405` `Allow: GET`. Ids whose fetch outlives the deadline are left out. The index of cards is rebuilt when the config ETag changes and then calls `Retain`.
- [ ] AC8 (Go): route table lists `/api/values` as protected (method class); with a fake gate denying *read* it answers `401`. `cmd/navidock` builds one `Fetcher` with the registry and passes it to `server.Options`.

## Design notes
- Files: `internal/integration/value.go` (`CheckValue`, `ReadBody`, condition vocabulary, error codes), `internal/integration/fetcher.go` (`Fetcher`, the only file allowed to build an HTTP client, per the M4a lint rule), `internal/server/values.go`.
- `Fetcher` fields: `reg`, `client` (built once), `userAgent`, `now`, `sem` (4), `deadline` (20 s), cache `map[key]*entry`, inflight `map[key]*call`. An entry keeps `value *Value`, `fetchedAt`, `err *ErrorInfo`, `failures int`, `nextTry time.Time`.
- `Pending.Wait` returns a `Result{Value *Value; FetchedAt *time.Time; Stale bool; Error *ErrorInfo}`, which is exactly what `/api/values` serialises per id.
- The fake integration for tests lives in `internal/integration/integrationtest` (M4a's `Counter`, extended with a configurable fetch function).

## Security considerations
- Only saved cards are fetched (ids are looked up in the stored config), and each at most once per TTL (or per back-off interval after errors), so guests allowed to view (ADR 0013 Q1) cannot make the server fetch arbitrary URLs or fetch faster than the TTL.
- All network access goes through the host client with the outbound rules; the lint rule from M4a keeps integrations from building their own.
- Values are cleaned and size-limited before they are cached or served, so an upstream (or a future plugin) cannot inject markup or huge payloads; the UI renders them as text (ADR 0017).
- Open questions Q1–Q6 (ADR 0019) are untouched.

## Test strategy
- Table tests for `CheckValue` and `ReadBody`.
- Fetcher tests with the fake integration, a fake clock and channels to hold fetches (single-flight, concurrency limit, stale refresh, back-off, panic, `Retain`); one test with an `httptest` server checks the `User-Agent` and that the client is the outbound one (a request to a link-local address is refused).
- Server tests through `server.New` with a store holding fake cards; route-table and gate tests extended.

## Risks / open questions
- The back-off formula uses the TTL as a cap, so a 5-minute TTL card retries every 5 minutes at most; acceptable for M4 types (AEMET 30 min, news 15 min).
