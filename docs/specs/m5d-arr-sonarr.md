# M5d — \*arr base & Sonarr

## Goal
A user adds a Sonarr connection (address + API key) and puts three cards on a board: the download **queue** (progress bars), the **calendar** of upcoming episodes, and the **health** checks with their severity. The shared `internal/integration/arr` helper makes Radarr and Lidarr (M5e) mostly a manifest and a mapping.

## Scope
- In:
  - `level` on `list` items (ADR 0024): Go check, TS reader (shared cases), plugin `list` shape, accessible marker in the list renderer, `integration.level.*` texts.
  - `internal/integration/arr` (unregistered helper, ADR 0027): connection spec (`url`, `insecureTls`, `X-Api-Key` header secret) and its en/es texts, base URL (sub-path kept), GET with JSON + body cap, `system/status` test, health → `list` with `level`, paged queue → `progress`, calendar window.
  - `sonarr` integration: connection Test, cards `sonarr.queue` (`progress`, stat = items in the queue), `sonarr.calendar` (`list`, options `days` 1–30 default 7 and `limit` 1–50 default 10), `sonarr.health` (`list` with `level`, stat = warnings + errors).
- Out (explicitly deferred): Radarr and Lidarr (M5e), Prowlarr and Bazarr (M5f), artwork (#60, none for now), actions (search, remove from queue), the `counts` view (M5c).

## Acceptance criteria
- [x] AC1: `CheckValue("list")` keeps `level` `info`/`warning`/`error`, drops any other text (item kept) and refuses a non-text level (`invalid_value`); `readList` gives the same results on the shared cases in `internal/integration/testdata/list-cases.json`; a plugin `list` mapping may produce `level`.
- [ ] AC2: The list renderer draws a level marker before the title: a different shape per level with a translated label (`role="img"`, `aria-label` and `title` from `integration.level.*`, en + es), so the level is not told by colour alone.
- [ ] AC3: `arr` connection: the spec has a required `url` field, `insecureTls`, and the secret as header `X-Api-Key`; `TestConnection` does one `GET <url>/api/v3/system/status` (sub-path kept) with the host-injected key and accepts only a JSON object; 401 → `upstream_unauthorized`, other statuses → `upstream_status`, a non-object → `invalid_response`; with no saved key a fetch is `missing_secret` and sends no request.
- [ ] AC4: `sonarr.health` reads `GET /api/v3/health`: `notice` → `info`, `warning`, `error` (unknown types kept without a level), `ok` results left out, title = message, link = `wikiUrl` (http/https only); stat = number of warnings and errors.
- [ ] AC5: `sonarr.queue` reads one page, `GET /api/v3/queue?page=1&pageSize=<limit>&includeSeries=true&includeEpisode=true`: title `Series · S01E02` (release title when the series is unknown), subtitle = episode title, `progress = round(100·(size−sizeleft)/size)` when `size > 0`, state mapped as in ADR 0024 (errors before warnings before paused/queued/done/active), `eta` = `estimatedCompletionTime` only while active, `summary` = error and status messages, link to the series page by a checked slug; stat = `totalRecords`.
- [ ] AC6: `sonarr.calendar` reads `GET /api/v3/calendar?start=<now>&end=<now+days>&unmonitored=false&includeSeries=true` (RFC 3339 UTC): items sorted by `airDateUtc`, cut to `limit`, title = series title, source = `S01E02 · Episode title`, time = air time, link to the series page.
- [ ] AC7: Every request is a `GET` with `Accept: application/json`; bodies over the cap, broken JSON or the wrong shape are `invalid_response`; 429 → `upstream_rate_limited`; what `Fetch` returns passes `CheckValue` unchanged.
- [ ] AC8: `sonarr` is in `builtin.All()`; every label/help key exists in en and es; TTLs queue 30 s, health 5 min, calendar 30 min (ADR 0027).
- [ ] AC9: Playwright: against a local fake Sonarr, add a connection through the UI (Test works, the key is not in `/api/config`), show the three cards (queue progress and state, calendar items, health with level markers in en and es); the fake server only saw GETs with the key.

## Design notes
- ADR 0027 (one integration per app on a shared `arr` helper) and ADR 0024 (`progress`, `level`) already decide the shapes; this spec only fixes the details below, none of which needs a new ADR.
- `arr.Client{Env, Base, API}` with `API = "api/v3"` (Sonarr, Radarr) or `"api/v1"` (Lidarr). Shared pieces: `Connection()`, `ConnectionI18n(app, example)`, `BaseURL`, `TestStatus`, `Health`, `Queue(ctx, limit, query, describe)`, `Calendar(ctx, now, days, query)`. App-specific mapping (title/subtitle/link of a queue record, list item of a calendar entry) stays in the app package.
- Queue state mapping (first match wins): `status` `failed`, `trackedDownloadStatus` `error` or `trackedDownloadState` `failed`/`failedPending` → `error`; `status` `warning`/`downloadClientUnavailable`, `trackedDownloadStatus` `warning` or `trackedDownloadState` `importBlocked` → `warning`; `paused` → `paused`; `queued`/`delay` → `queued`; `completed` or `trackedDownloadState` `importPending`/`importing`/`imported` → `done`; `downloading` → `active`; anything else → no state.
- Calendar window: `[now, now + days·24 h)`; `start`/`end` sent in UTC. An episode without `airDateUtc` cannot be placed and is skipped.
- Body cap 4 MiB (a queue page of 50 or a 30-day calendar with embedded series stays well below it).
- Links: `<connection url>/series/<titleSlug>` only when the slug matches `^[a-z0-9]+(-[a-z0-9]+)*$`.
- UI: `LevelIcon.svelte` (info: circle with "i", warning: triangle, error: circle with a cross) before the list item title.

## Test strategy
- Fixtures handcrafted from the Sonarr v3 OpenAPI file (`src/Sonarr.Api.V3/openapi.json`: `SystemResource`, `HealthResource`, `QueueResourcePagingResource`, `EpisodeResource`, `SeriesResource`) under `internal/integration/arr/testdata` and `internal/integration/sonarr/testdata`, served by `httptest`. Fictional series names; no real data.
- Fetches through `integration.NewFetcher` with an in-memory `SecretSource` assert the `X-Api-Key` header on the server side.
- Playwright serves the same fixtures from a local `node:http` server.

## Security considerations
- The key is a connection secret injected by the host as `X-Api-Key` (ADR 0023, ADR 0019); the packages never see it. Same origin binding as every connection.
- Only `GET` requests; no user text in paths except the connection URL. Links built only from the connection URL plus a checked slug; `wikiUrl` passes the usual http/https check.
- No open security decision.

## Risks / open questions
- Sonarr v3 vs v4 differences: both serve `/api/v3` with these fields; v4 may omit `sizeleft` on some records (then no progress).
