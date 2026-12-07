# M7a — YouTube: latest videos from channels (no key)

Design: [ADR 0040](../adr/0040-youtube-channel-feeds.md) (public channel feeds, shared feed parser); contract [ADR 0014](../adr/0014-integration-contract.md)–[0018](../adr/0018-integration-network-and-access.md). Answers used: [ADR 0019](../adr/0019-m4-security-decisions.md) **Q5 = A** (plain text, no images). Q3 does not apply (fixed origin), no secret, no connection. Depends on M4e (feed parser). Independent of every open M7 security question below.

## Goal
A user adds a "YouTube" card, lists the channels (or playlists) they follow, and sees the newest videos as plain text links with the channel name and time, Shorts hidden unless they ask for them; the `stat` variant shows how many videos arrived in the last 24 hours.

## Scope
- In: `internal/integration/feed` (the news parser and HTML-to-text moved out of `news`, exported `Parse`, items with `Published` and `Updated`); `news` switched to it with no behaviour change; `internal/integration/youtube` (manifest, entry normalisation + `OptionsValidator`, fetch, merge, Shorts filter, `stat`); registration in `builtin.All()`; `en`/`es` texts; handcrafted fixtures; README integrations list; the `new-integration` skill points at `feed` for feed-based integrations.
- Out: thumbnails (M7e, Q1); `@handle`, `/c/` and `/user/` URLs (need the Data API or page scraping); Data API key and OAuth (Q2); Google Takeout import (M7f); durations, view counts, live/upcoming badges; video descriptions as summaries.

## Acceptance criteria
- [x] AC1: `internal/integration/feed` exports `Parse(body []byte, base *url.URL) (Feed, error)` with `Feed{Title, Items}` and `Item{Title, URL, Summary, Published, Updated}`; the parser, HTML-to-text and their unit tests (memory bound, DTD refusal, encodings, dates, relative links) move there unchanged; `news` uses it with "updated, else published" and every existing `news` test passes unmodified.
- [x] AC2: manifest `youtube`, card `youtube.videos`: fields `channels` (`list` of `text`, required, `maxItems` 50), `limit` (`number` 1–50, default 15), `hideShorts` (`boolean`, default `true`); view `list`, `stat: true`, TTL 30 min, default size 2×4; labels and help in `en`/`es` (help says where to copy a channel id: channel page → description → "Share channel" → "Copy channel ID"); `GET /api/integrations` lists it and a card saved through `PUT /api/config` on the real server is accepted.
- [x] AC3: entry normalisation (table test, shared by `ValidateOptions` and `Fetch`), surrounding spaces trimmed: `UC`+22 of `[A-Za-z0-9_-]` → `channel_id`; `https://www.youtube.com/channel/UC…`, also `youtube.com`, `m.youtube.com`, `http`, trailing path or query → `channel_id`; playlist id `^(PL|UU|OL)[A-Za-z0-9_-]{10,64}$` and `https://www.youtube.com/playlist?list=…` → `playlist_id`; `https://www.youtube.com/feeds/videos.xml?channel_id=…|playlist_id=…` → the same. Everything else (`@name`, `/c/…`, `/user/…`, `youtu.be`, other hosts, ids of the wrong length or characters) → problem `invalid_format` at `….options.channels[i]`.
- [x] AC4: `Fetch` requests only `GET {base}/feeds/videos.xml` with exactly one query parameter (`channel_id` or `playlist_id`) built with `url.Values` from the normalised id; entries naming the same feed are fetched once; at most 4 feeds at a time within the 20 s deadline; each body is read with `ReadBody(resp, 1 MiB)`. `New()` uses `https://www.youtube.com`; tests use the unexported `newWithBase` with an `httptest` URL.
- [x] AC5: from the channel fixture each item has `title`, `url` (the entry's `alternate` link, http/https only), `source` = feed title (channel name), `time` = `published`, else `updated`; an entry whose `updated` is newer than another's `published` does not move ahead of it (ordering is by `published`). Items of all feeds are merged, de-duplicated by URL, sorted newest first (undated last) and cut to `limit`.
- [x] AC6: with `hideShorts` true, entries whose link path starts with `/shorts/` are dropped before the limit is applied (the card still fills up to `limit` from the remaining videos); with `false` they are kept as ordinary items.
- [x] AC7: one failing feed does not hide the others; if all fail, the first entry's error is returned. Status mapping through `integration.StatusError`: 404 → `upstream_status` (status 404, YouTube's answer for unknown ids and its intermittent outages), 429 → `upstream_rate_limited`, 5xx → `upstream_status`; HTML or non-Atom XML → `invalid_response`; a body over 1 MiB → `invalid_response`.
- [x] AC8: `stat.value` = number of merged items (after the Shorts filter, before the limit) published after `env.Now() − 24 h`, as text; no unit; `label` = the channel name when the card has one entry, omitted otherwise. The returned value passes `integration.CheckValue("list", true, …)` unchanged.
- [x] AC9: `go test -race ./...` and lint pass; a Playwright flow against the real server with `/api/values` intercepted adds a YouTube card through the type picker (channel id typed, Shorts box checked by default), saves it, and sees the intercepted items rendered as links; an invalid entry (`@name`) shows the translated `invalid_format` error on the field. README lists the card. — *Done: the `invalid_format` error is shown in the save-problems list next to the card (the existing place for server-side option problems; no UI change in M7a). `-race` needs cgo, so on Windows the Go tests ran without it.*

