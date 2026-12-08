# M5c — Media: Jellyfin libraries & `counts` view

Design: [ADR 0024](../adr/0024-media-views.md) (`counts` view: named numbers, `label` is user data or `labelKey` a manifest i18n key, `Intl.NumberFormat`, plugin shape), [ADR 0025](../adr/0025-jellyfin-integration.md) (Decision 2: `GET /Library/MediaFolders` + one `GET /Items?parentId=…&limit=0` count per library, API key only, no user), [ADR 0017](../adr/0017-integration-values-and-stat-variant.md) (value contract). Depends on M5a (connection, `get`) and M5b.

## Goal
A user adds a "Jellyfin: libraries" card and sees how many movies, shows, albums… each of their Jellyfin libraries holds, as large numbers in their own language's number format, labelled with the names they gave the libraries.

## Scope
- In: `counts` view (Go check, `Manifest.View`, shared cases file, TS reader, Svelte renderer, one-row and list-section rendering, plugin runtime shape); `labelKey` checked against the card's own manifest texts; `jellyfin.libraries` card; `en`/`es` texts; fixtures; Playwright flow; README; `new-integration` skill.
- Out: links into the libraries (the Jellyfin web client's library routes differ by version and library type; the item link of M5a opens an item, not a library), a total in a `stat` (counts of different kinds do not add up), per-user library visibility (ADR 0025 Decision 2: server-wide), episode/song counts as a second number per library, list `level` (M5d).

## Acceptance criteria
- [x] AC1: `integration.CheckValue("counts", …)` accepts `{items: [...]}`: 0–20 items (more are cut); `value` an integer 0 – 2^53−1, anything else (missing, fraction, negative, too big, not a number) → `invalid_value`; exactly one of `label` (plain text, ≤ 100 runes) or `labelKey`: both → `invalid_value`, neither (or a label that is empty after cleaning) → the item is skipped; `url` as `list` (else dropped); unknown keys or no `items` array → `invalid_value`. `Manifest.View` accepts `counts`. Cases live in `internal/integration/testdata/counts-cases.json`, run by Go and Vitest (`readCounts`).
- [x] AC2: a `labelKey` item is kept only when the key is in the card's own manifest `en` texts: the fetcher checks values with `CheckValueWith(view, stat, v, manifest.I18n["en"])`; plain `CheckValue` knows no keys and drops every `labelKey` item. The shared cases carry the known keys. The TS reader drops keys the catalog manifest does not have.
- [x] AC3: the plugin runtime maps `counts` (array `items`, max 20; `value` required, as integer; `label`, `labelKey`, `url` text) and a handcrafted response maps to a value that passes the check; a plugin's `labelKey` refers to the plugin manifest's texts. Plugins may declare `view: "counts"`.
- [x] AC4 (UI): the `counts` renderer shows a wrapping grid, one cell per item: the number formatted with `Intl.NumberFormat` in the UI locale (compact above 99,999 with the full number for screen readers and as a tooltip), the label below (`labelKey` resolved with `integrationText`; link when `url`). Markup is a description list (`dt` label, `dd` number); no hard-coded strings (en + es); light/dark through theme variables; one-row cells show the first label and number; an empty list shows the empty text. — *In a card narrower than 15rem (the default 2×2 at most widths) each item is one row, label left and number right, so several items fit and numbers are never cut (CSS container query); Playwright covers both layouts, light and dark were checked on screenshots; the one-row cell and the empty text are checked by svelte-check only.*
- [x] AC5: manifest card `jellyfin.libraries` (label "Jellyfin: libraries"): field `connection` (required); view `counts`, `stat: false`, TTL 30 min, size 2×2, help text that it shows the whole server; manifest version `1.2.0`; every key in `en` and `es`.
- [x] AC6: requests: `GET {base}/Library/MediaFolders?isHidden=false`, then for each of the first 20 named libraries `GET {base}/Items?parentId={Id}&recursive=true&limit=0&enableTotalRecordCount=true` plus `includeItemTypes` by `CollectionType` (`movies` → `Movie`, `tvshows` → `Series`, `music` → `MusicAlbum`, `musicvideos` → `MusicVideo`, `books` → `Book,AudioBook`, `boxsets` → `BoxSet`, `photos` → `Photo`, `homevideos` → `Video,Photo`) or `isFolder=false` for any other or no type; sub-path kept; at most 2 count requests at a time; all `GET` with `Accept: application/json`, asserted by the `httptest` handler with the injected key.
- [x] AC7: mapping: one item per library in upstream order, `label` = the library `Name` (libraries without a name or without a valid `Id` are skipped), `value` = `TotalRecordCount`; no `labelKey`, no `url`, no stat; the value passes `CheckValue("counts", false, …)` unchanged. No libraries → `{"items":[]}` with no count request.
- [x] AC8: errors: `/Library/MediaFolders` as M5a (401/403 → `upstream_unauthorized`, 404/500 → `upstream_status`, non-JSON, no `Items` array, body over 1 MiB → `invalid_response`). Count requests: a library whose count fails (status, transport, body without an integer `TotalRecordCount`) is left out and the rest are shown; when every count fails, the first library's error is returned. A cancelled fetch stops starting requests.
- [x] AC9 (Playwright): against a local upstream started in the test file: add a Jellyfin connection and a "Jellyfin: libraries" card; the card shows the library names and their counts formatted for `en-US` (`12,345`), and in an `es-ES` browser (`12.345`, Spanish card title); at the default size no cell is wider than the card; every upstream request is a `GET` with the injected key.

## Design notes
- `counts` Go check in `value.go` next to `checkStatus`; `CheckValue` becomes a wrapper of `CheckValueWith(..., nil)`; the fetcher passes the card's manifest `en` texts (built-ins and plugins alike).
- TS: `web/src/lib/integrations/counts.ts` (`readCounts(data, hasKey)`, `formatCount`), `CountsView.svelte`; `IntegrationCard` dispatches on `view` like the other views.
- Jellyfin: `libraries.go` with the folder/count structs (`BaseItemDtoQueryResult.Items[].{Name, Id, CollectionType}`, `TotalRecordCount`), a 2-slot semaphore and a `sync.WaitGroup`; counts are kept in library order whatever order the answers come in.
- Per-library failures are skipped rather than failing the card: one broken library (deleted while fetching, a 500 on a huge library) should not hide the others; the whole card fails only when nothing could be counted, so a bad key still shows as `upstream_unauthorized`.

## Security considerations
- Only `GET` (asserted in Go tests and Playwright); the key is host-injected as in M5a; no change to the injector, outbound rules or secrets.
- Request count is bounded: 1 + at most 20 per fetch, at most 2 in flight, every 30 min per card.
- Library ids go into the query only after the M5a id check (32 hex digits or a UUID) and are query-escaped.
- Labels are the user's own library names, plain text, cut to 100 runes; `labelKey` can only name texts of the card's own manifest, so a value cannot pull another integration's or the host's strings.

## Test strategy
- Fixtures in `internal/integration/jellyfin/testdata/`, handcrafted from the Jellyfin OpenAPI 12.4.0 document (operations `GetMediaFolders` and `GetItems`; schemas `BaseItemDtoQueryResult`, `BaseItemDto`, `CollectionType`): `media-folders.json` (movies, shows, music, a mixed library without `CollectionType`, books, a library without a name, one with a malformed id), `media-folders-empty.json`, and count answers built per `parentId` by the test server. Fictional names only.
- Go table tests through `httptest` and the `Fetcher` (no network); a concurrency probe asserts at most 2 count requests in flight.
- Vitest: shared counts cases, number formatting in `en`/`es`.
- Playwright: local `node:http` upstream.

## Risks / open questions
- All requests of one fetch share the fetcher's 20 s deadline: with 20 libraries (10 rounds of 2) each count must answer in about 2 s, else the card shows a timeout. `limit=0` counts are index queries and usually fast.
- `includeItemTypes` per library type is a choice (a TV library counts shows, not episodes; a music library counts albums); users may prefer other units. An option can be added later without changing the view.

## Verification
Done locally (Windows): `go test ./...` (1530 passed; CI runs `-race`), golangci-lint v2.15.0 (0 issues), prettier, eslint, svelte-check (0 errors), Vitest (560 passed), `npm run build`, full Playwright (155 passed). Initial JS 62.1 kB gzip (only the `counts` entry of the view list is in it); the counts reader and renderer live in the existing lazy Dashboard chunk (9.0 kB gzip), no new chunk.
