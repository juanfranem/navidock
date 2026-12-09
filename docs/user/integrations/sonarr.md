# Sonarr

**Category:** [Media management (\*arr)](../integrations.md#media-management-arr)

The download queue, the upcoming episodes, what is wanted, the disk space and the health of your Sonarr. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Sonarr: queue

![The Sonarr queue card: episodes being downloaded with a progress bar and when they finish](../../images/cards/sonarr.queue.png)

`sonarr.queue`: The episodes being downloaded: progress bar, downloading/paused/queued/warning/error/done, and when each ends; the compact style shows how many items are queued. Each links to the series page in Sonarr and shows its poster beside it (turn off "Show posters" to leave the pictures out). ([in the gallery](../cards.md#sonarrqueue))

### Sonarr: calendar

![The Sonarr calendar card: the episodes that air soon, soonest first](../../images/cards/sonarr.calendar.png)

`sonarr.calendar`: The monitored episodes airing in the next 1–30 days (default 7), soonest first. Each links to the series page in Sonarr and shows its poster beside it (turn off "Show posters" to leave the pictures out). ([in the gallery](../cards.md#sonarrcalendar))

### Sonarr: wanted

![The Sonarr wanted card: two numbers, how many items are missing and how many are below the quality cutoff](../../images/cards/sonarr.wanted.png)

`sonarr.wanted`: How many monitored episodes are missing and how many have a file below the quality cutoff, as two numbers written the way your language writes them; the compact style shows the number missing. Each number links to Sonarr's own Wanted page. ([in the gallery](../cards.md#sonarrwanted))

### Sonarr: disk space

![The Sonarr disk space card: one row per root folder with a bar showing how full it is, one of them nearly full](../../images/cards/sonarr.disk.png)

`sonarr.disk`: One row per root folder (Settings → Media Management → Root Folders) with how much of the disk is used. A folder shows a warning when less than 10 % of its disk is free and an error when Sonarr cannot reach it. Folder paths are shown as Sonarr reports them; guests see them with the server's address hidden. ([in the gallery](../cards.md#sonarrdisk))

### Sonarr: health

![The Sonarr health card: two problems reported by Sonarr, a warning and a notice](../../images/cards/sonarr.health.png)

`sonarr.health`: The problems Sonarr reports, with a marker for notice, warning or error; the compact style counts warnings and errors. ([in the gallery](../cards.md#sonarrhealth))

## Connect

Add a "Sonarr server" in **Connections** with the address you open Sonarr at (including its URL Base, if you set one) and the API key from Sonarr's Settings → General → Security. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only sends read requests (ADR 0027) but does not check what the key allows. A key is sent only to the address of its own connection, never to another app on the same host.

## Options

### `sonarr.queue`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |
| `limit` | How many items to show | 10 |
| `covers` | Show the poster beside each item | on |

### `sonarr.calendar`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |
| `covers` | Show the poster beside each item | on |

### `sonarr.health`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |

### `sonarr.wanted`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |

### `sonarr.disk`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `sonarr.queue` | every 30 seconds |
| `sonarr.calendar` | every 30 minutes |
| `sonarr.health` | every 5 minutes |
| `sonarr.wanted` | every 10 minutes |
| `sonarr.disk` | every 10 minutes |

## What guests see

Guests see these cards, without covers: pictures are fetched through NaviDock with your key, so only signed-in users get them (everyone, if login is off). Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
