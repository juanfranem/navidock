# M4d1 — Integrations: connections, contract & config (server)

Design: [M4d design](m4d-connections.md), [ADR 0023](../adr/0023-integration-connections-and-secrets.md) Decisions 1 and 2 (client part). Answers used: ADR 0019 Q3 = B, Q6 = A. Depends on M4c. No secrets yet (M4d2).

## Goal
Integrations can declare a shared connection, the config stores connections and lets cards reference them, and fetches receive the connection and use its TLS opt-in. Nothing changes for users yet: no built-in declares a connection until M4f.

## Scope
- In: `Manifest.Connection` / `ConnectionSpec` / `SecretSpec` types and registry checks; `connection` field type (Go + TS validator + shared cases); schema v9 `connections` with validation, canonical form and card references; catalog JSON serves the connection spec (`testable` from `ConnectionTester`); `Card.Connection` filled by the values card index; cache key with the connection; per-fetch client with `InsecureTLS` from the connection and `NoLocalAfterPublic` on (Q3 = B); `ConnectionTester` interface (no route yet); plugin loader refuses connections; fake integration in `integrationtest` with a connection.
- Out: `secrets.json`, secret and test routes, injection, `missing_secret` (M4d2); any UI beyond the TS field validator (M4d3); plugin connections (M8f).

