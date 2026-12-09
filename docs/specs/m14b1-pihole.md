# M14b1 — Network: Pi-hole v6 🔒

## Goal
The user adds a connection to a Pi-hole v6 (address and, if Pi-hole has one, its password or an app password) and puts cards on a board that show today's DNS queries and blocked share, whether blocking is on, and the last 24 hours of queries as a chart.

## Scope
- In:
  - Host: the session parts ADR 0062 left for M14b, as fixed in [ADR 0069](../adr/0069-session-json-header-logout.md): `login.body: json`, `value.from: json`, `send.in: header`, `logout`.
  - Integration `pihole` (public), connection + Test, three cards: `pihole.summary` (`counts`, stat), `pihole.blocked` (`gauge`), `pihole.activity` (`chart`).
  - User docs page, overview row, gallery screenshots, nav, e2e flow, en + es texts.
- Out (explicitly deferred): enabling/disabling blocking (an action, roadmap says "no enable/disable action at first"); top domains, top clients, query log (DNS clients and browsing are personal; would be private cards later); Pi-hole v5 (`api.php`, end of life); two-factor codes (the user creates an app password instead).

## Depends on
M14a1 (session sign-in in the host, ADR 0062). M12d (views) is done.

## Upstream API (Pi-hole FTL v6)
Sources: [docs.pi-hole.net/api](https://docs.pi-hole.net/api/), [auth](https://docs.pi-hole.net/api/auth/), and the OpenAPI files in [pi-hole/FTL `src/api/docs/content/specs`](https://github.com/pi-hole/FTL/tree/master/src/api/docs/content/specs) (`main.yaml`, `auth.yaml`, `stats.yaml`, `history.yaml`, `dns.yaml`). Every path is under `<connection URL>/api`.

| Use | Request | Fields read |
|---|---|---|
| Sign in (host) | `POST /api/auth` JSON `{"password": "…"}` | `session.sid` (string); `401` wrong password, `400` bad body, `429` too many tries |
| Sign out (host) | `DELETE /api/auth` with `X-FTL-SID` | `204` |
| Test, summary, gauge | `GET /api/stats/summary` | `queries.total`, `queries.blocked`, `queries.percent_blocked` (number), `queries.unique_domains`, `queries.cached`, `queries.forwarded`, `clients.active`, `gravity.domains_being_blocked` |
| Gauge | `GET /api/dns/blocking` | `blocking`: `enabled` \| `disabled` \| `failed` \| `unknown`; `timer` (seconds or `null`) |
| Chart | `GET /api/history` | `history[]`: `timestamp` (Unix seconds, number), `total`, `blocked`, `cached`, `forwarded` (integers) |

A request without a valid session is `401` with an `error` object. With no password set on Pi-hole, no sign-in is needed.

## Connection
- Fields: `url` (required, the Pi-hole address **without** `/admin`, e.g. `http://pi.hole`; a sub-path is kept). `InsecureTLS` allowed (Pi-hole's own certificate is self-signed).
- Secret: `in: session`, optional, no `userField`, label "Password or app password". Session description exactly as in ADR 0069 (login `/api/auth` JSON `password`, value `/session/sid`, send header `X-FTL-SID`, expired `[401]`, logout `/api/auth`).
- Help text: where to create an app password (Settings → Web interface / API → "Configure app password"), that it must be used when two-factor authentication is on, that too many wrong tries make Pi-hole refuse logins for a while.
- Test: `GET /api/stats/summary` → `200` with a `queries` object.

## Cards

| Card | View | Options | Requests | TTL | Size |
|---|---|---|---|---|---|
| `pihole.summary` | `counts`, `stat: true` | `connection` | `stats/summary` | 1 min | 2×2 |
| `pihole.blocked` | `gauge` | `connection` | `stats/summary`, `dns/blocking` | 1 min | 1×2 |
| `pihole.activity` | `chart` | `connection`, `series` (`both` default, `total`, `blocked`) | `history` | 5 min | 2×2 |

- **summary** items (labelKeys): `queries` = `queries.total`, `blocked` = `queries.blocked`, `cached` = `queries.cached`, `forwarded` = `queries.forwarded`, `domains` = `queries.unique_domains`, `clients` = `clients.active`, `blocklist` = `gravity.domains_being_blocked`. A missing or negative number leaves its item out; no item at all is `invalid_response`. Stat: `percent_blocked` with one decimal and unit `%` (no label). Items link to `<url>/admin/` (queries, blocked to `<url>/admin/queries`).
- **blocked**: one gauge, `percent` = `round(percent_blocked)` clamped 0–100, `value` = `percent_blocked` (one decimal), unit `%`. `labelKey` `blocked` when `blocking` is `enabled`; `blockedOff` ("Blocking off") with `level: warning` when `disabled`; `blockedFailed` with `level: error` when `failed`; `unknown` keeps `blocked` without a level. A failed `dns/blocking` request fails the card like the summary (both are needed).
- **activity**: series `total` (labelKey `queries`) and/or `blocked` (labelKey `blocked`), no unit, `min` 0, points `{t: timestamp as RFC 3339 UTC, v: count}` oldest first. Pi-hole gives 10-minute slots over 24 h (≈ 144 points, under the 150 cap); if more come, keep the newest 150. The service keeps the history, so `Env.Record` is not used.

## Acceptance criteria
- [x] AC1: Manifest check accepts the ADR 0069 shape and refuses: `names` with `from: json`, `pointer` with `from: cookie`, a pointer not starting with `/` or over 128 characters, `send.in: header` without a name or with `Cookie`/`Authorization`/`Host`/`Content-Length`, `logout` with a bad path or on a non-session secret, `login.user` without a `userField`. The plugin loader still refuses `session` (built-ins only).
- [x] AC2: JSON login: the first fetch sends exactly one `POST <url>/api/auth` with `Content-Type: application/json` and body `{"password":"<secret>"}` (no other member); later requests carry `X-FTL-SID: <sid>` only to the bound origin (a redirect to a second server arrives without it); an `X-FTL-SID` set by the integration is replaced. A login answer with `session.sid` missing, `null`, a number, over 512 bytes or with a space is a refusal (gate closes, `upstream_unauthorized`); a `401` login is a refusal; `429` is `upstream_rate_limited`.
- [x] AC3: Expiry and logout: a `401` on a request with the session gives one new login and one repeat; replacing the secret, editing the address or removing the connection sends exactly one `DELETE <old url>/api/auth` with the old `X-FTL-SID` to the old origin only; a Test with a typed password logs its session out; no logout follows an `expired` answer; a logout answered `302` is not followed; the fifth concurrent logout is skipped; the integration never sees a logout answer. With no secret saved no login and no logout happen and requests go out bare.
- [x] AC4: `pihole` manifest valid and in `builtin.All()`: public, connection as above, `InsecureTLS`, every text in en and es; Test calls `GET /api/stats/summary` and maps errors as AC8.
- [x] AC5: `pihole.summary` reads `stats/summary` and returns the seven counts and the stat as specified (missing numbers left out, links under `/admin/`); the value passes `CheckValueWith`.
- [x] AC6: `pihole.blocked` returns one gauge per the blocking state table (`enabled`, `disabled`, `failed`, `unknown`), percent rounded and clamped, value with one decimal; passes `CheckValueWith`.
- [x] AC7: `pihole.activity` maps `history` to the chosen series oldest first with UTC times, drops rows with a bad timestamp or negative count, keeps the newest 150; passes `CheckValueWith`.
- [x] AC8: Errors: refused or missing password when Pi-hole has one → `upstream_unauthorized`; `404` (e.g. `/admin` typed in the URL, or Pi-hole v5) and `5xx` → `upstream_status`; a body over 1 MiB, non-JSON or JSON without `queries`/`history` → `invalid_response`; every data request is a `GET`.
- [x] AC9: Docs: `docs/user/integrations/pihole.md` (what to type, app password and 2FA, the lock-out warning, refresh rates, guests see all three cards, sessions are freed on sign-out), row in `docs/user/integrations.md`, entries in `docs/user/cards.md` with screenshots from `web/screenshots/fixtures/cards.json`, nav in `zensical.toml`, plugin reference rows updated (`session` members); docs tests and the strict docs build pass.
- [x] AC10: Playwright against a local fake Pi-hole (`node:http`): add the connection with a password (Test works, password not in `/api/config`), add the three cards, see counts, gauge and chart in en and es; the fake saw one login.

## Design notes
- Host work lives where M14a1 put the session code (`signInTransport` and the session store of the `Fetcher`); the logout queue is a small bounded worker owned by the same store. No new dependency.
- Package `internal/integration/pihole`: a `get(ctx, env, base, path, v)` helper with `integration.ReadBody(resp, 1<<20)` and `StatusError`; the host's sign-in errors are handed on unchanged (`errors.As` to `*integration.Error`).
- Public: the three cards hold aggregate numbers only (no domain or client names). Guests see them like any public card.
- Fixtures (handcrafted from the FTL OpenAPI files, fictional numbers), in `internal/integration/pihole/testdata/` with a `README.md` citing the sources: `auth-ok.json`, `auth-wrong.json` (401 body), `auth-no-sid.json`, `summary.json`, `summary-partial.json`, `blocking-enabled.json`, `blocking-disabled.json`, `blocking-failed.json`, `history.json` (144 slots), `history-bad-rows.json`, `error-401.json`.
- Mechanism tests use a fake integration in `internal/integration` and `httptest` servers counting logins and logouts, with a second server for every "must see nothing" case and a fake clock.

## Security considerations
- Relies on ADR 0061 **Q10 = A**: sign-in that returns a session is allowed for Pi-hole v6; the host posts the saved password to that service's login address on the same bound origin, keeps the session in memory only (never on disk, never sent to the browser) and signs in again when it expires. ADR 0062 (mechanism, gate, Test budget, origin rules) and ADR 0069 (JSON, header, logout) implement it; nothing is reopened.
- Secrets stay write-only and origin-bound (ADR 0019, ADR 0023); plain http shows the password wording of the warning (ADR 0062 Decision 4).
- The logout is a `DELETE` sent by the host, never by integration code, only to the origin that issued the session; data requests are `GET` only.
- No open security decision. The PR gets the `security-reviewer`.

## Built differently from the first design
- **Activity scale.** The spec asked for series with `min` 0. The `chart` check keeps a fixed `min`/`max` only as a pair (ADR 0059), and the busiest slot is not known, so the series carry neither and the chart scales itself.
- **AC10 logins.** The fake Pi-hole sees two logins in the flow, not one: the Test with the typed password signs in and out on its own (a typed secret never fills the session store, ADR 0062 Decision 5), and the three cards then share one login with the saved password. The test asserts both.
- **Example plugin renamed in a test.** `internal/plugin/testdata/packages/pihole.json` is an example declarative plugin with the id `pihole`. A plugin may not take a built-in's id, so `cmd/navidock/plugins_test.go` installs that package under the id `dnsbox`; the plugin package tests are unchanged.
- **Test logout.** A Test with a typed password (or a session no store kept) logs its session out when it ends, through the same queue as the other logouts.
- **Logouts nobody keeps.** A login that ends with no store keeping its session (its connection was removed meanwhile, or a Test whose caller already went away) logs the session out itself, so a card waiting on it may see one `401`. One logout queue (4 in flight) is shared by the fetcher and every typed-password Test.
- **Known gap.** A skipped fifth logout, a crash or a restart leave the session to expire on Pi-hole.

## Risks / open questions
- Not confirmed from the docs: the history slot length (the examples step by 600 s; the card does not depend on it), the exact login rate limit and session cap, and whether `/api/auth` answers `200` with a `null` sid when Pi-hole has no password (handled as a refusal; the help text says to leave the password empty then).
- Sessions are bound to the client IP on Pi-hole's side; a NaviDock behind changing NAT may see more `401`s, which the expiry path absorbs.
