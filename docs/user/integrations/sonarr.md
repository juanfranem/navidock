# Sonarr

The download queue, the upcoming episodes and the health of your Sonarr. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Sonarr: queue

![The Sonarr queue card: episodes being downloaded with a progress bar and when they finish](../../images/cards/sonarr.queue.png)

`sonarr.queue`: The episodes being downloaded: progress bar, downloading/paused/queued/warning/error/done, and when each ends; the compact style shows how many items are queued. Each links to the series page in Sonarr. ([in the gallery](../cards.md#sonarrqueue))

### Sonarr: calendar

![The Sonarr calendar card: the episodes that air soon, soonest first](../../images/cards/sonarr.calendar.png)

`sonarr.calendar`: The monitored episodes airing in the next 1–30 days (default 7), soonest first. Each links to the series page in Sonarr. ([in the gallery](../cards.md#sonarrcalendar))

### Sonarr: health

![The Sonarr health card: two problems reported by Sonarr, a warning and a notice](../../images/cards/sonarr.health.png)

`sonarr.health`: The problems Sonarr reports, with a marker for notice, warning or error; the compact style counts warnings and errors. ([in the gallery](../cards.md#sonarrhealth))

## Connect

Add a "Sonarr server" in **Connections** with the address you open Sonarr at (including its URL Base, if you set one) and the API key from Sonarr's Settings → General → Security. To type the key, see [Connections and secrets](../integrations.md#connections-and-secrets).

## Key permissions

NaviDock only sends read requests (ADR 0027) but does not check what the key allows. A key is sent only to the address of its own connection, never to another app on the same host.

## Options

### `sonarr.queue`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |
| `limit` | How many items to show | 10 |

### `sonarr.calendar`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |

### `sonarr.health`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `sonarr.queue` | every 30 seconds |
| `sonarr.calendar` | every 30 minutes |
| `sonarr.health` | every 5 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
