# M14a — Downloads: qBittorrent, Transmission & SABnzbd

## Goal
A user adds a connection to qBittorrent, Transmission or SABnzbd and puts a card on a board that shows what is downloading (name, percent, state, time left) and, in the `stat` variant, the download speed. The two new host-side sign-in ways of [ADR 0062](../adr/0062-basic-and-session-sign-in.md) ship with their first users.

## Recommended split
Two pull requests, each shippable alone, in this order. Both are 🔒 (security review).

| Part | Content | Criteria |
|---|---|---|
| **M14a1** | Session sign-in in the host (sessions, credential gate, plugin refusal, form texts), the `downloads` helper, qBittorrent | AC1–AC7 |
| **M14a2** | Basic sign-in in the host (reuses the gate), Transmission, SABnzbd | AC8–AC12 |

M14a1 is the larger one: the mechanism is about half of it. SABnzbd needs nothing new and rides with Transmission to keep M14a1 reviewable.

## Scope
- In:
  - Host: `SecretSpec.in` `session` (form body, cookie in, cookie out) and `basic`, `userField`, session map, credential gate, Test rules, manifest check, plugin loader refusal, the browser's manifest reader, `connections.plainHttp` wording for passwords, plugin reference rows.
  - `internal/integration/downloads` (unregistered helper, as `arr`): speed text, percent, ranking and cutting of items, shared en/es texts.
  - Integrations `qbittorrent`, `transmission`, `sabnzbd`, each `Private`, each with a connection, a Test and one card.
  - User docs page per integration (ADR 0054) with the ban warning for qBittorrent.
- Out (explicitly deferred): API-key sign-in for qBittorrent 5.2+ (qBittorrent signs in with user name and password only); actions (pause, resume, remove); upload speed and ratio; a speed `chart`; history of finished downloads; per-item links; Pi-hole's parts of the session shape (`json`, `header`, `logout`: M14b); Deluge, NZBGet, rTorrent.

## Connections

| Integration | Fields | Secret | Test request |
|---|---|---|---|
| `qbittorrent` | `url` (required), `username` (text, optional) | `in: session`, `userField: username`, optional; login `POST <url>/api/v2/auth/login` form `username`/`password`; cookie `SID` or `QBT_SID_*`; sent as cookie; expired `[403]`; `referer: true` | `GET <url>/api/v2/app/version` → `200` with a short text |
| `transmission` | `url` (required), `username` (text, optional) | `in: basic`, `userField: username`, optional | `POST <rpc>` `{"method":"session-get","arguments":{"fields":["version"]}}` → `result` is `"success"` |
| `sabnzbd` | `url` (required) | `in: query`, `name: apikey` (required; ADR 0023, nothing new) | `GET <url>/api?mode=queue&output=json&limit=1` → an object with `queue` |

All three allow `insecureTls`. A sub-path in `url` is kept (`http://nas/qbt`). Transmission's `<rpc>` is `<url>/transmission/rpc`, or `<url>` itself when its path already ends in `/rpc`. The secret is optional for qBittorrent and Transmission because both can run without a password on a trusted network; SABnzbd's help text asks for the full API key, not the NZB key.

## Cards
One card per integration, view `progress`, `stat: true`, TTL 30 s ([ADR 0026](../adr/0026-live-cards-short-ttl.md), [ADR 0032](../adr/0032-short-ttl-for-built-in-integrations.md)), default size as `sonarr.queue`.

| Card | Options | Requests per fetch |
|---|---|---|
| `qbittorrent.torrents` | `connection`, `show` (`downloading` default, `all`), `limit` (1–50, default 10) | `GET /api/v2/torrents/info?filter=<show>&sort=dlspeed&reverse=true&limit=50`, `GET /api/v2/transfer/info` |
| `transmission.torrents` | `connection`, `show`, `limit` | one `torrent-get` with fields `name`, `percentDone`, `status`, `eta`, `rateDownload`, `error`, `errorString`, `leftUntilDone` (after the `409` handshake) |
| `sabnzbd.queue` | `connection`, `limit` | `GET /api?mode=queue&output=json&limit=<limit>` |

Item mapping (fields of the `progress` view, [ADR 0024](../adr/0024-media-views.md)):

| | qBittorrent | Transmission | SABnzbd |
|---|---|---|---|
| `title` | `name` | `name` | `filename` |
| `progress` | `round(100·progress)` | `round(100·percentDone)` | `percentage` |
| `subtitle` | item speed while active | item speed while active | — |
| `summary` | — | `errorString` when `error ≠ 0` | — |
| `eta` | now + `eta` s, only while active and `eta` < 8640000 | now + `eta` s, only while active and `eta` ≥ 0 | now + `timeleft` (`[D:]H:MM:SS`), only while active and not zero |
| `stat` | `dl_info_speed` | sum of `rateDownload` | `kbpersec` |