## Acceptance criteria
- [x] AC1: `NewRegistry` accepts a manifest with a valid `ConnectionSpec` and refuses, table-tested with one row per rule: both or neither of `urlField`/`origin`; `urlField` naming a missing, non-`url` or optional field; `origin` with a path, query, or a scheme other than https (http accepted only for a loopback IP literal); `insecureTls` with `origin`; bad `secret.in`; header name not a token or in the deny list (`Authorization` accepted); bad query name; `prefix` on a query secret or > 32 chars; missing `en`/`es` labels; two `connection` fields in a card; a `connection` field that is optional, in a manifest without `connection`, inside `ConnectionSpec.Fields` or as `list` items.
- [x] AC2: `fields-cases.json` gains `connection` cases (valid id, `required`, `invalid_format` for non-string / bad pattern); Go and Vitest both pass them.
- [x] AC3: `GET /api/integrations` serves `connection` (labels, fields, `urlField`/`origin`, `insecureTls`, `secret` with `in`/`name`/`prefix`, `testable`), and omits it for integrations without one (catalog test with the fake integration).
- [x] AC4: schema v9: a v8 file loads unchanged and is written back as v9; `connections` validated as in the design (id pattern and uniqueness, name required/≤ 100, ≤ 50 entries, options by the spec's fields at `connections[i].options.<key>`, `insecureTls` refused when not allowed, `unknown_type` for a built-in without a spec, external connections opaque ≤ 8 KiB); canonical form omits `insecureTls: false` and empty `connections`. `SCHEMA_VERSION` in `web/e2e/helpers.ts` follows.
- [x] AC5: a built-in card's `connection` field must reference a connection of the same integration: missing id or another integration's connection → `unknown_connection` at `boards[i].sections[j].cards[k].options.<key>`; removing a connection still referenced fails the same way.
- [x] AC6: the values card index fills `Card.Connection` (canonical options, `insecureTls`, origin from `urlField` or `origin`, normalised: lower-case scheme/host, default port removed); the fake integration's `Fetch` receives it; the cache key changes when the connection's options or `insecureTls` change and is shared by two cards on the same connection with equal options.
- [x] AC7: each integration fetch uses its own client with `NoLocalAfterPublic` (a public → loopback redirect is `blocked_address`, tested with the outbound test resolver hook or an `httptest` pair as the theme import tests do) and `InsecureTLS` only when the card's connection has it (`httptest.NewTLSServer`: fails with a normal connection, succeeds with `insecureTls: true`). User-Agent and redirect-header stripping still hold (existing tests pass).
- [x] AC8: the plugin package check refuses `manifest.connection` and any `connection` field with `unsupported_feature` (until M8f); existing plugin tests pass.
- [x] AC9: `go test -race ./...`, `golangci-lint`, `npm run test:unit`, `npm run lint`, `npm run check` pass.

## Design notes
- Types, rules and JSON as in [the design](m4d-connections.md#contract-additions-internalintegration-contract-stays-1). `origin()` normalisation lives in `internal/integration` (`Origin(u *url.URL) string`) so M4d2 and the plugin guard share it; the plugin package's own `origin` helper should call it.
- `config.Connection` type + `validateConnections` in `validate.go`; card reference check runs after both cards and connections are validated, so problems carry both paths when relevant.
- `integration.Key(c Card, version string)` hashes `connection id \x00 canonical options \x00 insecureTls \x00 SecretRev` after the existing parts when `c.Connection != nil`.
- `Fetcher.clientFor(conn *Connection) *http.Client` replaces the shared client; keep `forbidigo` exception limited to `fetcher.go`.
- `integrationtest` fake gains `fake.conn` (connection with a `url` field, `insecureTls` allowed, header secret `X-Api-Key`) and a card type using it.

Choices made while implementing (closest to the design and ADR 0023):
- Manifest problem paths and codes: neither `urlField` nor `origin` → `connection` `required`; both → `connection.origin` `invalid_format`; a bad `urlField` → `connection.urlField` `invalid_format`; a bad fixed origin → `connection.origin` `invalid_url`; `insecureTls` with `origin` → `connection.insecureTls` `invalid_format`; secret rules → `connection.secret.{in,name,prefix}` `invalid_format` (`prefix` > 32 → `too_long`); > 10 connection fields → `connection.fields` `too_many`; a `connection` field inside the connection or in a manifest without one → `…type` `unknown_type`; a second one in a card → `…type` `duplicate`; an optional one → `…required` `invalid_format`.
- A fixed `origin` must already be in the canonical form `Origin` returns (lower case, no default port, no trailing slash), so host and M4d2 compare strings only. `Origin` also drops a trailing dot of the host and writes IP addresses canonically, like the plugin guard did; the plugin's `origin` helper now calls it (the guard compares origins built by the same function on both sides, so dropping the spelled-out default port changes nothing).
- `Origin` returns `(origin, ok)` and fails closed (PR #52 review): a host with a byte >= 0x80 or a `%` (the transport converts non-ASCII hosts through IDNA, so `http://İnas.com` would read as `http://inas.com` but connect to `xn--inas-qwc.com`; IPv6 zones), an empty host, or a single-label host with a trailing dot (`nas.` skips the resolver's search domains, so it is not the same host as `nas`; `nas.lan.` still becomes `nas.lan`). Only A–Z are lower-cased. The plugin guard refuses a request whose URL has no origin.
- Integration `url` fields (card, list and connection options) refuse a host that is not plain ASCII, or holds a `%`, with `non_ascii_host` ("type the host in its punycode form (xn--…)", en + es), read from the raw string in Go and TypeScript alike (shared cases). This check sits next to `IsWebURL` in the field rule rather than inside it: `IsWebURL` also validates link cards and item links in values, and a stored config with an IDN link would stop loading at start. Links never carry secrets, so they keep accepting IDN hosts.
- `insecureTls` applies only to requests whose `Origin` equals the connection's origin: `outbound.Options.InsecureTLSFor` picks a strict or an insecure transport per request (both share the dialer, so NoLocalAfterPublic still sees every hop); a redirect to another host is verified.
- Connection ids have their own namespace (they may equal a board, section or card id); they are unique among connections only, as the design says.
- A connection's `options` may be absent for a built-in integration (empty, like card options); an external connection needs an object, like an external card.
- The values card index gives a card whose connection cannot be resolved (only possible for a hand-edited file) `invalid_options` without fetching.
- The NoLocalAfterPublic fetch test needs a "public" address offline: `outbound.SetPublicForTest(addr)` marks one `ip:port` (an `httptest` listener) as public. It is a no-op unless a test calls it. A forbidigo rule bans it outside `_test.go` files.
- The UI keeps dropping card types with a `connection` field from the catalog until M4d3 can edit it; `FieldType` and the validator already know the type. `unknown_connection` has en/es texts.

## Security considerations
- Q3 = B: `NoLocalAfterPublic` on every integration fetch (also covers M4e feeds; if M4e lands first it turns it on and this AC only adds the connection test).
- Q6 = A: TLS skip only from a connection whose spec allows it; feeds and fixed upstreams cannot.
- Connections hold no secrets; `ConnectionSpec.Fields` cannot have a secret type (there is none), so nothing secret enters `config.json`.

## Test strategy
- Table-driven registry and config tests; shared field cases; catalog JSON golden test; fetcher tests on `httptest` (plain and TLS) with the fake integration. No network.

## Risks / open questions
- Building a client per fetch drops keep-alive between fetches; at one fetch per card per TTL this is negligible (measure idle RAM in the PR anyway).
