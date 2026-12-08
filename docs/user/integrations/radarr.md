# Radarr

The download queue, the upcoming movies and the health of your Radarr. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Radarr: queue

![The Radarr queue card: movies being downloaded with a progress bar and when they finish](../../images/cards/radarr.queue.png)

`radarr.queue`: The movies being downloaded: progress bar, state and when each ends; the compact style shows how many items are queued. Each links to the movie page in Radarr. ([in the gallery](../cards.md#radarrqueue))

### Radarr: calendar

![The Radarr calendar card: the movies that come out soon, each with the kind of release](../../images/cards/radarr.calendar.png)

`radarr.calendar`: The monitored movies coming out in the next 1–30 days (default 7), once each at its first release date; its "Release" option picks which dates count (any, in cinemas, digital or physical). Each links to the movie page in Radarr. ([in the gallery](../cards.md#radarrcalendar))

### Radarr: health

![The Radarr health card: two problems reported by Radarr, an error and a notice](../../images/cards/radarr.health.png)

`radarr.health`: The problems Radarr reports, with a marker for notice, warning or error; the compact style counts warnings and errors. ([in the gallery](../cards.md#radarrhealth))

## Connect

Add a "Radarr server" in **Connections** with the address you open Radarr at (including its URL Base, if you set one) and the API key from Radarr's Settings → General → Security, the same way as for [Sonarr](sonarr.md). To type the key, see [Connections and secrets](../integrations.md#connections-and-secrets).

## Key permissions

NaviDock only sends read requests (ADR 0027) but does not check what the key allows. A key is sent only to the address of its own connection, never to another app on the same host.

## Options

### `radarr.queue`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |
| `limit` | How many items to show | 10 |

### `radarr.calendar`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |
| `release` | Which release dates count: any, in cinemas, digital or physical | any |

### `radarr.health`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `radarr.queue` | every 30 seconds |
| `radarr.calendar` | every 30 minutes |
| `radarr.health` | every 5 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
