# M14d — Media: Plex 🔒

## Goal
The user adds a connection to their own Plex Media Server (address + Plex token, with a clear warning that the token reaches the whole Plex account) and puts cards on a board that show what is playing, a grid of recently added covers, and how many items each library holds.

## Scope
- In: integration `plex` (public, one private card), connection + Test, cards `plex.now-playing` (`progress`, stat, private), `plex.latest` (`posters`), `plex.libraries` (`counts`); an `ArtworkImager` for covers from the user's server. User docs page, overview row, gallery screenshots, nav, e2e flow, en + es texts.
- Out (explicitly deferred): signing in through plex.tv (PIN flow, account APIs, server discovery): NaviDock never talks to `plex.tv`; links into Plex Web (they need the server's machine id and usually open `app.plex.tv`); on deck/continue watching; stopping streams (an action); shared/managed users.

## Depends on
- M12a: `posters` view, covers on `progress` items, `ArtworkImager`, guests get no image references (ADR 0064).
- M13a1: `CardSpec.Private` ([ADR 0065](../adr/0065-private-card-types.md)) for `plex.now-playing`.

## Upstream API
Source: the official [Plex Media Server API docs](https://developer.plex.tv/pms/) (2025). The token goes in the header `X-Plex-Token` (the docs allow it as a query argument too; NaviDock never does that). `Accept: application/json` is needed (XML otherwise); `X-Plex-Client-Identifier` is "typically required". During start-up the server answers `503` with `Retry-After`.

| Use | Request | Fields read (`MediaContainer`) |
|---|---|---|
| Test | `GET /library/sections/all` | `Directory[]` present (needs the token; `/identity` does not) |
| Libraries | `GET /library/sections/all`, then per section `GET /library/sections/{key}/all` with `X-Plex-Container-Start: 0`, `X-Plex-Container-Size: 0` | `Directory[]`: `key`, `type` (`movie`, `show`, `artist`, `photo`), `title`, `hidden`; per section: `totalSize` |
| Latest | per matching section `GET /library/sections/{key}/all?sort=addedAt:desc&type=<n>` with `X-Plex-Container-Start: 0`, `X-Plex-Container-Size: <limit>` | `Metadata[]`: `ratingKey`, `type`, `title`, `year`, `addedAt` (Unix s), `thumb`, `grandparentTitle`, `grandparentThumb`, `parentTitle`, `parentThumb` |
| Now playing | `GET /status/sessions` | `Metadata[]`: `type`, `title`, `grandparentTitle`, `parentIndex`, `index`, `viewOffset`, `duration` (ms), `thumb`, `grandparentThumb`, `parentThumb`, `User.title`, `Player.state` (`playing` \| `paused` \| `buffering`), `Player.product`, `Player.title` |
| Cover (host, image route) | `GET /photo/:/transcode?url=<thumb path>&width=<w>&height=<h>&minSize=1&upscale=1` | image bytes |

Plex `type` numbers for `type=`: 1 movie, 2 show, 4 episode, 8 artist, 9 album.

## Connection
- Fields: `url` (required: the server's own address, e.g. `http://192.168.1.10:32400` or its `https://…plex.direct:32400` address; sub-path kept). `InsecureTLS` allowed.
- Secret: `in: header`, `name: X-Plex-Token`, no prefix, required. The secret's help text **starts with the warning** (en): "A Plex token gives access to your whole Plex account, not only this server. NaviDock sends it only to the server address above, never to plex.tv." (es: "Un token de Plex da acceso a toda tu cuenta de Plex, no solo a este servidor. NaviDock solo lo envía a la dirección del servidor de arriba, nunca a plex.tv."), then where to find it (Plex Web → an item → ⋯ → Get Info → View XML → `X-Plex-Token` in the address).
- **Refused address**: a connection whose host is `plex.tv` or ends in `.plex.tv` (case-insensitive) is `blocked_address` in `Fetch`, `TestConnection` and `ImageURL`, before any request. `app.plex.tv` included.
- Every request sets `Accept: application/json`, `X-Plex-Product: NaviDock`, `X-Plex-Client-Identifier: navidock` (constants, not secrets).

## Cards

| Card | View | Options | TTL | Size | Guests |
|---|---|---|---|---|---|
| `plex.now-playing` | `progress`, `stat: true` | `connection`, `showUsers` (default off), `covers` (default on) | 30 s | 2×2 | `sign_in_required` (`private`) |
| `plex.latest` | `posters` | `connection`, `kind` (`all` default, `movies`, `shows`, `music`), `limit` (1–24, default 12) | 10 min | 4×2 | titles, no covers (ADR 0064 Decision 7) |
| `plex.libraries` | `counts` | `connection` | 10 min | 2×2 | yes |

- **now-playing** item: `title`: movie → `title`; episode → `grandparentTitle` (the show); track → `title`. `subtitle`: episode → `S<parentIndex>E<index> · <title>`; track → `grandparentTitle` (artist); movie → none; then ` · <User.title> · <Player.title>` only with `showUsers`, else ` · <Player.product>`. `progress` = `round(100 · viewOffset / duration)` clamped (none when `duration` ≤ 0); `state` `playing`/`buffering` → `active`, `paused` → `paused`; `eta` = now + (`duration` − `viewOffset`) while playing; `image` with `covers` (movie: `thumb`; episode: `grandparentThumb`; track: `parentThumb` with `shape: square`). Stat = number of sessions. Without `showUsers` no user or player name is in the value.
- **latest**: sections from `/library/sections/all` (not `hidden`) whose `type` matches `kind` (`movies` → `movie` sections with `type=1`; `shows` → `show` sections with `type=4` episodes; `music` → `artist` sections with `type=9` albums; `all` → all three); one request per section, at most 2 at a time; merged newest first by `addedAt`, cut to `limit`. Item: movie → `title`, `subtitle` = `year`; episode → `title` = `grandparentTitle`, `subtitle` = `S<parentIndex>E<index>`, cover from `grandparentThumb`; album → `title`, `subtitle` = `parentTitle` (artist), `shape: square`, cover from `thumb`; `time` = `addedAt`.
- **libraries**: one `counts` item per non-hidden section with `label` = its `title` (data text) and `value` = `totalSize`; up to 20 sections, at most 2 requests at a time; a section whose count fails is left out; all failing fails the card.
- **Imager**: a response `thumb` path is used only if it matches `^/library/metadata/([1-9][0-9]{0,9})/thumb/([0-9]{1,12})$`; anything else (absolute URLs, `/:/resources/...`) gives no image. Target = `p-<ratingKey>-<stamp>` (poster, 2:3) or `s-<ratingKey>-<stamp>` (square), pattern `^[ps]-[1-9][0-9]{0,9}-[0-9]{1,12}$`, and must be in the last value. `ImageURL` = `<url>/photo/:/transcode?url=%2Flibrary%2Fmetadata%2F<rk>%2Fthumb%2F<stamp>&width=240&height=360&minSize=1&upscale=1` (`300×300` for `s-`), rebuilt from the two numbers only. `ArtworkTarget` true. The host adds `X-Plex-Token` (bound origin only).

## Acceptance criteria
- [x] AC1: `plex` manifest valid and in `builtin.All()`: public integration, `plex.now-playing` has `private: true`, connection with `url`, `InsecureTLS`, secret header `X-Plex-Token`; every text in en and es; the secret help text begins with the account-wide warning in both languages and the connection dialog shows it (Playwright).
- [x] AC2: A connection to `https://plex.tv`, `https://app.plex.tv`, `HTTPS://Foo.Plex.TV:443` gives `blocked_address` from Fetch, Test and `ImageURL` with no request; `https://x.plex.direct:32400` and LAN addresses are accepted. Through `integration.NewFetcher`, the token reaches only the bound origin as a header (never in a URL; a redirect to a second server arrives without it).
- [x] AC3: Test calls `GET /library/sections/all` with `Accept: application/json` and the two `X-Plex-*` constants; `401` → `upstream_unauthorized`.
- [x] AC4: `plex.now-playing` maps movie, episode and track sessions (playing, paused, buffering) to items, states, progress, eta, covers and stat as specified; `showUsers` off leaves no `User.title`/`Player.title` in the value; `covers` off leaves no `image`; guests get `sign_in_required` and nothing is fetched for them; passes `CheckValueWith`.
- [x] AC5: `plex.latest` requests only matching, non-hidden sections with `sort=addedAt:desc`, `type` and the container headers, at most 2 at once; merges by `addedAt`, cuts to `limit`, maps titles, subtitles, shapes and covers; passes `CheckValueWith` (`posters`).
- [x] AC6: `plex.libraries` returns one count per non-hidden section from `totalSize` (container size 0), leaves failed sections out, fails when all fail; passes `CheckValueWith`.
- [x] AC7: Images: only thumb paths matching the pattern become targets; targets not in the last value or not matching are `404` with no request; the transcode URL is built from the numbers only and the fake server sees `X-Plex-Token` on it; `ArtworkTarget` is true; guests' values hold no `card-image:` reference (ADR 0064 Decision 7, one test).
- [x] AC8: Errors: `401` → `upstream_unauthorized`; `503` (start-up) and other `5xx`, `404` → `upstream_status`; XML or non-JSON answer, body over 4 MiB, or no `MediaContainer` → `invalid_response`; every request is a `GET`.
- [x] AC9: Docs: `docs/user/integrations/plex.md` (the token warning first, how to find the token, that NaviDock never contacts plex.tv, use the server's own address, now playing is signed-in only and names are opt-in, guests see covers as placeholders, refresh rates), overview row, gallery entries with screenshots, nav; docs tests and the strict build pass.
- [x] AC10: Playwright against a local fake Plex (JSON + tiny JPEG): add the connection (warning visible, Test works, token not in `/api/config`), add the three cards, see bars, a cover grid and counts in en and es; a guest sees "sign in to see this" on now playing and placeholders on latest.

## Design notes
- Package `internal/integration/plex`, URL connection like `jellyfin`; a `get(ctx, env, base, path, query, headers, v)` helper that adds the constant headers and the container headers when asked.
- **Why `plex.now-playing` is private and the others are not**: it shows titles being watched (and, opted in, who and on which device); latest and libraries show the library the admin curates, as `jellyfin.latest` and `jellyfin.libraries` do.
- Fixtures handcrafted from the samples in the PMS docs (fictional titles, users and players), in `internal/integration/plex/testdata/` with a `README.md`: `sections.json` (movie, show, artist, a hidden photo section), `section-count-<key>.json`, `section-latest-movies.json`, `section-latest-episodes.json`, `section-latest-albums.json`, `sessions.json` (movie playing, episode paused, track buffering), `sessions-empty.json`, `unauthorized.html`, `cover.jpg`.

## Implementation notes
- Beyond the spec: a redirect that leaves the connection's scheme and host (plex.tv included) is refused as `blocked_address` instead of being followed without the token, so no request goes anywhere else.
- Test accepts an answer with a `MediaContainer` and no `Directory` (a server with no library yet): the token is already proven by the 401 check.
- `plex.latest` leaves out a library whose request fails and fails only when all fail (like libraries); `hidden` is read as a boolean or a number.

## Security considerations
- Relies on ADR 0061 **Q11 = A**: Plex is allowed with a warning in the connection form that a Plex token reaches the whole account; the token is sent only to the user's server address, never to `plex.tv`. Implemented by: host-injected header bound to the connection's origin (ADR 0023), refusal of `plex.tv` hosts in the integration, no plex.tv URL anywhere in the package, the token never in a query string, and the help text warning.
- Covers rely on ADR 0061 **Q4 = A** as applied by ADR 0064 (image route, signed-in only, everyone while login is off; guests get no image references), with the user's own Plex server as the only source and no response-reported address ever fetched (thumb paths are validated and rebuilt from integers).
- `plex.now-playing` private and user/device names opt-in: the privacy default of this milestone, not a security answer.
- No open security decision. The PR gets the `security-reviewer`.

## Risks / open questions
- Not confirmed from the docs: `/library/sections/all` on older servers (the long-standing `/library/sections` may be the only one there; the fixtures follow the docs), the `sort=addedAt:desc` and `type=` filters on `/library/sections/{key}/all` (documented as a pattern by `/sorts`, not in the sample), and the `/photo/:/transcode` parameters (`url`, `width`, `height`, `minSize`, `upscale`; the docs show only error samples). If transcode is refused on a server, the image fails and the placeholder shows.
- A home user may type a `plex.direct` address whose certificate only matches that name; the docs explain both choices.
