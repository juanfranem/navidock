# M14g2 — Nextcloud and Speedtest Tracker

## Goal
The user can add two more built-in integrations: **Nextcloud** (users, files, shares, app updates and how loaded the server is) and **Speedtest Tracker** (the last internet speed test and its history), each with a connection, a Test button and two cards.

## Scope
- In: `nextcloud` (`nextcloud.stats` as `counts`, `nextcloud.system` as `gauge`) and `speedtest` (`speedtest.latest` as `counts` with a stat, `speedtest.history` as `chart`). Both read-only (GET only). User docs, gallery, screenshots, e2e flow, en + es texts.
- Out: running a speed test from NaviDock (the API can, but it is a write), Nextcloud per-user data (needs a user login, not a static key), the Nextcloud OS-status block, links in the cards.

## Acceptance criteria
Each one is verifiable by an automated test (screenshots and layout by real browser checks).
- [x] AC1: `nextcloud` has a manifest accepted by `NewRegistry` and registered in `builtin.All()`: connection with a required `url`, `InsecureTLS`, and a secret sent as header `NC-Token` with no prefix; `en` and `es` texts for every key; option validation (connection required).
- [x] AC2: `nextcloud.stats` (`counts`, stat = active users) reads `GET /ocs/v2.php/apps/serverinfo/api/v1/info?format=json&skipApps=false` (sub-path kept) with the key injected by the host, plus `OCS-APIRequest: true`, and shows active users in the last 24 hours, files, shares and apps with updates; an item missing in the answer is left out; the value passes `CheckValueWith`. Without a key no request is made (`missing_secret`); the key is not sent after a redirect to another host.
- [x] AC3: `nextcloud.system` (`gauge`) shows memory used % (middle: used GiB), swap used % (only when the server has swap) and CPU load % (1-minute load over the number of CPUs, capped at 100, middle: the load). Memory comes from KiB (`mem_total`, `mem_free`; `-1` or missing means unknown and the gauge is left out). Level `warning` from 75 %, `error` from 90 %, none below. The value passes `CheckValueWith`.
- [x] AC4: `nextcloud` Test connection and Fetch map 401/403 to invalid key, 404 and 5xx to upstream status, a non-JSON or an answer without `ocs.data` to `invalid_response`, a body over 1 MiB to `invalid_response`; every request is a GET.
- [x] AC5: `speedtest` has a manifest accepted by `NewRegistry` and registered in `builtin.All()`: connection with `url`, `InsecureTLS`, secret as `Authorization: Bearer <token>`; `en` and `es` texts.
- [x] AC6: `speedtest.latest` (`counts`, stat = download in Mbps) reads `GET /api/v1/results/latest` with `Accept: application/json` and shows download and upload in Mbps and ping in ms. Speeds come from `download_bits`/`upload_bits` (bits per second ÷ 10^6); when only `download`/`upload` (bytes per second) are present they are × 8 ÷ 10^6. Counts are whole numbers (rounded), the stat has at most one decimal. Missing values are left out; none at all is `invalid_response`.
- [x] AC7: `speedtest.history` (`chart`) reads `GET /api/v1/results?per_page=150&sort=-created_at` and returns two series (download, upload; unit Mbps), oldest first, at most 150 points, from `created_at`; results without speeds (failed tests) are skipped; values keep two decimals; passes `CheckValueWith`.
- [x] AC8: `speedtest` Test connection and Fetch map 401/403/404/5xx like AC4, invalid JSON to `invalid_response`, bodies are capped at 1 MiB; a fetch through the host sends `Authorization: Bearer <token>` and, without a key, no request is made.
- [x] AC9: docs: a page per integration (`docs/user/integrations/nextcloud.md`, `speedtest.md`), the overview table, the card gallery with real screenshots, nav in `zensical.toml`; docs tests and the docs build pass.
- [x] AC10: e2e: add each card through the UI against a local fake server and see its values.

## Design notes
What the official APIs really offer (and so how this differs from the first idea):
- Nextcloud serverinfo has no total disk size, only `freespace`: a **storage used %** gauge is impossible, so the system card shows memory, swap and CPU load instead. `skipApps` defaults to true; `nextcloud.stats` sends `skipApps=false` so `apps.num_updates_available` is present (the server then asks the app store, hence a 10-minute refresh). The key is the `NC-Token` header, set with `occ config:app:set serverinfo token --value …`; OCS routes want `OCS-APIRequest: true`, which is not a secret.
- Speedtest Tracker documents no units for `download`/`upload`. In the app they are bytes per second (`bandwidth`) and `download_bits`/`upload_bits` the same in bits per second, so `*_bits` is preferred. Ping is milliseconds. The list parameter is documented as `per.page`; PHP reads it as `per_page`, which is what is sent. `/results/latest` returns a bare result (a `data` wrapper is tolerated). The service keeps its own history, so `Env.Record` is not used.
- Refresh: `nextcloud.stats` and `nextcloud.system` 10 min and 1 min; `speedtest.latest` 5 min and `speedtest.history` 10 min (own LAN services, no quotas; tests run hourly at most, usually).
- Fixtures are handcrafted from https://github.com/nextcloud/serverinfo (README, `ApiController`, `SystemStatistics`, `ShareStatistics`) and https://docs.speedtest-tracker.dev/api (authorization, results); recorded in each `testdata/README.md`.

## Security considerations
Static keys in a header only, injected by the host and bound to the connection's origin (ADR 0019, 0023); the packages never see them. GET only, bodies capped, no links built from responses. No new way of signing in. Nextcloud is a private integration (`Manifest.Private`): its cards show user activity and the number of pending app updates, so guests get `sign_in_required` and the card is not fetched for them. Speedtest Tracker stays public (speeds only). Nothing open for the maintainer.

## Risks / open questions
- Speedtest unit assumption (above) is not stated in the docs; the tests lock the `_bits` field, and the user docs say Mbps.
- `skipApps=false` makes Nextcloud call the app store; the card is slow-refresh for that reason.
