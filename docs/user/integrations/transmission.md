# Transmission

**Category:** [Downloads](../integrations.md#downloads)

The torrents you are downloading, with progress, speed and when they finish. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Transmission: torrents

![The Transmission torrents card: three downloads with a progress bar, their speed and when they finish](../../images/cards/transmission.torrents.png)

`transmission.torrents`: The unfinished downloads, in the order downloading, error, warning, queued, paused, done and the most complete first within each: progress bar, state, speed and when each ends; a torrent with a tracker problem shows the message. The compact style shows the total download speed. ([in the gallery](../cards.md#transmissiontorrents))

## Connect

Add a "Transmission server" in **Connections** with the address of its web interface (NaviDock adds `/transmission/rpc` itself, unless the address already ends in `/rpc`; a sub-path behind a reverse proxy is kept), and the user name and password of the RPC. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. If Transmission lets your network in without a password, leave both empty; if it requires one and none is saved, the card shows "refused the credentials".

NaviDock sends the user name and password as HTTP Basic, only to the connection's own address and never after a redirect to another one. It is not kept anywhere but the secrets file, like a key.

A refused password is not retried: after Transmission answers 401 the card keeps saying so and NaviDock does not send that password again by itself, however long you wait. To try again, fix the password and press **Test**: with a new password typed in the form, or with the saved one, it asks once and, when it works, the card follows. Saving a new password also starts fresh. A few requests already on their way when the password is changed on the daemon may still be refused. NaviDock also keeps the refused passwords it sends to one server, cards and **Test** together, to 4 within 2 hours; when they are spent, **Test** says there were too many wrong passwords and waits until the oldest one is 2 hours old.

## Key permissions

NaviDock reads (ADR 0027): it sends the RPC methods `torrent-get` and `session-get`. Transmission's RPC is a POST for every method; these two do not change anything. Only if you turn on actions it also sends `torrent-stop` and `torrent-start`.

**Pause and resume.** With login on, a signed-in user, and **Allow actions** ticked on the connection (**Settings** → **Connections**; off by default), the card gets **Pause** or **Resume** on each torrent and **Pause all** / **Resume all** above the list. They need no confirmation and do nothing else: no removal of torrents or data. The merged [Downloads](downloads.md) card never shows them. NaviDock sends `torrent-stop` or `torrent-start` for that torrent's hash, or for every torrent. With the checkbox off, or for a guest, nothing is sent to Transmission. See [Actions](../integrations.md#actions).

## Options

### `transmission.torrents`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Transmission server | required |
| `show` | Downloads in progress, or all torrents | downloading |
| `limit` | How many items to show (1 to 50) | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `transmission.torrents` | every 30 seconds |

## What guests see

Guests must sign in to see this card: it shows what you download, so it is hidden from guests (see [Connections and secrets](../integrations.md#connections-and-secrets)).
