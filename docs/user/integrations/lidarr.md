# Lidarr

The download queue, the upcoming albums and the health of your Lidarr. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Lidarr: queue

![The Lidarr queue card: albums being downloaded with a progress bar](../../images/cards/lidarr.queue.png)

`lidarr.queue`: The albums being downloaded: progress bar, state and when each ends; the compact style shows how many items are queued. Each links to the artist page in Lidarr. ([in the gallery](../cards.md#lidarrqueue))

### Lidarr: calendar

![The Lidarr calendar card: the albums that come out soon, each with its artist](../../images/cards/lidarr.calendar.png)

`lidarr.calendar`: The monitored albums coming out in the next 1–30 days (default 7), soonest first, with their artist. Each links to the artist page in Lidarr. ([in the gallery](../cards.md#lidarrcalendar))

### Lidarr: health

![The Lidarr health card: one warning reported by Lidarr](../../images/cards/lidarr.health.png)

`lidarr.health`: The problems Lidarr reports, with a marker for notice, warning or error; the compact style counts warnings and errors. ([in the gallery](../cards.md#lidarrhealth))

## Connect

Add a "Lidarr server" in **Connections** with the address you open Lidarr at (including its URL Base, if you set one) and the API key from Lidarr's Settings → General → Security, the same way as for [Sonarr](sonarr.md). To type the key, see [Connections and secrets](../integrations.md#connections-and-secrets).

## Key permissions

NaviDock only sends read requests (ADR 0027) but does not check what the key allows. A key is sent only to the address of its own connection, never to another app on the same host.

## Options

### `lidarr.queue`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |
| `limit` | How many items to show | 10 |

### `lidarr.calendar`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |

### `lidarr.health`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `lidarr.queue` | every 30 seconds |
| `lidarr.calendar` | every 30 minutes |
| `lidarr.health` | every 5 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
