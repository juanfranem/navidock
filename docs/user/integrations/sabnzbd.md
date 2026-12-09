# SABnzbd

**Category:** [Downloads](../integrations.md#downloads)

The downloads in SABnzbd's queue, with progress and when they finish. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### SABnzbd: queue

![The SABnzbd queue card: three downloads with a progress bar and when they finish](../../images/cards/sabnzbd.queue.png)

`sabnzbd.queue`: The queue in SABnzbd's own order: progress bar, state and when each ends (a paused queue shows every item as paused); the compact style shows the total download speed. ([in the gallery](../cards.md#sabnzbdqueue))

## Connect

Add a "SABnzbd server" in **Connections** with the address you open SABnzbd at (a sub-path behind a reverse proxy is kept) and its **API key**. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. Test asks for one queue item.

Use the full API key (SABnzbd, Config, General, Security), not the NZB key: the NZB key is refused.

## Key permissions

NaviDock only reads (ADR 0027): the queue and the download speed.

## Options

### `sabnzbd.queue`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The SABnzbd server | required |
| `limit` | How many items to show (1 to 50) | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `sabnzbd.queue` | every 30 seconds |

## What guests see

Guests must sign in to see this card: it shows what you download, so it is hidden from guests (see [Connections and secrets](../integrations.md#connections-and-secrets)).
