# M8c — Plugins: runtime (declarative) & loading installed plugins (server)

Design: [ADR 0022](../adr/0022-declarative-plugin-runtime.md) (proposed; valid only if **Q1 = A**), [ADR 0021](../adr/0021-external-plugins-architecture.md) Decision 3 (storage and start-up loading). Depends on M8a, M8b. Waits for the maintainer: **Q1, Q5, Q6** (and Q2 = A is assumed: nothing runs in the browser). Questions: [M8a](m8a-plugin-package.md#open-questions-for-the-maintainer).

If Q1 = B (WebAssembly), the architect rewrites AC2–AC6 of this spec for a wazero runtime (new ADR); AC1, AC7 and AC8 stay.

## Goal
Plugins present in the data dir are loaded at start-up, appear in the card catalog, and their cards fetch and show values through the host views, with no third-party code running. Packages get into the data dir only by tests or by hand until M8d.

## Scope
- In: `plugin.Declarative` runtime (`Check` at install/load time, `New` → `integration.Integration`); request building, response mapping and status mapping (ADR 0022); host-side destination enforcement per Q5; `<data>/plugins/state.json` reading and start-up loading with SHA-256 check; broken plugins reported, not fatal; `-no-plugins` flag / `NAVIDOCK_NO_PLUGINS=1`.
- Out: downloading, installing, updating (M8d); UI (M8e); secrets unless Q6 = B **and** M4d is merged (then AC9 is added here or in a follow-up).

## Acceptance criteria
- [ ] AC1 *(independent)*: start-up loading: `plugin.LoadInstalled(dataDir, expect)` reads `plugins/state.json` (missing file = no plugins), reads each `plugins/<id>/<version>.json`, refuses one whose SHA-256 differs from the state (`checksum_mismatch`) or that fails `plugin.Parse` (its code), and returns the loaded integrations plus `broken map[id]code`; `cmd/navidock` builds the catalog from built-ins + loaded plugins and logs each broken one. A built-in id wins over a plugin id (`id_taken`). Test with a temp data dir and fake runtime.
- [ ] AC2 *(Q1 = A)*: `Declarative.Check` refuses at load time: placeholders naming unknown fields or fields of type `boolean`/`list`; a `url` field placeholder not at the start of `url`; non-http(s) URL templates; denied header names (ADR 0022 list); `maxBytes` > 2 MiB; malformed expressions; `data` keys not in the card's view shape; `each` where the view has no array or nesting > 2; `stat` mapping when the card spec has `stat: false`; a `fetch` block > 16 KiB. Each with a path and a code. Table test over fixtures.
- [ ] AC3 *(Q1 = A)*: request building: placeholders substituted from canonical options; non-URL placeholders percent-escaped as path segments; `query` values query-escaped, empty/absent optional values drop the parameter; method `GET`; headers set as declared; the request goes through `Env.HTTP` (NaviDock `User-Agent` asserted on `httptest`).
- [ ] AC4 *(Q1 = A)*: mapping: JSON Pointer (RFC 6901, `~0`/`~1` escapes) on the response or the `each` element; `const`, `text`/`int`/`time` conversions (RFC 3339, `YYYY-MM-DD`, Unix s/ms), `count`, `map` with `default`, `concat` (≤ 8 parts); missing pointers omit optional fields and skip items lacking a required field; `each.max` respected. Results pass through `CheckValue` (a mapping producing `<b>x</b>` shows it as text; a `javascript:` URL is dropped). Table tests with handcrafted response fixtures in `internal/plugin/testdata/responses/`.
- [ ] AC5 *(Q1 = A)*: status and body handling: 401/403 → `upstream_unauthorized`, 429 → `upstream_rate_limited`, other non-2xx → `upstream_status` with the status, non-JSON or over `maxBytes` → `invalid_response`; tested on `httptest`.
- [ ] AC6 *(Q5)*: destination enforcement (with Q5 = A): a round tripper wrapping `Env.HTTP` allows a request (and each redirect hop) only if its host matches `permissions.hosts` (exact or `*.suffix`, case-insensitive, port-insensitive for 80/443 only) or equals the origin of a `url` option of that card; anything else → `blocked_address` before any connection. `permissions.hosts` entries are syntax-checked at load (`Check`): hostnames or `*.` + hostname, no IP literals if Q5 = C, ≤ 20 entries. Tests with `httptest` and a redirect to an undeclared host.
- [ ] AC7 *(independent)*: `-no-plugins` (and `NAVIDOCK_NO_PLUGINS=1`) starts with built-ins only; plugin cards then show `not_installed`; `state.json` is not touched.
- [ ] AC8 *(independent)*: end-to-end in Go: a temp data dir with one valid fixture plugin (list view + stat) and one broken plugin; `server.New` with the resulting catalog; `GET /api/integrations` lists the valid plugin's manifest (with its `en` labels) and not the broken one; `GET /api/values` for a card of the valid plugin returns the mapped value fetched from `httptest`; for the broken one `plugin_error`.

## Design notes
- Files: `internal/plugin/declarative/{check,request,mapping,guard}.go` (or flat in `internal/plugin` if small), `internal/plugin/load.go`. The runtime is the only code in `internal/plugin` that issues requests, and only through `Env.HTTP`; extend the `forbidigo` rule to `internal/plugin/...`.
- Expressions are parsed once at load into a small tree (`ptr`, `const`, `conv`, `count`, `enum`, `concat`, `each`), so a fetch does no re-parsing.
- Per-card TTL comes from `ttlSec` with the usual clamp [5 min, 24 h] (ADR 0016).
- Example fixtures (also the M9 author guide's examples): a Pi-hole-like summary (`list` + `stat`) and a weather-like API (`forecast` with `map` onto the condition vocabulary).

## Security considerations
- No third-party code runs; the host interprets data with bounded work: response ≤ 2 MiB, ≤ 50 output items, expression depth ≤ 2, concat ≤ 8.
- All requests go through `internal/outbound` (link-local/metadata always refused) plus the Q5 guard on every hop; headers that carry identity or credentials cannot be set by a plugin.
- Values are cleaned by `CheckValue` like built-ins, so no markup reaches the page.
- Packages are re-hashed at start-up; a modified file is not loaded.
- Secrets: none until Q6 is answered and M4d exists.

## Test strategy
Go table tests over package and response fixtures; `httptest` servers for request/status/redirect tests; temp data dirs for loading. No network.

## Risks / open questions
- The declarative format will not fit every API; the author guide (M9) must state its limits clearly.

## Notes from M8b
- `config.Load` reads the built-in ids from the catalog once, at load time; plugins swapped in later are treated as external. If M8c starts with installed plugins already in the catalog at load time, pass `config.Load` an explicit list of built-in ids so plugin cards are not taken for built-ins.
- The catalog can swap between the values handler's card index check (installed, options valid) and `Fetcher.Start`, which reads `Current()` again. Pass the registry (or generation) the index was built from into `Start` and re-check, or skip the fetch, when it no longer matches, so a card is never fetched by a plugin version that did not validate its options.
- External card options are opaque at save time: config checks only shape (object, ≤ 8 KiB, ≤ 16 levels deep) and the installed plugin's field schema runs only at fetch time (`invalid_options`). Whether installed plugins also get save-time validation, and how plugin secrets stay out of `options` (which are stored in `config.json` and exported), must be settled together with #43 Q6 and #35.
