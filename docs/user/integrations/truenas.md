# TrueNAS

**Category:** [Servers and containers](../integrations.md#servers-and-containers)

The health and space of your storage pools, the state and temperature of your disks, and the alerts of a TrueNAS server. It needs TrueNAS 25.04 or later (NaviDock uses the JSON-RPC API over a WebSocket, which replaces the REST API that TrueNAS 26 removes). Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### TrueNAS: pools

![The TrueNAS pools card: three pools with their space used, one of them with a warning](../../images/cards/truenas.pools.png)

`truenas.pools`: One row per pool with its space used and a state: green when the pool is online and healthy, orange when it is degraded or online but not healthy, red when it is faulted, unavailable, offline or removed. The stat counts the healthy pools ("2/3"). ([in the gallery](../cards.md#truenaspools))

### TrueNAS: disks

![The TrueNAS disks card: five disks with their state and temperature](../../images/cards/truenas.disks.png)

`truenas.disks`: One row per disk of your pools (data, log, cache, spare, special and dedup disks), with the temperature when TrueNAS has one. A disk is orange when it has read, write or checksum errors or is degraded, and red when it is faulted, unavailable, offline or removed. A spare that is waiting or in use counts as fine, not as an alarm. At most 50 disks are shown. ([in the gallery](../cards.md#truenasdisks))

### TrueNAS: alerts

![The TrueNAS alerts card: three alerts, newest first, with an error, a warning and an info icon](../../images/cards/truenas.alerts.png)

`truenas.alerts`: The alerts that are not dismissed, newest first, with an info, warning or error marker. Alerts can name hosts and services, so only signed-in users see this card. ([in the gallery](../cards.md#truenasalerts))

## Connect

Add a "TrueNAS server" in **Connections** with:

- **Server address**: the address you open TrueNAS at. It must start with `https://`, for example `https://nas.local` (NaviDock adds `/api/current` itself; a sub-path behind a reverse proxy is kept). A plain `http://` address is refused. TrueNAS revokes an API key that has travelled over plain http, so NaviDock never sends it that way. A self-signed certificate is fine: turn on the connection's **Skip TLS certificate verification** option.
- **User name**: the TrueNAS user the key belongs to.
- **API key**: create it in TrueNAS under **Credentials > Users**, then **API Keys**.

Make a dedicated user with only the **Readonly Admin** role (`READONLY_ADMIN`) and create the key for that user. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

Each time a card refreshes, NaviDock opens a secure WebSocket to that address, signs in with the key, asks what the card needs and closes the socket. Nothing is kept open between refreshes. A refused key is not retried: fix it and press **Test**.

## Key permissions

NaviDock only reads. It calls `pool.query`, `disk.temperatures`, `alert.list` and, for **Test**, `system.info`: all of them allowed to the Readonly Admin role. If TrueNAS refuses one, the card says the key lacks `READONLY_ADMIN`. If it only refuses the temperatures, the disks card shows the disks without them.

## Options

### `truenas.pools`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The TrueNAS server | required |

### `truenas.disks`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The TrueNAS server | required |

### `truenas.alerts`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The TrueNAS server | required |
| `limit` | How many alerts to show (1 to 20) | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `truenas.pools` | every minute |
| `truenas.disks` | every 5 minutes |
| `truenas.alerts` | every minute |

## What guests see

Guests see the pools and disks cards like any other public card (see [Connections and secrets](../integrations.md#connections-and-secrets)): names, states, space and temperatures, no addresses or key. The alerts card is for signed-in users only: it shows "Sign in to see this card" to guests, and NaviDock asks TrueNAS nothing for them.
