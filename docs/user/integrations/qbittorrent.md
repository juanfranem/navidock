# qBittorrent

The torrents you are downloading, with progress, speed and when they finish. Add its card in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### qBittorrent: torrents

![The qBittorrent torrents card: three downloads with a progress bar, their speed and when they finish](../../images/cards/qbittorrent.torrents.png)

`qbittorrent.torrents`: The unfinished downloads, in the order downloading, error, queued, paused, done and the most complete first within each: progress bar, state, speed and when each ends; the compact style shows the total download speed. ([in the gallery](../cards.md#qbittorrenttorrents))

## Connect

Add a "qBittorrent server" in **Connections** with the address you open qBittorrent's Web UI at, and the user name and password you sign in to the Web UI with. To type the password, see [Connections and secrets](../integrations.md#connections-and-secrets). Test makes a real sign-in.

qBittorrent has no key for this: NaviDock signs in like a browser does and keeps the session only in memory, never on disk. It is sent only to the connection's own address and is dropped when you change the password, the address or the connection.

A wrong password is not retried at once, because qBittorrent bans an address after repeated failures (by default five, for one hour). NaviDock sends at most 4 refused sign-ins to one server, cards and **Test** together, until a sign-in works or 2 hours pass since the oldest of them; when that is spent, **Test** says there were too many wrong passwords and waits. After a refused password a card also waits 5 minutes before the next try, then 30 minutes, then 6 hours. A password you fix on the service is tried again by **Test** with the saved password (once the card's wait allows it) or with the one you type; a successful sign-in resets the count. If qBittorrent is set to skip the password for your network, leave the password empty.

## Key permissions

NaviDock only reads (ADR 0027): the torrent list and the transfer speed. Use an account that is allowed to open the Web UI; it does not need more.

## Options

### `qbittorrent.torrents`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The qBittorrent server | required |
| `show` | Downloads in progress, or all torrents | downloading |
| `limit` | How many items to show (1 to 50) | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `qbittorrent.torrents` | every 30 seconds |

## What guests see

Guests must sign in to see this card: it shows what you download, so it is hidden from guests (see [Connections and secrets](../integrations.md#connections-and-secrets)).
