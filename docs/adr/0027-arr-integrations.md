# 0027 — \*arr integrations: one integration per app on a shared helper

Status: accepted. Views from [ADR 0024](0024-media-views.md); connections and secrets from [ADR 0023](0023-integration-connections-and-secrets.md) and [ADR 0019](0019-m4-security-decisions.md).

## Context
M5 adds Sonarr, Radarr, Lidarr, Prowlarr and Bazarr (queue, calendar, health). The four Servarr apps share one API design (OpenAPI files in each repository: [Sonarr](https://github.com/Sonarr/Sonarr/blob/develop/src/Sonarr.Api.V3/openapi.json), [Radarr](https://github.com/Radarr/Radarr/blob/develop/src/Radarr.Api.V3/openapi.json), [Lidarr](https://github.com/Lidarr/Lidarr/blob/develop/src/Lidarr.Api.V1/openapi.json), [Prowlarr](https://github.com/Prowlarr/Prowlarr/blob/develop/src/Prowlarr.Api.V1/openapi.json)):
- auth: header `X-Api-Key` (or query `apikey`); API root `/api/v3` (Sonarr, Radarr) or `/api/v1` (Lidarr, Prowlarr); an optional "URL Base" sub-path;
- identical `GET …/health` (`[{source, type: ok|notice|warning|error, message, wikiUrl}]`) and `GET …/system/status`;
- `GET …/queue` paged (`{page, pageSize, totalRecords, records}`) with common record fields (`title`, `size`, `sizeleft`, `timeleft`, `estimatedCompletionTime`, `status`, `trackedDownloadStatus`, `trackedDownloadState`, `errorMessage`, `downloadClient`) plus an app-specific embedded item (series+episode, movie, artist+album);
- `GET …/calendar?start&end` returning app-specific items (episodes, movies, albums); Prowlarr has no queue or calendar.
Bazarr is a different code base ([`bazarr/api`](https://github.com/morpheus65535/bazarr/tree/master/bazarr/api)): `X-API-KEY` header (header names are case-insensitive, so the same header as above), `/api/system/health`, `/api/badges`.

## Options
1. **One `arr` integration** with an `app` select on the connection and cards `arr.queue`, `arr.calendar`, `arr.health`. Fewest manifests, but the catalog shows "\*arr" instead of the apps users know, invalid pairs (Prowlarr queue) can only fail at fetch time, and one secret binding covers keys of different apps.
2. **One integration per app** (`sonarr`, `radarr`, `lidarr`, `prowlarr`, `bazarr`), each with its own connection and only the cards it supports, built on an unregistered helper package `internal/integration/arr` (connection spec builder, status mapping, health/queue/status decoding, queue → `progress` mapping, calendar window). *Chosen.*
3. **Declarative plugins** (ADR 0022) instead of built-ins. Possible for health, but the queue needs computed progress (`1 − sizeleft/size`) and state mapping, and calendar needs a date window; the runtime has neither.

## Decision
Option 2.
- Each app: connection `{fields: [url], urlField: "url", insecureTls: true, secret: {in: "header", name: "X-Api-Key"}}`; `TestConnection` = `GET …/system/status` (Bazarr: `/api/system/status`).
- Cards: Sonarr, Radarr, Lidarr → `queue` (`progress` view, `stat` = number of items), `calendar` (`list`, next N days, option `days` 1–30, default 7), `health` (`list` with `level`, `stat` = number of warnings and errors); Prowlarr → `health` and `indexers` (`counts`: enabled / failing); Bazarr → `health` and `wanted` (`counts` with `labelKey`s for episodes and movies).
- Queue state mapping is the one in ADR 0024; `progress = round(100 · (size − sizeleft) / size)` when `size > 0`; `eta = estimatedCompletionTime`. Status messages go to `summary`. Queue requests set `pageSize` to the card limit (≤ 50) and include the embedded item.
- Links open the app's own pages under the connection URL (series/movie/artist detail by slug or id), http/https only.
- Only `GET` requests are made; tests assert the method and the `X-Api-Key` header (host-injected).
- TTLs: queue 30 s (ADR 0026), health 5 min, calendar 30 min, counts 10 min.

## Consequences
- Five small packages, each mostly manifest + mapping; shared code lives once in `arr` with its own tests and fixtures.
- An API key is bound to its app's integration and origin (ADR 0023 Decision 3): a Sonarr key is never sent by the Radarr integration even if both run on one host behind one reverse proxy.
- Readarr (retired upstream) and Whisparr are not covered; another Servarr app is a new small package on the same helper.
