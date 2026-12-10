# M19f4 — New integrations: Traefik 🔒

Fourth part of M19f (network; [M19f1](m19f1-technitium.md) holds the [open security questions](m19f1-technitium.md#open-security-questions), asked in [#190](https://github.com/juanfranem/navidock/issues/190)). Builds on [ADR 0062](../adr/0062-basic-and-session-sign-in.md) (host-side Basic, optional secret, credential gate) and [ADR 0024](../adr/0024-media-views.md) (`counts`, `list` with `level`).

**Decision (#190): Q4 = A** (maintainer answered "Q1 A, Q2 A, Q3 A, Q4 A, Q5 A"): both open (`api.insecure` on the LAN) and optional Basic, values carry only names, kinds, statuses and error texts, private.

## Goal
A Traefik v3 user adds a connection to Traefik's API and puts **Traefik: overview** (how many routers, services and middlewares, with warnings and errors) and **Traefik: problems** (the routers and services that are not working) cards on a board.

## Scope
- In (after Q4): integration `traefik` (`internal/integration/traefik`, category `network`, private), cards `traefik.overview` (`counts`, stat) and `traefik.problems` (`list`); user docs, i18n `en` + `es`, one Playwright flow.
- Out: router rules, backend server URLs, middleware settings and entry point addresses in any value; `/api/rawdata`, `/api/support-dump`, `/debug/*`; metrics (Prometheus); `forwardAuth`/`digestAuth`-protected APIs; Traefik v1/v2-only shapes; any write (Traefik's API has none).

## Upstream API
Sources: [API & dashboard reference](https://doc.traefik.io/traefik/reference/install-configuration/api-dashboard/) (endpoints, `api.insecure`, `api@internal`, "should be at least secured by authentication"); answer shapes and the `page`/`per_page`/`X-Next-Page`, `search` and `status` query parameters from Traefik's `pkg/api` handlers, confirmed against the source when the fixtures are written. Paths are under the connection URL (sub-path kept; `api.basePath` users type it).

| Use | Request | Fields read |
|---|---|---|
| Test, overview | `GET /api/overview` | `http`, `tcp`, `udp` → `routers`/`services`/`middlewares` → `total`, `warnings`, `errors` |
| problems | `GET /api/{http,tcp,udp}/routers?per_page=100` and `/services?per_page=100` | `name`, `provider`, `status` (`enabled`, `disabled`, `warning`), `error[]`; services also `serverStatus` (map of server → `UP`/`DOWN`, **values only counted, keys never read into a value**) |

## Cards

| Card | View | Options | TTL | Size |
|---|---|---|---|---|
| `traefik.overview` | `counts`, `stat: true` | `connection` | 1 min | 2×1 |
| `traefik.problems` | `list`, `stat: true` | `connection`, `limit` (1–50, default 10) | 1 min | 2×2 |

- **overview** items (labelKeys): `routers`, `services`, `middlewares` (sums over `http`, `tcp`, `udp`; `udp` has no middlewares), `warnings`, `errors` (sums over all). Stat: `routers`, no label.
- **problems**: items for routers and services with `status` `disabled` → `error` or `warning` → `warning`, and services with at least one `DOWN` server (`warning` if some are `UP`, `error` if none). Title = `name` (e.g. `whoami@docker`); subtitle = kind (`HTTP router`, `TCP service`, …, and `N/M DOWN`) and, when present, the first `error` text scrubbed and cut to 200 characters. The kind and `DOWN` words are Traefik's own terms as its English-only dashboard shows them, kept untranslated like service names: the list contract has no `sourceKey`, and adding one is a contract change out of scope. Scrub rule (Traefik embeds config in error texts, e.g. `error while parsing rule <rule>: ...`, `error parsing server URL <url>: ...`): when the text contains `rule ` or `server URL `, only the words before and including it are kept (`error while parsing rule`); any remaining `scheme://...` token (up to whitespace) becomes `<url>`; the cut comes after. Errors first, then warnings, then by name; cut to `limit`. At most 2 requests at a time; only the first page (100) per list is read and the docs say so. Stat: number of problems; none → empty list with "All routers and services are working".

## Acceptance criteria (assume Q4 = A)
- [x] AC1 *(manifest)*: `traefik` in `builtin.All()` (category `network`), `Private`, `ConnectionTester`; connection = `url` + `username` (text, optional) + `InsecureTLS` + **optional** secret `{in: basic, userField: username}`; both cards; every text in `en` and `es`; help says: the API address (an `api.insecure` port kept on the LAN, or a router to `api@internal` with `basicAuth`), never publish port 8080, `forwardAuth` is not supported.
- [x] AC2 *(credential)*: with a saved password, requests to the bound origin carry the host's Basic header; without one no header is sent and the card works against an open fake; a redirect to a second server (e.g. a `forwardAuth` login page) arrives without the header and the card is `invalid_response`; a `401` closes the credential gate. Test calls `/api/overview`.
- [x] AC3 *(overview)*: sums from `overview.json`, missing sections count as zero, no section at all → `invalid_response`; passes `CheckValueWith`.
- [x] AC4 *(problems)*: one fixture entry per case (disabled router, warning router, service all `DOWN`, service partly `DOWN`, healthy ones left out), ordering, `limit`, error text cut to 200; the value holds **no** router rule, server URL or middleware setting (fixtures carry them; a test searches the value for them); passes `CheckValueWith`.
- [x] AC5 *(errors)*: `401` → `upstream_unauthorized`; `403` → `upstream_unauthorized`; `404` (API not enabled or wrong base path) → `upstream_status`; non-JSON, an HTML page, body over 2 MiB → `invalid_response`; every request is a `GET`.
- [x] AC6 *(docs and e2e)*: `docs/user/integrations/traefik.md` (how to enable the API safely with both setups as config snippets, the warning about port 8080, refresh, guests see nothing), tile, gallery entries with screenshots, nav; docs tests and strict build pass. Playwright against a local fake Traefik API (`node:http`, one run with Basic): add the connection, add both cards, see their values in `en` and `es`.

## Design notes
- Package modelled on `adguard` (Basic via the host, optional secret). Decoding structs declare only the fields read, so rules, URLs and middleware settings are never decoded at all (`serverStatus` decodes as `map[string]string` and only its values are counted).
- `tcp`/`udp` lists may be absent when no such entry point exists: a `404` on those two lists is treated as empty, not as an error.

## Test strategy
Fixtures handcrafted from the Traefik docs and `pkg/api` sources (fictional names, RFC 5737 / `example.com` hosts) in `internal/integration/traefik/testdata/` with a `README.md`: `overview.json`, `overview-http-only.json`, `http-routers.json`, `http-services.json`, `tcp-routers.json`, `udp-services.json`, `login-page.html`. Go table tests with an `httptest` fake (open and Basic variants) through `integration.NewFetcher`. Playwright fake in the test file. No network.

## Security considerations
- Depends on **Q4**. With A: no new host mechanism (optional Basic as ADR 0061 Q9 = A, ADR 0062); the new part is the data: Traefik's API describes the user's whole reverse-proxy setup, so the integration is private and decodes only names, statuses and error texts.
- NaviDock never tells users to expose the API publicly; the docs show the LAN-only and `basicAuth` setups.
- The PR gets the `security-reviewer`.

## Risks / open questions
- Error texts from Traefik may include host names or addresses; they are shown to signed-in users only (private) and cut to 200 characters.
- Only the first 100 entries per list are read; very large setups may miss problems on later pages (the docs say so).
</content>
