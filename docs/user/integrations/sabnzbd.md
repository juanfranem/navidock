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

NaviDock reads the queue and the download speed (ADR 0027), and only pauses or resumes if you turn on actions. The same API key does both.

**Pause and resume.** With login on, a signed-in user, and **Allow actions** ticked on the connection (**Settings** → **Connections**; off by default), the card gets **Pause** or **Resume** on each download and **Pause all** / **Resume all** above the list. They need no confirmation and do nothing else: no delete, no change of priority or settings. The merged [Downloads](downloads.md) card never shows them. While the whole queue is paused, the single downloads lose their buttons and only **Pause all** / **Resume all** remain, because SABnzbd keeps a single job paused too. With the checkbox off, or for a guest, nothing is sent to SABnzbd. See [Actions](../integrations.md#actions).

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
