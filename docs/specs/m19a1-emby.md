# M19a1 — New integrations: Emby

## Goal
The user adds a connection to their Emby server (address + API key) and puts cards on a board that show what was added lately, what is playing now and how much each library holds, like the Jellyfin cards.

## Scope
- In: integration `emby` (public), connection + Test, cards `emby.latest` (`list`), `emby.now-playing` (`progress`, stat), `emby.libraries` (`counts`). Docs page, catalog tile, gallery entries with screenshots, nav, e2e flow, en + es texts.
- Out (explicitly deferred): covers and a posters card (they need the image route; a later milestone can add them), user-specific views, actions, M18d (the merged now playing card, which depends on this milestone).

## Upstream API
Source: the official Emby REST API docs (dev.emby.media, swagger of Emby Server 4.8). Fixtures are handcrafted from its sample shapes with fictional titles. The key goes in the header `X-Emby-Token` (the docs also allow `api_key` in the query; NaviDock never uses that). Routes live under `/emby/`. Item ids are whole numbers in strings.

| Use | Request | Fields read |
|---|---|---|
| Test | `GET /emby/System/Info` | object (needs the key; `/System/Info/Public` does not) |
| Latest | `GET /emby/Items?Recursive=true&SortBy=DateCreated&SortOrder=Descending&IncludeItemTypes=…&Limit=n&Fields=DateCreated` | `Items[]`: `Name`, `Id`, `ServerId`, `Type`, `SeriesName`, `ParentIndexNumber`, `IndexNumber`, `ProductionYear`, `AlbumArtist`, `DateCreated` |
| Now playing | `GET /emby/Sessions?ActiveWithinSeconds=960` | array: `PlayState.PositionTicks`, `PlayState.IsPaused`, `UserName`, `Client`, `DeviceName`, `NowPlayingItem` (item fields + `RunTimeTicks`, `Artists`) |
| Libraries | `GET /emby/Library/MediaFolders`, then per folder `GET /emby/Items?ParentId=id&Recursive=true&Limit=0` | `Items[]`: `Name`, `Id`, `CollectionType`; per folder `TotalRecordCount` |

## Cards
| Card | View | Options | TTL | Size | Guests |
|---|---|---|---|---|---|
| `emby.latest` | `list` | `connection`, `kind` (`all`, `movies`, `episodes`, `albums`), `limit` (1–20, default 10) | 10 min | 2×2 | yes, links removed (as Jellyfin) |
| `emby.now-playing` | `progress`, stat | `connection`, `showUsers` (default off) | 30 s | 2×2 | yes, links removed (as Jellyfin) |
| `emby.libraries` | `counts` | `connection` | 30 min | 2×2 | yes |

## Acceptance criteria
- [x] AC1: `emby` manifest valid and in `builtin.All()`, category `media`: URL connection with `InsecureTLS`, secret header `X-Emby-Token` with no prefix; every text in en and es; public integration.
- [x] AC2: Test calls `GET /emby/System/Info` with the key; `401` gives `upstream_unauthorized`; a non-object body gives `invalid_response`. Through `integration.NewFetcher` the key reaches only the connection's origin as the header; a missing key gives `missing_secret` with no request.
- [x] AC3: `emby.latest` asks for the right item types per `kind`, keeps a sub-path of the address, maps movies, episodes (`S01E02 · name`) and albums, builds links from the connection plus a checked numeric id, cuts to `limit`; passes `CheckValue`.
- [ ] AC4: `emby.now-playing` maps movie, episode and track sessions to items with progress, state (`active`/`paused`) and eta, skips sessions that play nothing; user and device names are not in the value unless `showUsers`; stat is the number of streams; passes `CheckValue`.
- [ ] AC5: `emby.libraries` returns one count per library from `TotalRecordCount` with at most 2 requests at once, leaves failed libraries out and fails when all fail; passes `CheckValue`.
- [ ] AC6: Errors: `401`/`403`, `404`, `5xx` map through `StatusError`; a body that is not JSON, lacks `Items` or is over 1 MiB is `invalid_response`; unusable options or address give `not_configured`.
- [ ] AC7: Docs: `docs/user/integrations/emby.md` with the standard header, catalog tile, gallery entries with screenshots, nav and README row; docs tests and the strict docs build pass.
- [ ] AC8: Playwright against a local fake Emby: add the connection, the three cards, see the list, a progress bar and the counts; the key is not in `/api/config`.

## Design notes
- Separate package `internal/integration/emby`: Jellyfin's code is tied to its id format (hex), web client links and image routes, so no clean shared helper exists; copying the small parts keeps both packages independent.
- Security: same choice as Jellyfin (ADR 0025): the key is a connection secret the host injects as a header on the bound origin. Nothing new is open.

## Risks / open questions
- Not confirmed from the docs: `ActiveWithinSeconds` on `/Sessions` and `Limit=0` on `/Items` with `TotalRecordCount` (both are in Emby's swagger; the fixtures follow it).
