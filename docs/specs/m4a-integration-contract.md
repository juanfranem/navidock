# M4a — Integrations: contract, field schema & catalog (server)

Design: [ADR 0014](../adr/0014-integration-contract.md) (contract), [ADR 0015](../adr/0015-integration-settings-schema.md) (field schema), [ADR 0017](../adr/0017-integration-values-and-stat-variant.md) (views, `stat` variant), [ADR 0018](../adr/0018-integration-network-and-access.md) (route class, lint rule). Depends on none of the open security questions in [ADR 0019](../adr/0019-m4-security-decisions.md).

## Goal
The server knows what an integration is: integrations declare their card types and options in a manifest, the config accepts and validates integration cards against those options (schema v7, including the `stat` variant), and the UI can read the catalog from `GET /api/integrations`. No built-in integration ships yet, so users see no change.

## Scope
- In: package `internal/integration` (contract types, `Manifest`/`CardSpec`/`Field`, `Registry` with manifest checks, field-schema validation and canonical encoding, `OptionsValidator` hook, `Problem`); `internal/integration/builtin` with `All()` returning an empty list; shared test cases `internal/integration/testdata/fields-cases.json`; config schema v7; `GET /api/integrations`; route-table entry; `forbidigo` rule in `.golangci.yml`; wiring in `cmd/navidock`.
- Out (explicitly deferred): `Fetch` execution, cache, value validation and `/api/values` (M4b); any UI, TS validator and Vitest run of the shared cases (M4c); connections and secrets (M4d, 🔒); real integrations (M4e news, M4f AEMET).

## Acceptance criteria
- [ ] AC1 (Go): `integration.NewRegistry(list ...Integration)` accepts a valid fake manifest and returns an error naming the problem for each of: manifest `id` not matching `^[a-z][a-z0-9-]{1,30}$`; duplicate manifest id; `contract` ≠ 1; card `type` not `<id>.<name>` (`name` `^[a-z][a-z0-9-]{0,30}$`) or duplicated; `view` not `list`/`forecast`; `w`/`h` outside 1–4; a field with an invalid or duplicate `key`, an unknown `type`, `number` without both `min` ≤ `max`, `select` without 1–50 unique choices, `list` with `items` other than `text`/`url` or `maxItems` outside 1–50, `maxLength` outside 1–2048, a `default` of the wrong JSON type; any `labelKey`/`helpKey`/choice `labelKey` missing from `i18n.en` or `i18n.es`. `TTL` is clamped to [5 min, 24 h] (table test).
- [ ] AC2 (Go): `integration.ValidateOptions(fields, raw, path)` and `integration.CanonicalOptions(fields, raw)` pass every case in `internal/integration/testdata/fields-cases.json` (≥ 30 cases covering all six types: valid values, `required` (missing, empty string, empty list), `too_long`, `out_of_range`, non-integer numbers → `invalid_format`, `invalid_url` (non-http(s), no host, > 2048 → `too_long`), unknown choice → `invalid_format`, list `too_many` / `duplicate` / per-item errors at `….<key>[n]`, unknown key → `unknown_field`, non-object options → `invalid_format`). The canonical form has keys in field order and leaves absent optional fields absent; keys matched case-insensitively by `encoding/json` cannot survive (`{"URL":…}` for key `url` → `unknown_field`).
- [ ] AC3 (Go): schema version 7: `CurrentVersion` = 7, migration 6→7 is a no-op, a v6 fixture loads unchanged except `version`. `config.Load(dir, config.WithIntegrations(reg))` and `config.ValidateWith(doc, reg)` validate an integration card (`type` from the registry) with its fields at `boards[i].sections[j].cards[k].options…`, then with its `OptionsValidator` (only if the declarative checks passed), and store the canonical options. `config.Validate(doc)` and `config.Load(dir)` without a registry behave exactly as before (existing tests pass unchanged); an unregistered type is still `unknown_type`.
- [ ] AC4 (Go): card `variant` rules: link cards accept `compact`/`tile`; integration cards accept `compact` and, only if their spec has `stat: true`, `stat`; every other combination → `invalid_format` at `….cards[k].variant`. `PUT /api/config` with such a card → `422` with that detail.
- [ ] AC5 (Go): `GET /api/integrations` → `200` `{"contract":1,"integrations":[…]}` with each manifest as JSON (`id`, `version`, `contract`, `cards[]` with `type`, `labelKey`, `fields`, `view`, `stat`, `ttlSec`, `w`, `h`; `i18n`), integrations sorted by `id`, `Cache-Control: no-store`; `HEAD` allowed; other methods → `405` with `Allow: GET, HEAD`. With an empty registry → `{"contract":1,"integrations":[]}`.
- [ ] AC6 (Go): the route-table test lists `/api/integrations` as protected (method class); with a fake gate denying *read*, `GET /api/integrations` → `401 {"error":"unauthenticated"}`.
- [ ] AC7 (Go/lint): `builtin.All()` returns an empty slice and a unit test asserts `NewRegistry(builtin.All()...)` succeeds (this test guards every future built-in manifest). `cmd/navidock` builds the registry once and passes it to `config.Load` and `server.Options` (new field `Integrations`); a startup with an existing v6 `config.json` migrates it to v7. `.golangci.yml` enables `forbidigo` with the patterns of ADR 0018 scoped to `internal/integration/`; `make lint` passes.
- [ ] AC8: `go test -race ./...`, `make lint` and the existing Vitest/Playwright suites pass unchanged; no new Go module dependency.

