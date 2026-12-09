# M19f1 — New integrations: Technitium DNS

First of four parts of M19f (network: [M19f2](m19f2-unifi.md) UniFi, [M19f3](m19f3-opnsense.md) OPNsense, [M19f4](m19f4-traefik.md) Traefik). Builds on [ADR 0079](../adr/0079-technitium-dns-source.md) (Bearer API token, last-24-hours stats, third source of the DNS card), [ADR 0072](../adr/0072-merged-dns-card.md) (merged DNS card), [ADR 0059](../adr/0059-chart-and-gauge-views.md) (`chart`), [ADR 0066](../adr/0066-missing-permission-error.md) (`missing_permission`). Security answers relied on: [ADR 0019](../adr/0019-m4-security-decisions.md) and [ADR 0023](../adr/0023-integration-connections-and-secrets.md) (static key in a header, origin-bound). **Not blocked.** This spec also holds the one [Open security questions](#open-security-questions) section for all of M19f.

## Goal
A Technitium DNS Server user adds a connection (address + API token) and puts **Technitium: summary** and **Technitium: activity** cards on a board, and can add the Technitium server to the merged **DNS** card next to Pi-hole and AdGuard Home.

## Scope
- In: integration `technitium` (`internal/integration/technitium`, category `network`, public), cards `technitium.summary` (`counts`, stat) and `technitium.activity` (`chart`); exported `Read` for `dns.summary` and a third optional field there; user docs, i18n `en` + `es`, one Playwright flow.
- Out: pausing blocking (`/api/settings/temporaryDisableBlocking`, an action: Q5); top clients and top domains (personal, would need a private card); session sign-in with a password; the `token` query parameter (versions before 15.0); cluster stats (`node=cluster`).

## Upstream API
Source: [APIDOCS.md](https://github.com/TechnitiumSoftware/DnsServer/blob/master/APIDOCS.md) ("API Authentication", "API Response Format", "Get Stats"). Paths are under the connection URL.

| Use | Request | Fields read |
|---|---|---|
| Test | `GET /api/dashboard/stats/get?type=LastHour&utc=true` | `status`, `response.stats.totalQueries` |
| summary, activity, `Read` | `GET /api/dashboard/stats/get?type=LastDay&utc=true` | `status`, `errorMessage`; `response.stats.{totalQueries, totalBlocked, totalNxDomain, totalServerFailure, totalCached, totalClients}`; `response.mainChartData.labels[]` (UTC times), `datasets[]` with `label` `Total` / `Blocked` and `data[]` |

Every answer is HTTP `200` with JSON `status`: `ok`, `error` (+ `errorMessage`), `invalid-token`, `2fa-required`.

## Cards

| Card | View | Options | TTL | Size |
|---|---|---|---|---|
| `technitium.summary` | `counts`, `stat: true` | `connection` | 1 min | 2×2 |
| `technitium.activity` | `chart` | `connection`, `series` (`both` default, `total`, `blocked`) | 5 min | 2×2 |

- **summary** items (labelKeys): `queries`, `blocked`, `nxDomain`, `serverFailure`, `cached`, `clients` from the fields above (missing or negative → left out; none → `invalid_response`). Stat: blocked share `totalBlocked / totalQueries × 100`, one decimal, `%`, no label; no stat at zero queries. Items link to `<url>/` (the console).
- **activity**: series `total` (dataset `Total`) and/or `blocked` (dataset `Blocked`) with times from `labels` (RFC 3339, UTC, whole seconds), oldest first, newest 150 kept, `min` 0 and `max` = the series' largest value (at least 1), as `adguard.activity`. A label that does not parse drops its point; datasets of unequal length are aligned on their last entry. `Env.Record` is not used.

## Acceptance criteria
- [ ] AC1 *(manifest)*: `technitium` is in `builtin.All()` (category `network`), public, a `ConnectionTester`; connection = `url` + `InsecureTLS` + a **required** secret `{in: header, name: Authorization, prefix: "Bearer "}`; the two cards as in the table; every text in `en` and `es`; the token help says: create a user with only *Dashboard: View*, create an API token for it (it does not expire), Technitium 15.0+.
- [ ] AC2 *(credential)*: through `integration.NewFetcher` with an in-memory secret, requests to the bound origin carry `Authorization: Bearer <token>` set by the host; no request URL holds the token; a request redirected to a second server arrives without it; with no secret saved the card is `missing_secret` and no request is sent.
- [ ] AC3 *(status mapping)*: `invalid-token` → `upstream_unauthorized`; `error` with an access-denied message → `missing_permission` naming *Dashboard: View*; other `error`, `2fa-required`, no `status`, non-JSON, body over 1 MiB → `invalid_response`; HTTP `401`/`403` → `upstream_unauthorized`, `404`/`5xx` → `upstream_status`; every request is a `GET`. Test uses `LastHour` and passes only on `status: ok` with `totalQueries`.
- [ ] AC4 *(summary)*: the six counts and the stat from `stats-lastday.json` as specified (missing numbers left out, no stat at zero queries, links); passes `CheckValueWith`.
- [ ] AC5 *(activity)*: with `stats-lastday.json` the chart has 24 points per series at the label times, oldest first; `series` picks one or both; unequal datasets aligned on the last entry; a bad label drops its point; passes `CheckValueWith`.
- [ ] AC6 *(merged card)*: `technitium.Read` returns `dnsstats.Snapshot{Queries, Blocked, Share, URL}`; `dns.summary` has a third optional field `technitium` (`Integration: "technitium"`), its label is "DNS (Pi-hole, AdGuard Home, Technitium)" in `en` and `es`, a failing Technitium is a warning row ("Technitium DNS: check the API token" on `upstream_unauthorized`), totals add the three servers; existing `dnssummary` tests still pass and a saved card without the field still validates.
- [ ] AC7 *(docs and e2e)*: `docs/user/integrations/technitium.md` (token steps, least-privilege user, version 15.0+, refresh rates, guests see all cards), tile in the network category, gallery entries with screenshots, nav, `dns` page mentions Technitium; docs tests and strict build pass. Playwright against a local fake Technitium (`node:http`, checks the Bearer header): add the connection (Test works, token not in `/api/config`), add both cards and see their values in `en` and `es`.

## Design notes
- Package modelled on `adguard` (URL connection, one `get` helper, `ReadBody` cap 1 MiB) with a small `envelope{Status, ErrorMessage string; Response json.RawMessage}` decoded first, then the `stats` and `mainChartData` parts.
- The access-denied text is matched on a prefix taken from Technitium's source when the fixture is written (`DnsWebService` throws a `DnsWebServiceException` with an "Access was denied" message); if it cannot be confirmed, `error` stays `invalid_response` and AC3 is adjusted in the PR.
- `dnssummary.sources` gains one entry; `authText` "Technitium DNS: check the API token", `es` "Technitium DNS: revisa el token de API".

## Test strategy
Fixtures handcrafted from APIDOCS.md "Get Stats" (fictional numbers, no client names or domains in the top lists) in `internal/integration/technitium/testdata/` with a `README.md`: `stats-lastday.json` (24 hourly labels), `stats-lasthour.json`, `stats-zero.json`, `stats-uneven.json`, `invalid-token.json`, `access-denied.json`, `error.json`, `2fa-required.json`. Go table tests with an `httptest` fake that checks the `Authorization` header, through `integration.NewFetcher` with an in-memory `SecretSource`; `dnssummary_test.go` gains Technitium rows. Playwright fake in the test file, as `adguard.e2e.ts`. No network.

## Security considerations
- Nothing new: the API token is a header secret injected by the host only to the bound origin (ADR 0019, ADR 0023); this package never reads it. A key header has no credential gate (ADR 0062's gate is for passwords), but a refused token sends one request per card per back-off, which Technitium does not punish.
- Public cards: aggregate numbers only (ADR 0072 Decision 1). GET only.
- The PR gets the `security-reviewer` (new integration with a secret).

## Open security questions
One section for all of M19f (four sub-milestones). Asked in issue [#190](https://github.com/juanfranem/navidock/issues/190) (`needs-maintainer`). Answer each with a letter; **A is the recommendation and a complete answer**.

**Q1 — UniFi: password sign-in for controllers without an API key (blocks nothing; A ships M19f2 as designed).** M19f2 uses the official Network Integration API with an `X-API-KEY` header (ADR 0078), already allowed by ADR 0019/0023. Controllers older than Network 9.0 only have the classic API: user + password login (`/api/auth/login` on UniFi OS, `/api/login` otherwise), a session cookie, and on UniFi OS an `X-CSRF-Token` read from a **response header** and sent back on every request.
- **A (recommended).** API key only. Older controllers are not supported; no password is stored; no host change. The connection form warns that the key carries the creating admin's rights.
- **B.** Also a classic login mode: extend ADR 0061 Q10 to UniFi and the declarative session as proposed in [#187](https://github.com/juanfranem/navidock/issues/187) Q3 (fixed login members, JSON success check, a second value copied into a header), **plus** reading that second value from a response header instead of the JSON body. Answering B here follows whatever #187 Q3 decides for the shared parts; only the response-header source is new.
- **C.** Classic login only (works on every version, stores an admin password, undocumented API).

**Q2 — OPNsense: API key + secret as HTTP Basic (blocks all of M19f3).** OPNsense signs API calls with a key/secret pair created per user in *System → Access → Users* and sent as HTTP Basic (`key:secret`); privileges are the user's page privileges ([OPNsense API docs](https://docs.opnsense.org/development/how-tos/api.html)). The host already builds Basic (ADR 0061 Q9 = A, ADR 0062), but the **key** would sit in a normal connection field (shown in the form and in config exports), only the **secret** in the write-only secret store.
- **A (recommended).** Q9 = A applies: `key` is the Basic user field (a normal field, like a user name; useless without the secret), `secret` is the write-only secret; credential gate and budget as for every Basic secret. Docs ask for a dedicated user with only the privileges of the gateway status and traffic pages.
- **B.** As A, but the key is also a secret: a connection with two secret values. A new secret shape in the host, the form and exports, for a value that alone grants nothing.
- **C.** No OPNsense: drop it from the roadmap.

**Q3 — pfSense: no supported API to use (blocks the pfSense part of M19f3).** pfSense CE has no built-in REST API. The community package pfrest (`pfSense-pkg-RESTAPI`, `X-API-Key` header) went into maintenance mode on 2026-10-30 and stops working when Netgate removes PHP ([discussion #962](https://github.com/pfrest/pfSense-pkg-RESTAPI/discussions/962)). Netgate's own API (pfSense 26.x, Nexus) signs in with user + password to `POST /api/login` (body base64 JSON), returns a 300-second JWT plus a 24-hour refresh cookie, and answers an expired session with `400`; its reference is not yet published as a stable document.
- **A (recommended).** No pfSense in M19f. Revisit when Netgate documents its API (ideally with API keys); the roadmap keeps a pfSense line.
- **B.** pfrest with its API key in a header (allowed mechanism, but an unofficial, end-of-life package the user must install on the firewall).
- **C.** Netgate's API with a password session: extend Q10 to pfSense and the host session for a base64 body, a Bearer value from JSON, a refresh cookie and `400` = expired (wider than #187 Q3).

**Q4 — Traefik: reading its API and how it is exposed (blocks all of M19f4).** Traefik's API has no sign-in of its own. It is reached either on the `traefik` entry point with `api.insecure=true` (no authentication, port 8080) or through a router to `api@internal` protected by a middleware such as `basicAuth` ([Traefik API docs](https://doc.traefik.io/traefik/reference/install-configuration/api-dashboard/), which say not to expose it publicly). It returns router rules (host names), backend server URLs and middleware settings.
- **A (recommended).** Support both: no secret (an `api.insecure` port on the LAN) and an optional Basic user + password (router with `basicAuth`, Q9 = A). Values carry only router/service names, kinds, statuses and error texts (cut to 200), **never** rules, backend URLs or middleware settings; the integration is private. The docs say to keep port 8080 on the LAN, recommend the `basicAuth` router, and say `forwardAuth` (Authelia, Authentik) is not supported.
- **B.** Basic only: the docs require the `basicAuth` router and the form makes the password required (NaviDock cannot tell whether a server without authentication is meant to be open).
- **C.** No Traefik: drop it from the roadmap.

**Q5 — Technitium: pausing blocking from the DNS card (blocks nothing; A keeps M19f1 read-only).** Pi-hole and AdGuard Home can pause from the DNS card under ADR 0073 (M17c). Technitium's `/api/settings/temporaryDisableBlocking?minutes=N` needs the *Settings: Modify* permission, which also lets the token change every DNS setting.
- **A (recommended).** Read-only: the token needs *Dashboard: View* only; Technitium does not join the pause action.
- **B.** Join the pause action under ADR 0073 (signed-in, login on, "Allow actions" switch on); the docs say the token then needs *Settings: Modify*, with what that allows.
- **C.** B with a second, separate token used only for the action (a second secret on one connection: new host shape).

## Risks / open questions
- Versions before 15.0 are not supported (the Bearer header is documented from 15.0).
- `LastDay` covers the last 24 hours in hourly steps; Pi-hole's "today" starts at midnight. The docs say so.
- The access-denied mapping depends on an error text (Design notes).
</content>
