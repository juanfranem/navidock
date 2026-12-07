# M8c — Plugins: runtime (declarative) & loading installed plugins (server)

Design: [ADR 0022](../adr/0022-declarative-plugin-runtime.md) (accepted, Q1 = A), [ADR 0021](../adr/0021-external-plugins-architecture.md) Decision 3 (storage and start-up loading). Depends on M8a, M8b. Maintainer answers ([#43](https://github.com/juanfranem/navidock/issues/43)): **Q1 = A, Q2 = A, Q5 = A, Q6 = B** (no secrets until M4d is merged).


## Goal
Plugins present in the data dir are loaded at start-up, appear in the card catalog, and their cards fetch and show values through the host views, with no third-party code running. Packages get into the data dir only by tests or by hand until M8d.

## Scope
- In: `plugin.Declarative` runtime (`Check` at install/load time, `New` → `integration.Integration`); request building, response mapping and status mapping (ADR 0022); host-side destination enforcement per Q5; `<data>/plugins/state.json` reading and start-up loading with SHA-256 check; broken plugins reported, not fatal; `-no-plugins` flag / `NAVIDOCK_NO_PLUGINS=1`.
- Out: downloading, installing, updating (M8d); UI (M8e); secrets unless Q6 = B **and** M4d is merged (then AC9 is added here or in a follow-up).

## Acceptance criteria
- [x] AC1 *(independent)*: start-up loading: `plugin.LoadInstalled(dataDir, expect)` reads `plugins/state.json` (missing file = no plugins), reads each `plugins/<id>/<version>.json`, refuses one whose SHA-256 differs from the state (`checksum_mismatch`) or that fails `plugin.Parse` (its code), and returns the loaded integrations plus `broken map[id]code`; `cmd/navidock` builds the catalog from built-ins + loaded plugins and logs each broken one. A built-in id wins over a plugin id (`id_taken`). Test with a temp data dir and fake runtime.
- [x] AC2 *(Q1 = A)*: `Declarative.Check` refuses at load time: placeholders naming unknown fields or fields of type `boolean`/`list`; a `url` field placeholder not at the start of `url`; non-http(s) URL templates; denied header names (ADR 0022 list); `maxBytes` > 2 MiB; malformed expressions; `data` keys not in the card's view shape; `each` where the view has no array or nesting > 2; `stat` mapping when the card spec has `stat: false`; a `fetch` block > 16 KiB. Each with a path and a code. Table test over fixtures.
- [x] AC3 *(Q1 = A)*: request building: placeholders substituted from canonical options; non-URL placeholders percent-escaped as path segments; `query` values query-escaped, empty/absent optional values drop the parameter; method `GET`; headers set as declared; the request goes through `Env.HTTP` (NaviDock `User-Agent` asserted on `httptest`).
- [x] AC4 *(Q1 = A)*: mapping: JSON Pointer (RFC 6901, `~0`/`~1` escapes) on the response or the `each` element; `const`, `text`/`int`/`time` conversions (RFC 3339, `YYYY-MM-DD`, Unix s/ms), `count`, `map` with `default`, `concat` (≤ 8 parts); missing pointers omit optional fields and skip items lacking a required field; `each.max` respected. Results pass through `CheckValue` (a mapping producing `<b>x</b>` shows it as text; a `javascript:` URL is dropped). Table tests with handcrafted response fixtures in `internal/plugin/testdata/responses/`.
- [x] AC5 *(Q1 = A)*: status and body handling: 401/403 → `upstream_unauthorized`, 429 → `upstream_rate_limited`, other non-2xx → `upstream_status` with the status, non-JSON or over `maxBytes` → `invalid_response`; tested on `httptest`.
- [x] AC6 *(Q5)*: destination enforcement (with Q5 = A): a round tripper wrapping `Env.HTTP` allows a request (and each redirect hop) only if its host matches `permissions.hosts` (exact or `*.suffix`, case-insensitive, port-insensitive for 80/443 only) or equals the origin of a `url` option of that card; anything else → `blocked_address` before any connection. `permissions.hosts` entries are syntax-checked at load (`Check`): hostnames or `*.` + hostname (IP literals allowed, Q5 = A), ≤ 20 entries. Tests with `httptest` and a redirect to an undeclared host.
- [x] AC7 *(independent)*: `-no-plugins` (and `NAVIDOCK_NO_PLUGINS=1`) starts with built-ins only; plugin cards then show `not_installed`; `state.json` is not touched.
- [x] AC8 *(independent)*: end-to-end in Go: a temp data dir with one valid fixture plugin (list view + stat) and one broken plugin; `server.New` with the resulting catalog; `GET /api/integrations` lists the valid plugin's manifest (with its `en` labels) and not the broken one; `GET /api/values` for a card of the valid plugin returns the mapped value fetched from `httptest`; for the broken one `plugin_error`.

## Design notes
- Files: `internal/plugin/declarative/{check,request,mapping,guard}.go` (or flat in `internal/plugin` if small), `internal/plugin/load.go`. The runtime is the only code in `internal/plugin` that issues requests, and only through `Env.HTTP`; extend the `forbidigo` rule to `internal/plugin/...`.
- Expressions are parsed once at load into a small tree (`ptr`, `const`, `conv`, `count`, `enum`, `concat`, `each`), so a fetch does no re-parsing.
- Per-card TTL comes from `ttlSec` with the usual clamp [5 min, 24 h] (ADR 0016).
- Example fixtures (also the M9 author guide's examples): a Pi-hole-like summary (`list` + `stat`) and a weather-like API (`forecast` with `map` onto the condition vocabulary).

Choices made while implementing (closest to ADR 0022):
- Files are flat in `internal/plugin`: `declarative.go` (runtime, fetch-block check), `template.go`, `expr.go`, `mapping.go`, `hosts.go`, `fetch.go`, `guard.go`, `load.go`. Only `guard.go` touches a client's transport (it copies `Env.HTTP` and wraps its transport); the lint rule exempts that file alone.
- `Runtime` gained `New(Package) (integration.Integration, error)`; the runtime name is `declarative`. `integration.NewRegistryWithPlugins(builtins, plugins)` builds the registry, requiring only `en` labels for plugins.
- `state.json` is `{"plugins": [{id, source, version, sha256, installedAt?, previous?}]}`. A state file that cannot be read (bad JSON, an id that is not a manifest id, a version that is not plain semver, a duplicate id) is logged and NaviDock starts with built-ins only. Per-plugin codes besides `Parse`'s: `missing_package`, `checksum_mismatch`, `id_mismatch` (the state id differs from the manifest id).
- Problem paths use a key only when it is a plain name (`[A-Za-z0-9_-]{1,40}`); otherwise the parent path, so paths stay bounded. Codes: `required`, `unknown_field`, `invalid_format`, `too_large`, `too_many`, `out_of_range`, `invalid_host`, `host_not_permitted` (a fixed URL host not in `permissions.hosts`), `invalid_url`, `invalid_template`, `unknown_option`, `invalid_option_type`, `invalid_placement`, `denied_header`, `invalid_expression`, `each_not_allowed` (each where the view has no array, which also covers nesting), `stat_not_allowed`.
- URL templates: placeholders are `{{options.<key>}}` exactly. A `url` field placeholder must be first and be followed by `/`, `?` or nothing (a trailing `/` of the value is dropped before a `/`). Other placeholders only in the path: after the host and before any `?` or `#` (query values go in `query`, which is query-escaped). The denied header list adds `User-Agent`, `Content-Length`, `Accept-Encoding` (setting it turns off transparent gzip), `Forwarded`, `X-Real-IP` and `X-Forwarded-*` to ADR 0022's, plus the identity headers of auth proxies (`Remote-*`, `X-Remote-*`, `X-Authentik-*`, `X-Auth-Request-*`, `X-WEBAUTH-*`, `Cf-Access-*`, `X-Pomerium-*`, `X-User`, `X-Email`, `X-Username`) and the host's own `-auth-header`, so a plugin cannot claim a user to a LAN service that trusts those headers.
- `each`: a number `max` is the item limit; any other `max` is an item field (forecast days have a `max` temperature, whose limit then defaults to the view's 7).
- A `concat` with an absent part is absent. `count` of a missing array is absent. Numbers keep their written form as text (`41.6`); `int` rounds. A `forecast` day `date` taken from an RFC 3339 time keeps its calendar day, also through a `time` conversion (it keeps the response's offset); from a Unix time it is the UTC day (to state in the M9 author guide). State digests compare case-insensitively.
- Q5 guard: a request is allowed when its origin (scheme, host, port) equals the origin of one of the card's `url` options, or when its host matches a `permissions.hosts` entry (exact, or `*.suffix` for subdomains only, case-insensitive) and the port is 80, 443 or the scheme default. Hosts entries are host names, `*.` + host name, or IP literals without brackets; no ports. A refused hop fails with `outbound.ErrBlocked` before connecting, so it shows as `blocked_address`.
- The values handler takes the registry and generation together (`Catalog.Snapshot`) and fetches with `Fetcher.StartIn(reg, card)`, which skips the fetch when the catalog swapped since; the card shows on the next poll.
- `config.WithBuiltinIDs` names the built-ins; `cmd/navidock` passes it, so plugin cards are external even though the plugins are in the catalog at load time.

## Security considerations
- No third-party code runs; the host interprets data with bounded work: response ≤ 2 MiB, ≤ 50 output items, expression depth ≤ 2, concat ≤ 8.
- All requests go through `internal/outbound` (link-local/metadata always refused) plus the Q5 guard on every hop; headers that carry identity or credentials cannot be set by a plugin.
- Values are cleaned by `CheckValue` like built-ins, so no markup reaches the page.
- Packages are re-hashed at start-up; a modified file is not loaded.
- Secrets: none in M8c (Q6 = B needs M4d, blocked on #35). There is no `secret` field type yet (the manifest check refuses it as `unknown_type`), so a plugin cannot ask for one.

## Test strategy
Go table tests over package and response fixtures; `httptest` servers for request/status/redirect tests; temp data dirs for loading. No network.

## Risks / open questions
- The declarative format will not fit every API; the author guide (M9) must state its limits clearly.

## Notes from M8b
- `config.Load` reads the built-in ids from the catalog once, at load time; plugins swapped in later are treated as external. If M8c starts with installed plugins already in the catalog at load time, pass `config.Load` an explicit list of built-in ids so plugin cards are not taken for built-ins.
- The catalog can swap between the values handler's card index check (installed, options valid) and `Fetcher.Start`, which reads `Current()` again. Pass the registry (or generation) the index was built from into `Start` and re-check, or skip the fetch, when it no longer matches, so a card is never fetched by a plugin version that did not validate its options.
- External card options are opaque at save time: config checks only shape (object, ≤ 8 KiB, ≤ 16 levels deep) and the installed plugin's field schema runs only at fetch time (`invalid_options`). Whether installed plugins also get save-time validation, and how plugin secrets stay out of `options` (which are stored in `config.json` and exported), must be settled together with #43 Q6 and #35.
