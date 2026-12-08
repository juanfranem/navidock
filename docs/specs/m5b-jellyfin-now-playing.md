# M5b — Media: Jellyfin now playing, `progress` view & live cards

Design: [ADR 0024](../adr/0024-media-views.md) (`progress` view, stat label fallback), [ADR 0025](../adr/0025-jellyfin-integration.md) (Decision 2: `GET /Sessions?activeWithinSeconds=960`; Decision 3: `showUsers` default off), [ADR 0026](../adr/0026-live-cards-short-ttl.md) (30 s TTL floor, faster polling), [ADR 0017](../adr/0017-integration-values-and-stat-variant.md) (value contract, `stat`). Depends on M5a (connection, `get`, links). ADR 0032 (M6) later lowers the floor to 10 s for built-ins; not part of this milestone.

## Goal
A user adds a "Jellyfin: now playing" card and sees what is being played on the server right now — title, client, a progress bar, playing or paused, and when it ends — refreshed about every 30 seconds while the board is on screen. User and device names stay hidden unless the card asks for them.

## Scope
- In: `progress` view (Go `CheckValue`, `Manifest.View`, TS reader, shared cases file, Svelte renderer with a six-state icon set, one-row and list-section rendering, plugin runtime shape); stat label fallback; `integration.MinTTL` 30 s; poll interval from the board's smallest TTL; `jellyfin.now-playing` card; `en`/`es` texts; fixtures; Playwright flow; README; `new-integration` skill.
- Out: `counts` view (M5c), list `level` (M5d), artwork (open security question), Jellyfin WebSocket push (ADR 0026 Option 3), the 10 s built-in floor (ADR 0032, M6), remote control of sessions (only `GET`).

## Acceptance criteria
- [x] AC1: `integration.CheckValue("progress", …)` accepts `{items: [...]}` (0–50 items, more are cut) with `title` 1–300 (items without one are skipped), `subtitle` ≤ 300, `summary` ≤ 500, `url` as `list`, `progress` an integer 0–100 (anything else dropped), `state` one of `active|paused|queued|warning|error|done` (else dropped), `eta` RFC 3339 (else dropped, stored in UTC); unknown keys or a missing `items` array → `invalid_value`. `Manifest.View` accepts `progress`. Cases live in `internal/integration/testdata/progress-cases.json`, run by Go and Vitest (`readProgress`).
- [x] AC2: the plugin runtime (`internal/plugin/mapping.go`) maps `progress` (array `items`, max 50; `title` required; `progress` as integer; others text) and a handcrafted response maps to a value that passes `CheckValue` unchanged.
- [x] AC3: `integration.MinTTL` is 30 s: a card TTL of 10 s is served as 30 s, for built-in manifests; plugin manifests keep the 5 min floor (`plugin.MinTTL`, ADR 0026 amendment) and errors back off at least 5 min; existing TTLs are unchanged.
- [x] AC4 (Vitest): `pollInterval(ttls)` = `min(60 s, max(30 s, smallest TTL))`, 60 s when the board has no integration cards; the board's values poll uses it and restarts only when ids or interval change.
- [x] AC5: manifest card `jellyfin.now-playing` (label "Jellyfin: now playing"): fields `connection` (required) and `showUsers` (`boolean`, default `false`, with help text); view `progress`, `stat: true`, TTL 30 s, size 2×2; manifest version `1.1.0`; every key in `en` and `es`.
- [x] AC6: request `GET {base}/Sessions?activeWithinSeconds=960` with `Accept: application/json` (sub-path kept); the `httptest` handler asserts `GET` and the injected `Authorization`. Errors as M5a AC4 (401/403, 404, 500, non-JSON, a JSON object instead of an array, body over 1 MiB).
- [x] AC7: mapping, in upstream order, sessions without a named `NowPlayingItem` skipped: title — movie `Name`; episode `SeriesName · S02E05` (`SeriesName · Name` without both numbers, `Name` without a series); audio `Name`; summary — episode `Name`, audio `Artists` joined or `AlbumArtist`, movie `ProductionYear`; `progress` = ⌊`PositionTicks` × 100 / `RunTimeTicks`⌋ clamped to 0–100, absent without a runtime; `state` = `paused` if `PlayState.IsPaused`, else `active`; `eta` = now + remaining time only while playing; `url` = the M5a item link. The value passes `CheckValue("progress", true, …)` unchanged.
- [x] AC8: privacy: with `showUsers` off (or absent) the subtitle is `Client` and the value contains no `UserName` nor `DeviceName`; with it on the subtitle is `UserName · DeviceName` (empty parts left out, the client when both are empty). `stat` = number of sessions shown, no label (the UI shows the card name).
- [x] AC9 (UI): the `progress` renderer shows one row per item with a state icon (inline SVG, translated `aria-label`), title (link if `url`), muted subtitle, a native `<progress max="100">` with an accessible name, and a relative `eta`; one-row cells show the first title and its percentage; empty list → "Nothing playing" style empty text; the `stat` variant without a label shows the card type's translated name. No hard-coded strings (en + es). — *Playwright covers the rows, icons, bars, eta and stat fallback; the one-row cell and the empty text are checked by svelte-check only (no component tests in the repo).*
- [x] AC10 (Playwright): against a local upstream started in the test file: add a Jellyfin connection and a "Jellyfin: now playing" card; the card shows the fixture titles, client names, progress bars and the paused state, no user names; enabling "Show user and device names" shows them; the board polls `/api/values` every 30 s (browser clock); every upstream request is a `GET` with the injected key.