State mapping (first match wins; anything else → no state):

- **qBittorrent** `state`: `error`, `missingFiles` → `error`; `pausedDL`, `stoppedDL` → `paused`; `queuedDL`, `stalledDL` → `queued`; `downloading`, `forcedDL`, `metaDL`, `forcedMetaDL`, `allocating`, `checkingDL`, `checkingResumeData`, `moving` → `active`; `uploading`, `forcedUP`, `stalledUP`, `queuedUP`, `checkingUP`, `pausedUP`, `stoppedUP` → `done`.
- **Transmission**: `error` 3 → `error`; `error` 1 or 2 → `warning` (libtransmission: tracker warning, tracker error, local error); `leftUntilDone` = 0 or `status` 5/6 → `done`; `status` 0 → `paused`; 1 or 3 → `queued`; 2 or 4 → `active`.
- **SABnzbd** slot `status`: `Failed` → `error`; queue `paused` true or `Paused` → `paused`; `Queued`, `Propagating` → `queued`; `Downloading`, `Fetching`, `Grabbing`, `Checking`, `QuickCheck`, `Verifying`, `Repairing`, `Extracting` → `active`; `Completed` → `done`.

`show: downloading` keeps items that are not `done` (qBittorrent filters on the server; Transmission in the integration). Items are ranked by state (`active`, `error`, `warning`, `queued`, `paused`, `done`), then percent high to low, then title, and cut to `limit`. SABnzbd keeps the queue's own order.

