# M18a — One downloads card over several download clients

Design: [ADR 0071](../adr/0071-merged-downloads-card.md) (no service "kind" in the contract; shared `Read` per client; upload in the stat label; `titleKey` on `progress` items). It applies [ADR 0060](../adr/0060-cards-with-several-connections.md) (cards with several connections) unchanged and builds on [ADR 0062](../adr/0062-basic-and-session-sign-in.md) (host-side sign-in), [ADR 0024](../adr/0024-media-views.md) (`progress` view) and [ADR 0045](../adr/0045-frigate-events.md) (`titleKey`). It depends on M12c (ADR 0060 in place) and M14a (the three clients).

## Goal
A user who already has qBittorrent, Transmission and/or SABnzbd connections adds one **Downloads** card. It shows every client's queue together, most relevant first, each row saying which client it comes from, with the total download speed as the stat and the total upload speed beside it. When one client is down, the others are still shown.

## Scope
- In:
  - Helper `internal/integration/downloads`: `Snapshot{Items, Down, Up}` and `Query{Show, Limit, Now}`.
  - `qbittorrent`, `transmission`, `sabnzbd`: export `Read(ctx, conn, env, Query) (downloads.Snapshot, error)` and build their own `Fetch` on it, so their single cards do not change. qBittorrent also reads `up_info_speed` from the `transfer/info` it already asks for. Transmission adds `rateUpload` to its `torrent-get` fields.
  - New built-in integration `downloads` (package `internal/integration/downloadqueue`) with the card `downloads.queue`, registered in `builtin.All()`.
  - `progress` items may carry `titleKey` (Go check, TS reader, shared cases, `ProgressView`).
  - User docs: `docs/user/integrations/downloads.md`, the card in `docs/user/integrations.md` and `docs/user/cards.md`.
- Out (explicitly deferred): a service "kind" in the contract and plugin download clients (ADR 0071 Decision 1); NZBGet and Deluge (M19b adds them to this card: one field and one `Read` each); two servers of one client on one card (add a second card, ADR 0060); pause/resume actions on this card (M17b covers the single cards); per-client speed rows; covers.

## Acceptance criteria
Each one must be verifiable by an automated test (or by the ui-verifier for visual items).
- [x] AC1 *(single cards unchanged)*: `qbittorrent.torrents`, `transmission.torrents` and `sabnzbd.queue` return exactly the values they return today for every existing fixture (existing tests unchanged and green). Each package's `Read` returns the same items plus `Down`. `Up` is the `up_info_speed` of qBittorrent and the sum of `rateUpload` over Transmission's torrents (new fixture fields from the official API docs). `Up` is 0 for SABnzbd. A negative or missing upload value counts as 0 and is not an error.
- [x] AC2 *(card manifest)*: `downloads` is in `builtin.All()`. Its manifest is valid, has no connection, is `Private`, and has one card `downloads.queue` (`progress`, `Stat: true`, TTL 30 s, 2×2). Its fields are `qbittorrent`, `transmission`, `sabnzbd` (optional `connection` fields naming those integrations, in this order), `show` (`downloading` | `all`, default `downloading`; SABnzbd ignores it) and `limit` (1–50, default 10). Every label, help and warning key exists in `en` and `es`. A card with no client chosen is refused on save with `required` on the three connection fields.
- [x] AC3 *(merged value)*: with the three clients answering from fixtures through `integration.NewFetcher`, each client gets only its own requests, carrying only its own credential: the qBittorrent session cookie, Transmission Basic and session id, the SABnzbd `apikey`. Nothing goes to a client whose field is empty. Items from all clients are merged and ordered by `downloads.Rank`, then cut to `limit`. Each item's `subtitle` starts with the client's name (`qBittorrent · 1.5 MiB/s`, `Transmission`, `SABnzbd`). The stat value and unit are the summed download speed (`downloads.Speed`). `Stat.Label` is `↑ <summed upload>`, or empty when no client that answered reports upload. The value passes `CheckValue` unchanged.
- [x] AC4 *(one client down)*: a chosen client may answer 401/403, 500 or broken JSON, time out, refuse a sign-in, or have no usable secret. The value then still holds the other clients' items and speeds, preceded by one row per failed client with `state: "warning"`, no progress, and a `titleKey`: `<client>Auth` for `missing_secret` and `upstream_unauthorized`, `<client>Down` otherwise. These rows never carry an upstream message. They do not count against `limit`, and the whole list stays within 50 items. When every chosen client fails, `Fetch` returns the first one's error in field order.
- [x] AC5 *(`titleKey` on `progress`)*: Go `CheckValueWith` keeps a `progress` item's `titleKey` only when it is a key of the card's manifest texts. It drops an unknown key and keeps the item, and `title` stays required. TS `readProgress` keeps a string `titleKey`. Shared cases in `internal/integration/testdata/progress-cases.json` cover both. `ProgressView` shows the translated text in the UI locale and falls back to `title` (Vitest on the `listTitle` helper it renders with; the Spanish text on screen is checked by AC8).
- [x] AC6 *(private, guests)*: for a caller without write access, `GET /api/values` answers `sign_in_required` for a `downloads.queue` card without fetching it, and the guest config drops its options, like the cards of the three source integrations.
- [x] AC7 *(cache and sign-in)*: the card's cache key changes when any chosen connection, its options or its secret revision changes. A merged card and a `qbittorrent.torrents` card on the same connection share one sign-in. A refused password on that connection counts once against the host's credential gate, not once per card (`httptest` server counting login POSTs).
- [x] AC8 *(Playwright)*: run against local fake qBittorrent, Transmission and SABnzbd servers (the fakes of `qbittorrent.e2e.ts` and `transmission-sabnzbd.e2e.ts`), with the three connections saved. A Downloads card added through the UI shows rows from all three with their client names, the summed speed as the stat, and its name in Spanish. After the fake SABnzbd starts answering 500 and the value is fetched again, the torrent rows remain, with one translated warning row for SABnzbd.

