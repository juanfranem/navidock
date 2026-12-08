# YouTube

The newest videos of your channels and playlists, from YouTube's public feeds. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### YouTube

![The YouTube card: the newest videos of a few channels, each with the channel name and when it was published](../../images/cards/youtube.videos.png)

`youtube.videos`: The newest videos of up to 50 channels or playlists, from YouTube's public feeds, as plain-text links with the channel name and time; Shorts are hidden unless you untick "Hide Shorts". The compact style shows how many videos arrived in the last 24 hours. Each video shows a small thumbnail while **Load icons from other sites** is on; the browser downloads it from `i.ytimg.com` (see [Icons and privacy](../dashboards.md#icons-and-privacy)). With the setting off no thumbnail is shown and the browser never contacts YouTube. ([in the gallery](../cards.md#youtubevideos))

## Connect

No connection needed, no account or key. Add a **YouTube** card and list the channels.

## Key permissions

None: there is no key and no account.

## Options

- List channel IDs (copy one from the channel page: description → "Share channel" → "Copy channel ID"), `youtube.com/channel/…` or playlist addresses; @handles are not accepted.
- "Import from Google Takeout" fills the list from the `subscriptions.csv` of your Google Takeout export (read in your browser; only the channel IDs are kept, up to 50 per card).

### `youtube.videos`

| Option | Meaning | Default |
|---|---|---|
| `channels` | Channel IDs (start with `UC`), channel addresses or playlists, one per line, up to 50 | required |
| `limit` | How many videos to show | 15 |
| `hideShorts` | Leave YouTube Shorts out | on |

## Refresh

| Card | Refreshed |
|---|---|
| `youtube.videos` | every 30 minutes |

## What guests see

Guests see it.
