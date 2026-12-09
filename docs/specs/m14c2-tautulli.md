# M14c2 — Media: Tautulli activity, history and recently added

## Goal
The user adds a connection to Tautulli (address + API key) and puts cards on a board that show what is playing on Plex right now, what was watched last, and a grid of covers of what was recently added, without giving NaviDock a Plex token.

## Scope
- In: integration `tautulli` (private), connection + Test, cards `tautulli.activity` (`progress`, stat), `tautulli.history` (`list`), `tautulli.recently-added` (`posters`), an `ArtworkImager` for covers through Tautulli's `pms_image_proxy`. User docs page, overview row, gallery screenshots, nav, e2e flow, en + es texts.
- Out (explicitly deferred): home stats (top users, top platforms: personal and not asked for), libraries (M14d Plex has them), terminating streams (an action), the `apikey` query parameter (removed by Tautulli 2.19 for `/api`).

## Depends on
M12a (the `posters` view, covers on `progress` items, `ArtworkImager`, guest image removal: ADR 0064).

## Upstream API
Sources: [Tautulli API reference](https://docs.tautulli.com/api-reference) and the [v2.18.0 / v2.19.0 changelog](https://github.com/Tautulli/Tautulli/blob/master/CHANGELOG.md) (2.18.0: "Allow X-Api-Key header"; 2.19.0: "Only allow X-Api-Key header for /api"). Every call is `GET <connection URL>/api/v2?cmd=<command>&…` with the header `X-Api-Key`. Answers are wrapped: `{"response": {"result": "success" | "error", "message": …, "data": …}}`.

| Use | Command and parameters | Fields read (in `response.data`) |
|---|---|---|
| Test | `get_tautulli_info` | any object is enough |
| Activity | `get_activity` | `stream_count`; `sessions[]`: `full_title`, `title`, `media_type`, `state` (`playing` \| `paused` \| `buffering`), `progress_percent`, `view_offset`, `duration` (ms), `product`, `player`, `friendly_name`, `rating_key`, `parent_rating_key`, `grandparent_rating_key` |
| History | `get_history&length=<limit>&order_column=date&order_dir=desc` | `data[]`: `full_title`, `title`, `date`/`stopped` (Unix s), `percent_complete`, `friendly_name`, `rating_key` |
| Recently added | `get_recently_added&count=<limit>[&media_type=movie\|show\|artist]` | `recently_added[]`: `title`, `parent_title`, `grandparent_title`, `media_type`, `added_at` (Unix s), `year`, `rating_key`, `parent_rating_key`, `grandparent_rating_key` |
| Cover (host, image route) | `pms_image_proxy&rating_key=<id>&width=<w>&height=<h>&img_format=jpg&fallback=poster` | image bytes |

Tautulli returns numbers as strings in many fields; the parser accepts both.

## Connection
- Fields: `url` (required, sub-path kept, Tautulli's `HTTP_ROOT`). `InsecureTLS` allowed.
- Secret: `in: header`, `name: X-Api-Key`, required. Help: "Settings → Web Interface → API key; Tautulli 2.18 or later".
- Test: `get_tautulli_info` → `result: success`.

## Cards

| Card | View | Options | TTL | Size |
|---|---|---|---|---|
| `tautulli.activity` | `progress`, `stat: true` | `connection`, `showUsers` (default off), `covers` (default on) | 30 s | 2×2 |
| `tautulli.history` | `list` | `connection`, `limit` (1–25, default 10), `showUsers` (default off) | 5 min | 2×2 |
| `tautulli.recently-added` | `posters` | `connection`, `kind` (`all` default, `movie`, `show`, `artist`), `limit` (1–24, default 12) | 10 min | 4×4 |

- **activity** item: `title` = `full_title` (fallback `title`); `subtitle` = `friendly_name · player` when `showUsers`, else `product`; `progress` = `round(progress_percent)` 0–100; `state` `playing`/`buffering` → `active`, `paused` → `paused`; `eta` = now + (`duration` − `view_offset`) while playing; `image` (with `covers`) = `card-image:rk-<id>` of the cover owner (`grandparent_rating_key` for episodes, `parent_rating_key` for tracks with `shape: square`, else `rating_key`). Stat = `stream_count`. Without `showUsers` neither user nor player name is in the value.
- **history** item: `title` = `full_title`; `time` = `stopped` (fallback `date`) as RFC 3339 UTC; `source` = `round(percent_complete)%`; `summary` = `friendly_name` only with `showUsers`; `url` = `<url>/info?rating_key=<id>`; `level` none.
- **recently-added** item: `title` = `title` (for `episode`: `grandparent_title`; for `season`: `parent_title`; for `track`/`album`: `title`); `subtitle` = `year` or the artist (`parent_title` for albums); `time` = `added_at`; `image` = `card-image:rk-<cover owner id>`; `shape` `square` for `artist`, `album`, `track`, else `poster`; `url` = `<url>/info?rating_key=<id>`.
- **Targets**: `rk-<id>` for a poster (2:3), `rks-<id>` for a square cover; wherever this spec writes `card-image:rk-<id>` with `shape: square`, the target is `rks-<id>`.
- **Imager**: targets match `^rks?-[1-9][0-9]{0,9}$` and must be in the card's last value (ADR 0047/0064); `ImageURL` = `<url>/api/v2?cmd=pms_image_proxy&rating_key=<id>&width=240&height=360&img_format=jpg&fallback=poster` (`width=300&height=300&fallback=cover` for `rks-`); `ArtworkTarget` is true for all of them. The host adds `X-Api-Key` (bound origin). The `img` parameter is never sent, so Tautulli never fetches a URL chosen from a response.

## Acceptance criteria
- [x] AC1: `tautulli` manifest valid and in `builtin.All()`: `Private`, connection with `url`, `InsecureTLS`, secret header `X-Api-Key`; every text in en and es; the key never appears in a URL (asserted on every request the fake server sees).
- [x] AC2: Test calls `get_tautulli_info`; `result: "error"` with a key message or `401` → `upstream_unauthorized`; without a key no request (`missing_secret`).
- [x] AC3: `tautulli.activity` maps sessions (movie, episode, track; playing, paused, buffering) to items, states, progress, eta, covers and the stat as specified; with `showUsers` off no user or player name is in the value; with `covers` off no `image` key exists; passes `CheckValueWith`.
- [x] AC4: `tautulli.history` sends `length`, `order_column=date`, `order_dir=desc` and maps title, time, percent, link and opt-in user; at most `limit` items; passes `CheckValueWith`.
- [x] AC5: `tautulli.recently-added` sends `count` and `media_type` (none for `all`), maps titles per media type, shapes, times and image references; passes `CheckValueWith` for the `posters` view.
- [x] AC6: Images: `ImageTargets` returns only `rk-`/`rks-` targets present in the last value; a target not in it, or not matching the pattern, is `404` with no upstream request; `ImageURL` is built from the connection URL and the id only, and the fake server sees `X-Api-Key` on it; `ArtworkTarget` is true.
- [x] AC7: Errors: `401`/`403` → `upstream_unauthorized`; `404`, `5xx` → `upstream_status`; `result: "error"` (other message), body over 2 MiB, non-JSON or no `response.data` → `invalid_response`; every request is a `GET`. Guests get `sign_in_required` and nothing is fetched for them.
- [x] AC8: Docs: `docs/user/integrations/tautulli.md` (what to type, version 2.18+, why no Plex token is needed, user names opt-in, signed-in only, covers come from your Plex through Tautulli, refresh rates), overview row, gallery entries with screenshots (canned covers as M12a's gallery does), nav; docs tests and the strict build pass.
- [x] AC9: Playwright against a local fake Tautulli serving JSON and small JPEG fixtures: add the connection (Test works, key not in `/api/config`), add the three cards, see bars, rows and a cover grid in en and es.

## Design notes
- Package `internal/integration/tautulli`, URL connection like `jellyfin`; one `call(ctx, env, base, cmd, params, v)` helper that checks `response.result` and decodes `response.data`.
- Private (whole integration): activity and history say who watches what. The posters card would be safe for guests (ADR 0064 Decision 7 removes images for them) but the visibility switch is per integration; a mixed setup would need ADR 0065 per-card flags and is not worth a dependency here.
- Fixtures handcrafted from the API reference, fictional titles and users, in `internal/integration/tautulli/testdata/` with a `README.md`: `info.json`, `activity.json` (three sessions), `activity-empty.json`, `history.json`, `recently-added.json` (movie, episode, season, album), `error-key.json`, `cover.jpg` (tiny valid JPEG).

## Security considerations
- A static API key in a header, injected by the host and bound to the connection's origin (ADR 0019, ADR 0023). The header (not `apikey=`) keeps the key out of URLs and logs.
- Covers rely on ADR 0061 **Q4 = A** as applied by ADR 0064: artwork reaches the browser only through the same-origin image route, for signed-in users only (everyone while login is off); guests see placeholders. The source is the user's own server (Tautulli serving the user's Plex artwork); no address reported by a response is ever fetched (`img` is never sent, targets are integers) — the rule of **Q5 = A** applied to Tautulli.
- No open security decision.

## Risks / open questions
- Not confirmed: that `pms_image_proxy` answers image bytes with an image `Content-Type` (the reference lists "Returns: None"); the host's magic-byte check (ADR 0047) protects either way. The exact error message for a wrong key (the test maps any `result: "error"` on Test with `401` or a message containing "API key" to `upstream_unauthorized`).
- Not confirmed: the accepted values of `fallback` (`poster` and `cover` are used by Tautulli's own web UI); a wrong value only changes the placeholder Tautulli draws.
- Tautulli older than 2.18 rejects the header: the docs say 2.18 or later.

## Implementation notes
- Recently added subtitles: `year` for movies and shows, the episode title for episodes, the season name for seasons, the artist for albums and tracks (the spec said year or artist only; an episode tile with the show year was not useful). A season uses its own poster, an episode its show's.
- A `result: "error"` whose message contains "apikey" or "api key" is `upstream_unauthorized` for every call, not only Test. Upstream messages are never copied into errors.
- The recently added card's default size is 4×4 (as `jellyfin.latest-posters`): at 4×2 the grid cut off titles and tiles. The history card labels its option "Show user names" (it has no player in its value).
- Guest handling is enforced by the host (`Private`); `internal/server/values_tautulli_test.go` checks a guest gets `sign_in_required` with zero upstream requests.
