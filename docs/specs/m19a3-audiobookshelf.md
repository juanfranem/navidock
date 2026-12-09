# M19a3 — New integrations: Audiobookshelf

## Goal
The user adds a connection to their Audiobookshelf server (address + API token) and puts cards on a board that show what was added lately, how much each library holds and what the token's user is listening to.

## Scope
- In: integration `audiobookshelf` (public), connection + Test, cards `audiobookshelf.latest` (`list`), `audiobookshelf.libraries` (`counts`), `audiobookshelf.in-progress` (`progress`, private card, ADR 0065). Docs page, catalog tile, gallery entries with screenshots, nav, e2e flow, en + es texts.
- Out (explicitly deferred): covers, listening statistics over time, per-user views, actions.

## Upstream API
Source: the official Audiobookshelf API docs (api.audiobookshelf.org). Fixtures are handcrafted from its sample shapes with fictional titles. The token goes in `Authorization: Bearer <token>` (the docs also allow `?token=` in the query; NaviDock never uses that). Library ids are validated (`^[A-Za-z0-9_-]{1,64}$`) before they go into a path.

| Use | Request | Fields read |
|---|---|---|
| Test | `GET /api/libraries` | `libraries` array (needs the token) |
| Latest | `GET /api/libraries` then per library `GET /api/libraries/{id}/items?sort=addedAt&desc=1&limit=n&minified=1` | libraries: `id`, `name`; `results[]`: `id`, `addedAt` (ms), `media.metadata.title`, `authorName`/`author` |
| Libraries | `GET /api/libraries`, then per library `GET /api/libraries/{id}/items?limit=1&minified=1` | `total` |
| In progress | `GET /api/me/items-in-progress` and `GET /api/me` | `libraryItems[]`: `id`, `media.metadata.title`, `authorName`/`author`, `recentEpisode.id`/`title`; `mediaProgress[]`: `libraryItemId`, `episodeId`, `progress` (0–1), `isFinished` |

## Cards
| Card | View | Options | TTL | Size | Guests |
|---|---|---|---|---|---|
| `audiobookshelf.latest` | `list` | `connection`, `limit` (1–20, default 10) | 10 min | 2×2 | yes, links removed |
| `audiobookshelf.libraries` | `counts` | `connection` | 30 min | 2×2 | yes |
| `audiobookshelf.in-progress` | `progress` | `connection` | 1 min | 2×2 | no (private card) |

## Acceptance criteria
- [x] AC1: `audiobookshelf` manifest valid and in `builtin.All()`, category `media`: URL connection with `InsecureTLS`, secret header `Authorization` with prefix `Bearer `; every text in en and es; integration public, only `in-progress` private.
- [x] AC2: Test calls `GET /api/libraries` with the token; `401` gives `upstream_unauthorized`; a body without `libraries` gives `invalid_response`. Through `integration.NewFetcher` the token reaches only the connection's origin as the header; a missing token gives `missing_secret` with no request.
- [x] AC3: `audiobookshelf.latest` merges the newest items of every library (≤ 10 libraries, ≤ 2 requests at once), newest first, cut to `limit`, keeps a sub-path of the address, builds links from the connection plus a checked id, drops libraries with an invalid id (no request); passes `CheckValue`.
- [x] AC4: `audiobookshelf.libraries` returns one count per library from `total`, leaves failed libraries out and fails when all fail; passes `CheckValue`.
- [x] AC5: `audiobookshelf.in-progress` maps items in progress to progress items (percent from `mediaProgress`, no state), skips finished ones; is private: guests get `sign_in_required`; passes `CheckValue`.
- [x] AC6: Errors: `401`/`403`, `404`, `5xx` map through `StatusError`; a body that is not JSON, lacks its array or is over 1 MiB is `invalid_response`; unusable options or address give `not_configured`.
- [x] AC7: Docs: `docs/user/integrations/audiobookshelf.md` with the standard header, catalog tile, gallery entries with screenshots, nav and README row; docs tests and the strict docs build pass.
- [x] AC8: Playwright against a local fake Audiobookshelf: add the connection, the three cards, see list, counts and a progress bar; the token is not in `/api/config`.

## Design notes
- Own package `internal/integration/audiobookshelf`, copying the small helpers of emby (base URL, `get`) to keep packages independent.
- The token belongs to one user, so the "in progress" card shows that user's listening: private card per ADR 0065 (the established rule for personal data), as Plex's now playing.
- Items in progress show the author as the subtitle; podcast episodes (`recentEpisode`) put the episode's title in the summary; their progress is matched by `episodeId`.

## Security considerations
Same choice as Emby/Jellyfin (ADR 0023/0025): the token is a connection secret the host injects as a header on the bound origin; nothing new is open. Ids from the upstream are checked before they enter a path or link.

## Risks / open questions
- Not confirmed from the docs: `limit=1` returns `total` (the docs list `total` in the items response; `limit=0` means no limit, so it is not used).
