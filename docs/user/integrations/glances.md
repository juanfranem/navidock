# Glances

**Category:** [Monitoring](../integrations.md#monitoring)

How busy a server is, read from its Glances: CPU, memory, swap and load as gauges, their last hours as a chart, and how full each disk is. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Glances: system

![The Glances system card: four rings for CPU, memory, swap and load](../../images/cards/glances.system.png)

`glances.system`: Four rings: the CPU use, the memory use (with the GiB in use in the middle), the swap use and the load of the last minute (as a share of the CPU cores, with the load itself in the middle). A ring turns to a warning from 75 % and to an error from 90 %. Swap is left out when the host has none. ([in the gallery](../cards.md#glancessystem))

### Glances: history

![The Glances history card: two lines, CPU and memory use, over the last hours](../../images/cards/glances.history.png)

`glances.history`: The CPU and memory use as two lines from 0 to 100 %. NaviDock takes one sample at each refresh and keeps them in memory only, so the chart starts again, empty, after a restart of NaviDock, and shows about 150 minutes (150 samples, one a minute). ([in the gallery](../cards.md#glanceshistory))

### Glances: disks

![The Glances disks card: one row per file system with how full it is](../../images/cards/glances.disks.png)

`glances.disks`: One row per file system, sorted by mount point (up to 50), with the space used and its size. A row is marked as a warning from 85 % full and as an error from 95 %. File systems with no size are left out. ([in the gallery](../cards.md#glancesdisks))

## Connect

Add a "Glances server" in **Connections** with the address of Glances' web server (by default port `61208`, for example `http://192.168.1.10:61208`; a sub-path behind a reverse proxy works) and the **API version**: API 5 for current Glances, API 4 for Glances 4.x. A wrong version makes the cards say the service answered with an error (404). See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

Glances is open unless it was started with `--password`. If it was, type the password; the user name is `glances` unless you started Glances with another one. If it is open, leave the password empty. To type the password, see [Connections and secrets](../integrations.md#connections-and-secrets).

NaviDock sends the user name and password as HTTP Basic, only to the connection's own address and never after a redirect to another one. It is not kept anywhere but the secrets file, like a key. A refused password is not retried: after Glances answers 401 the cards keep saying so and NaviDock does not send that password again by itself. To try again, fix the password and press **Test**. **Test** reads the CPU, so it also tells you whether the password works.

## Key permissions

None to set: Glances has one password for everything. NaviDock only reads: it sends GET requests to `/api/<version>/cpu`, `mem`, `memswap`, `load` and `fs`, and nothing else.

## Options

### `glances.system`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Glances server | required |

### `glances.history`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Glances server | required |

### `glances.disks`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Glances server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `glances.system` | every 30 seconds |
| `glances.history` | every minute |
| `glances.disks` | every 5 minutes |

## What guests see

Guests see `glances.system` and `glances.history`, which hold only percentages. Sign in to see this card applies to `glances.disks`: the mount points of your disks can reveal the names of shares, users or backups, so guests get "sign in to see this" and NaviDock does not ask Glances for them. Guests never see the connection's address, user name or password, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
