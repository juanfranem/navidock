# Jackett

**Category:** [Media management (\*arr)](../integrations.md#media-management-arr)

How many of your Jackett indexers work and which ones fail. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Jackett: indexers

![The Jackett indexers card: how many indexers are set up and how many report an error](../../images/cards/jackett.summary.png)

`jackett.summary`: How many indexers are set up and how many currently report an error, with numbers written the way your language writes them. ([in the gallery](../cards.md#jackettsummary))

### Jackett: indexer status

![The Jackett indexer status card: one row per indexer with OK or error](../../images/cards/jackett.indexers.png)

`jackett.indexers`: Every configured indexer with its state, the failing ones first. NaviDock never shows Jackett's error text, only the state. ([in the gallery](../cards.md#jackettindexers))

## Connect

Add a "Jackett server" in **Connections** with the address you open Jackett at (a sub-path behind a reverse proxy works) and its API key. The key is shown at the top right of the Jackett dashboard as "API Key". See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

**Troubleshooting:** both cards need a Jackett with **no admin password** set (Jackett's dashboard, "Admin password"). With a password, Jackett answers with its login page instead of the indexer list, and **Test** fails with an invalid response. Clear the admin password in Jackett (and keep Jackett off the open internet) to use these cards.

## Key permissions

NaviDock only reads. Jackett has a single key that also allows searching, so keep it secret and regenerate it in Jackett if it leaks. NaviDock sends it only to the server address of the connection, as the `apikey` parameter of its requests, and never puts it in a link shown on the board.

## Options

### `jackett.summary`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jackett server | required |

### `jackett.indexers`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jackett server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `jackett.summary` | every 5 minutes |
| `jackett.indexers` | every 5 minutes |

## What guests see

Guests see the summary card: two numbers. The indexer status card lists the trackers you use, so it is for signed-in users only: it shows "Sign in to see this card" to guests, and NaviDock asks your server nothing for them. Guests never see the connection's address or key (see [Connections and secrets](../integrations.md#connections-and-secrets)).