Speed text (`downloads.Speed`): bytes per second in 1024 steps with units `B/s`, `KiB/s`, `MiB/s`, `GiB/s`; one decimal below 100, none from 100. The stat has `value` and `unit` and no label (the card's name is the fallback, M5b).

## Private or public
All three manifests are `Private` ([ADR 0045](../adr/0045-frigate-events.md) Decision 5): guests get `sign_in_required` and nothing is fetched for them; with login off everyone sees the cards.

Why: the titles are raw torrent and release names, typed by nobody and not curated. They say what a person in the house downloads, which is personal in the way calendar events (ADR 0061 Q3 = B) and camera events (ADR 0033 Q7 = B) are. The \*arr queues stay public because they show library titles the admin chose to track. The visibility model has one switch per integration, so the speed stat is hidden from guests too; a per-card "show to guests" switch does not exist and would be a new maintainer decision. Hiding only the names behind an option (as Jellyfin's `showUsers`) would leave a queue of nameless bars, so it was not chosen.

## Error mapping

| Situation | Code |
|---|---|
| No secret saved and the service asks for one (qBittorrent `403`, Transmission `401`) | `upstream_unauthorized` |
| Wrong password, wrong key, banned address, gate closed (ADR 0062 Decision 3) | `upstream_unauthorized` |
| SABnzbd `401`/`403`, or `200` with `status: false` and an error that starts with `API Key` | `upstream_unauthorized` |
| SABnzbd `200` with `status: false`, another error | `invalid_response` |
| Login or data request answered `429`; Test budget used up | `upstream_rate_limited` |
| Login answered `3xx`, or `200` with a malformed session value | `invalid_response` |
| Transmission `409` twice in a row, or `result` other than `"success"` | `invalid_response` |
| Secret saved for another address or integration | `missing_secret` (no request) |
| Other statuses, body over the cap (4 MiB), broken JSON, timeouts, refused addresses | as every integration (`upstream_status`, `invalid_response`, `upstream_timeout`, `blocked_address`) |

An integration must hand the host's sign-in errors on unchanged (`errors.As` to `*integration.Error`), not turn them into `upstream_unreachable`.

## Acceptance criteria
Each one must be verifiable by an automated test (or by the ui-verifier for visual items).

### M14a1 — session sign-in and qBittorrent
- [x] AC1: Manifest check: `in: "session"` needs a valid `session` (path, body, names, send, expired as ADR 0062 Decision 1) and refuses `name`/`prefix`/`suffix`; `userField` must name a `text` field of the connection; the parts kept for M14b (`json`, `header`, `logout`) are refused for now. The plugin loader refuses `in: "basic"`, `in: "session"`, `userField` and `session` with `unsupported_feature` at their paths (the built-ins-only reference test lists them), and a sourced integration that declares `session` gets `missing_secret` and sends nothing. The browser's manifest reader keeps a connection with these secrets (shared cases).
- [x] AC2: First fetch of a qBittorrent card: exactly one `POST <url>/api/v2/auth/login` (sub-path kept) with a form body holding the user name field and the saved password, `Referer` set to the origin, password not in the URL; later requests carry `Cookie: <name the server gave>=<value>` for both `SID` and `QBT_SID_8080`; the integration's requests and responses hold neither password, cookie nor `Set-Cookie`. Ten fetches at once with no session make one login. With no secret saved no login is made and requests go out bare.
- [x] AC3: Expiry and change: a `403` on a request that carried the session causes one new login and one repeat of that request; a second `403` reaches the integration; a server that always answers `403` gets at most one login a minute (fake clock). Replacing the secret, editing the user name or the address, or removing the connection means the old session value is never sent again; a session is never written to the data directory.
- [x] AC4: Credential gate: a refused login (`401`, `403`, or `200` without a cookie) gives `upstream_unauthorized`; 20 further fetches send nothing, and so does every later one, however long it waits, until the secret changes (new revision), a Test signs in with it, or the process restarts; a login that works clears the gate; `429` gives `upstream_rate_limited` and waits for `Retry-After` within 5 min–1 h (a forced Test does not shorten it); a network error or `5xx` is not counted and shows its own error to every card of the connection.
- [x] AC5: Limits of ADR 0062 Decision 4, each against a second `httptest` server that must see nothing: login answered `302` to it (card fails, not followed); data request redirected to it (no `Cookie`); connection edited or imported to point at it (`missing_secret`, no login). A `Set-Cookie` on a data answer does not change the session sent next. A server echoing the password or the session value in its JSON gives `invalid_value`. With the log captured, failed logins and fetches contain neither value. A link-local address is `blocked_address` with no login.
- [x] AC6: Test button: with a typed secret it signs in, checks `app/version`, and leaves the session map and the saved secret's gate untouched; with the saved secret and a closed gate it forces one try; one refusal budget per origin is shared by cards and Tests (typed or saved): after 4 logins that did not end in a success within a sliding window of 2 hours (a login that this Test itself sent and the service accepted clears it; a Test on a stored session does not), the Test answers `upstream_rate_limited` and sends nothing, also for Tests in parallel; a forced Test never opens a `429` gate. Over `http` the form shows the password wording of the plain-http warning (en + es).
- [x] AC7: `qbittorrent.torrents`: the two GETs of "Cards" with `filter` from `show`; items, states, `eta`, ranking, `limit` and the speed stat as specified, including both `pausedDL` and `stoppedDL`; the value passes `CheckValue` unchanged; the manifest is `Private`, in `builtin.All()`, TTL 30 s, every text in en and es. Playwright against a local fake qBittorrent: add the connection (Test works, password not in `/api/config`), the card shows bars and states in en and es, a guest sees "sign in to see this", the fake saw one login.

### M14a2 — Basic sign-in, Transmission and SABnzbd
- [x] AC8 (M14a2): `in: "basic"`: requests to the bound origin carry `Authorization: Basic base64(user:password)` (UTF-8, empty user allowed, no `userField` allowed); a user name with `:` or a control character is refused when the connection is saved (`invalid_format`); a request redirected to a second server, or a connection moved to it, arrives without the header; a server echoing the header's base64 gives `invalid_value`; with no secret saved no header is sent.
- [x] AC9 (M14a2): The gate covers Basic: a `401` to a request that carried the header closes it on the 5 min / 30 min / 6 h schedule for every card of that connection, and the next non-`401` answer opens it; Test follows AC6's rules.
- [x] AC10 (M14a2): Transmission handshake: the first `POST` gets `409` with `X-Transmission-Session-Id`, the integration repeats it once with that header, both carry the Basic header added by the host; a second `409` is `invalid_response`; the fake server only sees methods `torrent-get` and `session-get`; the RPC address rule (`/transmission/rpc` added unless the path ends in `/rpc`) holds.
- [x] AC11 (M14a2): `transmission.torrents` and `sabnzbd.queue` map items, states (queue-level pause and `error` 1/2/3 included), `eta` (Transmission `-1`/`-2` and SABnzbd `0:00:00` give none; `1:02:03:04` is parsed), percent and the speed stat as specified; SABnzbd sends `apikey` only through the host; values pass `CheckValue` unchanged.
- [x] AC12 (M14a2): Errors as the table above (SABnzbd `status: false` both ways, body over the cap, broken JSON); both manifests are `Private`, in `builtin.All()`, TTL 30 s, texts in en and es; Playwright adds both connections against local fakes (Test works, secrets not in `/api/config`) and shows both cards.

## Design notes

Built in M14a1, where the build differs from or adds to the text above:
- `Connection` gained a `URL` member (the typed address, or the origin of a fixed-origin connection), so the host can bind a session to it.
- A secret saved for a connection whose `in` is `session` but not bound to the current address gives `missing_secret` even when the secret is optional (as the error table says); a connection with no secret saved signs in nowhere.
- The Test button tells a saved secret from a typed one by the saved secret's revision (`Rev != ""`).
Built in M14a2:
- AC9 follows ADR 0062 Decision 3 as amended in the M14a1 review, not the 5 min / 30 min / 6 h schedule of its first wording: a `401` to a request that carried the Basic header closes the gate until the secret changes or a Test with the saved password gets a non-`401` answer; the next non-`401` answer (of a forced Test) opens it.
- Basic has no login: the first request of a key, while the service has not accepted the password, is a probe that takes a slot of the origin's budget; other requests wait for it. A `401` on a password that worked before also counts a slot. Network errors, `5xx` and `429` are not refusals.
- The user name check on save (`:` or control character, `invalid_format` at `options.<userField>`) lives in `integration.CheckConnectionUser`, called by the config validator; the web form has no matching check, it shows the server's refusal.
- SABnzbd's `show` option does not exist (the queue has no finished items to hide); Transmission's stat sums `rateDownload` of every torrent, shown or not.
- Mechanism: [ADR 0062](../adr/0062-basic-and-session-sign-in.md). In `internal/integration`: `SecretSpec.UserField`, `SecretSpec.Session`, constants `SecretInBasic`/`SecretInSession`; `checkSecret` grows the two cases; a `signInTransport` takes the place of `secretTransport` for these kinds (same origin test, same `resp.Request` rule) and talks to a session-and-gate store owned by the `Fetcher`; the store is pruned where the server already calls `Fetcher.Retain`. `carriesSecret` also receives the Basic credential and the session value.
- The login is sent with the fetch's own base transport (outbound rules, TLS choice) and bypasses `http.Client` redirects by construction.
- `internal/secrets` could not be read in the design session (permission rule on the folder). The implementer checks that the placement recorded with a secret (ADR 0023 #75: `in`, `name`) accepts the new `in` values; it only matters for plugins, which cannot use them.
- Transmission uses the old request format (`method`/`arguments`, camelCase fields): every released version accepts it, 4.1 included (deprecated there). The `409` answer's `X-Transmission-Rpc-Version` header (4.1+) is the switch to the new format when a later version drops the old one.
- No new dependency. The lightweight budget is not touched in a measurable way (two small maps, a few kB of UI texts); report JS size in the PRs as usual.
- Plugin reference (`docs/plugins/reference.md`): `in` lists the two values as built-ins only; rows `userField` and `session` marked *built-ins only*.

## Test strategy
- Fixtures handcrafted from the official docs, fictional names only: qBittorrent WebUI API (`torrents/info`, `transfer/info`, login answers of 4.x/5.1 and 5.2+), Transmission rpc-spec 4.0.6 (`torrent-get`, `session-get`), SABnzbd API (`mode=queue`, the two key errors). Under each package's `testdata/`.
- Mechanism tests in `internal/integration` use a small fake integration and `httptest` servers that count logins and record headers, a fake clock (`FetcherOptions.Now`) for the gate, and a second server for every "must see nothing" case. The threat table of ADR 0062 is the checklist.
- Integration tests go through `integration.NewFetcher` with an in-memory `SecretSource`, so the server side asserts what the host added.
- Playwright serves the same fixtures from local `node:http` fakes.

## Security considerations
- Relies on ADR 0061 Q9 = A (Basic: user name as a field, password as the secret, host-built header, bound origin only) and Q10 = A (login on the bound origin, session in memory only, renewed on expiry). Storage, write-only secrets, origin binding and the plain-http warning are unchanged (ADR 0019, ADR 0023).
- A wrong password can still ban NaviDock's address on qBittorrent if the user also keeps guessing in the Test button or restarts often; the gate and the Test budget keep one connection under a default threshold, and the user docs say so.
- Only read requests after sign-in: `GET` for qBittorrent and SABnzbd; Transmission's RPC is `POST` by design and limited to `torrent-get` and `session-get`.
- Both pull requests get the `security-reviewer`.

### Open security decisions
1. **qBittorrent API key (5.2+)** — ADR 0062 "Open question". A: accept a key in the same box (recognised by its `qbt_` prefix, sent as `Authorization: Bearer`, no login); B: password only; C: key only. Recommended: **A**. M14a1 ships as B if unanswered; A then adds one criterion (a `qbt_` secret makes no login and sends the header only to the bound origin).

Not open, but the maintainer may want to know: downloads are `Private` (the stricter choice). Showing them to guests would need a decision.

## Risks / open questions
- qBittorrent's default ban threshold and the `403` on expiry come from its source, not its API page; confirm both against a real install's answers when writing fixtures (fixtures only, never in tests).
- SABnzbd's HTTP status for a wrong key differs between versions; both forms are mapped.
- A user with more than 50 unfinished torrents sees the 50 fastest ranked, not all of them (qBittorrent); Transmission returns every torrent in one answer, capped at 4 MiB.
- Speed units are binary (`MiB/s`) and use `.` as the decimal mark in every language, as other numeric stats.
