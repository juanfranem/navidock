# 0064 — The `posters` view and artwork from Jellyfin and the \*arr apps

Status: accepted (design for M12a and M12b). Security answers: [ADR 0061](0061-m11-m14-security-decisions.md) Q4 = A (artwork through the image route as it is, signed-in users only, everyone while login is off; guests see the same cards without covers) and Q5 = A (\*arr posters only from the \*arr server's own `MediaCover` files, same connection and key; TMDB, TVDB and fanart addresses are never fetched). This ADR does not reopen them. It builds on [ADR 0047](0047-card-images.md) (image route, `Imager`, `card-image:` references) and amends [ADR 0050](0050-guest-value-links.md) (guests).

## Context
M12a and M12b put covers on media cards: a grid of covers for "recently added", a cover beside what is playing, posters on \*arr queue and calendar rows. ADR 0047 already gives everything an image needs: a built-in `Imager` names the targets of a card, the host fetches through the connection with the secret, checks magic bytes and size, and serves the bytes at `GET /api/cards/{cardId}/image?target=` to signed-in users only. What it does not have:

- **a view whose items are covers**: `list` thumbnails are 96×54 (16:9, made for YouTube and Frigate) and crop a 2:3 poster to a strip;
- **covers on `progress` items** and **non-16:9 thumbnails on `list` items**;
- **a cache that suits artwork**: entries live 5 s and at most 32 exist (made for camera snapshots). A board with two poster cards of 20 covers would refetch 40 images every few seconds and push camera images out (`busy`);
- **what guests get**: with login on, the route answers guests `401`, so a guest would get 20 broken images per card.

Upstream facts (primary sources):

- **Jellyfin** (OpenAPI 12.4.0, [api.jellyfin.org](https://api.jellyfin.org/)): `GET /Items/{itemId}/Images/{imageType}` with `maxWidth`, `maxHeight`, `fillWidth`, `fillHeight`, `quality` (0–100, default 90), `format`, `tag`; answers `image/*`; the server resizes and caches. `BaseItemDto` carries `ImageTags` (`{"Primary": tag}`), `SeriesId` + `SeriesPrimaryImageTag` (episodes), `AlbumId` + `AlbumPrimaryImageTag` (tracks); `GET /Items` takes `enableImageTypes` and `imageTypeLimit`.
- **Sonarr, Radarr** ([Sonarr v3 OpenAPI](https://github.com/Sonarr/Sonarr/blob/develop/src/Sonarr.Api.V3/openapi.json), [Radarr v3 OpenAPI](https://github.com/Radarr/Radarr/blob/develop/src/Radarr.Api.V3/openapi.json)): `GET /api/v3/mediacover/{seriesId|movieId}/{filename}`, behind the API key like every `/api` route. The apps keep the poster as `poster.jpg` plus smaller copies (`poster-500.jpg`, `poster-250.jpg`). `MediaCover` resources carry `coverType` (`poster`, `banner`, `fanart`, …), `url` (a local `/MediaCover/...` path) and `remoteUrl` (TMDB/TVDB). Queue records carry `seriesId` / `movieId`; Sonarr calendar entries `seriesId`, Radarr calendar entries are movies (`id`).
- **Lidarr** ([v1 OpenAPI](https://github.com/Lidarr/Lidarr/blob/develop/src/Lidarr.Api.V1/openapi.json)): `GET /api/v1/mediacover/album/{albumId}/{filename}` and `…/artist/{artistId}/{filename}`; album covers are `cover` type (square). Queue records carry `albumId`; calendar entries are albums (`id`).
- **Wanted and disk** (same OpenAPI files): `GET …/wanted/missing` and `…/wanted/cutoff` are paged (`page`, `pageSize`, `monitored`) and return `totalRecords`; `GET …/rootfolder` returns `path`, `accessible`, `freeSpace` and, except in Radarr, `totalSpace` (Lidarr also `name`); `GET …/diskspace` returns every mount with `path`, `label`, `freeSpace`, `totalSpace`.

Prior art: Homarr's and Dashy's media widgets show a horizontal strip or grid of posters from the media server; Jellyfin's own home screen uses 2:3 posters for movies and series and square covers for music.

## Decision 1 — The `posters` view
```json
{ "items": [
  { "title": "Dune: Part Two", "subtitle": "2024", "time": "2026-12-07T21:30:00Z",
    "url": "https://media.example.com/web/#/details?id=…", "image": "card-image:4f1c…", "shape": "poster" },
  { "title": "Random Access Memories", "subtitle": "Daft Punk", "image": "card-image:9a0b…", "shape": "square" }
] }
```
- `items`: required, **0–24** kept (extra cut). An item without a `title` (1–300 after cleaning) is skipped.
- `subtitle` ≤ 300, `time` RFC 3339 (shown relative, "3 days ago"), `url` with the `list` rules (http/https, no userinfo; dropped for guests when it points at the connection, ADR 0050).
- `image`: **only** a card image reference `card-image:<target>` (`CardImagePattern`); the YouTube form of `list` is not accepted, so a `posters` value never makes a browser contact another host. Anything else is dropped (the item stays, with a placeholder).
- `shape`: `poster` (2:3) or `square` (1:1); anything else, or absent, is `poster`. Per item, because one Jellyfin "latest" card mixes movies (posters) and albums (square covers). Tiles have one width; the image box takes the item's shape, the grid aligns rows to the top.
- No `badge` and no `progress`: free-text badges cannot be translated, and no M12–M14 card needs a bar on a poster (playing items use `progress` with a cover, Decision 3). Both can be added later without breaking values.
- No stat by default; a card type may set `stat` as with any view. One-row cells show the first item's title (as `list`).
- Same contract on both sides: Go `checkPosters`, TS `readPosters`, shared cases `internal/integration/testdata/posters-cases.json`.

**Rendering.** A wrapping grid (`repeat(auto-fill, minmax(6.5rem, 1fr))`) inside the card's scroll area. Each tile: the image box (`aspect-ratio: 2 / 3` or `1`, `object-fit: cover`), then the title (2 lines), then the subtitle and relative time (1 line each, muted). The whole tile is the link when there is a `url`. `<img alt="" loading="lazy" decoding="async">` with `width`/`height` set from the shape so nothing jumps; the title next to it is the accessible name, so the image is decorative. Items are keyed by target (or title and index), so a refetch that reorders items does not reload covers that stay.

**No image** (guest, item without artwork, load failure): the same box, filled with `var(--border)`, showing the title clamped to 4 lines; tiles keep their size, so a guest's grid looks like a signed-in user's without the pictures. On a load error the UI retries **once** after 2 s with `&v=1` (covers a `503 busy` or a queued fetch that timed out), then keeps the placeholder until the value changes.

## Decision 2 — Who may use `posters`: built-ins only
Plugins have no `Imager` (ADR 0047 Decision 1), so a plugin `posters` card would only ever show placeholders: a `list` does that job better. `posters` gets **no plugin shape** in `internal/plugin/mapping.go`; `pluginViews()` already filters on shapes, so the views gallery (`internal/plugin/views_doc_test.go`, `docs/plugins/views.md`, `web/screenshots/fixtures/views/`) needs no section, picture or fixture for it. `Manifest.View` accepts `posters` for built-ins; the plugin manifest check refuses it like any view without a shape. `docs/plugins/views.md` gains one sentence: `image` and `posters` are for built-in integrations only, because they show images NaviDock fetches. If plugins ever get images, the shape is added then.

## Decision 3 — Covers on `progress` and `list` items
- **`progress` items** (M12a) gain optional `image` (card image reference only, as `posters`) and `shape` (`poster` | `square`, default `poster`). The row gets a 2.5 rem wide cover on the left (`aspect-ratio` from the shape); without an image the row is exactly as today (no placeholder: progress rows are text-first). Go checker, TS reader and `progress-cases.json` change together. The plugin `progress` shape does **not** gain `image`.
- **`list` items** (M12b) gain optional `shape` (`poster` | `square` | `wide`). It only matters with a card image reference: `wide` (the default, so Frigate and YouTube rows are unchanged) is today's 96×54 thumbnail; `poster` is 2.5 × 3.75 rem, `square` 2.5 rem. The plugin `list` shape does not gain it (plugins have no images), so the gallery fixture does not change.

## Decision 4 — How existing cards opt in
A card type has one view (`CardSpec.View`); the UI and `CheckValue` read it from the spec. Options:

1. **A display option that changes the view** of `jellyfin.latest` (list or posters). One card in the picker, but the view would depend on options: a change to `CardSpec`, `CheckValue`, the TS dispatcher and the plugin contract, for one card.
2. **Switch `jellyfin.latest` to `posters`.** Every existing 2×2 text list becomes a grid of covers on upgrade, and guests' boards become grids of grey boxes.
3. **A new card type for the grid; covers added to existing cards behind a card option.** *Chosen.*

So:
- **`jellyfin.latest-posters`** (new, view `posters`, "Jellyfin: recently added (covers)"): the same options and request as `jellyfin.latest` (`kind`, `limit` 1–20, default 12), TTL 10 min, 4×2. `jellyfin.latest` stays a text list, unchanged.
- **`jellyfin.now-playing`**: new boolean option `covers` (default **on**) puts a cover on each `progress` item.
- **`sonarr|radarr|lidarr.queue`** and **`…calendar`** (M12b): the same `covers` option (default on) puts posters on their `progress` and `list` items.
- With `covers` off the value carries no image reference at all, so nothing is ever requested. Saved cards without the option get the default; the option is part of the cache key like any option.

## Decision 5 — Targets and upstream URLs
Targets follow ADR 0047: `ImageTargets(card, last)` returns only the targets referenced by `card-image:` in the card's **last fetched value** (items of `posters`, `progress` or `list`), each re-checked against the integration's own pattern; anything else is `404` with no request. `ImageURL` builds the address from the connection's base URL (sub-path kept) and the checked target only: the browser never names a path, and no address the upstream reports (Jellyfin image URLs, \*arr `url` / `remoteUrl`) is ever used.

| Integration | Target | Upstream URL | Shape |
|---|---|---|---|
| Jellyfin | image owner id, 32 lowercase hex digits (UUIDs normalised): the item for movies and albums, `SeriesId` for episodes, `AlbumId` for tracks; only when the matching image tag is present | `{base}/Items/{id}/Images/Primary?maxHeight=360&quality=85` | movie, episode (series poster): `poster`; album, track: `square` |
| Sonarr | `series-<id>` (`seriesId`, `^[1-9][0-9]{0,9}$`) | `{base}/api/v3/mediacover/{id}/poster-500.jpg` | `poster` |
| Radarr | `movie-<id>` (`movieId` or the calendar movie's `id`) | `{base}/api/v3/mediacover/{id}/poster-500.jpg` | `poster` |
| Lidarr | `album-<id>` (`albumId` or the calendar album's `id`) | `{base}/api/v1/mediacover/album/{id}/cover-500.jpg` | `square` |

- **Sizes, never originals.** Jellyfin resizes to at most 360 px tall (a 6.5 rem tile at device pixel ratio 2 is about 210 × 315 px) at quality 85: typically 20–45 kB. The \*arr apps keep resized copies of each poster; the 500 px copy is the one sharp enough at ratio 2 (≈ 40–80 kB). No `format` is forced: the `Accept` header of ADR 0047 already limits answers to JPEG, PNG and WebP, and anything else is `unsupported_image`.
- If an app answers with its full-size original instead (for example when the resized copy is missing), the 2 MiB limit still applies; above it the item shows its placeholder.
- One URL per target, whatever the view: a now-playing cover and the same item's grid cover share one cache entry.
- Headers are unchanged: the host injects the connection secret only to the bound origin (the Jellyfin image endpoint needs no key, but sending it is harmless and keeps one code path); redirects are not followed.

## Decision 6 — Caching artwork
Artwork for a given target does not change in an hour; camera snapshots change every second. Options:

1. **Keep 5 s for everything.** Every poll and every reload refetches all covers; posters starve cameras of the 32 entries.
2. **Let the browser cache** (`Cache-Control: private, max-age=…`). Cheapest, but images would stay on disk in shared browsers after sign-out, and ADR 0047 fixed `no-store`; changing it is a security question for no real gain on a LAN.
3. **A longer server-side cache for targets the imager marks as artwork, with its own caps.** *Chosen.*

```go
// ArtworkImager is optionally implemented by an Imager whose targets include
// artwork: images that do not change for a given target (posters, covers).
// The host caches those longer and apart from other images.
type ArtworkImager interface {
	// ArtworkTarget reports whether target of card is artwork. Pure.
	ArtworkTarget(card Card, target string) bool
}
```
- Artwork entries: a successful image is kept **1 hour**; a failure only **30 s** (a fetch that timed out behind a queue must not leave a grey box for an hour).
- Their own caps, so artwork can never make a camera `busy` or evict it: at most **96** artwork entries and **4 MiB** of artwork bytes; on insert, expired entries go, then the least recently served ones until both caps hold. At most 32 artwork fetches may run at once (more → `busy`, as today). Camera entries keep the 32-entry / 5 s rules of ADR 0047.
- The **2 upstream fetches at once** of ADR 0047 stay, shared by all images: a board never sends a media server more than two image requests at a time, however many covers it shows.
- The route keeps `Cache-Control: no-store`; a reload is served from the host's memory. A live request (ADR 0048) never refetches artwork (`LiveImager` is not implemented for these targets).
- Key: `Key(card) + target` as today, so identical cards share covers and a re-saved secret or edited options start fresh entries.

How many requests a board triggers: the browser loads covers lazily (only tiles near the viewport) and at most ~6 at a time per origin over HTTP/1.1; the host turns them into at most 2 upstream requests at once, and each cover at most once an hour per (card key, target). Opening a board of 3 poster cards × 12 covers on a LAN costs 36 upstream requests (≈ 1–2 s with two at a time), then none for an hour.

Memory: at most 4 MiB of artwork plus the camera cache of ADR 0047. Entries expire lazily (on the next image request or config change), so a board left open and then idle may hold up to 4 MiB until then; the M12a pull request reports idle RAM with a full cover cache.

## Decision 7 — Guests get no image references
ADR 0050 rewrites values for callers without write access and left `image` keys untouched. It now also **removes every `image` whose value is a `card-image:` reference**, at any depth, for every card with a connection (YouTube thumbnails, which are not served by NaviDock, stay). Guests while login is on therefore see the same tiles with placeholders and rows without covers, the browser sends no request that would only get `401`, and the image route is never called by a guest page. With login off everyone has write access and sees covers (ADR 0061 Q4). The cached value is untouched (the rewrite works on a copy), so `ImageTargets` still offers the targets to signed-in users.

## Decision 8 — M12b cards on the shared `arr` helper
- **`<app>.wanted`** (Sonarr, Radarr, Lidarr; view `counts`, stat = missing count, TTL 10 min): two requests `GET …/wanted/missing?page=1&pageSize=1&monitored=true` and `…/wanted/cutoff?page=1&pageSize=1&monitored=true`, reading only `totalRecords`. Items with `labelKey` `missing` and `cutoffUnmet` ("Missing", "Cutoff unmet"), linked to the app's own Wanted pages under the connection URL. Helper: `arr.Client.Wanted`.
- **`<app>.disk`** (Sonarr, Radarr, Lidarr; view `status`, no stat, TTL 10 min): one row per **root folder** (not every mount: `diskspace` lists Docker's `/etc/hosts` and friends), name = Lidarr's `name` or the folder path, `usage` = `{used: total − free, total}`. `rootfolder` gives `freeSpace` and, except Radarr, `totalSpace`; when a total is missing the helper reads `diskspace` once and takes the mount whose `path` is the longest prefix of the folder path (separator-aware, `/` and `\`, case-insensitive for drive letters). State: `error` when `accessible` is false, `warning` when free is under 10 % of total, else `ok`; a folder without a usable total shows its state without usage. A gauge was considered: it shows at most 8 rings and reads worse for long paths; `status` rows with a usage bar are what Unraid disks already use. Helper: `arr.Client.DiskSpace`.
- Prowlarr and Bazarr are unchanged (no root folders, no covers; Bazarr already has `wanted`).

## Consequences
- One new view (Go + TS + shared cases + one Svelte component in the lazy integration-card chunk: initial JS does not grow), two additive item fields on existing views, one optional host interface, one guest rewrite rule. No new route, header, secret kind, outbound destination or CSP change.
- `integration.Views()` gains `posters`; plugins cannot use it, and the views gallery is unchanged.
- Integrations move to new minor versions: `jellyfin` 1.3.0 (M12a); `sonarr`, `radarr`, `lidarr` 1.1.0 (M12b). Saved cards keep working; their cache keys change once (new integration version), as with every update.
- Covers cost the media server one resized-image request per cover per hour per card key, two at a time at most.
- Guests never see covers while login is on; that is the maintainer's answer (Q4 = A), not a limitation to fix later.
- M12c (upcoming across the \*arr apps), M14c (Jellyseerr/Overseerr) and M14d (Plex) can show covers with an `ArtworkImager` and the `posters` view without another host change; M14c's posters from TMDB would be remote addresses and need their own security answer.
