# M1d — Link card status indicator 🔒

> **Decision S1 answered (#8): option A**, with TLS verification on by default plus a per-card opt-out, and link-local / metadata ranges blocked. See [ADR 0007](../adr/0007-m1-security-decisions.md).

## Goal
A link card can optionally show whether its service is up (green/red dot with latency), checked periodically while the dashboard is open.

## Scope
- In: `status` option on link cards (schema v2 + first migration), server-side checker with cache and limits, `GET /api/status`, status dot in the card, toggle in the card form.
- Out (explicitly deferred): history/uptime graphs, notifications, custom expected status codes, checks for non-link cards (M4 integrations have their own polling).

## Acceptance criteria
- [x] AC1: Schema version 2 adds optional `link` options `status: bool` (default `false`) and `insecureTls: bool` (default `false`); `migrate v1→v2` is applied on load and import; a v1 fixture loads, is rewritten as v2 with the previous file kept as `config.v1.bak`, and a v1 export can still be imported.
- [x] AC2: `GET /api/status?cards=<id>,<id>` returns `{ "<id>": {"state":"up"|"down","code":200,"latencyMs":12,"checkedAt":"<RFC3339>"} }` only for listed cards that exist and have `status: true`; unknown ids are omitted; more than 200 ids → `400`. The URL checked is always the one stored in the config, never taken from the request.
- [x] AC3: Check semantics (tests with `httptest` servers): `HEAD`, retried as `GET` on `405`/`501`; redirects are not followed and count as up; any status < 500 is up, ≥ 500 down; connection error or 5 s timeout → down; the response body is never read beyond what `net/http` needs.
- [x] AC4: TLS: certificates are verified by default (self-signed `httptest.NewTLSServer` → down); with `insecureTls: true` the same server → up.
- [x] AC5: Destination rule: requests to link-local / cloud-metadata addresses (`169.254.0.0/16`, `fe80::/10`, `fd00:ec2::254`) are refused after DNS resolution (checked in the dialer's `Control` hook, so DNS rebinding cannot bypass it) and reported as down. (Exact list per the maintainer's answer. Extended by #17, answer A: `100.100.100.200` and NAT64 forms (`64:ff9b::/96`, `64:ff9b:1::/48`) whose embedded IPv4 is blocked; see ADR 0007.)
- [x] AC6: Results are cached 30 s per card; concurrent requests for the same card share one check; at most 4 checks run at once; changing a card's URL invalidates its cache entry (tests with a fake clock and a counting handler).
- [x] AC7: UI: cards with `status: true` show a dot with translated `aria-label` ("Online, 12 ms" / "Offline"); the board polls `GET /api/status` for its visible cards every 60 s only while `document.visibilityState === "visible"`; the card form (M1c) has the two toggles, with a translated warning next to "skip TLS verification".

## Design notes
- `internal/status`: `Checker{client *http.Client; cache; sem chan struct{}; now func() time.Time}`; two `http.Client`s (verifying / `InsecureSkipVerify`), `CheckRedirect` returns `http.ErrUseLastResponse`, custom `net.Dialer.Control` enforcing AC5. `User-Agent: NaviDock/<version>`.
- No background goroutine: checks are on demand from `GET /api/status` and cached, so an unopened dashboard makes no outbound requests.
- No new dependencies.

## Test strategy
- Only local `httptest` servers (plain and TLS); the destination-rule test uses a dialer `Control` unit test with fake addresses, not real network.
- Vitest for the polling helper with fake timers and a mocked `document.visibilityState`.

## Security considerations
- This is the first feature that makes the server send requests to user-configured URLs → maintainer decision **S1**. Mitigations designed in: ids-not-URLs in the API, no redirects, no bodies returned, timeouts, concurrency cap, cache, blocked metadata ranges, TLS verification on by default.

## Risks / open questions
- Some services answer `HEAD` incorrectly (e.g. `404`) while `GET` works; `404` still counts as up, which is the desired "reachable" semantics.
