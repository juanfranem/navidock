# M14g1 — Immich and Paperless-ngx

## Goal
The user can add two built-in integrations: **Immich** (how many photos and videos the library holds, how full the server's disk is) and **Paperless-ngx** (document counts and the newest documents, with a link into the web UI).

## Scope
- In: `immich` integration (connection: URL + API key in `x-api-key`, opt-in insecure TLS), cards `immich.stats` (`counts`) and `immich.storage` (`gauge`); `paperless` integration (connection: URL + token sent as `Authorization: Token <token>`, opt-in insecure TLS), cards `paperless.stats` (`counts`) and `paperless.recent` (`list`, `limit` option, newest by date added). Both read-only (GET), user docs pages, gallery entries with screenshots, e2e flows.
- Out: Immich albums/recent assets (needs search POST endpoints), per-user usage (names of people), Paperless tags/correspondent lists, any login flow other than a static key/token.

## Official API sources (checked while writing the spec)
- Immich OpenAPI (`open-api/immich-openapi-specs.json`, https://api.immich.app): `GET /server/statistics` returns `ServerStatsResponseDto` (`photos`, `videos`, `usage`, `usagePhotos`, `usageVideos`, `usageByUser[]`); it is **admin only** and needs the API key permission `server.statistics`. `GET /server/storage` returns `ServerStorageResponseDto` (`diskSizeRaw`, `diskUseRaw`, `diskAvailableRaw`, `diskUsagePercentage`, text variants); permission `server.storage`. `GET /server/about` needs `server.about` (`GET /server/ping` needs no key, so it cannot test a key). The API key security scheme is the header `x-api-key`. Immich keys can be limited to permissions, so a read-only key is possible.
- Paperless-ngx REST API (https://docs.paperless-ngx.com/api/ and `src/documents/views.py`): `Authorization: Token <token>` (token from "My Profile"); `GET /api/statistics/` returns `documents_total`, `documents_inbox`, `inbox_tag`, `tag_count`, `correspondent_count`, `document_type_count`, ...; `GET /api/documents/` is paged (`page`, `page_size`; `count`, `results`) and accepts `ordering=-added`; each result has `id`, `title`, `created`, `added`. The web UI opens a document at `/documents/<id>/details`.
- Adjusted from the suggested scope: Immich has no read-only "photos by month" cheap call, so the card shows totals; the library size is a whole number of GiB inside the `counts` card; `paperless.stats` is 2x3 so five numbers fit; the disk gauge is its own card.

## Acceptance criteria
- [x] AC1: `immich` manifest is valid (connection with `url`, `InsecureTLS`, header secret `x-api-key` with no prefix; cards `immich.stats` counts and `immich.storage` gauge; en and es texts) and it is registered in `builtin.All()`.
- [x] AC2: `immich.stats` requests `GET <base>/api/server/statistics` (sub-path kept) with the key injected by the host, and returns counts Photos, Videos and Library size in GiB (whole, rounded), passing `CheckValue`.
- [x] AC3: `immich.storage` requests `GET <base>/api/server/storage` and returns one gauge: percent used (whole, 0–100 clamped), value in GiB used, and a level (warning from 85 %, error from 95 %).
- [x] AC4: Immich errors: 401/403 → `upstream_unauthorized` (a key without permission included), 404/5xx → `upstream_status`, a non-JSON or incomplete body → `invalid_response`, a body over the cap → `invalid_response`; no key bound → `missing_secret` and no request; the key never reaches another host after a redirect. `TestConnection` calls `GET /api/server/about` with the same mapping.
- [x] AC5: `paperless` manifest is valid (private; connection with `url`, `InsecureTLS`, header secret `Authorization` with prefix `Token `; cards `paperless.stats` counts and `paperless.recent` list with `limit` 1–20, default 5; en and es) and registered.
- [x] AC6: `paperless.stats` requests `GET <base>/api/statistics/` and returns counts Documents, Inbox, Correspondents, Tags, Document types; Documents and Inbox link to the web UI (inbox filtered by the inbox tag id when Paperless gives one).
- [x] AC7: `paperless.recent` requests `GET <base>/api/documents/?ordering=-added&page_size=<limit>&fields=id,title,created,added` and returns the documents in upstream order with title, `time` = date added (RFC 3339 UTC) and a link `<base>/documents/<id>/details`; documents without a title or with a non-positive id are skipped; at most `limit` items.
- [x] AC8: Paperless errors and `TestConnection` (`GET /api/statistics/`) map as in AC4; both Paperless cards are not fetched for guests (`Private`).
- [x] AC9: Docs pages `docs/user/integrations/immich.md` and `paperless.md`, overview table, gallery entries with real screenshots and nav pass the docs tests and the strict docs build.
- [x] AC10: Playwright flows add an Immich and a Paperless card through the UI against a local upstream and show their values.

## Design notes
Packages `internal/integration/immich` and `internal/integration/paperless`, modelled on `jellyfin` (URL connection, sub-path kept, `get` helper with `ReadBody`). The host injects the secret; the packages never build an auth header. Fixtures are handcrafted from the pages above (see each `testdata/README.md`).

TTLs: `immich.stats` 10 min, `immich.storage` 5 min, `paperless.stats` 5 min, `paperless.recent` 5 min (own LAN services, no quotas, but not live data).

Privacy: Immich returns user names in `usageByUser`; the card never reads them. Paperless document titles are private, so the whole `paperless` integration is `Private` like Frigate.

## Security considerations
No new auth mechanism: a static key in a header, bound to the connection's origin (ADR 0019, 0023). Outbound only through `env.HTTP`. Links are built from the connection URL plus a validated numeric id.

## Risks / open questions
Immich `server.statistics` is admin-only: the docs page says the key must belong to an administrator. Paperless `fields=` is ignored by very old versions; the parser accepts extra fields.
