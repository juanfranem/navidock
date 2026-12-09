# Prowlarr

**Category:** [Media management (\*arr)](../integrations.md#media-management-arr)

The health and the indexers of your Prowlarr. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Prowlarr: health

![The Prowlarr health card: one warning reported by Prowlarr](../../images/cards/prowlarr.health.png)

`prowlarr.health`: The problems Prowlarr reports, with a marker for notice, warning or error; the compact style counts warnings and errors. ([in the gallery](../cards.md#prowlarrhealth))

### Prowlarr: indexers

![The Prowlarr indexers card: how many indexers are enabled and how many are paused](../../images/cards/prowlarr.indexers.png)

`prowlarr.indexers`: How many indexers are enabled and how many of them Prowlarr has paused after failures. ([in the gallery](../cards.md#prowlarrindexers))

## Connect

Add a "Prowlarr server" in **Connections** with the address you open Prowlarr at (including its URL Base, if you set one) and the API key from Prowlarr's Settings → General → Security. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only sends read requests (ADR 0027) but does not check what the key allows. A key is sent only to the address of its own connection, never to another app on the same host.

## Options

### `prowlarr.health`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Prowlarr server | required |

### `prowlarr.indexers`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Prowlarr server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `prowlarr.health` | every 5 minutes |
| `prowlarr.indexers` | every 5 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
