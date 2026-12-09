# M14c1 — Media: Seerr (Jellyseerr, Overseerr) requests

## Goal
The user adds a connection to Seerr, Jellyseerr or Overseerr (address + API key) and puts cards on a board that show how many requests wait for approval and which titles were requested most recently.

## Scope
- In: integration `seerr` (private), connection + Test, cards `seerr.requests` (`counts`, stat) and `seerr.recent` (`list`). User docs page, overview row, gallery screenshots, nav, e2e flow, en + es texts.
- Out (explicitly deferred): approving or declining (actions); posters (Seerr's `posterPath` is a TMDB path: fetching it, directly or through Seerr's image proxy, is a remote artwork source that ADR 0061 Q4/Q5 do not cover, as ADR 0064's Consequences say); issues; per-user quotas.

## Depends on
Nothing new (connections, M4d). Independent of M12a.

## Upstream API
Overseerr and Jellyseerr merged into **Seerr** in 2025; the API paths are the same in all three. Sources: [Seerr OpenAPI `seerr-api.yml`](https://github.com/seerr-team/seerr/blob/develop/seerr-api.yml), [Overseerr OpenAPI `overseerr-api.yml`](https://github.com/sct/overseerr/blob/develop/overseerr-api.yml). Auth: header `X-Api-Key` (Settings → General → API Key). Paths are under `<connection URL>/api/v1`.

| Use | Request | Fields read |
|---|---|---|
| Test, counts | `GET /api/v1/request/count` | `total`, `movie`, `tv`, `pending`, `approved`, `declined`, `processing`, `available` (numbers) |
| Recent list | `GET /api/v1/request?take=<limit>&skip=0&filter=<filter>&sort=added` | `results[]`: `id`, `status` (1 pending, 2 approved, 3 declined), `createdAt`, `type` (`movie` \| `tv`), `is4k`, `media.tmdbId`, `media.mediaType`, `media.status` (1–6), `requestedBy.displayName` |
| Title of each item | `GET /api/v1/movie/{tmdbId}` or `GET /api/v1/tv/{tmdbId}` | movie: `title`, `releaseDate`; tv: `name`, `firstAirDate` |

`GET /request` returns every user's requests only for a key with `ADMIN` or `MANAGE_REQUESTS`; the application API key is an admin key. The default sort direction is newest first (Seerr also accepts `sortDirection`, Overseerr does not; it is not sent).

## Connection
- Fields: `url` (required, sub-path kept). `InsecureTLS` allowed.
- Secret: `in: header`, `name: X-Api-Key`, required. Help: "Settings → General → API Key in Seerr, Jellyseerr or Overseerr".
- Test: `GET /api/v1/request/count` → `200` with a numeric `pending`.

## Cards

| Card | View | Options | TTL | Size |
|---|---|---|---|---|
| `seerr.requests` | `counts`, `stat: true` | `connection` | 5 min | 2×1 |
| `seerr.recent` | `list` | `connection`, `filter` (`pending` default, `all`), `limit` (1–10, default 5), `showUsers` (boolean, default off) | 5 min | 2×2 |

- **requests** items (labelKeys): `pending`, `approved`, `processing`, `available`, `declined`; links `<url>/requests?filter=pending|approved|processing|available` (declined links to `<url>/requests`). Missing or negative → left out. Stat: `pending` (no label).
- **recent**: one list request, then one title request per item, at most 2 at a time, stopping with `ctx`. Item: `title` = movie `title` / tv `name`; `source` = year from `releaseDate` / `firstAirDate` (first 4 digits) plus ` · 4K` when `is4k`; `time` = `createdAt` (RFC 3339 UTC); `url` = `<url>/movie/<tmdbId>` or `<url>/tv/<tmdbId>` (`tmdbId` a positive integer, else no link); `summary` = `requestedBy.displayName` only when `showUsers` is on, otherwise absent from the value; `level` = `warning` for a declined request (`status` 3), none otherwise. An item whose title request fails, or whose `tmdbId` is missing, is left out (per-item failures do not fail the card); if the list request fails, the card fails. Type comes from `type`, falling back to `media.mediaType`.

## Acceptance criteria
- [ ] AC1: `seerr` manifest valid and in `builtin.All()`: `Private`, connection with `url`, `InsecureTLS`, secret header `X-Api-Key` without prefix; `showUsers` help text says who is shown; every text in en and es.
- [ ] AC2: Through `integration.NewFetcher`: the key reaches the bound origin as `X-Api-Key` and not a second server after a redirect; without a key no request is made (`missing_secret`).
- [ ] AC3: `seerr.requests` reads `request/count` and returns the five counts with links and the pending stat; passes `CheckValueWith`.
- [ ] AC4: `seerr.recent` sends `take`, `filter` (`pending` or `all`) and `sort=added`, then one title request per item (never more than 2 at once, counted by the fake server), and maps title, year, 4K, time, link and level as specified; movie and tv fixtures both covered.
- [ ] AC5: With `showUsers` off the value holds no user name anywhere (asserted on the JSON); with it on `summary` is the display name. Items without `tmdbId` or whose title request answers `404` are left out; the value passes `CheckValueWith`; at most `limit` items.
- [ ] AC6: Errors (Fetch and Test): `401`/`403` → `upstream_unauthorized`; `404`, `5xx` → `upstream_status`; body over 1 MiB, non-JSON, `request/count` without `pending`, or a list without `results` → `invalid_response`; every request is a `GET`.
- [ ] AC7: Guests get `sign_in_required` for both cards and nothing is fetched for them.
- [ ] AC8: Docs: `docs/user/integrations/seerr.md` (named "Seerr (Jellyseerr, Overseerr)", what to type, the admin key sees everyone's requests, user names are opt-in, signed-in only, refresh rate, no posters and why), overview row, gallery entries with screenshots, nav; docs tests and the strict build pass.
- [ ] AC9: Playwright against a local fake Seerr: add the connection (Test works, key not in `/api/config`), add both cards, see counts and the list in en and es.

## Design notes
- Package `internal/integration/seerr`, modelled on `paperless` (URL connection, `get` helper, `ReadBody` cap 1 MiB per answer).
- Private (whole integration, `Manifest.Private`): the list says which titles people in the house asked for, and with `showUsers` who asked; the counts card is private too because the visibility switch is per integration (ADR 0065's per-card flag is not needed for this).
- Fixtures handcrafted from the OpenAPI schemas (`MediaRequest`, `MediaInfo`, `MovieDetails`, `TvDetails`), fictional titles and users, in `internal/integration/seerr/testdata/` with a `README.md`: `count.json`, `count-partial.json`, `requests-pending.json`, `requests-all.json` (one declined, one 4K, one without `tmdbId`), `movie-<id>.json`, `tv-<id>.json`, `error-403.json`.

## Security considerations
- A static API key in a header, injected by the host and bound to the connection's origin (ADR 0019, ADR 0023); nothing new.
- ADR 0061 Q4/Q5 are why there are no posters: the only artwork Seerr has is TMDB's, a remote address the user's server reports; ADR 0064 notes it would need its own answer. Not asked: plain lists cover the milestone.
- The card shows only what the user's own server returns; links are built from the connection URL and a validated integer id.
- No open security decision.

## Risks / open questions
- Not confirmed in the OpenAPI schema: `MediaRequest.type` and `MediaInfo.mediaType` (present in the apps' entities and answers, not in the schema); the fallback order covers both. The request `status` enum lists 1–3 only; newer versions may add more (unknown values get no level).
- Each list fetch costs up to 11 requests to the user's server; Seerr answers title lookups from its own TMDB cache.
