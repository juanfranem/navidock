# M14e2 — Server: Uptime Kuma and Glances 🔒

## Goal
The user adds Uptime Kuma (address + the slug of a status page) and shows its monitors as up/down rows, and adds Glances (address, optional user and password) and shows a host's CPU, memory, swap and load as gauges, their last hours as a chart, and its disks.

## Scope
- In:
  - Integration `uptimekuma` (public): card `uptimekuma.monitors` (`status`, stat), read from a status page.
  - Integration `glances` (public): cards `glances.system` (`gauge`), `glances.history` (`chart`, `Env.Record`), `glances.disks` (`status`).
  - User docs pages, overview rows, gallery screenshots, nav, e2e flows, en + es texts.
- Out (explicitly deferred): Uptime Kuma's `/metrics` endpoint (Prometheus text, API key as a Basic password) and its Socket.IO admin API; response times and uptime percentages (the `status` view has no place for them); Glances' JWT bearer tokens (`POST /api/5/token`), its own history endpoints, sensors, network, processes and containers; Glances API v3.

## Depends on
- M14a2 (HTTP Basic sign-in in the host) for Glances. Uptime Kuma needs nothing new and could ship alone if M14a2 is late.
- M12e (`Env.Record`, done).

## Upstream API

### Uptime Kuma
Sources: [`server/routers/status-page-router.js`](https://github.com/louislam/uptime-kuma/blob/master/server/routers/status-page-router.js), [`server/model/status_page.js`](https://github.com/louislam/uptime-kuma/blob/master/server/model/status_page.js), constants in [`src/util.ts`](https://github.com/louislam/uptime-kuma/blob/master/src/util.ts). Uptime Kuma has no documented REST API for monitors; the status page JSON is public (no auth) and shows exactly the monitors the user put on that page.

| Use | Request | Fields read |
|---|---|---|
| Test, names | `GET /api/status-page/{slug}` | `config.title`; `publicGroupList[].monitorList[]`: `id`, `name` |
| States | `GET /api/status-page/heartbeat/{slug}` | `heartbeatList` = `{"<monitorId>": [ {status, …} ]}` oldest first (last = newest); `uptimeList` not used |

Heartbeat `status`: 0 down, 1 up, 2 pending, 3 maintenance. Unknown slug: `404` on the first call (the heartbeat call answers empty lists).

### Glances
Source: [Glances RESTful API](https://glances.readthedocs.io/en/latest/api/restful.html) (v5 page; v4 has the same plugin fields). Open by default; with a password set, HTTP Basic with user `glances` by default.

| Use | Request | Fields read |
|---|---|---|
| Test | `GET /api/<v>/cpu` | `total` |
| System, history | `GET /api/<v>/cpu`, `/mem`, `/memswap`, `/load` | cpu `total` (%); mem `percent`, `used`, `total` (bytes); memswap `percent`, `total`; load `min1`, `min5`, `min15`, `cpucore` |
| Disks | `GET /api/<v>/fs` | `[]`: `mnt_point`, `size`, `used` (bytes), `percent`, `fs_type` |

`<v>` is `4` or `5` (connection field).

## Connections

| Integration | Fields | Secret | Test |
|---|---|---|---|
| `uptimekuma` | `url` (required, sub-path kept), `slug` (text, required: the part after `/status/` in the status page address) | none | `GET /api/status-page/{slug}` → object with `publicGroupList` |
| `glances` | `url` (required, e.g. `http://server:61208`, sub-path kept), `apiVersion` (select `5` default, `4`), `username` (text, default `glances`) | `in: basic`, `userField: username`, optional | `GET /api/<v>/cpu` → object with `total` |

Both allow `InsecureTLS`. `slug` must match `^[A-Za-z0-9_-]{1,64}$`; anything else is `invalid_options` with no request (checked in Fetch and Test, since a connection field cannot carry a pattern). Uptime Kuma help: "Create a status page with the monitors you want and type its slug; the page is public in Uptime Kuma anyway." Glances help: "Leave the password empty unless Glances was started with `--password`; Glances 4.x: choose API 4."

## Cards

| Card | View | Options | Requests | TTL | Size |
|---|---|---|---|---|---|
| `uptimekuma.monitors` | `status`, stat | `connection`, `show` (`all` default, `problems`) | both status page calls | 1 min | 2×3 |
| `glances.system` | `gauge` | `connection` | cpu, mem, memswap, load | 30 s | 2×2 |
| `glances.history` | `chart` | `connection` | cpu, mem | 1 min | 2×2 |
| `glances.disks` | `status` | `connection` | fs | 5 min | 2×2 |

- **monitors**: one row per monitor of every public group, in page order, duplicates (same id) once; name = `name`; state from the newest heartbeat: up → `ok`, down → `error`, pending → `warning`, maintenance → `paused`, none → `unknown`. `show: problems` keeps rows that are not `ok`. Summary row: `config.title` (data text), state `error` if any row is `error`, else `warning` if any is `warning`, else `ok`. Stat: up/total (all monitors, before `show`). No links (monitor URLs are not shown).
- **system** gauges: `cpu` = `round(cpu.total)`; `memory` = `round(mem.percent)`, value used GiB (one decimal), unit `GiB`; `swap` = `round(memswap.percent)` only when `memswap.total` > 0; `load` = `round(100 · min1 / cpucore)` clamped 0–100, value `min1` (two decimals), no unit, left out when `cpucore` ≤ 0. Levels: `warning` from 75 %, `error` from 90 % (all four). A failed request leaves its gauge out; all failing fails the card.
- **history**: `env.Record("cpu", cpu.total)` and `env.Record("mem", mem.percent)`, series labelKeys `cpu`, `memory`, unit `%`, `min` 0, `max` 100. A missing number records nothing for that series. The user docs say the chart is kept in memory, starts again after a restart and covers about 150 minutes at this TTL.
- **disks**: one row per file system with `size` > 0, name `mnt_point`, usage `{used, total: size}`, state `ok`, `warning` from 85 %, `error` from 95 %; sorted by mount point; at most 50.

## Acceptance criteria
- [x] AC1: `uptimekuma` manifest valid and in `builtin.All()`: public, connection with `url`, `slug`, `InsecureTLS`, no secret; texts in en and es; a bad slug (`../x`, empty, 65 characters, `a b`) is `invalid_options` with no request, from Fetch and Test.
- [x] AC2: `uptimekuma.monitors` maps groups, duplicates, the newest heartbeat per monitor, all four states and no heartbeat, `show: problems`, summary and stat as specified; passes `CheckValueWith`.
- [x] AC3: Uptime Kuma errors: `404` (unknown slug) and `5xx` → `upstream_status`; body over 2 MiB, non-JSON, or no `publicGroupList` → `invalid_response`; every request is a `GET` to the two paths with the slug path-escaped.
- [x] AC4: `glances` manifest valid and in `builtin.All()`: public, connection with `url`, `apiVersion`, `username` (default `glances`), `InsecureTLS`, secret `in: basic` with `userField: username`, optional; texts in en and es. Through `integration.NewFetcher` with a password: `Authorization: Basic base64("glances:<pw>")` reaches only the bound origin; with none, no header; requests use `/api/4/` or `/api/5/` per the field.
- [x] AC5: `glances.system` returns the four gauges with values, units and levels as specified (swap left out at zero total, load left out without `cpucore`, one failed request leaves one gauge out); passes `CheckValueWith`.
- [x] AC6: `glances.history` records `cpu` and `mem` through `Env.Record`: with a test recorder, three fetches give three points per series oldest first with `min`/`max` 0–100; without a recorder each series holds the single new point; passes `CheckValueWith`.
- [x] AC7: `glances.disks` maps file systems to rows, usage, levels, sorting and the 50 cap; passes `CheckValueWith`. Glances errors: `401` → `upstream_unauthorized` (and the gate of ADR 0062 applies); `404` (wrong API version) and `5xx` → `upstream_status`; body over 1 MiB or non-JSON → `invalid_response`; every request is a `GET`.
- [x] AC8: Docs: `docs/user/integrations/uptimekuma.md` (named after the integration id, which the docs test requires; status page and slug, only monitors on that page, public data) and `glances.md` (API version, optional password and user, chart kept in memory and empty after a restart), overview rows, gallery entries with screenshots, nav; docs tests and the strict build pass.
- [x] AC9: Playwright against local fakes (Glances fake requires Basic): add both connections (Test works, password not in `/api/config`), add `uptimekuma.monitors`, `glances.system` and `glances.disks`, see rows and gauges in en and es.

## Design notes
- Packages `internal/integration/uptimekuma` and `internal/integration/glances`, URL connections like `immich`. Glances' four requests run at most 2 at a time.
- Public: server health and monitor names the user already publishes on a status page; no personal activity.
- Fixtures handcrafted from the sources above, fictional names, with a `README.md` in each `testdata/`: Uptime Kuma `page.json` (two groups, a duplicate monitor), `page-2x.json` (the 2.x `incidents` key), `heartbeat.json` (all four states, one monitor without beats); Glances `cpu.json`, `mem.json`, `memswap.json`, `memswap-none.json`, `load.json`, `fs.json`.

## Security considerations
- Glances relies on ADR 0061 **Q9 = A**: the user name is a normal connection field, the password is the secret, the host builds the `Authorization: Basic` header and sends it only to the connection's origin (mechanism and credential gate: ADR 0062, built in M14a2).
- Uptime Kuma has no secret: it reads a status page that Uptime Kuma serves publicly. The slug is checked before it becomes part of a path.
- GET only; secrets write-only and origin-bound (ADR 0019, ADR 0023).
- No open security decision. The PR gets the `security-reviewer` (Basic sign-in user).

## Risks / open questions
- Not confirmed: the fields of `monitorList` entries beyond `id` and `name` (built by `toPublicJSON`, not read here); the HTTP status of an unknown slug on `/api/status-page/{slug}` (the router calls `sendHttpError` with "Status Page Not Found"; mapped as any non-200); Glances v4 field names (taken from the v5 page, which documents the same plugins).
- Uptime Kuma caches status page answers for 1–5 minutes, so the card can lag a monitor change by that much; the docs say so.

## Implementation notes
- The Uptime Kuma page is `uptimekuma.md`, not `uptime-kuma.md`: the docs test names each page after the integration id.
- A status page without a title shows its slug in the summary row.
- A Glances card whose requests all failed returns the first error in request order; a missing number leaves its gauge or series out, and with none left the card is `invalid_response`.
- Review decisions: `glances.disks` is a private card (ADR 0065), because mount points can reveal share, user or backup names; guests get `sign_in_required` and no fs request is sent. Both `target()` functions drop user info typed in the address, so only the host adds credentials.
- Screenshot fixtures take an optional `connectionOptions` for connections with a required field besides the address (the slug).
