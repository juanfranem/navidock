# Beszel

**Category:** [Monitoring](../integrations.md#monitoring)

The systems your own Beszel hub monitors, each shown as up, down or paused. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Beszel: systems

![The Beszel systems card: every system with an up, down or paused marker and the count of systems that are up](../../images/cards/beszel.systems.png)

`beszel.systems`: One row per system with a marker: up, down, paused, or unknown while Beszel is still waiting for its first report. The summary is down if any system is down, and the figure is how many are up out of all. Names are plain text, long ones are cut, and at most 50 rows are shown. ([in the gallery](../cards.md#beszelsystems))

## Connect

Add a "Beszel hub" in **Connections** with the address you open Beszel at, and the e-mail and password of a Beszel user (a read-only user is enough). NaviDock signs in by itself with them and keeps only the session in memory: it asks Beszel for a new one when it expires, and it does not try a password again once Beszel has refused it (save the connection again to try again). Users with two-factor sign-in are not supported. Any `400` answer to the sign-in counts as a wrong password, so a proxy that answers `400` (for example plain `http` sent to an `https` port) shows the same error: check the address first. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

Beszel has no API keys: NaviDock signs in as a user. It only reads the list of systems (`/api/collections/systems/records`). The password stays on the server and the session token is sent only to the hub's address of the connection, as the `Authorization` header, never in a link.

## Options

### `beszel.systems`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Beszel hub | required |
| `show` | All systems, or only those that are not up | all |

## Refresh

| Card | Refreshed |
|---|---|
| `beszel.systems` | every minute |

## What guests see

Guests see nothing of this integration's cards. System names show what runs on your network, so `beszel.systems` is for signed-in users only (everyone sees it while login is off): Sign in to see this card applies to it, and NaviDock asks your hub nothing for guests. Guests never see the connection's address, e-mail or password (see [Connections and secrets](../integrations.md#connections-and-secrets)).
