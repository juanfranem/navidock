# M19e1 — New integrations: Beszel, Gatus, Healthchecks

## Goal
The user adds a connection to their Gatus and/or Healthchecks and puts `status` cards on a board that show which endpoints or checks are up or down. Beszel (a systems grid) was blocked on a decision and is done in a second part, see below.

## Scope
- In: integration `gatus` (category `monitoring`) with connection + Test and card `gatus.endpoints`; integration `healthchecks` (category `monitoring`) with connection + Test and card `healthchecks.checks`. Docs pages, catalog tiles, gallery entries, nav, README row, e2e flow, en + es texts. Part 2: integration `beszel` (category `monitoring`) with e-mail + password sign-in and card `beszel.systems`.
- Out: pausing or pinging checks, history charts, Gatus alert configuration, Healthchecks channels and flips.

## Upstream API
Sources: Gatus README ("Endpoint statuses" API, `GET /api/v1/endpoints/statuses`, `results[].success`, optional `Authorization: Bearer` when the instance sits behind a gateway); Healthchecks "Management API" docs (`GET /api/v3/checks/`, header `X-Api-Key`, read-only key; `status` is `up`, `down`, `grace`, `paused`, `new`). Fixtures are handcrafted from those shapes with fictional names.

| Service | Use | Request | Fields read |
|---|---|---|---|
| Gatus | Test and card | `GET /api/v1/endpoints/statuses?page=1&pageSize=1` | `name`, `group`, `results[-1].success` |
| Healthchecks | Test and card | `GET /api/v3/checks/` | `checks[]`: `name`, `status`, `slug` |

## Cards
| Card | View | Options | TTL | Size | Guests |
|---|---|---|---|---|---|
| `gatus.endpoints` | `status` (stat `up/total`) | `connection`, `show` (all, problems) | 1 min | 2×3 | no (private card) |
| `healthchecks.checks` | `status` (stat `up/total`) | `connection`, `show` (all, problems) | 1 min | 2×3 | no (private card) |

Decision (visibility): Uptime Kuma is public because its status page is public by definition. Gatus (often open) and Healthchecks (needs an API key) list names of internal endpoints and jobs, so both cards are private (signed-in only), the safer default; the integrations are otherwise public.

## Acceptance criteria
- [x] AC1: `gatus` manifest valid and in `builtin.All()`, category `monitoring`: URL connection, an optional secret sent as `Authorization: Bearer`; `gatus.endpoints` is a private `status` card with a stat; en and es texts. Test calls the statuses endpoint.
- [x] AC2: `gatus.endpoints` shows each endpoint (`group/name` or `name`) with state from its newest result (`success` true `ok`, false `error`, no result `unknown`), summary and stat `up/total`, `show=problems` leaves out `ok`; names are plain text cut to 100 characters; at most 50 rows; passes `CheckValue`.
- [x] AC3: Gatus errors: `401`/`403`, `404`, `5xx` through `StatusError`; non-JSON, a non-array body or a body over 2 MiB is `invalid_response`; unusable address is `not_configured`; the token reaches only the connection's origin and never the URL; with no secret no header is sent.
- [x] AC4: `healthchecks` manifest valid and in `builtin.All()`, category `monitoring`: URL connection (hosted `https://healthchecks.io` or self-hosted), a required secret in the header `X-Api-Key`; `healthchecks.checks` is a private `status` card with a stat; en and es texts. Test calls `GET /api/v3/checks/`; a missing key gives `missing_secret` with no request.
- [x] AC5: `healthchecks.checks` maps `up` to `ok`, `grace` to `warning`, `down` to `error`, `paused` to `paused`, `new` and anything else to `unknown`; stat `up/total`, `show=problems` leaves out `ok` and `paused`; plain-text names cut to 100, at most 50 rows; the key is sent only as the header; errors map as in AC3; passes `CheckValue`.
- [x] AC6: Docs: `docs/user/integrations/gatus.md` and `healthchecks.md` with the standard header, catalog tiles, gallery entries, nav and README row; docs tests pass.
- [x] AC7: Playwright against local fake Gatus and Healthchecks servers: add each connection and card, see the rows; names with markup stay text; the key is not in `/api/config` or any URL.

## Design notes
- Own packages, copying the base-URL helper of gotify and the `status` value building of uptimekuma.
- Gatus `page` and `pageSize` page the results of each endpoint, not the endpoints: all endpoints are always returned (the card shows 50 rows, the stat counts all). `pageSize=1` asks only the newest result of each, so the answer stays under the 2 MiB cap for large instances.
- No links are built from upstream data.

## Security considerations
Nothing new is open: both secrets use the existing host-side header mode (ADR 0023); packages never read or log them. Private cards are not fetched for guests (ADR 0065).

## Beszel (part 2)
Decision (issue #183, answer **A**): the host may send a session token as `Authorization`, only when the built-in manifest opts in with `session.allowAuthorization` ([ADR 0083](../adr/0083-session-authorization-header.md)). Everything else of ADR 0062/0069 applies unchanged (secrets stored by the host, token in memory, origin binding, credential gate, no retry of a refused password, one re-login on 401/403, built-ins only).

Upstream (Beszel is PocketBase): `POST /api/collections/users/auth-with-password` with JSON `{identity, password}` answers `{token, record}`; later requests carry `Authorization: <token>` (raw, no `Bearer`). `GET /api/collections/systems/records?perPage=200&sort=name` answers `{items:[{name, status}]}`, `status` is `up`, `down`, `paused`, `pending`. Fixtures are handcrafted from the PocketBase and Beszel docs with fictional names.

| Card | View | Options | TTL | Size | Guests |
|---|---|---|---|---|---|
| `beszel.systems` | `status` (stat `up/total`) | `connection`, `show` (all, problems) | 1 min | 2×3 | no (private card) |

- [x] AC8: `SessionSpec.AllowAuthorization` (built-ins only): `send.name` `Authorization` is accepted only with it; without it the check still refuses it; a plugin manifest with a session is still refused. With it the host sends the JSON session value as `Authorization` (raw) to the connection's origin only, never to another origin (redirect included), and never echoes it.
- [x] AC9: `beszel` manifest valid and in `builtin.All()`, category `monitoring`: URL connection, a required session secret (`userField` e-mail, `identity` + `password` JSON login, token at `/token`, sent as `Authorization`, expired `401`/`403`); `beszel.systems` is a private `status` card with a stat; en and es texts. Test lists the systems (a missing password gives `missing_secret` with no request).
- [x] AC10: `beszel.systems` maps `up` to `ok`, `down` to `error`, `paused` to `paused`, `pending` and anything else to `unknown`; stat `up/total`; `show=problems` leaves out `ok` and `paused`; plain-text names cut to 100, at most 50 rows; errors through `StatusError`; non-JSON or a body over 2 MiB is `invalid_response`; passes `CheckValue`; the token never appears in values or errors.
- [x] AC11: Docs `docs/user/integrations/beszel.md`, catalog tile, gallery entry, nav, README row, card screenshot; docs tests pass.
- [x] AC12: Playwright against a local fake Beszel (login, then records only with the token in `Authorization`): add the connection and card, see the rows; markup stays text; the password and token are not in `/api/config` or any URL.
