# M5f — Prowlarr & Bazarr

## Goal
A user adds a Prowlarr and a Bazarr connection (address + API key) and puts four cards on a board: the **health** of each app with severity markers, how many Prowlarr **indexers** are enabled and how many are failing, and how many episodes and movies Bazarr still **wants** subtitles for.

## Scope
- In:
  - `prowlarr` integration on the `arr` helper (ADR 0027, API root `/api/v1`): connection Test, cards `prowlarr.health` (`list` with `level`, stat = warnings + errors) and `prowlarr.indexers` (`counts`: enabled / failing).
  - `bazarr` integration on the `arr` request helper with API root `api` and its own parsing (different code base, ADR 0027): connection (`url`, `insecureTls`, header secret `X-API-KEY`), Test, cards `bazarr.health` (`list` with `level`, stat = number of issues) and `bazarr.wanted` (`counts` with `labelKey`s from `/api/badges`).
  - en + es texts, README, Playwright flow against a local fake Prowlarr and Bazarr.
- Out (explicitly deferred): actions (test or enable an indexer, search subtitles), per-indexer lists, Bazarr history, artwork (#60).

## Acceptance criteria
- [x] AC1: `prowlarr` connection = `arr.Connection()` (`X-Api-Key`); `TestConnection` does one `GET <url>/api/v1/system/status` (sub-path kept) and accepts only a JSON object; a wrong key → `upstream_unauthorized`; with no saved key a fetch is `missing_secret` and sends no request.
- [x] AC2: `prowlarr.health` reads `GET /api/v1/health` exactly like Sonarr's health (`notice` → `info`, `warning`, `error`, `ok` left out, link = `wikiUrl`); stat = warnings + errors.
- [x] AC3: `prowlarr.indexers` reads `GET /api/v1/indexer` and `GET /api/v1/indexerstatus` and returns `counts` items `[{labelKey: "indexers.enabled"}, {labelKey: "indexers.failing"}]`: enabled = indexers with `enable: true`; failing = enabled indexers with a status whose `disabledTill` is after now. A broken or non-array body of either is `invalid_response`; no stat.
- [x] AC4: `bazarr` connection: required `url`, `insecureTls`, secret header `X-API-KEY`; `TestConnection` does one `GET <url>/api/system/status` and accepts only an object with a `data` object; 401 → `upstream_unauthorized`, other statuses → `upstream_status`; no saved key → `missing_secret` and no request.
- [x] AC5: `bazarr.health` reads `GET /api/system/health` (`{"data": [{"object", "issue"}]}`): each issue is an item with title = issue, source = object, level `warning` (Bazarr has no severity); items without an issue are left out; stat = number of issues; `data` missing or not an array → `invalid_response`.
- [x] AC6: `bazarr.wanted` reads `GET /api/badges` and returns `counts` items `wanted.episodes` (link `<url>/wanted/series`), `wanted.movies` (link `<url>/wanted/movies`) and `wanted.providers` (throttled providers, link `<url>/system/providers`); a missing or negative number is `invalid_response`.
- [x] AC7: Every request is a `GET` with `Accept: application/json`, bodies capped at 4 MiB (the `arr` helper's cap); what `Fetch` returns passes `CheckValue` unchanged; every label/help/labelKey text exists in en and es; both are in `builtin.All()`; TTLs: health 5 min, indexers 5 min, wanted 15 min.
- [x] AC8: Playwright: against a local fake Prowlarr and Bazarr, add both connections through the UI (Test works), show the four cards with their values in en and es; the fake servers only saw GETs with the key.

## Design notes
- Prowlarr is a Servarr app: `arr.NewClient(conn, env, arr.APIv1)`, `arr.Connection()`, `arr.ConnectionI18n("Prowlarr", …)`, `arr.TestStatus`, `Client.Health`. No change to the helper.
- Indexers: `IndexerResource.enable` (bool) and `IndexerStatusResource{indexerId, disabledTill, mostRecentFailure, initialFailure}`. Prowlarr keeps a status row for an indexer after a failure and blocks it until `disabledTill`; its own "Indexers unavailable due to failures" health check counts the rows whose `disabledTill` is in the future, so "failing" means the same here. A status of a disabled indexer is not counted (the user turned it off). The two requests run one after the other.
- Bazarr: `internal/integration/bazarr` builds its client with `arr.NewClient(conn, env, "api")`, so requests (`<url>/api/<path>`, GET, JSON, status mapping, 4 MiB cap) go through the shared helper; only the parsing of its answers is Bazarr's own (`arr.Value` marshals the result). The helper's connection spec is not used: Bazarr declares its own. Header `X-API-KEY` as in Bazarr's `authenticate` decorator; header names are case-insensitive anyway.
- Bazarr `BadgesGet`: `episodes`, `movies`, `providers`, `status`, `sonarr_signalr`, `radarr_signalr`, `announcements`; the card shows the first three. Links are the connection URL plus fixed paths of Bazarr's web UI.
- `counts` labels are `labelKey`s of the integration's own manifest texts (ADR 0024), resolved by the UI as in M5c; no new view or UI code.

## Test strategy
- Prowlarr fixtures handcrafted from the Prowlarr v1 OpenAPI (`src/Prowlarr.Api.V1/openapi.json`: `SystemResource`, `HealthResource`, `IndexerResource`, `IndexerStatusResource`); Bazarr fixtures from its Flask-RESTX models (`bazarr/api/system/status.py`, `bazarr/api/system/health.py` + `utilities/health.py`, `bazarr/api/badges/badges.py`). Fictional names. Served by `httptest`; fetches through `integration.NewFetcher` assert the key header on the server side.
- Playwright serves the same fixtures from a local `node:http` server.

## Security considerations
- Keys are connection secrets injected by the host (ADR 0023); the packages never see them. Only `GET`s; paths are fixed, links are the connection URL plus fixed paths (Bazarr) or `wikiUrl` checked for http/https (Prowlarr).
- No open security decision.

## Risks / open questions
- Bazarr's badge counts depend on which of Sonarr/Radarr it is connected to; an app it does not use reports 0, which the card shows as 0.
