# M8b — Plugins: live catalog & cards of missing plugins (server + UI states)

Design: [ADR 0021](../adr/0021-external-plugins-architecture.md) Decisions 4 and 5. Depends on M8a (`plugin.Package`, shared manifest checks). Depends on **no** maintainer answer (open questions in [M8a](m8a-plugin-package.md#open-questions-for-the-maintainer)): no plugin can be installed yet; this milestone only makes the host ready to change its catalog at run time and to keep cards whose plugin is absent.

## Goal
A config holding cards of plugins that are not installed loads, saves, exports and imports normally, and those cards show "plugin not installed" instead of breaking the dashboard. The integration catalog can be swapped at run time without a restart.

## Scope
- In: `integration.Catalog` (atomic current registry + generation); `config.Store`, `/api/integrations`, `/api/values` and the `Fetcher` read the catalog per call; config validation of external cards and the schema bump; fetch-time option validation; cache key with the integration version; error codes `not_installed`, `plugin_error`, `invalid_options` (Go + UI translations); `IntegrationCard` renders those states.
- Out: loading or installing plugins (M8c/M8d), the Plugins dialog (M8e).

## Acceptance criteria
- [x] AC1 *(independent)*: `integration.NewCatalog(reg)`; `Current()` returns the registry; `Swap(reg)` replaces it and increments `Generation()`; concurrent `Current`/`Swap` are race-free (`-race` test). `cmd/navidock` builds the catalog from the built-ins and passes it (not the registry) to `config.Load`, `server.Options` and `NewFetcher`.
- [x] AC2 *(independent)*: config validation: a card whose type matches `<id>.<name>` (ADR 0014 patterns), whose `id` is not a built-in id, is an external card: `options` must be a JSON object ≤ 8 KiB (`too_long` otherwise), re-encoded canonically; `variant` absent, `compact` or `stat` (else `invalid_format`); no option-level checks, **whether or not the plugin is installed**. Built-in card types keep strict validation; any other unknown type (not of the form `<id>.<name>`, or a built-in id with an unknown card name such as `news.nope`) stays `unknown_type`. Table tests.
- [x] AC3 *(independent)*: `config.CurrentVersion` bumped to the next version (v7 files load unchanged, no migration step needed beyond the version number) and `SCHEMA_VERSION` in `web/e2e/helpers.ts` bumped with it; a v7 fixture with only built-in cards loads and saves as the new version.
- [x] AC4 *(independent)*: swapping the catalog never invalidates the stored config: a store with external cards loads with an empty catalog, then with a catalog containing that plugin, then empty again, and `GET`/`PUT /api/config` keep working at each step.
- [ ] AC5 *(independent)*: `GET /api/values` for an external card whose plugin id is not in the current catalog returns `error.code = "not_installed"` without fetching; if the catalog reports the id as failed to load (`Catalog` carries a `broken map[id]code`), `plugin_error`; if installed but the stored options fail the card's field schema, `invalid_options` with no fetch.
- [x] AC6 *(independent)*: the `Fetcher` cache key includes the integration's `Manifest.Version`: after a swap to a registry with the same card type at a new version, the next request fetches again instead of serving the old value; when `Catalog.Generation()` changes, the values handler rebuilds its card index and calls `Retain` (test with the fake integration).
- [x] AC7 *(independent)*: `GET /api/integrations` serves `Current()` at request time (test: swap, then the response lists the new manifest).
- [ ] AC8 *(independent)*: UI: `IntegrationCard` shows translated messages for `not_installed` ("Plugin “{id}” is not installed"), `plugin_error` and `invalid_options` ("Edit this card"); the edit form of an external card whose type is not in the catalog shows the type and a read-only JSON view of its options instead of a `SchemaForm`, and the card can still be moved or deleted. `en` + `es` keys. Vitest + Playwright with intercepted `/api/integrations` and `/api/values`.

## Design notes
- `Catalog` lives in `internal/integration` (leaf package); `Registry` stays immutable. `NewFetcher`, `config.WithIntegrations` and `server.Options.Integrations` change type from `*Registry` to `*Catalog` (a `Catalog` wrapping `nil` is empty, as a nil `*Registry` is today).
- Option validation at fetch time reuses `integration.CheckOptions(spec, raw)` (the same field checks config runs for built-ins), called by the values handler before `Fetcher.Start`.
- Built-in ids are known from the built-in registry passed to the config package once (`config.WithBuiltinIDs` or derived from the catalog built at start, which always contains the built-ins).

## Security considerations
- External cards are inert data until a plugin is installed: no fetch happens for `not_installed`/`plugin_error`/`invalid_options`.
- The 8 KiB cap bounds config growth from external cards; options are never sent anywhere until validated by the installed plugin's schema.
- No new route; no access-class change.

## Test strategy
Go table tests for validation; catalog swap tests with `integrationtest` fakes and `-race`; server tests via `server.New`; Vitest for the card states; Playwright with intercepted APIs (no backend plugin needed).

## Risks / open questions
- Accepting `<id>.<name>` types makes typos in hand-edited configs show as "not installed" rather than `unknown_type`; accepted in ADR 0021.
- M4d is also planned to bump the schema; whichever lands first takes the next number, the other the one after (each with its own e2e bump).
