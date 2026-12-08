# M5e — Radarr & Lidarr

## Goal
A user adds a Radarr or a Lidarr connection (address + API key) and puts the same three cards M5d gave Sonarr on a board: the download **queue**, the **calendar** of upcoming movies or albums, and the **health** checks with their severity.

## Scope
- In:
  - `radarr` integration (API `/api/v3`): connection Test, cards `radarr.queue`, `radarr.calendar` (options `days`, `limit` and `release`), `radarr.health`.
  - `lidarr` integration (API `/api/v1`): connection Test, cards `lidarr.queue`, `lidarr.calendar` (options `days`, `limit`), `lidarr.health`.
  - `arr.QueueState`: Lidarr's extra tracked-download states (additive; Sonarr and Radarr never send them).
- Out (explicitly deferred): Prowlarr and Bazarr (M5f), artwork (#60, none for now), actions (search, remove from queue), album pages in Lidarr (links go to the artist, see Design notes), translated release-type words inside list items (no `list` field for it; see Design notes).

## Acceptance criteria
- [x] AC1: `arr.QueueState` maps Lidarr's `trackedDownloadState` `downloadFailed`, `downloadFailedPending` and `importFailed` to `error`; every existing `arr` and `sonarr` test passes unchanged.
- [ ] AC2: `radarr` and `lidarr` connections use `arr.Connection()` (`X-Api-Key`); `TestConnection` does one `GET <url>/api/v3/system/status` (Radarr) or `<url>/api/v1/system/status` (Lidarr), sub-path kept; a wrong key is `upstream_unauthorized`; with no saved key (or a key saved for another app) every card is `missing_secret` and sends no request.
- [ ] AC3: `radarr.health` and `lidarr.health` read `GET …/health` of their API root with the shared mapping (levels, `ok` left out, http/https `wikiUrl` links, stat = warnings + errors).
- [ ] AC4: `radarr.queue` reads `GET /api/v3/queue?page=1&pageSize=<limit>&includeMovie=true`: title `Movie title (year)` (the release title when Radarr does not know the movie), subtitle = quality name, progress/state/eta/summary from the shared mapping, link `<url>/movie/<titleSlug>` only when the slug matches `^[a-z0-9]+(-[a-z0-9]+)*$`; stat = `totalRecords`.
- [ ] AC5: `radarr.calendar` reads `GET /api/v3/calendar?start=<now>&end=<now+days>&unmonitored=false`; option `release` (`any` default, `cinemas`, `digital`, `physical`) picks which dates count; each movie is listed once, at its earliest counted date inside `[start, end)`, and left out when it has none; sorted by that date, cut to `limit`, title `Movie title (year)`, link as in AC4.
- [ ] AC6: `lidarr.queue` reads `GET /api/v1/queue?page=1&pageSize=<limit>&includeArtist=true&includeAlbum=true`: title = album title (the release title when the album is unknown), subtitle = artist name (record `artist`, else the album's `artist`), link `<url>/artist/<foreignArtistId>` only when the id is a lowercase MusicBrainz UUID; stat = `totalRecords`.
- [ ] AC7: `lidarr.calendar` reads `GET /api/v1/calendar?start=<now>&end=<now+days>&unmonitored=false&includeArtist=true`: title = album title, source = artist name, time = `releaseDate`, link to the artist as in AC6; albums without a release date or title are left out; sorted, cut to `limit`.
- [ ] AC8: Both are in `builtin.All()`; manifests valid (options `limit` 1–50 default 10, `days` 1–30 default 7, `release` choices); every label/help/choice key exists in en and es; TTLs queue 30 s, health 5 min, calendar 30 min; broken JSON or the wrong shape is `invalid_response`; what `Fetch` returns passes `CheckValue` unchanged.
- [ ] AC9: Playwright, against local fake Radarr and Lidarr servers: a Radarr connection added through the UI (Test works, the key is not in `/api/config`) and its queue card; calendar and health cards of both apps with their items, links and level markers; card names in Spanish; the fake servers only saw keyed GETs on their API root.

## Design notes
- ADR 0027 and ADR 0024 already decide the shapes. The `arr` helper is reused as it is (`arr.Client{API: arr.APIv3 | arr.APIv1}`, `TestStatus`, `Health`, `Queue`, `Calendar`, `ListValue`); the only helper change is AC1, a new `case` in `QueueState`. The packages follow `internal/integration/sonarr`.
- **Lidarr states** (Lidarr v1 OpenAPI `TrackedDownloadState`): `downloading, downloadFailed, downloadFailedPending, importBlocked, importPending, importing, importFailed, imported, ignored`; Sonarr and Radarr use `failed`/`failedPending` instead. The three Lidarr failure states map to `error`; the others are already known.
- **Radarr calendar dates.** A movie has up to three dates (`inCinemas`, `digitalRelease`, `physicalRelease`) and `/calendar` returns it when any of them falls inside the window. `list` items have no translatable field for the kind of date, and putting English words such as "Digital release" into the value would break the en/es rule, so the user picks which dates count with the `release` option (translated choices): `any` (default, like Radarr's own calendar), `cinemas`, `digital`, `physical`. Each movie appears once, at its earliest counted date inside `[start, end)` (no duplicate rows for one movie). The window check is done again here because Radarr returns the movie for any of its dates.
- **Links** (checked in the apps' web UI sources, `frontend/src/App/AppRoutes`):
  - Radarr: route `/movie/:titleSlug`; the details page finds the movie by `titleSlug`. Since Radarr v4 `titleSlug` is the TMDb id as text (`MovieResource.cs`: `TitleSlug = TmdbId.ToString()`); older versions used `title-tmdbid`. Both match `^[a-z0-9]+(-[a-z0-9]+)*$`; anything else gives no link.
  - Lidarr: route `/artist/:foreignArtistId` (and `/album/:foreignAlbumId`); Lidarr has no title slug, the id is a MusicBrainz UUID. Only `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$` gives a link. Items link to the artist (one page that lists the album), as the roadmap asks; album links can come later.
- Radarr's queue subtitle is the quality name (`quality.quality.name`), an upstream name such as `Bluray-1080p`, not a UI word. Lidarr's calendar `albumType` (`Album`, `EP`…) is an upstream English word and is not shown.
- Body cap and request rules are the helper's (4 MiB, GET, `Accept: application/json`).

## Test strategy
- Fixtures handcrafted from the official OpenAPI files: Radarr `src/Radarr.Api.V3/openapi.json` (`SystemResource`, `HealthResource`, `QueueResourcePagingResource`, `QueueResource`, `MovieResource`) and Lidarr `src/Lidarr.Api.V1/openapi.json` (`QueueResource`, `AlbumResource`, `ArtistResource`, `HealthResource`), under each package's `testdata/`, served by `httptest`. Fictional titles and made-up MusicBrainz ids; no real data, no secrets.
- Fetches through `integration.NewFetcher` with an in-memory `SecretSource` assert the `X-Api-Key` header on the server side.
- Playwright serves the same fixtures from local `node:http` servers; calendar dates are shifted to the requested `start` so the test does not depend on today's date.

## Security considerations
- Same as M5d: the key is a connection secret injected by the host as `X-Api-Key` (ADR 0023, ADR 0019), bound to its app's integration and origin (a Sonarr key is never sent by Radarr). Only `GET`; no user text in paths except the connection URL; links only from the connection URL plus a checked slug or UUID; `wikiUrl` passes the http/https check.
- No open security decision.

## Risks / open questions
- Lidarr's queue `status` is a free string in the OpenAPI file (no enum); the shared mapping lowercases it and leaves unknown values without a state.
- Radarr movies with dates only outside the window (returned by an older Radarr with a looser filter) are simply left out.
