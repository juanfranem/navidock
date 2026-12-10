# Deluge

**Category:** [Downloads](../integrations.md#downloads)

The torrents Deluge is downloading, with progress, state and when they finish. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Deluge: torrents

![The Deluge torrents card: three torrents with a progress bar, their speed and when they finish](../../images/cards/deluge.torrents.png)

`deluge.torrents`: The unfinished torrents, in the order downloading, error, queued, paused (the most complete first within each): progress bar, state, speed and when each ends. The compact style shows the current download speed. Choose "All torrents" to include the finished ones that are seeding. ([in the gallery](../cards.md#delugetorrents))

## Connect

Add a "Deluge server" in **Connections** with the address of Deluge's Web UI (for example `http://192.168.1.10:8112`; NaviDock adds `/json` itself, and a sub-path behind a reverse proxy is kept) and its password. Deluge has no user name: the Web UI has one password, `deluge` until you change it, and you should. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

The Web UI must be connected to its Deluge daemon (the Connection Manager shows it). If it is not, the card shows "returned an invalid response" until you connect it.

NaviDock signs in to the Web UI with the password and keeps the session only in memory, sending it only to the connection's own address. The password is not kept anywhere but the secrets file, like a key. When the session expires NaviDock signs in again by itself, once.

The Web UI is plain `http://` unless you put it behind a reverse proxy with TLS. Over `http://` anyone on your network could read the password and the session, so prefer an `https://` address.

A refused password is not retried: after Deluge refuses it the card keeps saying so and NaviDock does not send that password again by itself, however long you wait. To try again, fix the password and press **Test**. Saving a new password also starts fresh.

## Key permissions

NaviDock only reads: after signing in it sends the Web UI method `web.update_ui`, which does not change anything. It never pauses, resumes or removes torrents.

## Options

### `deluge.torrents`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Deluge server | required |
| `show` | Downloads in progress, or all torrents | downloading |
| `limit` | How many items to show (1 to 50) | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `deluge.torrents` | every 30 seconds |

## What guests see

Guests must sign in to see this card: it shows what you download, so it is hidden from guests (see [Connections and secrets](../integrations.md#connections-and-secrets)).
