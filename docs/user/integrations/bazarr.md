# Bazarr

**Category:** [Media management (\*arr)](../integrations.md#media-management-arr)

The health and the missing subtitles of your Bazarr. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Bazarr: health

![The Bazarr health card: one warning reported by Bazarr](../../images/cards/bazarr.health.png)

`bazarr.health`: The problems Bazarr reports (as warnings); the compact style counts them. ([in the gallery](../cards.md#bazarrhealth))

### Bazarr: wanted

![The Bazarr wanted card: how many episodes and movies miss subtitles and how many providers are paused](../../images/cards/bazarr.wanted.png)

`bazarr.wanted`: How many episodes and movies still miss subtitles, plus how many subtitle providers are paused, each linking to its page in Bazarr. ([in the gallery](../cards.md#bazarrwanted))

## Connect

Add a "Bazarr server" in **Connections** with the address you open Bazarr at (including its Base URL, if you set one) and the API key from Bazarr's Settings → General → Security. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only sends read requests (ADR 0027) but does not check what the key allows. A key is sent only to the address of its own connection, never to another app on the same host.

## Options

### `bazarr.health`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Bazarr server | required |

### `bazarr.wanted`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Bazarr server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `bazarr.health` | every 5 minutes |
| `bazarr.wanted` | every 15 minutes |

## What guests see

Guests see these cards. Guests never see the connection's address or key, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
