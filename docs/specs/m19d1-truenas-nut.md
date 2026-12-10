# M19d1 — New integrations: NUT (through PeaNUT) and TrueNAS 🔒

First half of M19d (the NAS milestone; [M19d2](m19d2-synology-openmediavault.md) has Synology and OpenMediaVault). Builds on [ADR 0076](../adr/0076-nut-through-peanut.md) (NUT through PeaNUT), [ADR 0077](../adr/0077-truenas-json-rpc-websocket.md) (TrueNAS over JSON-RPC on a WebSocket), [ADR 0062](../adr/0062-basic-and-session-sign-in.md) (host-side Basic sign-in, credential gate, per-origin budget), [ADR 0042](../adr/0042-status-view.md) (`status`), [ADR 0059](../adr/0059-chart-and-gauge-views.md) (`gauge`), [ADR 0065](../adr/0065-private-card-types.md) (private card types).

**Two parts, shipped in order.** Part A (PeaNUT) needs no new decision and is built first; it can merge on its own, as M19b did with NZBGet. Part B (TrueNAS) is **blocked on Q1** of "Open security questions" below and is built in a follow-up PR on the same spec once Q1 is answered.

## Goal
A user with a UPS served by NUT and the PeaNUT web front end adds a **NUT (PeaNUT): UPS** card that shows battery charge, load and runtime. A TrueNAS 25.04+ user (after Q1) adds **TrueNAS: pools**, **TrueNAS: disks** and **TrueNAS: alerts** cards.

