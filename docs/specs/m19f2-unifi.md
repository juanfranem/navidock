# M19f2 — New integrations: UniFi Network

Second part of M19f (network; [M19f1](m19f1-technitium.md) holds the [open security questions](m19f1-technitium.md#open-security-questions), asked in [#190](https://github.com/juanfranem/navidock/issues/190)). Builds on [ADR 0078](../adr/0078-unifi-integration-api.md) (official Network Integration API with an API key), [ADR 0042](../adr/0042-status-view.md) (`status`), [ADR 0059](../adr/0059-chart-and-gauge-views.md) (`gauge`, `chart`, `Env.Record`), [ADR 0068](../adr/0068-m13-view-additions.md) (`upSince`). Security answers relied on: [ADR 0019](../adr/0019-m4-security-decisions.md) and [ADR 0023](../adr/0023-integration-connections-and-secrets.md) (static key in a header, origin-bound). **Not blocked:** Q1 (password sign-in for old controllers) only decides whether a second mode is added later.

## Goal
A UniFi Network 9.0+ user adds a connection (console address + API key) and puts cards that show the adopted devices and their state, how many clients are connected (wired, wireless, VPN), the gateway's CPU, memory and uptime, and WAN download/upload over time.

## Scope
- In: integration `unifi` (`internal/integration/unifi`, category `network`, private), cards `unifi.devices`, `unifi.clients`, `unifi.gateway`, `unifi.wan`; user docs, i18n `en` + `es`, one Playwright flow.
- Out: the classic controller API and password sign-in (Q1); Network < 9.0; the cloud Site Manager API; device/client actions (restart, power-cycle, guest authorization); client names, MACs or IPs; the `/wans` list (10.x only, names only); several sites in one card.

## Upstream API
Source: UniFi Network API OpenAPI files [9.3.45](https://developer.ui.com/network/v9.3.45/openapi.json) and [10.1.84](https://developer.ui.com/network/v10.1.84/openapi.json), [Getting started](https://developer.ui.com/network/v10.1.84/gettingstarted) (key from the Network application's *Integrations* settings, header `X-API-KEY`; the exact menu path is taken from the current docs when the user page is written). Base: `<connection URL>/proxy/network/integration/v1`. Lists are `{offset, limit, count, totalCount, data}`; errors `{code, status, message}`; `401` = missing or wrong key.

| Use | Request | Fields read |
|---|---|---|
| Test | `GET /v1/info` | `applicationVersion` |
| every card | `GET /v1/sites?limit=200` | `data[].id`, `internalReference`, `name` |
| devices, gateway, wan | `GET /v1/sites/{siteId}/devices?limit=200` | `data[].id`, `name`, `model`, `state`, `features[]` |
| gateway, wan | `GET /v1/sites/{siteId}/devices/{deviceId}/statistics/latest` | `uptimeSec`, `cpuUtilizationPct`, `memoryUtilizationPct`, `uplink.rxRateBps`, `uplink.txRateBps` |
| clients | `GET /v1/sites/{siteId}/clients?limit=1[&filter=…]` | `totalCount` |

## Cards
All cards have `connection` and `site` (text, optional, ≤ 64: matched case-insensitively against `internalReference` then `name`; empty = the only site, else the one with `internalReference` `default`; no match → `invalid_response` and the docs say to check the site name).

| Card | View | Extra options | TTL | Size |
|---|---|---|---|---|
| `unifi.devices` | `status`, `stat: true` | `limit` (1–50, default 20) | 1 min | 2×2 |
| `unifi.clients` | `counts`, `stat: true` | — | 1 min | 2×1 |
| `unifi.gateway` | `gauge` | — | 30 s | 2×1 |
| `unifi.wan` | `chart`, `stat: true` | — | 30 s | 2×2 |

- **devices**: one row per device, `name` (fallback `model`), state `ONLINE` → `ok`; `UPDATING`, `GETTING_READY`, `ADOPTING`, `PENDING_ADOPTION` → `warning`; `OFFLINE`, `CONNECTION_INTERRUPTED`, `ISOLATED`, `DELETING`, `U5G_INCORRECT_TOPOLOGY` → `error`; anything else → `unknown`. Rows not `ok` first, then by name; cut to `limit`. Stat: `online/total`.
- **clients**: `total` (no filter), `wired` (`type.eq('WIRED')`), `wireless` (`type.eq('WIRELESS')`), `vpn` (`type.in('VPN','TELEPORT')`), at most 2 requests at a time; a failed filtered count is left out, a failed total is the card's error. Stat: total, no label.
- **gateway**: the first device whose `features` holds `gateway`; items `cpu` and `memory` (percent rounded and clamped 0–100, value one decimal, `%`, level `warning` ≥ 80, `error` ≥ 95); `upSince` = now − `uptimeSec`. No gateway → empty gauge with the generic empty text ("Nothing to show yet"); a dedicated text was not worth a new view field.
- **wan**: the gateway's `uplink.rxRateBps` / `txRateBps` read as bits per second, recorded with `Env.Record` as series `down` and `up` (Mbit/s, two decimals), `min` 0; stat = current download, unit `Mbit/s`, labelKey `down`. The docs say the chart starts empty and a restart empties it.

## Acceptance criteria
- [x] AC1 *(manifest)*: `unifi` is in `builtin.All()` (category `network`), `Private`, a `ConnectionTester`; connection = `url` + `InsecureTLS` + a **required** secret `{in: header, name: X-API-KEY}`; the four cards as in the tables; every text in `en` and `es`; the key help says where to create it, that it carries the creating admin's rights and is sent only to this address, and that Network 9.0+ is needed.
- [x] AC2 *(credential and paths)*: through `integration.NewFetcher` with an in-memory secret, every request is a `GET` under `<url>/proxy/network/integration/v1/` (sub-path kept) carrying `X-API-KEY` set by the host; a redirect to a second server arrives without it; no secret → `missing_secret`, no request; site ids from `/v1/sites` and device ids are used in a path only if they are UUIDs (else `invalid_response`, no request). Test calls `/v1/info` and passes only with `applicationVersion`.
- [x] AC3 *(site choice)*: empty option with one site, empty with several (picks `default`), match by `internalReference` and by `name` in any case, no match → `invalid_response`.
- [x] AC4 *(devices)*: the state table above with one fixture row per state, ordering, `limit`, stat `online/total`; private (a guest gets `sign_in_required` and no request is sent); passes `CheckValueWith`.
- [x] AC5 *(clients)*: four counts from `totalCount` with the exact `filter` strings, at most 2 requests in flight, a failed filter left out, a failed total is the error; no client name, MAC or IP is decoded (fixture rows carry them and the value has none).
- [x] AC6 *(gateway and wan)*: gateway chosen by `features`; gauge levels and `upSince`; no gateway → the empty text; `wan` with a fake recorder gives two series in Mbit/s and the stat, without a recorder only the new point; both pass `CheckValueWith`.
- [x] AC7 *(errors)*: `401` → `upstream_unauthorized`, `403` → `missing_permission`, `404`/`5xx` → `upstream_status`; a non-JSON body, an HTML login page (a classic controller without the Integration API) or a body over 2 MiB → `invalid_response`.
- [x] AC8 *(docs and e2e)*: `docs/user/integrations/unifi.md` (key steps, version, rights warning, site option, refresh rates, guests see nothing), tile in the network category, gallery entries with screenshots, nav; docs tests and strict build pass. Playwright against a local fake console (`node:http`, checks `X-API-KEY`): add the connection (Test works, key not in `/api/config`), add the four cards and see their values in `en` and `es`.

## Design notes
- Package modelled on `proxmox` (URL connection, header token, `InsecureTLS`, one `get` helper with `ReadBody` cap 2 MiB). `site.go` resolves the site; each card makes the sites request then its own (the sites answer is not cached between cards: one small request per fetch).
- UUID check: `^[0-9a-fA-F]{8}-([0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$`, then `url.PathEscape` anyway.
- The `filter` value is a package constant, URL-encoded with `url.Values`.

## Test strategy
Fixtures handcrafted from the 9.3.45 and 10.1.84 OpenAPI schemas (fictional names, RFC 5737 addresses, made-up UUIDs) in `internal/integration/unifi/testdata/` with a `README.md` (units note for `rxRateBps`): `info.json`, `sites-one.json`, `sites-many.json`, `devices.json` (one per state, one gateway), `devices-no-gateway.json`, `stats-gateway.json`, `clients-page.json` (`totalCount` per filter), `error-401.json`, `login-page.html`. Go table tests with an `httptest` fake that checks the header and the `filter` query, through `integration.NewFetcher` with an in-memory `SecretSource`; a fake `Env` recorder for `wan`. Playwright fake in the test file. No network.

## Security considerations
- Nothing new: the API key is a header secret injected by the host only to the bound origin (ADR 0019, ADR 0023); this package never reads it. The key's reach (full admin rights) is stated in the form and the docs, as for the Plex token (ADR 0061 Q11).
- Private integration; values hold device names, models and states, client **counts** only (no personal names: ADR 0025 Decision 3 is met by not reading them). GET only; the API's actions are never called.
- The PR gets the `security-reviewer`.

## Risks / open questions
- `rxRateBps`/`txRateBps` have no unit in the OpenAPI file; read as bits per second (ADR 0078). Wrong by ×8 if they are bytes; the fixture README records the assumption.
- Self-hosted Network Application (not UniFi OS) may serve the Integration API on another port or path; the docs ask for the address that serves `/proxy/network/integration/v1/info` and Test shows the result.
- "WAN" is the gateway's uplink; a dual-WAN gateway shows the active uplink only.
</content>
