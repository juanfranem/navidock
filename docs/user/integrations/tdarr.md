# Tdarr

**Category:** [Media](../integrations.md#media)

How long your Tdarr queue is and how much disk space transcoding has saved. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Tdarr: queue

![The Tdarr queue card: files waiting for transcoding, waiting for a health check and failed](../../images/cards/tdarr.queue.png)

`tdarr.queue`: Three numbers: files waiting to be transcoded, files waiting for a health check and files that failed either one. ([in the gallery](../cards.md#tdarrqueue))

### Tdarr: space saved

![The Tdarr space saved card: gigabytes saved and files processed](../../images/cards/tdarr.savings.png)

`tdarr.savings`: The disk space transcoding has saved, in GB, and how many files were processed (transcoded or not required). ([in the gallery](../cards.md#tdarrsavings))

## Connect

Add a "Tdarr server" in **Connections** with the address you open Tdarr at (usually port 8265; a sub-path behind a reverse proxy works). The API key is optional: add one only if you turned on API-key protection in Tdarr, and leave it empty otherwise. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only reads. It asks Tdarr for its statistics (a read-only query, although Tdarr takes it as a `POST`) and its status, and never changes a library, a node or the queue. If you set a key, NaviDock sends it only to the server address of the connection, as the `x-api-key` header.

## Options

### `tdarr.queue`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Tdarr server | required |

### `tdarr.savings`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Tdarr server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `tdarr.queue` | every 30 seconds while the board is open |
| `tdarr.savings` | every 10 minutes |

## What guests see

Guests see both cards: they are only totals, with no file names. Guests never see the connection's address or key (see [Connections and secrets](../integrations.md#connections-and-secrets)).
