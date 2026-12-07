# M4d2 — Integrations: secrets store, API & injection (server)

Design: [M4d design](m4d-connections.md), [ADR 0023](../adr/0023-integration-connections-and-secrets.md) Decisions 2–4. Answers used: ADR 0019 Q1 = A, Q2 = A, Q4 = A with 4.1(a); ADR 0021 Q6 = B (mechanism only). Depends on M4d1.

## Goal
A connection's secret can be set, replaced and removed through write-only routes, is kept in `<data>/secrets.json`, and is added by the host only to requests that go to the origin (and integration) it was saved for. Cards whose secret is missing or no longer matches show `missing_secret`. Connections can be tested before saving.

## Scope
- In: `internal/secrets` store; `GET/PUT/DELETE /api/connections/{id}/secret`; `POST /api/connections/{id}/test`; route-table rows; injector round tripper; fetch-time binding check and `missing_secret`; secret revision in the cache key and card index rebuild on secret changes; pruning after config writes and at start; `integration.Secret`/`SecretSource` types; no-leak tests.
- Out: UI (M4d3); real integrations (M4f); plugin connections (M8f).

## Acceptance criteria
- [x] AC1: `secrets.Store` loads a missing file as empty, refuses an invalid one at start-up (error names the file), writes `secrets.json` atomically with mode 0600 (asserted on Unix), and round-trips the format in the design (`version: 1`, per id `integration`, `origin`, `value`, `rev`, `updatedAt`); `Set` generates a new `rev` each time; `Retain` drops ids not given; `Generation` changes on every write.
- [x] AC2: `GET /api/connections/{id}/secret` → `{"set":false}` or `{"set":true,"matches":…,"updatedAt":…}` and never the value; `PUT` validates the value (empty → `required`, > 4096 bytes → `too_long`, control characters → `invalid_format`, all under `invalid_secret`), refuses `no_secret` when the integration is unknown or declares no secret, computes the origin from the **stored** connection; `DELETE` → 204; unknown id → 404 `unknown_connection`; other methods → 405 with `Allow`.
- [x] AC3: route classes: the three secret methods and `POST …/test` are `writeOnly` (rows added to `access_test.go`); with login on a guest gets 401 on `GET …/secret`.
- [x] AC4: injection (fake integration on `httptest`): a header secret (with prefix) and a query secret are present on requests to the bound origin, including after a same-origin redirect; absent after a redirect to another origin or port, and after https → http on the same host; the integration's `Fetch` never receives the value (it is not in `Card`, `Connection` or `Env`).
- [x] AC5: binding: after changing the stored connection's URL host, scheme or port, or its integration id (config `PUT`/import), its cards get `missing_secret` without any outbound request, and `GET …/secret` says `matches:false`; setting the secret again restores fetching. A card whose integration declares a secret and has none set gets `missing_secret` too.
- [x] AC6: replacing a secret changes the card's cache key (next `/api/values` refetches instead of serving the old value or waiting for the back-off); deleting it yields `missing_secret`.
- [x] AC7: after a successful `PUT /api/config` that removes a connection, its secret is deleted from the store and the file; secrets of connections still present are kept; at start-up secrets of unknown ids are dropped.
- [x] AC8: `POST …/test` with a draft connection and a typed secret runs `TestConnection` against `httptest` and returns `{"ok":true}`; a 401 upstream → `{"ok":false,"error":{"code":"upstream_unauthorized","status":401}}`; without a body secret it uses the saved one only if the draft's integration and origin match (otherwise `missing_secret`); invalid draft → 422 `invalid_config` with `connection.…` paths; integration without tester → 422 `not_testable`; it shares the 4-fetch semaphore and 20 s deadline.
- [x] AC9: no leak: with a known secret value, a test drives every route (`/api/config` and its export, `/api/values` with success and error results, `/api/integrations`, the secret and test routes, including error paths and a transport error on a query-secret request) and captures the server log; the value appears in none of them. `config.json` never contains it.
- [x] AC10: `go test -race ./...`, `golangci-lint`, `govulncheck` pass; idle RAM reported in the PR.

## Design notes
- `internal/secrets` imports `internal/integration` (for `integration.Secret`) and `internal/atomicfile`; `cmd/navidock` opens it next to the auth store and passes it to `server.Options` and `integration.FetcherOptions.Secrets`.
- `integration.Secret{Integration, Origin, Value, Rev string}`, `integration.SecretSource{ Secret(connID string) (Secret, bool) }`.
- Injector: `secretTransport{base, spec SecretSpec, secret Secret}` in `fetcher.go`; on each `RoundTrip`, if `Origin(r.URL) == secret.Origin`, clone the request and set `Header.Set(name, prefix+value)` or add the query parameter to the clone's URL. Never mutates the caller's request.
- The values card index (`server/values.go`) rebuilds when the config ETag, catalog generation **or secrets generation** changes; it sets `Connection.SecretRev` and returns `missing_secret` for cards it can tell already. The fetcher re-checks at run time (the store may change between index and fetch).
- Pruning: the config handler calls `secrets.Retain(connectionIDs(doc))` after `store.Put` succeeds.
- New stable codes: `missing_secret` (value error, ADR 0017 already lists it), `unknown_connection`, `invalid_secret`, `no_secret`, `not_testable`.

## Security considerations
- Q1 = A: file 0600, atomic writer, never exported or logged; AC1, AC9.
- Q2 = A: no route returns the value; AC2, AC9.
- Q4 = A: origin computed server-side from the stored connection, binding also to the integration id; enforced per request hop and at fetch time; AC4, AC5. 4.1(a): http origins are accepted; the warning is UI (M4d3).
- Review addition (stricter than Q4 = A, no new choice for the maintainer): the binding also records whether the connection skipped certificate checks when the secret was saved. A secret saved with checks on is never sent once the connection (or a test draft) skips them; it shows `missing_secret` / `matches:false` until saved again.
- Saving a secret and saving the config share one lock, so a secret is never saved for a connection a concurrent config save just removed. `Open` makes an existing `secrets.json` 0600 again (Unix).
- Test route sends a typed secret only to the draft's origin and a saved one only if the draft still matches its binding, so it cannot be used to move a saved key to another server.
- Logs: request errors are logged as codes; nothing logs request URLs of integration fetches.

## Test strategy
- Unit tests for the store (temp dir), injector (two `httptest` servers on different ports = different origins, redirects between them), server routes with the fake integration, and the leak test capturing `slog` output via a test handler. No network.

## Risks / open questions
- Query secrets may appear in the upstream's own access logs; that is how those APIs work (e.g. YouTube Data API `key`), and it only reaches the bound origin.
