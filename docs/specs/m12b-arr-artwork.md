# M12b — Artwork: \*arr posters, wanted counts & disk space

Design: [ADR 0064](../adr/0064-posters-view-and-artwork.md) (Decisions 3, 4, 5, 8). Security answers used: [ADR 0061](../adr/0061-m11-m14-security-decisions.md) Q4 = A (artwork through the image route, signed-in users only, guests without covers) and Q5 = A (\*arr posters only from the \*arr server's own `MediaCover` files, same connection and key; remote TMDB/TVDB/fanart addresses are never fetched). Builds on M12a (artwork cache, guest rewrite, `progress` item covers) and M5d/M5e ([ADR 0027](../adr/0027-arr-integrations.md), shared `arr` helper).

## Goal
A signed-in user sees posters on Sonarr, Radarr and Lidarr queue and calendar rows, a "wanted" card with the number of missing and cutoff-unmet items, and a "disk space" card with how full each root folder is.

## Scope
- In: optional `shape` on `list` items (Go, TS, shared cases, `ListView`); covers on `<app>.queue` and `<app>.calendar` behind a `covers` option; an `Imager` + `ArtworkImager` per app on `MediaCover`; `arr.Client.Wanted` and `<app>.wanted` (`counts`); `arr.Client.DiskSpace` and `<app>.disk` (`status`); `sonarr`, `radarr`, `lidarr` 1.1.0; i18n `en`/`es`; `docs/user/integrations/{sonarr,radarr,lidarr}.md`.
- Out: Prowlarr and Bazarr (no covers, no root folders); artist images in Lidarr (album covers only); fanart, banners and any remote image URL; a merged "upcoming" card (M12c); queue actions.

## Acceptance criteria
- [x] AC1 — `list` items gain optional `shape` (`poster` | `square` | `wide`; anything else dropped), Go `checkList` + TS `readList` + new rows in `list-cases.json`; existing cases and the plugin `list` shape unchanged (the views gallery fixture and test pass untouched). `ListView`: with a card image reference, `poster` → 2.5 × 3.75 rem cover, `square` → 2.5 rem, `wide` or none → today's 96×54 thumbnail; the narrow-card rule still hides covers.
- [x] AC2 — `covers` boolean option (default true) on `sonarr|radarr|lidarr.queue` and `.calendar`; `arr.Description` and calendar mapping carry an optional image target and shape. On: Sonarr items → `card-image:series-<seriesId>` poster; Radarr → `card-image:movie-<movieId>` (queue) or `movie-<id>` (calendar movie) poster; Lidarr → `card-image:album-<albumId>` (queue) or `album-<id>` (calendar album) square. An id that is not a positive integer below 10^10 gives no image. Off: the value has no `image` key. Saved cards without the option behave as on. Existing fixtures produce the same titles, subtitles, links, states and times as before.
- [x] AC3 — Sonarr `Imager` + `ArtworkImager`: `ImageTargets` returns only `series-<id>` targets referenced in the last value of a queue or calendar card (nil for health, wanted, disk); `ImageURL` = `{base}/api/v3/mediacover/{id}/poster-500.jpg` (URL Base kept); every target is artwork. Through `Fetcher.Image` with an `httptest` Sonarr: unreferenced target → `not_found`, no request; referenced → one `GET` with the host-injected `X-Api-Key`, bytes served; repeated within the hour → no request.
- [x] AC4 — Radarr (`{base}/api/v3/mediacover/{id}/poster-500.jpg`, `movie-<id>`) and Lidarr (`{base}/api/v1/mediacover/album/{id}/cover-500.jpg`, `album-<id>`) imagers with the AC3 behaviour; a target of one app's form is refused by another app's imager (`series-1` on Radarr → `not_found`).
- [x] AC5 — Remote artwork is never used (Q5 = A): fixtures carry `images[]` with `remoteUrl` and `url` pointing at a second `httptest` server; after fetching every card and serving every image, that server received **zero** requests and no value contains its address or any `images[].url`.
- [x] AC6 — `<app>.wanted` (view `counts`, stat = missing count, TTL 10 min, 2×1): `GET {api}/wanted/missing?page=1&pageSize=1&monitored=true` and `{api}/wanted/cutoff?page=1&pageSize=1&monitored=true`; items `{labelKey: "missing", value}` and `{labelKey: "cutoffUnmet", value}` from `totalRecords`, linked to `{base}/wanted/missing` and `{base}/wanted/cutoffunmet`. Missing or negative `totalRecords` → `invalid_response`; a `401` on either → `upstream_unauthorized`. Only `GET`.
- [x] AC7 — `<app>.disk` (view `status`, no stat, TTL 10 min): one row per root folder from `{api}/rootfolder`, name = Lidarr `name` when set else `path`, `usage` = `{used: total − free, total}`; when a folder has no `totalSpace` (Radarr) `{api}/diskspace` is read once and the mount with the longest path prefix (separator-aware `/` and `\`, case-insensitive drive letters) gives the total; state `error` when `accessible` is false, `warning` when free < 10 % of total, else `ok`; a folder without a usable total keeps its state without usage; no root folders → empty `items`. `diskspace` is not requested when every folder has a total.
- [x] AC8 — UI and e2e: Playwright with intercepted APIs shows posters on a Sonarr queue (`progress`) and calendar (`list`, poster shape), a square Lidarr cover, a wanted card with two localised numbers and a disk card with usage bars and a warning row; a guest-shaped value shows rows without covers and no request to `/api/cards/*/image`. `ui-verifier` checks light and dark. New texts `en`/`es`, none hard-coded.
- [x] AC9 — `sonarr`, `radarr`, `lidarr` at 1.1.0; their user pages document covers, wanted and disk (and that guests see no covers); Go/TS tests, lint, build and docs checks pass; initial JS gzip size reported (expected unchanged: all UI code is in the lazy chunk).

## Design notes
- `arr` helper: `Description` gains `Image, Shape string`; `ListItem`/`ProgressItem` gain `Image`, `Shape` (`omitempty`); `Client.Wanted(ctx) (missing, cutoff int64, err)`; `Client.DiskSpace(ctx) (StatusData, error)`; a shared `arr.ImageTargets(last, prefix)` that collects `card-image:<prefix>-<n>` references from `items[].image` and an `arr.MediaCoverURL(base, api, segments…)` builder, so each app's imager is a few lines.
- Labels: `missing` ("Missing" / "Faltan"), `cutoffUnmet` ("Cutoff unmet" / "Calidad por mejorar"); card names "Sonarr: wanted", "Sonarr: disk space", etc.
- Wanted links use the apps' own Wanted pages; if an app's frontend has no such route the link is left out (verify against the app's frontend routes while implementing; record it below).

## Security considerations
- Q5 = A: image URLs are built from the connection base, the API root and a numeric id only; `MediaCover` `url`/`remoteUrl` fields are never read into a value or a request (AC5). The API key is host-injected only to the bound origin (ADR 0023); the image fetch keeps every ADR 0047 check.
- Q4 = A: guests get no `card-image:` references (M12a rewrite); the route stays write class.
- Root folder paths are shown as text to whoever sees the card; guests get the ADR 0050 text rewrite (connection host and LAN IPv4 masked, e.g. in UNC paths). No new secret, route, destination or CSP change. PR gets the `security-reviewer` pass.

## Test strategy
- Fixtures from the Sonarr v3, Radarr v3 and Lidarr v1 OpenAPI files (`QueueResource` with `seriesId`/`movieId`/`albumId`, calendar `EpisodeResource`/`MovieResource`/`AlbumResource` with `images[]`, `EpisodeResourcePagingResource`/`MovieResourcePagingResource`/`AlbumResourcePagingResource` with `totalRecords`, `RootFolderResource` with and without `totalSpace`, `DiskSpaceResource` lists with Docker noise mounts) in each app's `testdata/` and `internal/integration/arr/testdata/`.
- `httptest` upstreams asserting method, path, query and `X-Api-Key`; a second `httptest` "remote" server for AC5; tiny valid JPEG bytes; fake clock.
- Shared `list-cases.json` rows run by Go and Vitest; Playwright with intercepted routes. No network.

## Risks / open questions
- None open for the maintainer.
- If an app has no `poster-500.jpg` / `cover-500.jpg` copy it may answer with the original or `404`; the item then shows no cover (2 MiB limit, placeholder). Fixtures cover both answers.
- Size: ~1000–1300 changed lines (three apps, mostly manifest + fixtures).

## Decisions taken while implementing
- `arr.Description` and `arr.ListItem`/`ProgressItem` carry the full `card-image:<prefix>-<id>` reference (built by `arr.CardImage`, which reads the id as raw JSON text, so `1.5`, `"7"`, `1e3`, `0` and ids of 10 digits or more give no image). `CalendarItems` keeps its signature and always sets the image; each app's `Fetch` strips it with `arr.StripListCovers` when `covers` is off (`arrupcoming` copies only title, link, source and time, so it never carries a cover).
- Wanted links: `{base}/wanted/missing` and `{base}/wanted/cutoffunmet`. Checked in the frontend routes of Radarr and Lidarr (`AppRoutes`, GitHub `develop`); Sonarr uses the same paths. No link is left out.
- `arr.Client.WantedValue` builds the whole `counts` value (`Wanted` returns the two numbers). Root folders without a path and without a name are skipped; `accessible` absent counts as accessible; a free value above the total gives no usage. An error from `diskspace` (only read when a folder lacks a total) fails the card with that error.
- `wanted` is 2x1 and `disk` 2x2 by default (the spec gave only the wanted size).
- Light and dark were checked in Playwright on a board with the queue, calendar, wanted and disk cards, at 1440 px and at 390 px (one column): covers keep their sizes (2.5 rem wide, 2:3 and 1:1), text and bars are legible in both themes, no console errors. A 4-wide queue with a poster scrolls inside its card (2 rows high), which is the existing overflow behaviour; the default 2-wide size hides covers.
- A `shape` is kept only on `card-image:` references (Go `checkList` and the TS reader); a thumbnail or remote picture keeps the default frame.
- Fixtures: `testdata/` of each app plus `arr/testdata/`; `REMOTE_BASE` in them is replaced by the second `httptest` server's address (AC5), which fails the test if it is ever asked.
