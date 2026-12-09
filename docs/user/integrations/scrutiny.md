# Scrutiny

**Category:** [Monitoring](../integrations.md#monitoring)

The SMART health and temperature of the disks Scrutiny watches. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Scrutiny: disks

![The Scrutiny disks card: one row per disk with its health and temperature](../../images/cards/scrutiny.disks.png)

`scrutiny.disks`: One row per disk (up to 50) with its name (the label you gave it in Scrutiny, else its model, and the device name), its health and its temperature. Health is OK when Scrutiny reports the disk as passed, a warning when only Scrutiny's own thresholds failed, and an error when SMART itself failed. Failing disks come first, then the rest by name. A disk with no temperature reading shows none. ([in the gallery](../cards.md#scrutinydisks))

## Connect

Add a "Scrutiny server" in **Connections** with the address you open Scrutiny at (by default port `8080`, for example `http://192.168.1.10:8080`; a sub-path behind a reverse proxy works). Scrutiny has no key or password of its own, so there is nothing else to type. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. **Test** reads the disk summary.

## Key permissions

None: Scrutiny needs no key. NaviDock only reads: it sends one GET request to `/api/summary` and nothing else.

## Options

### `scrutiny.disks`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Scrutiny server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `scrutiny.disks` | every 5 minutes |

## What guests see

Guests see nothing of this integration's cards. Disk models, device names and health describe your hardware, so `scrutiny.disks` is for signed-in users only (everyone sees it while login is off): Sign in to see this card applies to it, and NaviDock asks Scrutiny nothing for guests. Guests never see the connection's address (see [Connections and secrets](../integrations.md#connections-and-secrets)).
