# Lidarr

**Category:** [Media management (\*arr)](../integrations.md#media-management-arr)

The download queue, the upcoming albums, what is wanted, the disk space and the health of your Lidarr. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Lidarr: queue

![The Lidarr queue card: albums being downloaded with a progress bar](../../images/cards/lidarr.queue.png)

`lidarr.queue`: The albums being downloaded: progress bar, state and when each ends; the compact style shows how many items are queued. Each links to the artist page in Lidarr and shows its album cover beside it (turn off "Show covers" to leave the pictures out). ([in the gallery](../cards.md#lidarrqueue))

### Lidarr: calendar

![The Lidarr calendar card: the albums that come out soon, each with its artist](../../images/cards/lidarr.calendar.png)

`lidarr.calendar`: The monitored albums coming out in the next 1–30 days (default 7), soonest first, with their artist. Each links to the artist page in Lidarr and shows its album cover beside it (turn off "Show covers" to leave the pictures out). ([in the gallery](../cards.md#lidarrcalendar))

### Lidarr: wanted

![The Lidarr wanted card: two numbers, how many items are missing and how many are below the quality cutoff](../../images/cards/lidarr.wanted.png)

`lidarr.wanted`: How many monitored albums are missing and how many have a file below the quality cutoff, as two numbers written the way your language writes them; the compact style shows the number missing. Each number links to Lidarr's own Wanted page. ([in the gallery](../cards.md#lidarrwanted))

### Lidarr: disk space

![The Lidarr disk space card: one row per root folder with a bar showing how full it is, one of them nearly full](../../images/cards/lidarr.disk.png)

`lidarr.disk`: One row per root folder (Settings → Media Management → Root Folders) with how much of the disk is used. A folder shows a warning when less than 10 % of its disk is free and an error when Lidarr cannot reach it. Folder paths are shown as Lidarr reports them; guests see them with the server's address hidden. ([in the gallery](../cards.md#lidarrdisk))

### Lidarr: health

![The Lidarr health card: one warning reported by Lidarr](../../images/cards/lidarr.health.png)

`lidarr.health`: The problems Lidarr reports, with a marker for notice, warning or error; the compact style counts warnings and errors. ([in the gallery](../cards.md#lidarrhealth))

## Connect

Add a "Lidarr server" in **Connections** with the address you open Lidarr at (including its URL Base, if you set one) and the API key from Lidarr's Settings → General → Security, the same way as for [Sonarr](sonarr.md). See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only sends read requests (ADR 0027) but does not check what the key allows. A key is sent only to the address of its own connection, never to another app on the same host.

## Options

### `lidarr.queue`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |
| `limit` | How many items to show | 10 |
| `covers` | Show the album cover beside each item | on |

### `lidarr.calendar`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |
| `covers` | Show the album cover beside each item | on |

### `lidarr.health`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |

### `lidarr.wanted`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |

### `lidarr.disk`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `lidarr.queue` | every 30 seconds |
| `lidarr.calendar` | every 30 minutes |
| `lidarr.health` | every 5 minutes |
| `lidarr.wanted` | every 10 minutes |
| `lidarr.disk` | every 10 minutes |

## What guests see

Guests see these cards, without covers: pictures are fetched through NaviDock with your key, so only signed-in users get them (everyone, if login is off). Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
