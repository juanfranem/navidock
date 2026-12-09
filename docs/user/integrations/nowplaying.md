# Now playing (Jellyfin, Plex, Emby)

**Category:** [Media](../integrations.md#media)

One list of everything being played right now, from your Jellyfin, Plex and Emby servers together. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Now playing (Jellyfin, Plex, Emby)

![The Now playing card: streams from a Jellyfin, a Plex and an Emby server in one list, each row naming its server](../../images/cards/nowplaying.sessions.png)

`nowplaying.sessions`: The streams of up to three servers in one list with a progress bar, in the order Jellyfin, Plex, Emby and by user within each, cut to 1–50 items (default 10). Each row's second line starts with the name of the server's connection (the product name if the connection has none): `Living room Jellyfin`, or `Living room Jellyfin · Robin · Chrome` with **Show users and devices** on. The number is how many streams are playing in total. ([in the gallery](../cards.md#nowplayingsessions))

If a server does not answer (it is down, or its key or token was rejected or is missing), the card still shows the others and puts one row at the top for it: "Plex did not answer" or "Plex: check the token", and it is tried again at the next refresh. Only when every server you chose fails does the card show an error. Those rows are not counted in the item limit.

## Connect

No connection needed of its own: the card uses the connections you saved for [Jellyfin](jellyfin.md), [Plex](plex.md) and [Emby](emby.md). Its form has one choice per server, each listing the connections of that product (**Manage connections** opens the dialog); leave a server on **Not used** to skip it, and choose at least one. To read two servers of the same product, add a second card. Removing a connection that a Now playing card uses is refused until you change the card. The covers of the single cards are not shown here.

## Key permissions

NaviDock only sends read requests and does not check what the credentials allow. Each server is asked with its own key or token: a credential is only ever sent to the address it was saved for, and never to another server.

## Options

### `nowplaying.sessions`

| Option | Meaning | Default |
|---|---|---|
| `jellyfin` | The Jellyfin server to read, or "Not used" | not used |
| `plex` | The Plex server to read, or "Not used" | not used |
| `emby` | The Emby server to read, or "Not used" | not used |
| `showUsers` | Show who is watching and on which device; turn it on only if everyone who sees the board may know | off |
| `limit` | How many items to show | 10 |

At least one of `jellyfin`, `plex` and `emby` must be chosen.

## Refresh

| Card | Refreshed |
|---|---|
| `nowplaying.sessions` | every 30 seconds |

## What guests see

Guests must sign in to see this card, even when it reads only Jellyfin or Emby: Plex's now playing is hidden from guests, and the merged card is as private as the most private source it can read. To let guests see what Jellyfin or Emby is playing, use their own cards, [`jellyfin.now-playing`](jellyfin.md) or [`emby.now-playing`](emby.md) (see [Connections and secrets](../integrations.md#connections-and-secrets)).