## Design notes
- Files: `internal/integration/integration.go` (interfaces, `Manifest`, `CardSpec`, `Card`, `Env`, `Value`, `Error`, `Problem` — `Value`/`Env`/`Error` are declared now so the contract is complete, used from M4b), `fields.go` (field types, `ValidateOptions`, `CanonicalOptions`), `registry.go` (`NewRegistry`, `Lookup(cardType) (CardSpec, Integration, bool)`, `Manifests()` sorted), `builtin/builtin.go`.
- `CardSpec.TTL`, `W`, `H` are `json:"-"`; `CardSpec.MarshalJSON` (or a separate catalog DTO in `server`) emits `ttlSec`, `w`, `h`.
- `Field` JSON: `{"key","type","labelKey","helpKey"?,"required"?,"maxLength"?,"min"?,"max"?,"choices"?:[{"value","labelKey"}],"items"?,"maxItems"?,"default"?}`. `maxLength` defaults to 200 for `text`; `url` is always ≤ 2048. `number` is an integer: JSON numbers with a fraction or exponent that is not integral → `invalid_format`.
- Config: `cardTypes` stays the built-in map (`link`); `validator` gets an optional `*integration.Registry` consulted when the type is not built in. `marshal` uses `integration.CanonicalOptions` for integration cards. Problems from `integration` are converted to `config.Problem` (same codes, already full paths).
- The fake integration used by tests (`fake.counter`: `label` text required, `count` number 1–10 default 3, `mode` select `a|b`, `urls` list of url maxItems 3; `stat: true`) lives in `internal/integration/integrationtest` so config and server tests share it.
- `server.Options.Integrations *integration.Registry`; nil → empty catalog. Handler in `internal/server/integrations.go`.
- No frontend changes: unknown card types already render a placeholder, and no integration card can be created yet.

## Security considerations
- No outbound requests, no secrets, no new write route. The only new route is read-only and classified *read* (ADR 0018), so it follows "guests can view" (ADR 0013 Q1).
- The catalog exposes only what is compiled into the binary (manifests, translations); no user data.
- Strict validation extends to integration options (unknown fields refused, canonical re-encoding), so an import cannot smuggle extra keys into the stored file.
- Open questions Q1–Q6 (ADR 0019) are untouched; nothing here presumes their answers.

## Test strategy
- Go table tests: registry checks (AC1) with small manifest builders; field cases driven by `testdata/fields-cases.json` (`{"name","fields","options","problems":[{"path","code"}],"canonical"?}`), the same file M4c's Vitest suite will run; config tests with the `integrationtest` fake (v6 fixture in `internal/config/testdata/`, invalid variants, `OptionsValidator` problem); server tests through `server.New` with `httptest` for `/api/integrations` and the fake gate.
- No network, no fixtures from external services in this milestone.

## Risks / open questions
- Field-schema parity with TS is only proven in M4c; keeping the cases file the single source of truth limits drift.
- If M8 chooses a non-Go sandbox whose manifest needs fields this contract lacks, they are additive (ADR 0014 contract versioning).
- ADR numbers 0014–0019 may collide with ADRs added concurrently on other branches (e.g. M3d); renumber on merge if so.
