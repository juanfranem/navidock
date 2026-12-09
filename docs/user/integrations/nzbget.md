# NZBGet

**Category:** [Downloads](../integrations.md#downloads)

The downloads in NZBGet's queue, with progress, state and when they finish. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### NZBGet: queue

![The NZBGet queue card: three downloads with a progress bar and when they finish](../../images/cards/nzbget.queue.png)

`nzbget.queue`: The downloads in NZBGet's queue, in the order downloading and processing, queued, paused (the most complete first within each): progress bar, state and when each ends. The compact style shows the current download speed. ([in the gallery](../cards.md#nzbgetqueue))

## Connect

Add an "NZBGet server" in **Connections** with the address of its web interface (NaviDock adds `/jsonrpc` itself; a sub-path behind a reverse proxy is kept), and the user name and password you set in NZBGet (Settings, Security: `ControlUsername` and `ControlPassword`). See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. If NZBGet lets your network in without a password, leave both empty; if it requires one and none is saved, the card shows "refused the credentials". Change NZBGet's default password: it is the same on every installation.

NaviDock sends the user name and password as HTTP Basic, only to the connection's own address and never after a redirect to another one. It is not kept anywhere but the secrets file, like a key.

A refused password is not retried: after NZBGet answers 401 the card keeps saying so and NaviDock does not send that password again by itself, however long you wait. To try again, fix the password and press **Test**. Saving a new password also starts fresh. NaviDock also keeps the refused passwords it sends to one server, cards and **Test** together, to 4 within 2 hours.

## Key permissions

NaviDock only reads: it sends the JSON-RPC methods `status` and `listgroups`, which do not change anything. It never pauses, resumes or removes downloads.

## Options

### `nzbget.queue`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The NZBGet server | required |
| `limit` | How many items to show (1 to 50) | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `nzbget.queue` | every 30 seconds |

## What guests see

Guests must sign in to see this card: it shows what you download, so it is hidden from guests (see [Connections and secrets](../integrations.md#connections-and-secrets)).