## Scope
- In, part A: integration `peanut` (`internal/integration/peanut`, category `server`, card `peanut.ups`); docs, i18n `en` + `es`, one Playwright flow.
- In, part B (decided in #187): a host WebSocket JSON-RPC helper (ADR 0077); integration `truenas` (`internal/integration/truenas`, category `server`, cards `truenas.pools`, `truenas.disks`, `truenas.alerts`); docs, i18n, one Playwright flow.
- Out: reading upsd directly over TCP (Q2); UPS commands, TrueNAS actions (scrub, dismiss alert, …), datasets/shares/apps/VMs, disk SMART test results, disks outside pools, TrueNAS CORE and SCALE ≤ 24.10, history charts. Everything is read-only.

## Upstream API
| Service | Use | Request | Fields read | Source |
|---|---|---|---|---|
| PeaNUT | Test; card with no `ups` | `GET <url>/api/v1/devices?meta=true` | array of flat objects; `peanut.device_id`, NUT vars | [README](https://github.com/Brandawg93/PeaNUT), [`devices/route.ts`](https://github.com/Brandawg93/PeaNUT/blob/main/src/app/api/v1/devices/route.ts) |
| PeaNUT | Card with `ups` | `GET <url>/api/v1/devices/<ups>` | flat object of NUT vars; `404` = not found | [`devices/[device]/route.ts`](https://github.com/Brandawg93/PeaNUT/blob/main/src/app/api/v1/devices/%5Bdevice%5D/route.ts) |
| NUT vars | — | — | `ups.status`, `battery.charge`, `battery.runtime` (s), `ups.load` (%), `ups.realpower` (W), `ups.model`/`device.model` | [NUT variable names](https://networkupstools.org/docs/developer-guide.chunked/apas02.html) |
| TrueNAS | all | WebSocket `<url>/api/current`, JSON-RPC 2.0 | — | [jsonrpc](https://api.truenas.com/v25.10/jsonrpc.html) |
| TrueNAS | Test | `system.info` | `version` | [system.info](https://api.truenas.com/v25.10/api_methods_system.info.html) |
| TrueNAS | pools, disks | `pool.query` | `name`, `status`, `healthy`, `size`, `allocated`, `topology.data[]` (`type`, `disk`, `status`, `stats.*_errors`, `children[]`) | [pool.query](https://api.truenas.com/v25.10/api_methods_pool.query.html) |
| TrueNAS | disks | `disk.temperatures` | map disk name → °C or null | [disk.temperatures](https://api.truenas.com/v25.10/api_methods_disk.temperatures.html) |
| TrueNAS | alerts | `alert.list` | `level`, `formatted`, `dismissed`, `datetime` | [alert.list](https://api.truenas.com/v25.10/api_methods_alert.list.html) |

## Cards
| Card | View | Options | TTL | Size | Guests |
|---|---|---|---|---|---|
| `peanut.ups` | `gauge` (battery, load), stat runtime min, label = status words | `connection`, `ups` (text, optional, `^[A-Za-z0-9._-]{1,64}$`) | 30 s | 2×2 | yes (as `unraid.ups`) |
| `truenas.pools` | `status`, stat `healthy/total` | `connection` | 1 min | 2×2 | yes |
| `truenas.disks` | `status` (state + temp) | `connection` | 5 min | 2×3 | yes |
| `truenas.alerts` | `list` with `level` | `connection`, `limit` (1–20, default 10) | 1 min | 2×3 | no (private card: alert texts name hosts, shares and addresses) |

## Acceptance criteria

### Part A — PeaNUT (unblocked)
- [x] AC1 *(manifest)*: `peanut` is in `builtin.All()` (category `server`), is a `ConnectionTester`; connection = URL (sub-path kept) + optional `username` field + optional Basic secret (`in: "basic"`, `userField: "username"`), `InsecureTLS` allowed; card `peanut.ups` as in the table; every `labelKey`/`helpKey` in `en` and `es`.
- [x] AC2 *(value)*: from fixtures (one UPS online and charging; on battery and low; replace battery; values as strings and as numbers; missing `ups.realpower`) the card has a `battery` gauge (`battery.charge`, level `error` at ≤ 20 % or with `LB`/`RB`, `warning` at ≤ 50 % or with `OB`) and a `load` gauge (`ups.load`, watts from `ups.realpower` when present, level as `unraid.ups`); stat = `battery.runtime` / 60 rounded, unit `min`, label = the known `ups.status` flags as words (`OL OB LB CHRG DISCHRG RB OVER BYPASS OFF FSD`; unknown flags dropped). Missing or out-of-range numbers leave that gauge out. Passes `CheckValue`.
- [x] AC3 *(requests and credential)*: with `ups` empty only `GET /api/v1/devices?meta=true` is sent and the first device is used; with `ups` set only `GET /api/v1/devices/<ups>` (path-escaped; an option outside the pattern is `invalid_options` with no request). Through `integration.NewFetcher`: the Basic header reaches only the connection's origin; no secret sends no header; a `401` closes the gate and a second fetch sends nothing (ADR 0062 Decision 3).
- [x] AC4 *(empty and bad answers)*: an empty device list or a `404` for the named UPS is an empty gauge ("Nothing to show yet"), not an error; `401`/`403`/`5xx` map through `StatusError`; non-JSON, a non-array list, a non-object device or a body over 256 KiB is `invalid_response`. `TestConnection` sends one list request and passes only for a JSON array.
- [x] AC5 *(docs)*: tile in `docs/user/integrations.md` (Server), page `docs/user/integrations/peanut.md` (says PeaNUT is required, links it, explains Basic only when PeaNUT auth is on), gallery entry, `zensical.toml` nav, README row; docs tests and site build pass.
- [x] AC6 *(Playwright)*: against a local `node:http` fake PeaNUT, add the connection and the card through the UI and see both gauges and the runtime.

### Part B — TrueNAS (decided in #187: Q1 A, Q2 A, Q3 A, Q4 A)
- [x] AC7 *(host WebSocket helper, ADR 0077)*: opens `wss://<host><sub-path>/api/current` only for the bound origin through the outbound client (a link-local target is `blocked_address` with no handshake; a `3xx` handshake is `invalid_response` and not followed; compression off; a 4 MiB+ message is `invalid_response`); signs in as Q1 decides; `AUTH_ERR`/`EXPIRED`/`OTP_REQUIRED` close the credential gate and count in the per-origin budget (8 parallel Tests send ≤ 4 logins); the API key appears in no URL, log line, error or value (log captured; an upstream echoing it is `invalid_value`). An `http://` connection URL is refused before any request (Q1 = A).
- [x] AC8 *(truenas manifest and pools)*: `truenas` in `builtin.All()` (category `server`), `ConnectionTester` calling `system.info`; connection = URL + `username` + required API key secret, `InsecureTLS` allowed; help text asks for a dedicated user with the `READONLY_ADMIN` role and says TrueNAS 25.04+. `truenas.pools` maps `ONLINE`+`healthy` → `ok`, `DEGRADED` (or `ONLINE` and not healthy) → `warning`, `FAULTED`/`UNAVAIL`/`OFFLINE`/`REMOVED` → `error`, anything else → `unknown`; usage `allocated`/`size`; stat `healthy/total`; passes `CheckValue`.
- [x] AC9 *(disks and alerts)*: `truenas.disks` walks each pool's `topology.data` (disks and the `children` of vdevs; spares/cache/log included, name = `disk`), state `ONLINE` (or a spare, `AVAIL`/`INUSE`) with zero errors → `ok`, with errors or `DEGRADED` → `warning`, `FAULTED`/`UNAVAIL`/`OFFLINE`/`REMOVED` → `error`, any other status → `unknown` (#187), temp from `disk.temperatures` (null → none), at most 50 rows. `truenas.alerts` leaves out `dismissed`, maps `INFO`/`NOTICE` → `info`, `WARNING` → `warning`, `ERROR`/`CRITICAL`/`ALERT`/`EMERGENCY` → `error`, title = `formatted` as plain text (markup removed) cut to 200, newest first, cut to `limit`; private (guest gets `sign_in_required`, no socket opened).
- [x] AC10 *(errors, docs, e2e)*: JSON-RPC errors map as ADR 0077 Decision 4 (`EACCES` → `missing_permission` naming `READONLY_ADMIN`); `docs/user/integrations/truenas.md` + tile + gallery + nav + README row (states the login per fetch, the HTTPS requirement and why); Playwright against a fake TrueNAS WebSocket server (minimal hand-written frame handling in the e2e helper, no new npm dependency) adds the connection and the three cards.

## Design notes
- `peanut`: copy `internal/integration/nzbget` for the Basic connection and `internal/integration/unraid/ups.go` for the gauge and levels (thresholds as constants in the package; do not import `unraid`).
- `truenas`: the integration gets a `Call` function from the host (ADR 0077 Decision 3); one socket per fetch, ≤ 2 calls (`pool.query`, then `disk.temperatures` for the disks card). `pool.query` is called with `[[], {"select": ["name","status","healthy","size","allocated","topology"]}]` when the method's docs allow `select`, else with `[]`.
- New dependency `github.com/coder/websocket` (ADR 0077 Decision 1), imported only by the host helper and its tests.
- No config schema bump.

## Test strategy
- Part A: Go table tests with an `httptest` fake PeaNUT (Basic check, both endpoints), fixtures in `internal/integration/peanut/testdata/` handcrafted from PeaNUT's route code and NUT's variable list, fictional models; through `integration.NewFetcher` for the credential cases.
- Part B: a fake TrueNAS on `httptest` with `websocket.Accept` (`httptest.NewTLSServer` for `wss`), answering `auth.login_ex` and the read methods from fixtures in `internal/integration/truenas/testdata/` handcrafted from the method pages linked above; a fake clock for the gate tests. No network.

## Security considerations
- Part A: nothing new. The PeaNUT password is a Basic secret sent by the host only to the bound origin (ADR 0061 Q9 = A, ADR 0062; precedent: Transmission, NZBGet); the package never reads it.
- Part B: a new transport (WebSocket) and a new way of presenting a credential (in a message, not a header) → Q1.

## Open security questions
One section for all of M19d (both sub-milestones); asked in issue [#187](https://github.com/juanfranem/navidock/issues/187) (`needs-maintainer`). Answer each with a letter; **A is the recommendation and a complete answer**.

**Q1 — TrueNAS: API key sent in the WebSocket sign-in message (blocks M19d1 part B).** TrueNAS 26 has no REST API; its WebSocket API signs in with a message `auth.login_ex` carrying the user name and the key, and TrueNAS revokes a key that ever travels over plain HTTP.
- **A (recommended).** The host (not the integration) sends `auth.login_ex` with `API_KEY_PLAIN` as the first message of each socket it opens to the bound origin; the key is the connection's secret, the user name a normal field. **Only `wss://`**: an `http://` URL is refused at save and Test with a text saying TrueNAS would revoke the key. Gate, budget, origin binding, echo check and "built-ins only" of ADR 0062 apply. Works on 25.04+.
- **B.** As A, but `ws://` allowed with the usual plain-http warning, as for other secrets. Simpler for users without a certificate, but the first fetch gets the key revoked and the card fails for good.
- **C.** SCRAM-SHA-512 (TrueNAS 26+): the key never crosses the wire, but only 26+, and hand-written SCRAM code in the host (more crypto to review). Could be added later on top of A.

**Q2 — NUT: read upsd directly over TCP (nothing blocked).** M19d1 reads NUT through PeaNUT's HTTP API (ADR 0076).
- **A (recommended).** PeaNUT only, for now. No raw TCP connection to user addresses; users without PeaNUT install it (one container).
- **B.** Also a `nut` integration that reads upsd on TCP 3493 without signing in (`LIST UPS`, `LIST VAR`): a new outbound path, a `host:port` connection and a dialer that must repeat the address rules of ADR 0018.
- **C.** B plus `USERNAME`/`PASSWORD` for upsd servers that ask for them: the password goes in clear on the line unless `STARTTLS` is configured.

**Q3 — Synology DSM and OpenMediaVault: password sign-in with a session (blocks all of M19d2).** Neither has API tokens. ADR 0061 Q10 allows session sign-in only for qBittorrent and Pi-hole, and the host mechanism (ADR 0062/0069) cannot express their logins: Synology posts `api=SYNO.API.Auth&version=6&method=login&account=…&passwd=…` and always answers HTTP `200` (success and errors such as `119` "invalid session" are in the body); OpenMediaVault posts `{"service":"session","method":"login","params":{"username":…,"password":…}}` to `/rpc.php` and says `response.authenticated: true`. Both log out with a `POST`, not a `DELETE`. Synology with CSRF protection on also wants a second value from the login (`synotoken`) in the header `X-SYNO-TOKEN`.
- **A (recommended).** Extend Q10 to Synology DSM and OpenMediaVault, and extend the declarative session spec (still host-side, built-ins only): constant extra login members (form or JSON, password and user name may sit inside a nested object), a JSON-pointer success check on the login answer, JSON-pointer error codes that mean "expired" on a `200` answer, one optional second value copied from the login answer into a header, and a `POST` logout with a constant body. The session is always sent as a cookie (`id` for DSM, OpenMediaVault's session cookie), **never as `_sid` in a URL**. Gate, budget, origin binding, memory-only sessions unchanged. (The same members would also fit Deluge, #180, but that issue keeps its own answer.)
- **B.** Same services, but one hand-written sign-in file per service in the host instead of declared data: same guarantees, more security-critical code to review per service (ADR 0062 Decision 1 option 3).
- **C.** No password sign-in for these: drop Synology and OpenMediaVault from the roadmap until they offer tokens.

**Q4 — Synology accounts with two-factor authentication (blocks the Synology part of M19d2 only).** DSM answers a login for a 2FA account with codes `403`/`406` ("code required") and gives no token alternative.
- **A (recommended).** Not supported: the docs ask for a dedicated DSM account without 2FA; codes `403`, `404`, `406` are a refusal (gate closes) with the text "this account needs a one-time code; use an account without 2FA".
- **B.** One-time setup: the user types a code in the Test dialog, the host asks DSM to "remember this device" and stores the returned `did` as a second secret. A new long-lived secret and a new UI flow.
- **C.** Store the TOTP seed and compute codes on the host: the second factor would sit next to the password, which defeats it.

## Risks / open questions
- TrueNAS method shapes differ slightly between 25.04, 25.10 and 26; fixtures come from the 25.10 pages and the parser ignores unknown members. `/api/current` follows the server's own version.
- PeaNUT's single-device route answers `404` for any internal error too; the card shows "Nothing to show yet" in both cases and the docs say to check the UPS name.
- One TrueNAS login per fetch fills TrueNAS's audit log (ADR 0077 Decision 2).
