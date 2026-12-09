# M18d — One "now playing" over Jellyfin, Plex and Emby

Design: no new ADR. Same shape as [ADR 0071](../adr/0071-merged-downloads-card.md) (a new built-in integration without a connection, one optional `connection` field per source, one shared exported `Read` per source, one warning row per failed source, an error only when all fail) on [ADR 0060](../adr/0060-cards-with-several-connections.md) unchanged. It depends on M18a and M19a1 (the three sources). Privacy follows M18c: the card is as private as its strictest source.

## Goal
A user with a Jellyfin, Plex and/or Emby connection adds one **Now playing** card. It lists what each server is playing right now, each row saying which server it comes from. When one server is down, the others are still shown.

## Scope
- In:
  - `jellyfin`, `plex` and `emby` export `Read(ctx, conn, env, showUsers) ([]nowplaying.Session, error)` (small helper package `internal/integration/nowplaying`), built on the request and parser their own now-playing cards use. Those cards do not change.
  - New built-in `nowplaying` (package `internal/integration/nowplayingcard`) with the card `nowplaying.sessions`, registered in `builtin.All()`, category `media`.
  - User docs (integration page, catalog tile, `cards.md`, menu, screenshot), en + es texts, one Playwright test.
- Out: covers (the image route belongs to each source's own card), two servers of one product on one card (add a second card, ADR 0060), playback controls.

## Acceptance criteria
- [ ] AC1 *(sources unchanged)*: `jellyfin.now-playing`, `plex.now-playing` and `emby.now-playing` return what they return today (existing tests unchanged and green); each package's `Read` returns the sessions of that card's value (title, subtitle, summary, url, progress, state, eta) without covers.
- [ ] AC2 *(manifest)*: `nowplaying` is in `builtin.All()`, valid, category `media`, no connection, `Private`, one card `nowplaying.sessions` (`progress`, `Stat: true`, TTL 30 s, 2×2) with optional `connection` fields `jellyfin`, `plex`, `emby` (in that order), `showUsers` (boolean, off) and `limit` (1–50, 10). Every label, help and warning key exists in `en` and `es`. A card with no server chosen is refused with `required` on the three fields.
- [ ] AC3 *(merged value)*: with the three servers answering from fixtures through `integration.NewFetcher`, each gets only its own requests and credential, nothing goes to an empty field. Rows are ordered by source (Jellyfin, Plex, Emby), then subtitle (user), then title; each row's subtitle starts with the server's connection name (the product name when it has none). Without `showUsers` no user or device name is in the value. The stat is the number of sessions (before `limit`); the value passes `CheckValue`.
- [ ] AC4 *(one server down)*: a chosen server may answer 401, 500, broken JSON, time out or have no usable secret. The value then holds the other servers' rows, preceded by one row with `state: "warning"` and a `titleKey` (`<source>Auth` for `missing_secret` and `upstream_unauthorized`, `<source>Down` otherwise), never an upstream message, not counted against `limit`. When every chosen server fails, `Fetch` returns the first one's error in field order.
- [ ] AC5 *(private, guests)*: for a guest `GET /api/values` answers `sign_in_required` for a `nowplaying.sessions` card without fetching any source, and the guest config drops its options. Jellyfin and Emby's own now-playing cards stay public, Plex's private, as before.
- [ ] AC6 *(Playwright)*: against local fake Jellyfin, Plex and Emby servers, a Now playing card added through the UI shows rows of all three with their server names and its name in Spanish; after the fake Plex answers 500 and the value is fetched again, the other rows remain with one translated warning row.

## Design notes
- Options: `{"jellyfin": "<id>", "plex": "<id>", "emby": "<id>", "showUsers": false, "limit": 10}`.
- Fetch copies `downloadqueue`: one goroutine per source, `env.HTTP = env.ClientFor(key)`, then `pkg.Read`; a panic in one source is that source's error.
- No config schema bump; the contract stays version 1.

## Test strategy
Go table-driven, `httptest` only; the sources' session fixtures (`testdata/`) are reused. The guest test copies `internal/server/agenda_private_test.go`; Playwright copies `web/e2e/agenda.e2e.ts` (port 4889 locally).

## Security considerations
- Nothing new in the model: secrets stay per connection and are injected by the host with one client per connection (ADR 0060); this package never sees a key or token. Built-ins only.
- Mixed privacy is settled as in M18c (ADR 0061 Q3 = B): Plex's now playing is private (ADR 0045, 0065) and Jellyfin's and Emby's are public, so the merged card is private, the strictest of its sources. A guest never reaches any source through it, not even a public one. A user who wants guests to see Jellyfin or Emby sessions keeps their own now-playing cards.
- User and device names are left out unless `showUsers` is on, as in the source cards (ADR 0025 Decision 3). Errors never carry upstream messages.
- Touches the `security-reviewer` trigger list (outbound clients with injected secrets).

### Open security decisions
None.

## Risks / open questions
- One server per product per card (fields are per integration).
- A partial result is cached for the 30 s TTL.
