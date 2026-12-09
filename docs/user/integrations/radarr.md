# Radarr

**Category:** [Media management (\*arr)](../integrations.md#media-management-arr)

The download queue, the upcoming movies, what is wanted, the disk space and the health of your Radarr. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Radarr: queue

![The Radarr queue card: movies being downloaded with a progress bar and when they finish](../../images/cards/radarr.queue.png)

`radarr.queue`: The movies being downloaded: progress bar, state and when each ends; the compact style shows how many items are queued. Each links to the movie page in Radarr and shows its poster beside it (turn off "Show posters" to leave the pictures out). ([in the gallery](../cards.md#radarrqueue))

### Radarr: calendar

![The Radarr calendar card: the movies that come out soon, each with the kind of release](../../images/cards/radarr.calendar.png)

`radarr.calendar`: The monitored movies coming out in the next 1–30 days (default 7), once each at its first release date; its "Release" option picks which dates count (any, in cinemas, digital or physical). Each links to the movie page in Radarr and shows its poster beside it (turn off "Show posters" to leave the pictures out). ([in the gallery](../cards.md#radarrcalendar))

### Radarr: wanted

![The Radarr wanted card: two numbers, how many items are missing and how many are below the quality cutoff](../../images/cards/radarr.wanted.png)

`radarr.wanted`: How many monitored movies are missing and how many have a file below the quality cutoff, as two numbers written the way your language writes them; the compact style shows the number missing. Each number links to Radarr's own Wanted page. ([in the gallery](../cards.md#radarrwanted))

### Radarr: disk space

![The Radarr disk space card: one row per root folder with a bar showing how full it is, one of them nearly full](../../images/cards/radarr.disk.png)

`radarr.disk`: One row per root folder (Settings → Media Management → Root Folders) with how much of the disk is used. A folder shows a warning when less than 10 % of its disk is free and an error when Radarr cannot reach it. Folder paths are shown as Radarr reports them; guests see them with the server's address hidden. ([in the gallery](../cards.md#radarrdisk))

### Radarr: health

![The Radarr health card: two problems reported by Radarr, an error and a notice](../../images/cards/radarr.health.png)

`radarr.health`: The problems Radarr reports, with a marker for notice, warning or error; the compact style counts warnings and errors. ([in the gallery](../cards.md#radarrhealth))

## Connect

Add a "Radarr server" in **Connections** with the address you open Radarr at (including its URL Base, if you set one) and the API key from Radarr's Settings → General → Security, the same way as for [Sonarr](sonarr.md). See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only sends read requests (ADR 0027) but does not check what the key allows. A key is sent only to the address of its own connection, never to another app on the same host.

## Options

### `radarr.queue`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |
| `limit` | How many items to show | 10 |
| `covers` | Show the poster beside each item | on |

### `radarr.calendar`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |
| `release` | Which release dates count: any, in cinemas, digital or physical | any |
| `covers` | Show the poster beside each item | on |

### `radarr.health`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |

### `radarr.wanted`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |

### `radarr.disk`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `radarr.queue` | every 30 seconds |
| `radarr.calendar` | every 30 minutes |
| `radarr.health` | every 5 minutes |
| `radarr.wanted` | every 10 minutes |
| `radarr.disk` | every 10 minutes |

## What guests see

Guests see these cards, without covers: pictures are fetched through NaviDock with your key, so only signed-in users get them (everyone, if login is off). Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
