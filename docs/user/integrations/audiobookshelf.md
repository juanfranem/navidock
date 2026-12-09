# Audiobookshelf

**Category:** [Media](../integrations.md#media)

What is new, how big your libraries are and what you are listening to on your Audiobookshelf server. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Audiobookshelf: recently added

![The Audiobookshelf recently added card: new books and podcasts with their author and when they were added](../../images/cards/audiobookshelf.latest.png)

`audiobookshelf.latest`: The newest books and podcasts of all the libraries the token's user can see, newest first, with the author and when each was added, linking to the item in Audiobookshelf. ([in the gallery](../cards.md#audiobookshelflatest))

### Audiobookshelf: libraries

![The Audiobookshelf libraries card: one big number per library, such as Audiobooks and Podcasts](../../images/cards/audiobookshelf.libraries.png)

`audiobookshelf.libraries`: How many items each of your libraries holds under the names you gave them, with numbers written the way your language writes them. ([in the gallery](../cards.md#audiobookshelflibraries))

### Audiobookshelf: listening

![The Audiobookshelf listening card: two items with a progress bar each](../../images/cards/audiobookshelf.in-progress.png)

`audiobookshelf.in-progress`: The books and podcast episodes the token's user has started and not finished, with a progress bar. ([in the gallery](../cards.md#audiobookshelfin-progress))

## Connect

Add an "Audiobookshelf server" in **Connections** with the address you open Audiobookshelf at (a sub-path behind a reverse proxy works) and an API token. Create the token in Audiobookshelf under Settings → Users → your user (or Settings → API Keys). See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only reads. The token acts as the Audiobookshelf user it belongs to, so use a user that can see the libraries you want on the board; for the listening card the progress shown is that user's. Keep the token secret and delete it in Audiobookshelf if it leaks. NaviDock sends it only to the server address of the connection, as the `Authorization` header, never in a link.

## Options

### `audiobookshelf.latest`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Audiobookshelf server | required |
| `limit` | How many items to show, 1 to 20 | 10 |

### `audiobookshelf.libraries`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Audiobookshelf server | required |

### `audiobookshelf.in-progress`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Audiobookshelf server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `audiobookshelf.latest` | every 10 minutes |
| `audiobookshelf.libraries` | every 30 minutes |
| `audiobookshelf.in-progress` | every minute while the board is open |

## What guests see

Guests see the recently added and libraries cards: they show what the library holds, not who listens to what. The listening card is for signed-in users only: it shows "Sign in to see this card" to guests, and NaviDock asks your server nothing for them. Guests never see the connection's address or token, and links to your server are removed from the cards they see (see [Connections and secrets](../integrations.md#connections-and-secrets)).
