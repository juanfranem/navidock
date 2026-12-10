# M19d2 — New integrations: Synology DSM and OpenMediaVault 🔒

Second half of M19d (after [M19d1](m19d1-truenas-nut.md)). Decided in #187: Q1 A, Q2 A, Q3 A, Q4 A. Both integrations sign in with a user name and password and need a host change to session sign-in, decided as security question **Q3** in [M19d1, "Open security questions"](m19d1-truenas-nut.md#open-security-questions); the Synology part also needs **Q4** (2FA). The criteria below assume Q3 = A and Q4 = A. Builds on [ADR 0062](../adr/0062-basic-and-session-sign-in.md) and [ADR 0069](../adr/0069-session-json-header-logout.md) (session sign-in, gate, budget, logout), [ADR 0042](../adr/0042-status-view.md), [ADR 0059](../adr/0059-chart-and-gauge-views.md) and [ADR 0068](../adr/0068-m13-view-additions.md) (`gauge` `upSince`).

The host extension of Q3 gets its own ADR (as ADR 0069 did for Pi-hole) written by the implementing session, with the threat tests of ADR 0062 extended to the new members.

## Goal
A Synology DSM 7 user adds **Synology: system** (CPU and memory meters) and **Synology: volumes** (state and space per volume) cards; an OpenMediaVault 6/7 user adds **OpenMediaVault: system** (CPU, memory, uptime) and **OpenMediaVault: file systems** (state and space) cards. Read-only.

## Scope
- In: the host session-sign-in extension (Q3 = A); integrations `synology` and `openmediavault` (`internal/integration/<id>`, category `server`); docs, i18n `en` + `es`, one Playwright flow each.
- Out: 2FA accounts (Q4 = A), DSM packages (Download Station, Surveillance, Photos), shares, users, SMART details, OMV plugins and background RPCs (`…Bg` methods polled through `exec.getOutput`), any action (shutdown, scrub, mount), history charts.
- If Q3 is answered B, AC1 becomes "one sign-in file per service" with the same tests; if C, this sub-milestone is dropped from the roadmap.

