# OpenMediaVault

**Category:** [Servers and containers](../integrations.md#servers-and-containers)

The processor load, the memory in use, the uptime and the file systems of an OpenMediaVault server. Needs OpenMediaVault 6 or 7. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### OpenMediaVault: system

![The OpenMediaVault system card: round meters for the CPU at 18 % and the memory at 40 %, with the time the server has been up under them](../../images/cards/openmediavault.system.png)

`openmediavault.system`: Round meters for the CPU in use and the memory in use (with the gigabytes in the middle), and under them how long the server has been up (hover for the boot time); the compact style shows the CPU %. The CPU meter turns yellow from 80 % and the memory meter from 85 %; both turn red from 95 %. ([in the gallery](../cards.md#openmediavaultsystem))

### OpenMediaVault: file systems

![The OpenMediaVault file systems card: two mounted file systems with their used space and one that is not mounted](../../images/cards/openmediavault.filesystems.png)

`openmediavault.filesystems`: Every file system (up to 50) with its label or device name, its state and used space; the compact style shows how many are mounted out of the total. A file system that is not mounted shows as stopped and a missing device as an error. ([in the gallery](../cards.md#openmediavaultfilesystems))

## Connect

Add an "OpenMediaVault server" in **Connections** with the address you open the web interface at (for example `http://192.168.1.30`; a sub-path behind a reverse proxy is kept), a user name and its password. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

Use an `https://` address: NaviDock sends the password on each sign-in, and over plain `http://` anyone on the network could read it.

OpenMediaVault has no API keys, so NaviDock signs in with that user and password, like the web interface does:

- It sends the password **only** to the connection's own address, never after a redirect to another one, and never to your browser, the logs or an error message.
- The session stays in NaviDock's memory only; NaviDock signs out when you change or remove the connection.
- It never retries a refused password by itself, and sends at most 4 wrong ones to your server (cards and **Test** together) in 2 hours. If the password is refused, fix it and press **Test**.
- NaviDock only reads: it calls two read methods and never a background task or a change.

## Key permissions

The web interface only lets users with the **administrator** role read the system and file system information, so the NaviDock user needs that role. Make a dedicated web interface user for NaviDock with a long password. NaviDock does not use the permissions beyond reading.

## Options

### `openmediavault.system`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The OpenMediaVault server | required |

### `openmediavault.filesystems`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The OpenMediaVault server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `openmediavault.system` | every 30 seconds |
| `openmediavault.filesystems` | every 5 minutes |

## What guests see

Guests see these cards like any other public card (see [Connections and secrets](../integrations.md#connections-and-secrets)): the load, the uptime, the file system names, states and used space, never the connection's address, user name or password.
