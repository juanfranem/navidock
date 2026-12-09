# 0078 — UniFi through the official Network Integration API (API key)

Status: accepted (architecture, [M19f2](../specs/m19f2-unifi.md)). Security answers relied on: [ADR 0019](0019-m4-security-decisions.md) and [ADR 0023](0023-integration-connections-and-secrets.md) (a static key in a header, bound to the connection's origin). The password sign-in for older controllers is **not** decided here: it is Q1 of the [M19f open security questions](../specs/m19f1-technitium.md#open-security-questions).

## Context
The roadmap asks for a UniFi card with clients, devices and WAN. UniFi has two local APIs:

| API | Sign-in | Status |
|---|---|---|
| Classic controller API (`/api/login` or, on UniFi OS, `/api/auth/login`, then `/proxy/network/api/s/<site>/stat/...`) | Local account user + password; a session cookie (`unifises` or `TOKEN`) and, on UniFi OS, an `X-CSRF-Token` read from a **response header** and sent back on every request | Undocumented, changes between versions; used by most third-party dashboards |
| **Network Integration API** (`/proxy/network/integration/v1/...`) | One API key from the Network application's *Integrations* settings, header `X-API-KEY`; stateless | Official, documented by Ubiquiti with an OpenAPI file per version ([developer.ui.com, Network API](https://developer.ui.com/network/v10.1.84/gettingstarted), OpenAPI `https://developer.ui.com/network/v10.1.84/openapi.json`); in UniFi Network 9.0 and later |

The cloud Site Manager API (`api.ui.com`) is a third one: it reaches the user's Ubiquiti account on the internet, not the local console, so it is out of scope.

What the official API gives (checked in the 9.3.45 and 10.1.84 OpenAPI files): `GET /v1/sites` (`id`, `internalReference`, `name`), `GET /v1/sites/{siteId}/devices` (`name`, `model`, `state` out of `ONLINE`, `OFFLINE`, `PENDING_ADOPTION`, `UPDATING`, `GETTING_READY`, `ADOPTING`, `DELETING`, `CONNECTION_INTERRUPTED`, `ISOLATED`, plus `U5G_INCORRECT_TOPOLOGY` in 10.x; `features` containing `gateway`), `GET .../devices/{deviceId}/statistics/latest` (`uptimeSec`, `cpuUtilizationPct`, `memoryUtilizationPct`, `uplink.rxRateBps`, `uplink.txRateBps`), `GET /v1/sites/{siteId}/clients` (`type`: `WIRED`, `WIRELESS`, `VPN`, `TELEPORT`; `filter=type.eq('WIRED')`). Every list is `{offset, limit, count, totalCount, data}`, `limit` ≤ 200. Errors are JSON `{code, status, message}`; a missing or wrong key is `401`. `GET /v1/sites/{siteId}/wans` exists only from 10.x and lists names only, so "WAN" is read from the gateway's uplink.

## Options
1. **Classic API with a password session.** Works on any controller version, but needs a host sign-in the declarative session (ADR 0062/0069) cannot express (the CSRF value comes from a response header, not the JSON body) and a password sign-in ADR 0061 Q10 does not allow for UniFi. Undocumented endpoints break silently.
2. **Official Integration API with an API key.** *Chosen.* A header key is already allowed (ADR 0019/0023); stateless, documented, no host change. Needs Network 9.0+.
3. **Both**, the user picks. Twice the code and fixtures, and option 1's security question still has to be answered.

## Decision
- Integration `unifi` uses only the Integration API. The connection is the console address (`url`, sub-path kept, `InsecureTLS` allowed: consoles ship self-signed certificates) and a **required** secret `{in: "header", name: "X-API-KEY"}`. Every request is `GET <url>/proxy/network/integration/v1/<path>`; the prefix is a constant of the package.
- A site is chosen by an optional card option `site` matched against `internalReference` (e.g. `default`) or `name`, case-insensitive; empty = the only site, else the one whose `internalReference` is `default`. Site ids from the answer are used in paths only after checking they are UUIDs.
- "WAN" = the uplink of the first device whose `features` contains `gateway`; its rates are sampled with `Env.Record` (ADR 0059) to draw a chart, because the API gives the current rate only.
- Client counts come from `totalCount` with `limit=1` and a `type` filter, so no client name, MAC or IP is ever read into a value.
- The integration is `Private` (device names and models are a map of the user's network).
- Read-only: the API's device and client actions (restart, power-cycle, authorize guest) are not used.

## Consequences
- No host change and no new security decision for the chosen path. Controllers older than Network 9.0 are not supported; the docs say so. If the maintainer answers Q1 with B, a classic-login mode can be added later as a second secret kind on the same connection without changing the card values.
- An API key carries the rights of the admin who created it (it can change the network). The connection form says so, as for the Plex token (ADR 0061 Q11): it is sent only to the console's address.
- The rate units (`rxRateBps`) are read as bits per second (the OpenAPI file has no description); a fixture note records it and a wrong guess is a factor-of-8 display bug, not a security issue.