## Design notes
- `feed` package: `news/parse.go` and `news/htmltext.go` move as they are; only `item.time` splits into `Published`/`Updated` and identifiers become exported. `news.merge` computes its time as `Updated` if set, else `Published` (today's behaviour).
- `youtube` package: `type entry struct{ kind, id string }` (`kind` = `channel_id`|`playlist_id`) and `func parseEntry(s string) (entry, bool)`; `ValidateOptions` reports the first bad index per entry; `Fetch` dedupes entries by `kind+id`.
- One `env.HTTP` client is enough: every request goes to the same fixed https origin (the per-source clients of news exist for user URLs).
- Shorts test is on the parsed URL path, not a substring of the whole URL.
- Items carry no summary: YouTube puts descriptions in `media:group/media:description`, which the shared parser does not read; titles are what a glance needs.
- Value budget: 50 titles with links stay far below the 64 KiB cap; no trimming loop needed, but the `CheckValue` round trip in AC8 guards it.

## Security considerations
- Fixed origin `https://www.youtube.com`; user text is only ever an id placed in a query parameter by `url.Values`, never a URL, so the card cannot reach the LAN or another host. Redirects follow the host client's rules (≤ 3, no local after public).
- No secret, no cookies, no account. The server (not the viewer's browser) contacts YouTube; YouTube learns the server's IP and which channels it polls. Nothing remote is loaded by the browser (Q5 = A).
- XML hardening is inherited unchanged from M4e through `feed` (no DTD expansion, attribute/depth bounds, 1 MiB per body, 4 bodies at a time).

## Test strategy
- Fixtures in `internal/integration/youtube/testdata/`, handcrafted from the Atom example in [YouTube Data API — push notifications](https://developers.google.com/youtube/v3/guides/push_notifications) (namespaces `http://www.w3.org/2005/Atom` and `http://www.youtube.com/xml/schemas/2015`, `yt:videoId`, `yt:channelId`, `link rel="alternate"`, `author`, `published`, `updated` with nanoseconds) extended to a full feed with RFC 4287 feed elements and a `media:group` (namespace `http://search.yahoo.com/mrss/`) the parser ignores: `channel.xml` (5 videos, 2 Shorts, one entry with `updated` newer than the next one's `published`), `channel-b.xml` (second channel, one duplicate URL), `playlist.xml`, `not-a-feed.html`. Ids and names are invented; no real channel data.
- `httptest` server routes on the `channel_id`/`playlist_id` query and returns 404/429/500 for chosen ids; a counter asserts duplicates are fetched once and that no more than 4 requests are in flight.
- `feed` tests are the moved news parser tests with their fixtures; `news` tests stay where they are as a regression check.
- Playwright: intercept `/api/values` (YouTube is a fixed external origin, so no local upstream can stand in for it on the real server).

## Open security decisions (M7)

**Answered in [#60](https://github.com/juanfranem/navidock/issues/60): `M7: B A A B`.** Q1 = B (thumbnails loaded by the browser from i.ytimg.com, only while "Load icons from other sites" is on); Q2 = A (no account access; Takeout import only); Q3 = A (recommend a least-privilege Unraid key, accept any key); Q4 = B (start/stop only for signed-in users with write access while login is on; hidden with login off). The text below is the question as asked.
These are for the whole of M7 and go into one `needs-maintainer` issue. **M7a and M7f do not depend on any of them**; M7b/M7c need Q3, M7d needs Q4, M7e needs Q1, anything beyond Takeout import needs Q2.

**Q1 — YouTube thumbnails (M7e).** Feed content is plain text today (ADR 0019 Q5 = A).
- **A. No images.** Titles, channel and time only. Nothing changes.
- **B. Thumbnails loaded by the browser from `https://i.ytimg.com/vi/<id>/mqdefault.jpg`**, built by the server from a validated video id (11 characters `[A-Za-z0-9_-]`), shown only while "Load icons from other sites" is on (the CSP already allows `img-src https:` then, ADR 0008/0011). Each viewer's browser tells Google its IP and that the dashboard was opened.
- **C. Thumbnails proxied by NaviDock** (`GET /api/integrations/youtube/thumb/<id>`, read class, fixed host `i.ytimg.com`, id-validated, JPEG only, ≤ 200 KiB, small in-memory LRU). No viewer IP reaches Google and the CSP stays `img-src 'self'`; adds an image-proxy endpoint and memory use on the server.
- **Recommendation: B** (same opt-in the remote-icons setting already gives; no new server surface).

**Q2 — Reading the user's own subscriptions (and "recommended").** Recommendations are not available from any official API (`activities.list home=true` is deprecated and returns nothing).
- **A. No account access.** The user lists channels; M7f imports a Google Takeout `subscriptions.csv` in the browser (the file never leaves the browser; only the channel ids are saved in the card).
- **B. A + a YouTube Data API key** (connection with a secret, fixed origin `https://www.googleapis.com`, key in the `key` query parameter): resolves `@handles` and imports a channel's subscriptions **only if they are public**. Costs quota; the key is a Google Cloud credential stored like the AEMET key.
- **C. OAuth 2.0 with the user's own Google Cloud OAuth client** (`youtube.readonly`): reads private subscriptions. Needs a new auth flow (client id/secret, callback route, refresh token in `secrets.json`), a per-user Google Cloud setup, and an unpublished ("Testing") app gets refresh tokens that expire after 7 days.
- **Recommendation: A** now; B later only if users ask for handle resolution. Not C.

**Q3 — Which Unraid API key does NaviDock ask for (M7b, M7c)?** An Unraid `ADMIN` key can do anything the web UI can (stop the array, delete containers); `VIEWER` reads everything except API keys (including config, logs and variables). The key is stored like every secret (ADR 0019 Q1 = A: `secrets.json`, 0600, plain).
- **A. Recommend least privilege, accept any key.** The connection help shows a ready-to-copy command, `unraid-api apikey --create --name navidock --permissions "ARRAY:READ_ANY,DISK:READ_ANY,DOCKER:READ_ANY,VMS:READ_ANY,INFO:READ_ANY"`, and the equivalent web UI steps; NaviDock does not check the key's rights.
- **B. A + warn.** "Test" also asks the API what the key may do (if the calling key's permissions are readable) and shows a warning when it has `ADMIN` or any write permission; saving is still allowed.
- **C. Refuse keys with write rights** (Test fails, cards show an error). Safest, but it would also block M7d actions and depends on the permission query being reliable across Unraid versions.
- **Recommendation: A** (B as a follow-up if the permission query proves stable).

**Q4 — Start/stop/restart Docker containers and VMs from the dashboard (M7d).** The Unraid API has the mutations; NaviDock has no "card action" contract yet (M6 Home Assistant toggles need one too). The key then needs `DOCKER:UPDATE_ANY` / `VMS:UPDATE_ANY`.
- **A. Read-only.** No actions in M7; M7d is dropped.
- **B. Actions for signed-in users with write access, only while login is on** (write-class `POST` route with the CSRF check, confirmation for stop/restart, action names from a fixed list, the target id taken from the last fetched value, never typed). With login off actions are hidden: otherwise anyone who reaches NaviDock could control containers with the stored key.
- **C. Like B, but also with login off** (anyone on the network who can open the dashboard can start/stop).
- **Recommendation: B.**

## Risks / open questions
- The feed URL is not formally documented by Google; it had intermittent 404s in late 2025. Per-feed errors keep the rest of the card working; if it disappears for good, Q2 option B is the fallback.
- YouTube may rate-limit a server polling many feeds; 50 channels per card every 30 min with 4 in flight is modest, and a 429 shows `upstream_rate_limited` with the last good value kept (ADR 0016).
- Moving the parser touches news (M4e); AC1 requires the news tests to pass unmodified so the move is provably behaviour-neutral.
