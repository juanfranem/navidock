# Gatus

**Category:** [Monitoring](../integrations.md#monitoring)

The endpoints your own Gatus monitors, each shown as up or down from its newest result. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Gatus: endpoints

![The Gatus endpoints card: every endpoint with an up or down marker and the count of endpoints that are up](../../images/cards/gatus.endpoints.png)

`gatus.endpoints`: One row per endpoint (as `group/name` when it has a group), with a marker from its newest result: up, down, or unknown while it has no result yet. The summary is down if any endpoint is down, and the figure is how many are up out of all. Names are plain text, long ones are cut, and at most 50 rows are shown. ([in the gallery](../cards.md#gatusendpoints))

## Connect

Add a "Gatus server" in **Connections** with the address you open Gatus at (a sub-path behind a reverse proxy works). Gatus needs no key by default. If a gateway or reverse proxy in front of it asks for a Bearer token, type it as the access token. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

Gatus has no accounts: its status API is read-only. NaviDock only reads `/api/v1/endpoints/statuses`. When you set an access token it is sent only to the server address of the connection, as `Authorization: Bearer`, and never in a link.

## Options

### `gatus.endpoints`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Gatus server | required |
| `show` | All endpoints, or only those that are not up | all |

## Refresh

| Card | Refreshed |
|---|---|
| `gatus.endpoints` | every minute |

## What guests see

Guests see nothing of this integration's cards. Endpoint names show what runs on your network, so `gatus.endpoints` is for signed-in users only (everyone sees it while login is off): Sign in to see this card applies to it, and NaviDock asks your server nothing for guests. Guests never see the connection's address or token (see [Connections and secrets](../integrations.md#connections-and-secrets)).
