# Healthchecks

**Category:** [Monitoring](../integrations.md#monitoring)

The checks of a Healthchecks project, hosted on healthchecks.io or on your own server, with their state. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Healthchecks: checks

![The Healthchecks checks card: every check with its state and the count of checks that are up](../../images/cards/healthchecks.checks.png)

`healthchecks.checks`: One row per check with its state: up, late (it missed its schedule and is in its grace time, shown as a warning), down, paused, or new (never pinged yet, shown as unknown). The summary is down if any check is down, and the figure is how many are up out of all. Names are plain text, long ones are cut, and at most 50 rows are shown. ([in the gallery](../cards.md#healthcheckschecks))

## Connect

Add a "Healthchecks project" in **Connections** with the address (`https://healthchecks.io` for the hosted service, or your own server's) and a read-only API key. In your project open **Settings**, then **API Access**, and create a read-only key; it does not expire, and deleting it there revokes it. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

Use a read-only key: it can list the checks of one project and nothing else, so NaviDock cannot pause, ping or delete anything. NaviDock only reads `/api/v3/checks/`, and sends the key only to the server address of the connection, in the `X-Api-Key` header, never in a link.

## Options

### `healthchecks.checks`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Healthchecks project | required |
| `show` | All checks, or only those that are late, down or new | all |

## Refresh

| Card | Refreshed |
|---|---|
| `healthchecks.checks` | every minute |

## What guests see

Guests see nothing of this integration's cards. Check names show your jobs and schedules, so `healthchecks.checks` is for signed-in users only (everyone sees it while login is off): Sign in to see this card applies to it, and NaviDock asks your server nothing for guests. Guests never see the connection's address or key (see [Connections and secrets](../integrations.md#connections-and-secrets)).