## Upstream API
| Service | Use | Request | Fields read | Source |
|---|---|---|---|---|
| DSM | login | `POST /webapi/entry.cgi` form `api=SYNO.API.Auth`, `version=6`, `method=login`, `account`, `passwd`, `format=cookie`, `enable_syno_token=yes` | `success`, `data.synotoken`, cookie `id`, `error.code` | [DSM Login Web API Guide](https://global.download.synology.com/download/Document/Software/DeveloperGuide/Os/DSM/All/enu/DSM_Login_Web_API_Guide_enu.pdf) |
| DSM | logout | `POST /webapi/entry.cgi` form `api=SYNO.API.Auth`, `version=6`, `method=logout` | — | same |
| DSM | Test, system | `api=SYNO.Core.System.Utilization&version=1&method=get` | `cpu.user_load`, `cpu.system_load`, `cpu.other_load`, `memory.real_usage` | not in Synology's public guides; shape from the DSM web UI as used by [Home Assistant's `synology_dsm`](https://www.home-assistant.io/integrations/synology_dsm/) client library |
| DSM | volumes | `api=SYNO.Storage.CGI.Storage&version=1&method=load_info` | `volumes[]`: `id`, `display_name` / `vol_path`, `status`, `size.used`, `size.total` | same |
| OMV | login | `POST /rpc.php` JSON `{"service":"session","method":"login","params":{"username","password"}}` | `response.authenticated`, session cookie | [openmediavault source](https://github.com/openmediavault/openmediavault) (`engined/rpc/session.inc`), [Homepage OMV proxy](https://github.com/gethomepage/homepage/blob/main/src/widgets/openmediavault/proxy.js) |
| OMV | logout | `POST /rpc.php` `{"service":"session","method":"logout","params":null}` | — | same |
| OMV | Test, system | `{"service":"system","method":"getInformation"}` | host name, CPU use, memory total/used, uptime | `engined/rpc/system.inc` |
| OMV | file systems | `{"service":"filesystemmgmt","method":"enumerateMountedFilesystems","params":{"includeroot":true}}` | device/label, `size`, `available`, `mounted`, `status` | `engined/rpc/filesystemmgmt.inc` |

Synology publishes no reference for the system and storage APIs, and OpenMediaVault publishes no RPC reference at all: fixtures are handcrafted from the primary source available (DSM's own web UI calls, OMV's RPC source) and the exact member names are confirmed when they are written. The parsers ignore unknown members and treat a missing number as "no gauge", never as an error.

## Cards
| Card | View | Options | TTL | Size | Guests |
|---|---|---|---|---|---|
| `synology.system` | `gauge` (CPU = user + system + other load, memory = `real_usage`), stat CPU % | `connection` | 30 s | 2×2 | yes |
| `synology.volumes` | `status` (usage), stat `normal/total` | `connection` | 5 min | 2×2 | yes |
| `openmediavault.system` | `gauge` (CPU, memory) + `upSince` | `connection` | 30 s | 2×2 | yes |
| `openmediavault.filesystems` | `status` (usage), stat `mounted/total` | `connection` | 5 min | 2×3 | yes |

## Acceptance criteria
- [x] AC1 *(host, Q3 = A)*: the session spec accepts constant login members (form and JSON, user and password inside a nested object), a success pointer + expected value, a list of "expired" body codes at a pointer for `200` answers, one optional extra value (JSON pointer in the login answer → a named header, header rules of ADR 0069) and a `POST` logout with a constant body; the manifest check refuses a constant member that collides with the user or password member, a pointer outside the ADR 0069 rules and a reserved header name. Threat tests of ADR 0062 run for both new shapes: success needs status **and** pointer; a `200` with an expired code signs in once and retries once; a body `400` code is a refusal (gate closes); no value from non-login answers; session only as a cookie, never in a URL; logout once on drop, never after "expired".
- [x] AC2 *(synology manifest)*: `synology` in `builtin.All()` (category `server`), `ConnectionTester` (one `SYNO.Core.System.Utilization` call); connection = URL + `username` + required password secret (session), `InsecureTLS` allowed; help text asks for a dedicated account without 2FA and states the DSM permission the APIs need (confirmed with the fixtures); `en` and `es` complete.
- [x] AC3 *(synology values)*: `synology.system` builds the two gauges (levels from fixed thresholds as `unraid` system), stat CPU %; `synology.volumes` maps `normal` → `ok`, `degraded`/`attention` → `warning`, `crashed` → `error`, other → `unknown`, usage from `size.used`/`size.total` (numbers sent as strings accepted), name = `display_name` or `vol_path`, ≤ 50 rows; both pass `CheckValue`.
- [~] AC4 *(partial: the host cannot tell DSM login codes apart, so 2FA and the 407 auto-block both give `upstream_unauthorized`; the help text and docs explain both)* *(synology errors)*: always-`200` answers with `success: false` map by code: `105` → `missing_permission`, `106`/`107`/`119` → expired (one re-login, then `upstream_unauthorized`), `400`/`401`/`402` on login → refusal, `403`/`404`/`406` → refusal with the 2FA text, `407` (address blocked by DSM) → refusal and the docs explain DSM's auto-block; anything else → `upstream_status`; non-JSON or over 1 MiB → `invalid_response`.
- [x] AC5 *(openmediavault manifest)*: `openmediavault` in `builtin.All()` (category `server`), `ConnectionTester` (`system.getInformation`); connection = URL + `username` + required password secret (session), `InsecureTLS` allowed; `en` and `es` complete.
- [x] AC6 *(openmediavault values)*: `openmediavault.system` builds CPU and memory gauges and `upSince` from the uptime; `openmediavault.filesystems` maps mounted + online → `ok`, not mounted → `stopped`, missing device → `error`, usage `size − available` / `size`, name = label or device file, ≤ 50 rows; both pass `CheckValue`.
- [x] AC7 *(openmediavault errors)*: an RPC answer with a non-null `error` maps to `upstream_status` (its message never shown); HTTP `401` on a data call is "expired" (one re-login); `5xx` through `StatusError`; non-JSON, a missing `response` or a body over 1 MiB → `invalid_response`.
- [x] AC8 *(credential path)*: for both, through `integration.NewFetcher`: the login goes only to the bound origin at the constant path; the password is only in the login body; the session cookie reaches only that origin; a wrong password makes one login and no later fetch logs in again until the secret changes or a Test signs in; the integrations never see the password, the session or the token (echo check).
- [x] AC9 *(docs)*: pages `docs/user/integrations/synology.md` and `openmediavault.md`, tiles (Server), gallery entries, `zensical.toml` nav, README rows; each page says which account to create and what the card reads; docs tests and site build pass.
- [x] AC10 *(Playwright)*: against local `node:http` fakes of DSM and OMV (login, one data call each), add each connection and its cards through the UI and see the meters and rows; the password is not in `/api/config` or any URL.

## Design notes
- Integrations copy `internal/integration/pihole` (session secret declared in the manifest, data calls through `env.HTTP`) and `internal/integration/unraid` (gauge levels, `status` rows with usage).
- DSM data calls are `GET /webapi/entry.cgi?api=…&version=…&method=…` (constants only in the query); the session goes as cookie `id` and the token as `X-SYNO-TOKEN` (both added by the host).
- No config schema bump. No new dependency.

## Test strategy
Go table tests with `httptest` fakes per service: login (good, wrong, 2FA codes, blocked), data calls, expired session, logout; fixtures in `internal/integration/synology/testdata/` and `internal/integration/openmediavault/testdata/`, fictional names, sizes as strings and numbers. Host tests in `internal/integration` for AC1 with a fake clock. Playwright with `node:http` fakes. No network.

## Security considerations
Everything security-relevant is Q3 and Q4 (see M19d1). Once answered as A: password only in the login body to the bound origin, session in memory only and only as a cookie, never in a URL, gate and per-origin budget unchanged, built-ins only.

## Risks / open questions
- Undocumented DSM and OMV data APIs can change between versions; parsers ignore unknown members and degrade to "no gauge" or an `unknown` row.
- DSM's auto-block blocks NaviDock's address after repeated failures (by default 10 within 5 minutes, to be confirmed in DSM's help when the docs page is written); the per-origin budget of ADR 0062 (≤ 4 failures in 2 h) stays below it.
- OMV 6 and 7 differ in some RPC member names; fixtures cover both where they differ.
