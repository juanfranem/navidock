# Speedtest Tracker

**Category:** [Network](../integrations.md#network)

The speed of your internet line, from your own [Speedtest Tracker](https://docs.speedtest-tracker.dev/) server. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Speedtest: last test

![The Speedtest last test card: download and upload in Mbps and ping in milliseconds](../../images/cards/speedtest.latest.png)

`speedtest.latest`: The result of the last speed test: download and upload in megabits per second (Mbps) and ping in milliseconds, as whole numbers. The Glance style shows the download. ([in the gallery](../cards.md#speedtestlatest))

### Speedtest: history

![The Speedtest history card: two lines, download and upload, over the last tests](../../images/cards/speedtest.history.png)

`speedtest.history`: Download and upload (Mbps) of the last tests (up to 150) as two small lines, oldest to newest. Failed tests are skipped. Speedtest Tracker keeps the history, so it is complete even if NaviDock was off. ([in the gallery](../cards.md#speedtesthistory))

## Connect

Add a "Speedtest Tracker server" in **Connections** with the address you open Speedtest Tracker at and an API token. In Speedtest Tracker, open your profile menu → **API Tokens**, create a token with only the "Read results" ability and copy it when it is shown (it is shown once). See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only reads. Give the token only the "Read results" ability: it then cannot run tests or list servers. The token does not expire unless you gave it a date; delete it in Speedtest Tracker if it leaks.

## Options

### `speedtest.latest`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Speedtest Tracker server | required |

### `speedtest.history`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Speedtest Tracker server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `speedtest.latest` | every 5 minutes |
| `speedtest.history` | every 10 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address or token (see [Connections and secrets](../integrations.md#connections-and-secrets)).
