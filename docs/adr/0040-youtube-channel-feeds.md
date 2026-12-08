# 0040 — YouTube through public channel feeds, sharing the news feed parser

Status: accepted (M7a). Thumbnails, API keys and OAuth are open security questions in the [M7a spec](../specs/m7a-youtube-channels.md#open-security-decisions-m7).

## Context
The roadmap asks for a YouTube "subscriptions feed / recommended videos" card. What YouTube offers:
- **Public channel and playlist feeds** (Atom 1.0, no key): `https://www.youtube.com/feeds/videos.xml?channel_id=UC…` or `?playlist_id=…`, the newest ~15 uploads per feed. The format is the Atom document Google documents for its push notifications, with `yt:videoId`, `yt:channelId`, a `rel="alternate"` watch link, `published` and `updated` ([YouTube Data API — push notifications](https://developers.google.com/youtube/v3/guides/push_notifications)). The feed URL itself is not formally documented; it has been stable for years but had a period of intermittent 404s in late 2025. A channel's feed includes its Shorts, whose entries link to `/shorts/<id>` instead of `/watch?v=<id>`.
- **YouTube Data API v3** with an API key: public data only, a daily quota (10 000 units by default). `subscriptions.list` with `channelId` returns a channel's subscriptions only if that channel made them public; `mine=true` needs OAuth ([subscriptions.list](https://developers.google.com/youtube/v3/docs/subscriptions/list)).
- **OAuth 2.0** (`youtube.readonly`): the only way to read a private subscription list. Each self-hoster would need their own Google Cloud project and OAuth client; an External app left in "Testing" gets refresh tokens that expire after 7 days ([Google OAuth 2.0 — refresh token expiration](https://developers.google.com/identity/protocols/oauth2#expiration)).
- **Recommendations** ("home" feed): not available. `activities.list` `home=true` is deprecated and returns an empty response ([activities.list](https://developers.google.com/youtube/v3/docs/activities/list)).

Prior art: Glance's `videos` widget takes a list of channel ids and reads the same public feeds, Shorts hidden unless `include-shorts: true`, and tells users to copy the id from the channel's "Share channel → Copy channel ID" menu ([Glance configuration — videos](https://github.com/glanceapp/glance/blob/main/docs/configuration.md#videos)).

The news card (M4e) can already show a channel feed if the user builds the URL, but it orders items by `updated` first (YouTube bumps `updated` when a video's statistics change, so old videos jump to the top), cannot hide Shorts and makes the user build a feed URL.

## Options
1. **Public feeds, user lists channels (no key).** A `youtube.videos` card takes channel ids, channel URLs or playlist ids (up to 50), fetches each feed from the fixed origin `https://www.youtube.com`, merges by `published`, hides Shorts by default. "My subscriptions" = the channels the user lists; a later sub-milestone can import them from a Google Takeout `subscriptions.csv` in the browser. No secret, no quota. *Chosen for M7a.*
2. **Data API v3 with an API key.** Adds handle (`@name`) resolution, durations and view counts, and public subscription lists; needs a connection with a secret, costs quota, and still cannot read private subscriptions or recommendations.
3. **OAuth with the user's own Google client.** The real private subscription list; a new auth flow (client secret, refresh tokens, callback URL), a large setup burden on every user, and 7-day token expiry unless they publish their app. Recommendations still impossible.

For the parser:
- **a. Move the news parser to a shared package `internal/integration/feed`** (exported `Parse`, items with both `Published` and `Updated`), used by news and YouTube. One hardened XML reader (memory bounds, DTD refusal, encodings) instead of two. *Chosen.*
- **b. A second, YouTube-only Atom parser.** Duplicates the hardening that took a review round in M4e.
- **c. Export `news.Parse`.** One integration importing another integration's package couples their versions and tests.

## Decision
Option 1 with parser option a.
- `internal/integration/feed` holds what `news/parse.go` and `news/htmltext.go` hold today (no behaviour change; the news tests keep passing). `feed.Item` keeps `Published` and `Updated` separately; news keeps "updated, else published", YouTube uses "published, else updated".
- The card's entries are normalised by one function shared by option validation and `Fetch`: `UC` + 22 characters, `https://(www.|m.)youtube.com/channel/UC…[/…]`, a playlist id (`PL`, `UU`, `OL` + 10–64 characters), `https://(www.|m.)youtube.com/playlist?list=…`, or a full `https://www.youtube.com/feeds/videos.xml?channel_id=…|playlist_id=…` URL. Handles (`@name`), `/c/` and `/user/` URLs are refused with a help text telling where to copy the channel id (resolving them needs the Data API or scraping a page).
- Requests go only to `https://www.youtube.com/feeds/videos.xml` built by the integration; user text is never used as a URL. The fixed origin means ADR 0019 Q3 (user URLs into the LAN) does not apply.
- Values use the existing `list` view (title, watch link, channel name as `source`, `published` as `time`); no new view and no images (ADR 0019 Q5 = A). The video id is kept out of the value: thumbnails, if approved, can be derived from it later without changing the parser.

## Consequences
- M7a is server-only plus texts: no new view, no UI component, no secret, no new dependency.
- "Subscriptions" are a list the user maintains (≤ 50 channels per card, several cards if needed). The Takeout CSV import (M7f) and Data API/OAuth variants are additive options or new card types; none needs a rewrite of the feed path.
- Up to 50 feed requests per card per TTL (30 min) to YouTube; fetched 4 at a time, each body ≤ 1 MiB, one failing channel does not hide the others. If YouTube retires the feeds, the card shows `upstream_status`, and option 2 becomes the fallback.

## Update (M7e)
Q1 = B: items carry an optional `image`, the thumbnail `https://i.ytimg.com/vi/<id>/mqdefault.jpg` built from the validated id in the video link; `CheckValue` keeps only that exact URL form, and the UI shows it only while "Load icons from other sites" is on. See the [M7e spec](../specs/m7e-youtube-thumbnails.md).
