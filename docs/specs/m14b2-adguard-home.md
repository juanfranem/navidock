# M14b2 — Network: AdGuard Home 🔒

## Goal
The user adds a connection to AdGuard Home (address, user name and password) and puts cards on a board that show DNS queries and what was blocked, whether protection is on, and queries over time as a chart.

## Scope
- In: integration `adguard` (public), connection + Test, three cards: `adguard.summary` (`counts`, stat), `adguard.blocked` (`gauge`), `adguard.activity` (`chart`). User docs page, overview row, gallery screenshots, nav, e2e flow, en + es texts.
- Out (explicitly deferred): turning protection on/off (an action); top clients, top domains, query log (personal: private cards later); the cookie login of the web UI (`/control/login`), which Basic makes unnecessary; the `recent` query parameter (newer versions only, and refused when larger than the configured statistics interval).

## Depends on
M14a2 (HTTP Basic sign-in in the host, ADR 0062). No other host change.

## Upstream API
Sources: [AdGuard Home OpenAPI](https://github.com/AdguardTeam/AdGuardHome/blob/master/openapi/openapi.yaml) and its [README](https://github.com/AdguardTeam/AdGuardHome/blob/master/openapi/README.md) ("a client must pass `Authorization` HTTP header along with all requests", Basic, base64 of `username:password`); array order from [`internal/stats/unit.go`](https://github.com/AdguardTeam/AdGuardHome/blob/master/internal/stats/unit.go). Paths are under `<connection URL>/control`.

| Use | Request | Fields read |
|---|---|---|
| Test, gauge | `GET /control/status` | `protection_enabled` (bool), `protection_disabled_duration` (int, ms), `running` (bool), `version` |
| Summary, gauge, chart | `GET /control/stats` | `time_units` (`hours` \| `days`), `num_dns_queries`, `num_blocked_filtering`, `num_replaced_safebrowsing`, `num_replaced_safesearch`, `num_replaced_parental`, `avg_processing_time` (seconds, number), `dns_queries[]`, `blocked_filtering[]` (integers, oldest first, last = the current hour or day) |

`time_units` is `days` when the statistics interval holds more than 7 days of hourly units; the arrays are then one entry per day.

## Connection
- Fields: `url` (required, sub-path kept), `username` (text, optional). `InsecureTLS` allowed.
- Secret: `in: basic`, `userField: username`, optional (an AdGuard Home with no users configured needs none). Label "Password".
- Help text: the user and password of the AdGuard Home web interface; AdGuard Home blocks an address for a while after several wrong passwords.
- Test: `GET /control/status` → `200` with `version`.

## Cards

| Card | View | Options | Requests | TTL | Size |
|---|---|---|---|---|---|
| `adguard.summary` | `counts`, `stat: true` | `connection` | `stats` | 1 min | 2×2 |
| `adguard.blocked` | `gauge` | `connection` | `status`, `stats` | 1 min | 1×2 |
| `adguard.activity` | `chart` | `connection`, `series` (`both` default, `total`, `blocked`) | `stats` | 5 min | 2×2 |

- **summary** items (labelKeys): `queries` = `num_dns_queries`, `blocked` = `num_blocked_filtering`, `safeBrowsing` = `num_replaced_safebrowsing`, `parental` = `num_replaced_parental`, `safeSearch` = `num_replaced_safesearch`, `avgMs` = `round(avg_processing_time × 1000)`. Missing or negative → item left out; none → `invalid_response`. Stat: blocked share = `num_blocked_filtering / num_dns_queries × 100` with one decimal, unit `%`, no label (no stat when there are no queries). Items link to `<url>/#` (dashboard) and `<url>/#logs` (blocked).
- **blocked**: one gauge, `percent` = rounded share clamped 0–100, `value` with one decimal, unit `%`. `labelKey` `blocked` while `protection_enabled`; `blockedOff` with `level: warning` when it is false (also when `protection_disabled_duration` > 0, i.e. paused); `running: false` → `level: error`, labelKey `notRunning`.
- **activity**: series `total` (from `dns_queries`) and/or `blocked` (from `blocked_filtering`), `min` 0 (the host keeps a fixed scale only when it has both ends, so each series also gets `max` = its largest value, at least 1; each sparkline is scaled alone). Times: the last entry is the current unit started at `now` truncated to the hour (`hours`) or to 00:00 UTC (`days`), each earlier entry one unit before; arrays of different lengths are aligned on their last entry; keep the newest 150. `Env.Record` is not used.

## Acceptance criteria
- [x] AC1: `adguard` manifest valid and in `builtin.All()`: public, connection with `url`, `username`, `InsecureTLS`, secret `in: basic` with `userField: username`, optional; every text in en and es.
- [x] AC2: Through `integration.NewFetcher` with an in-memory secret: requests to the bound origin carry `Authorization: Basic base64("admin:<password>")` built by the host; a request redirected to a second server arrives without it; with no secret saved no header is sent; the package never builds the header.
- [x] AC3: Test calls `GET /control/status`; `401` → `upstream_unauthorized` and the credential gate closes for that connection (ADR 0062 Decision 3, covered by M14a2's tests; here one integration test that a second fetch inside 5 minutes sends nothing).
- [x] AC4: `adguard.summary` returns the six counts and the stat as specified (missing numbers left out, no stat at zero queries, links); passes `CheckValueWith`.
- [x] AC5: `adguard.blocked` returns the gauge per protection state (`enabled`, disabled, paused, not running); passes `CheckValueWith`.
- [x] AC6: `adguard.activity` with a fake clock: `hours` and `days` fixtures give times at the right unit steps ending in the current unit, oldest first, newest 150 kept, unequal arrays aligned on the last entry; passes `CheckValueWith`.
- [x] AC7: Errors: `401`/`403` → `upstream_unauthorized`; `404`, `5xx` → `upstream_status`; body over 1 MiB, non-JSON, or `stats` without `num_dns_queries` → `invalid_response`; every request is a `GET`.
- [x] AC8: Docs: `docs/user/integrations/adguard.md` (what to type, lock-out warning, plain-http password warning, refresh rates, the time span follows AdGuard's statistics setting, guests see all cards), overview row, gallery entries with screenshots, nav; docs tests and the strict build pass.
- [x] AC9: Playwright against a local fake AdGuard Home that requires Basic: add the connection (Test works, password not in `/api/config`), add the three cards, see their values in en and es.

## Design notes
- Package `internal/integration/adguard`, modelled on `immich` (URL connection, `get` helper, `ReadBody` cap 1 MiB). `blocked` makes its two requests in parallel (2 at most) and fails if either fails.
- Public: aggregate numbers only.
- Fixtures handcrafted from the OpenAPI schemas (`ServerStatus`, `Stats`), fictional numbers, in `internal/integration/adguard/testdata/` with a `README.md`: `status.json`, `status-disabled.json`, `status-paused.json`, `status-not-running.json`, `stats-hours.json` (24 entries), `stats-days.json` (30 entries), `stats-partial.json`, `stats-uneven.json`.

## Security considerations
- Relies on ADR 0061 **Q9 = A**: the user name is a normal connection field, the password is the secret, the host builds the `Authorization: Basic` header and sends it only to the connection's origin. Mechanism and gate: ADR 0062 (built in M14a2); nothing new in the host.
- Secrets write-only and origin-bound (ADR 0019, 0023); plain http shows the password warning. GET only.
- No open security decision. The PR gets the `security-reviewer` (new integration on Basic).

## Risks / open questions
- Not confirmed: whether AdGuard Home's failed-login limiter (`auth_attempts`, `block_auth_min`) also counts failed Basic requests; the gate keeps tries low either way. The exact UI anchors (`#logs`) for links come from the current web UI, not the API docs.