## Design notes
- **Options**: `{"qbittorrent": "<conn id>", "transmission": "<conn id>", "sabnzbd": "<conn id>", "show": "downloading", "limit": 10}`. "Which clients" means which of the three fields are filled. At least one must be (`OptionsValidator`, as `arr.upcoming`).
- **Fetch**: one goroutine per chosen client, each with `env` whose `HTTP` is `env.ClientFor(key)` (and `NewHTTP`/`ClientFor` nil), then `pkg.Read(ctx, &conn, e, downloads.Query{Show: show, Limit: downloads.MaxLimit, Now: now})`. A connection and its client always travel together. Speeds are summed over the clients that answered. The items are prefixed and ranked, and the warning rows go first. Structure, error handling and test layout copy `internal/integration/arrupcoming`.
- **Texts**: catalog name "Downloads (qBittorrent, Transmission, SABnzbd)" / "Descargas (qBittorrent, Transmission, SABnzbd)". Field help says the field is optional, at least one must be chosen, and the server and its credential are the ones saved in Connections. Warning keys: `qbittorrentDown` "qBittorrent did not answer" / "qBittorrent no responde", `qbittorrentAuth` "qBittorrent: check the user and password" / "qBittorrent: revisa el usuario y la contraseña", the same for Transmission, and `sabnzbdAuth` "SABnzbd: check the API key" / "SABnzbd: revisa la clave de la API". `show`, `limit` and their choices come from `downloads.Texts()`.
- **Item text**: `subtitle` = client name, plus ` · <speed>` when the client's own row has a speed today. Product names are not translated (as app names in `arr.upcoming`).
- **Stat**: value and unit from `downloads.Speed(Down)`. `Label` is `"↑ " + downloads.SpeedText(Up)` when at least one torrent client answered, otherwise empty. The text has no words, so it needs no i18n.
- **UI**: no new component. `ProgressView` uses the existing title helper for `titleKey` (as `list`). The add-card form already handles optional connection fields with `integration` (M12c). Report the JS budget in the PR, which should show no visible change.
- No config schema bump. The contract stays version 1, and the only addition is `titleKey` on `progress` items.

## Test strategy
- Go, table-driven, `httptest` only, never the network. Client fixtures already exist under `internal/integration/{qbittorrent,transmission,sabnzbd}/testdata/`. They get the upload fields (`up_info_speed`, `rateUpload`) added from the official API docs, with fictional names. New fixtures only where a case needs one, under `internal/integration/downloadqueue/testdata/`.
- AC3/AC4/AC7 run through `integration.NewFetcher` with an in-memory `SecretSource` and three `httptest` upstreams. The qBittorrent fake answers its login and sets `SID`. The Transmission fake first answers 409 with `X-Transmission-Session-Id`. The SABnzbd fake checks `apikey`. `env.Now` is fixed.
- AC6 is a server test with a temp data dir and a guest session (copy the private-card tests of M14a).
- Vitest: `readProgress` with `titleKey`, the `ProgressView` title in `en`/`es`.
- Playwright (AC8): `node:http` fake servers as in the existing download-client e2e files. `page.route` only where a test must force what `/api/values` answers.

## Security considerations
- Nothing new in the security model. Each secret is the connection's: the qBittorrent password (session kept by the host), Transmission's Basic password, the SABnzbd API key. The host injects them per connection through ADR 0060's one-client-per-connection, bound with the connection's integration and origin (ADR 0019 Q4 = A, ADR 0023). This package never sees them.
- The card is private (`Private: true`, and ADR 0060 Decision 6 would make it private anyway), so guests see nothing, as with the three source integrations (AC6).
- Built-ins only: the fields are compiled in, and plugins cannot name these integrations (ADR 0060 Decision 7). No "kind" opens the card to plugin code (ADR 0071 Decision 1).
- Only the requests the single cards already send (GET for qBittorrent and SABnzbd, Transmission's read-only `torrent-get`). No user text in paths. Failed clients show fixed translated texts, never an upstream message.
- qBittorrent's ban protection (the credential gate, ADR 0062) is per connection and origin, so a second card on the same connection does not spend it twice (AC7).
- The change touches the `security-reviewer` trigger list (outbound clients with injected secrets). Run that review on the PR.

### Open security decisions
None. Secrets stay per connection. Guest rules are those of the source integrations, and the card is private because its sources are. Plugin download clients would need a new decision and are out of scope.

## Risks / open questions
- Field cap: ADR 0060 allows 5 connection fields. NZBGet and Deluge in M19b make exactly 5, so a sixth client needs the cap raised (ADR 0071).
- `Stat.Label` replaces the card name in the `stat` variant and in group rows with `↑ …` (ADR 0071 Decision 3). The ui-verifier should check that it reads well in a 1×1 cell, where the label hides first.
- A partial result is cached for the 30 s TTL, so a failed client is retried on the next fetch. qBittorrent's gate still stops repeated wrong passwords.
- Size: about 600–900 changed lines (three small refactors, one card package, the `progress` `titleKey`, docs, one e2e), so one PR.
