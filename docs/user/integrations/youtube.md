# YouTube

**Category:** [News, weather and calendars](../integrations.md#news-weather-and-calendars)

The newest videos of your channels and playlists, from YouTube's public feeds. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### YouTube

![The YouTube card: the newest videos of a few channels, each with the channel name and when it was published](../../images/cards/youtube.videos.png)

`youtube.videos`: The newest videos of up to 50 channels or playlists, from YouTube's public feeds, as plain-text links with the channel name and time; Shorts are hidden unless you untick "Hide Shorts". The compact style shows how many videos arrived in the last 24 hours. Each video shows a small thumbnail while **Load icons from other sites** is on; the browser downloads it from `i.ytimg.com` (see [Icons and privacy](../dashboards.md#icons-and-privacy)). With the setting off no thumbnail is shown and the browser never contacts YouTube. ([in the gallery](../cards.md#youtubevideos))

## Connect

No connection needed, no account or key. Add a **YouTube** card and list the channels.

### How @handles are resolved

YouTube's public feeds take a channel ID, not a handle. For a `@handle` NaviDock reads that channel's page on `https://www.youtube.com`, takes the channel ID from it, and keeps the answer in memory for a week, so it reads the page of each handle once a week at most (a handle that does not exist or has no channel for an hour). It sends no cookie, account or key, never shows or stores the page, and reads at most 3 MiB of it. Handles are not case-sensitive, and a handle and its channel ID on the same card count as one channel. The memory is emptied when NaviDock restarts, so each handle is read once after a restart too.

A card with many new handles may need a couple of refreshes the first time, because only four pages are read at once.

In some regions YouTube answers with a consent page on another address instead of the channel page. NaviDock never follows that, so the handle then shows an error; the channel ID always works. Use it if a handle stops working.

## Key permissions

None: there is no key and no account.

## Options

- List channels by `@handle` (`@name`, or its address `youtube.com/@name`), by channel ID (copy one from the channel page: description → "Share channel" → "Copy channel ID"), by `youtube.com/channel/…` address, or add playlist addresses. Older `youtube.com/c/…` and `youtube.com/user/…` addresses are not accepted.
- "Import from Google Takeout" fills the list from the `subscriptions.csv` of your Google Takeout export (read in your browser; only the channel IDs are kept, up to 50 per card).

### `youtube.videos`

| Option | Meaning | Default |
|---|---|---|
| `channels` | `@handles`, channel IDs (start with `UC`), channel addresses or playlists, one per line, up to 50 | required |
| `limit` | How many videos to show | 15 |
| `hideShorts` | Leave YouTube Shorts out | on |

## Refresh

| Card | Refreshed |
|---|---|
| `youtube.videos` | every 30 minutes |

## What guests see

Guests see it.
