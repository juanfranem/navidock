# Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)

**Category:** [Downloads](../integrations.md#downloads)

One list of everything you are downloading, from your qBittorrent, Transmission, SABnzbd, NZBGet and Deluge together. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)

![The Downloads card: torrents and Usenet downloads from three clients in one list, each row naming its client](../../images/cards/downloads.queue.png)

`downloads.queue`: The downloads of up to five clients in one list, most relevant first (downloading, then error, warning, queued, paused, done; the most complete first within each), cut to 1–50 items (default 10). Each row's second line starts with the client's name: `qBittorrent · 1.5 MiB/s`, `Transmission`, `SABnzbd`, `NZBGet`, `Deluge · 1.5 MiB/s`. The number is the total download speed of all the clients, and beside it the total upload speed as `↑ 512 KiB/s` (SABnzbd and NZBGet have no upload). ([in the gallery](../cards.md#downloadsqueue))

If a client does not answer (the server is down, the password or key was rejected or is missing), the card still shows the others and puts one row at the top for it: "qBittorrent did not answer" or "qBittorrent: check the user and password", and it is tried again at the next refresh. Only when every client you chose fails does the card show an error. Those rows are not counted in the item limit.

## Connect

No connection needed of its own: the card uses the connections you saved for [qBittorrent](qbittorrent.md), [Transmission](transmission.md), [SABnzbd](sabnzbd.md), [NZBGet](nzbget.md) and [Deluge](deluge.md). Its form has one choice per client, each listing the connections of that client (**Manage connections** opens the dialog); leave a client on **Not used** to skip it, and choose at least one. To read two servers of the same client, add a second card. Removing a connection that a Downloads card uses is refused until you change the card.

## Key permissions

NaviDock only sends read requests and does not check what the credentials allow. Each client is asked with its own address and its own password or key: a credential is only ever sent to the address it was saved for, and never to another client.

## Options

### `downloads.queue`

| Option | Meaning | Default |
|---|---|---|
| `qbittorrent` | The qBittorrent server to read, or "Not used" | not used |
| `transmission` | The Transmission server to read, or "Not used" | not used |
| `sabnzbd` | The SABnzbd server to read, or "Not used" | not used |
| `nzbget` | The NZBGet server to read, or "Not used" | not used |
| `deluge` | The Deluge server to read, or "Not used" | not used |
| `show` | Downloads in progress, or all torrents (SABnzbd and NZBGet always show their queue) | downloading |
| `limit` | How many items to show | 10 |

At least one of `qbittorrent`, `transmission`, `sabnzbd`, `nzbget` and `deluge` must be chosen.

## Refresh

| Card | Refreshed |
|---|---|
| `downloads.queue` | every 30 seconds |

## What guests see

Guests must sign in to see this card: it shows what you download, so it is hidden from guests (see [Connections and secrets](../integrations.md#connections-and-secrets)).
