# M19c — New integrations: Jackett & Tdarr

## Goal
The user adds a connection to their Jackett indexer proxy and/or their Tdarr transcoding server and puts read-only cards on a board: how many indexers work and which ones fail, how long the transcode queue is and how much disk space transcoding has saved.

## Scope
- In: integration `jackett` (public, category `arr`) with connection + Test and cards `jackett.summary` (`counts`) and `jackett.indexers` (`status`, private card, ADR 0065); integration `tdarr` (public, category `media`) with connection + Test and cards `tdarr.queue` and `tdarr.savings` (both `counts`). Docs pages, catalog tiles, gallery entries with screenshots, nav, README rows, e2e flows, en + es texts.
- Out (explicitly deferred): any action (re-queue, pause, run an indexer search), per-node/worker detail in Tdarr, search results from Jackett, charts of history.

## Upstream API
Sources: Jackett's README ("Jackett API", the `/api/v2.0/indexers` endpoint the web UI itself uses) and Tdarr's documentation (docs.tdarr.io, "API" and "Authentication"). Fixtures are handcrafted from those shapes with fictional indexers; no real responses.

| Service | Use | Request | Fields read |
|---|---|---|---|
| Jackett | Test, summary, indexers | `GET /api/v2.0/indexers?configured=true` | per indexer: `id`, `name`, `configured`, `last_error` (empty or missing = ok) |
| Tdarr | Test | `GET /api/v2/status` | `status` (string) |
| Tdarr | Queue, savings | `POST /api/v2/cruddb` with the read query `{"data":{"collection":"StatisticsJSONDB","mode":"getById","docID":"statistics"}}` | `table1Count` (transcode queue), `table2Count` (transcode success or not required, shown as "processed"), `table3Count` (transcode errors), `table4Count` (health-check queue), `table6Count` (health-check errors), `sizeDiff` (GB saved) |

The `POST` is how Tdarr exposes its read-only statistics; the body is a constant, nothing user-controlled enters it.

## Cards
| Card | View | Options | TTL | Size | Guests |
|---|---|---|---|---|---|
| `jackett.summary` | `counts` | `connection` | 5 min | 2×2 | yes |
| `jackett.indexers` | `status` | `connection` | 5 min | 2×3 | no (private card) |
| `tdarr.queue` | `counts` | `connection` | 30 s | 2×2 | yes |
| `tdarr.savings` | `counts` | `connection` | 10 min | 2×2 | yes |

Visibility follows ADR 0045/0065 like the other integrations: both integrations are public; aggregate numbers are visible to guests, while `jackett.indexers` names the trackers the user belongs to (private-tracker membership is personal) and is signed-in only.

## Acceptance criteria
- [x] AC1: `jackett` manifest valid and in `builtin.All()`, category `arr`: URL connection with `InsecureTLS`, a required secret sent as the query parameter `apikey`; every text in en and es; integration public, only `indexers` private.
- [x] AC2: Jackett Test calls `GET /api/v2.0/indexers?configured=true`; `401`/`403` give `upstream_unauthorized`; a body that is not a JSON array gives `invalid_response`. Through `integration.NewFetcher` the key reaches only the connection's origin as `apikey`; a missing key gives `missing_secret` with no request.
- [x] AC3: `jackett.summary` returns the number of configured indexers and the number with a `last_error`; passes `CheckValue`.
- [x] AC4: `jackett.indexers` returns one status row per configured indexer (`ok`, or `error` with a `last_error`), errors first then by name, cut at the view's limit; no link carries the key; guests get `sign_in_required`; passes `CheckValue`.
- [x] AC5: `tdarr` manifest valid and in `builtin.All()`, category `media`: URL connection with `InsecureTLS`, an optional secret in the header `x-api-key`; en and es texts; Test calls `GET /api/v2/status` (a body without `status` is `invalid_response`); with a secret the header reaches only the connection's origin, without one no header is sent and the fetch still works.
- [x] AC6: `tdarr.queue` returns the transcode queue, the health-check queue and the error count (transcode + health-check) as counts; passes `CheckValue`.
- [x] AC7: `tdarr.savings` returns space saved (GB, rounded to a whole number, never negative) and files processed (transcoded or not required) as counts; passes `CheckValue`.
- [x] AC8: Errors for both: `401`/`403`, `404`, `5xx` map through `StatusError`; a body that is not JSON, lacks its fields or is over 1 MiB is `invalid_response`; unusable options or address give `not_configured`.
- [x] AC9: Docs: `docs/user/integrations/jackett.md` and `tdarr.md` with the standard header, catalog tiles, gallery entries with screenshots, nav and README rows; docs tests and the strict docs build pass.
- [x] AC10: Playwright against local fake Jackett and Tdarr servers: add each connection and its cards, see counts and status rows; the secrets are not in `/api/config`.

## Design notes
- Own packages `internal/integration/jackett` and `internal/integration/tdarr`, copying the small helpers of audiobookshelf (base URL, `get`) to keep packages independent.
- Jackett's key is a `query` secret (`SecretSpec{In: "query", Name: "apikey"}`, ADR 0023): the host adds it to requests on the connection's origin only. Links are built from the connection URL alone, never from upstream URLs.
- Tdarr's key is optional (`SecretSpec.Optional`, ADR 0045 as with Frigate): servers without API-key protection work with none.
- `last_error` text from Jackett is not shown: it only maps the row to the `error` state, so no upstream text reaches the UI.

## Security considerations
Nothing new is open. Both secrets use the existing host-side modes (query parameter for Jackett, header for Tdarr); the integrations never read or log them. Tdarr's single `POST` has a constant body. Jackett's indexer names are shown only to signed-in users.

## Risks / open questions
- Jackett's `/api/v2.0/indexers` is the web UI's endpoint rather than a documented stable API; other dashboards call it with `apikey` as a query parameter.
- Known limitation: that endpoint sits behind Jackett's cookie login, so the API key works there only when no admin password is set in Jackett. With a password the answer is the login page and Test and both cards fail with `invalid_response`. Password support is out of scope (it would be a new auth mode).
- `table2Count` is Tdarr's "Transcode: Success/Not required", so the card calls it "Files processed", not "transcoded".
- The meaning of Tdarr's `table1Count`..`table6Count` (1-3 transcode queue/success/error, 4-6 the same for health checks) is taken from how other dashboards read the statistics document, not from a formal schema; a missing field is `invalid_response`.