## Design notes
- `progress` Go check sits next to `checkList` in `value.go`; the TS reader in `views.ts` mirrors it (drops what the UI cannot show; does not cut text — the server already did).
- `ProgressView.svelte` + `StateIcon.svelte` (six inline SVG states). `IntegrationCard` dispatches on `view`; for one-row cells the row text is `"42 %"` formatted with `Intl.NumberFormat(locale, {style: 'percent'})`.
- `pollInterval` lives in `poll.ts`; `Board.svelte` gets each card's `ttlSec` from the catalog.
- Jellyfin: `parseSessions` in `parse.go`, `session`/`playState` structs with only the used fields (`PlayState.{PositionTicks, IsPaused}`, `UserName`, `Client`, `DeviceName`, `NowPlayingItem.{Name, Id, ServerId, Type, SeriesName, ParentIndexNumber, IndexNumber, ProductionYear, AlbumArtist, Artists, RunTimeTicks}`). Ticks are 10⁷ per second.
- Card type is `jellyfin.now-playing`, not `nowPlaying` as ADR 0025 writes it: card names must match `^[a-z][a-z0-9-]{0,30}$` (ADR 0014), and changing that public pattern for one name is not worth it.

## Security considerations
- Only `GET` (asserted in Go tests and Playwright). The key is host-injected as in M5a; nothing new touches secrets, outbound rules or the injector, so no `security-reviewer` trigger beyond M5a's.
- Privacy (ADR 0025 Decision 3): user and device names are omitted from the value — not just hidden in the UI — unless `showUsers` is on, so they never reach the browser or the cache of a guest's board.
- Values are plain text; links only from the connection URL plus a validated id.
- Faster polling (30 s) applies only while a live card is on a visible board; upstream load is one request per card per ~30 s.

## Test strategy
- Fixtures in `internal/integration/jellyfin/testdata/`, handcrafted from the Jellyfin OpenAPI 12.4.0 document (schemas `SessionInfoDto`, `PlayerStateInfo`, `BaseItemDto`; operation `GetSessions`): `sessions.json` (a playing episode, a paused movie, a playing audio track with artists, an idle session without `NowPlayingItem`, a live channel without `RunTimeTicks`, an item without `Name`), `sessions-empty.json`. Fictional names only.
- Go table tests through `httptest` and the `Fetcher` (no network); fixed `env.Now` for `eta`.
- Vitest: shared progress cases, `pollInterval`, Board wiring via `pollValues` options.
- Playwright: local `node:http` upstream, `page.clock` for the poll interval.

## Risks / open questions
- Jellyfin reports `PositionTicks` only on progress check-ins (about every 10 s); the shown percentage can lag by that much plus the TTL.

## Verification
Done locally (Windows): `go test ./...` (1415 passed; CI runs `-race`), golangci-lint v2.15.0 (0 issues), prettier, eslint, svelte-check (0 errors), Vitest (473 passed), `npm run build`, full Playwright (148 passed). Initial JS 61.5 kB gzip (M5a: 59.7 kB); the progress renderer lives in the existing lazy Dashboard chunk (6.9 kB gzip), no new chunk.
