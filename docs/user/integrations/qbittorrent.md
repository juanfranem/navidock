# qBittorrent

**Category:** [Downloads](../integrations.md#downloads)

The torrents you are downloading, with progress, speed and when they finish. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### qBittorrent: torrents

![The qBittorrent torrents card: three downloads with a progress bar, their speed and when they finish](../../images/cards/qbittorrent.torrents.png)

`qbittorrent.torrents`: The unfinished downloads, in the order downloading, error, queued, paused, done and the most complete first within each: progress bar, state, speed and when each ends; the compact style shows the total download speed. ([in the gallery](../cards.md#qbittorrenttorrents))

## Connect

Add a "qBittorrent server" in **Connections** with the address you open qBittorrent's Web UI at, and the user name and password you sign in to the Web UI with. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. Test makes a real sign-in.

qBittorrent has no key for this: NaviDock signs in like a browser does and keeps the session only in memory, never on disk. It is sent only to the connection's own address and is dropped when you change the password, the address or the connection.

A wrong password is not retried: qBittorrent bans an address after repeated failures (by default five, for one hour). After a refused password the card keeps saying so and NaviDock does not try that password again by itself, however long you wait. To try again, fix the password and press **Test**: with a new password typed in the form, or with the saved one, it signs in once and, when it works, the card follows. Saving a new password also starts fresh. NaviDock also sends at most 4 refused sign-ins to one server, cards and **Test** together, within 2 hours; when they are spent, **Test** says there were too many wrong passwords and waits until the oldest one is 2 hours old. If qBittorrent is set to skip the password for your network, leave the password empty.

## Key permissions

NaviDock reads the torrent list and the transfer speed (ADR 0027), and only pauses or resumes if you turn on actions. Use an account that is allowed to open the Web UI; it does not need more.

**Pause and resume.** With login on, a signed-in user, and **Allow actions** ticked on the connection (**Settings** → **Connections**; off by default), the card gets **Pause** or **Resume** on each torrent and **Pause all** / **Resume all** above the list. They need no confirmation and do nothing else: no delete, no change of files or settings. The merged [Downloads](downloads.md) card never shows them. NaviDock asks the server's API version first and sends `stop`/`start` (qBittorrent 5) or `pause`/`resume` (older), for that torrent's hash or for all torrents. With the checkbox off, or for a guest, nothing is sent to qBittorrent. See [Actions](../integrations.md#actions).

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
