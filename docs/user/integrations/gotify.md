# Gotify

**Category:** [Monitoring](../integrations.md#monitoring)

The latest notifications of your own Gotify server, from every app or from one. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Gotify: messages

![The Gotify messages card: the latest notifications, each with its app, its time and a marker for important ones](../../images/cards/gotify.messages.png)

`gotify.messages`: The newest messages, newest first, each with its title (or its text when it has no title), the text as a tooltip, the app that sent it, the time and a marker: priority 5 to 7 is a warning and 8 or more an error. Messages are shown as plain text: links and formatting inside them are never turned into links or markup, and long texts are cut. ([in the gallery](../cards.md#gotifymessages))

## Connect

Add a "Gotify server" in **Connections** with the address you open Gotify at (a sub-path behind a reverse proxy works) and a client token. In the Gotify web app open **Clients**, create a client for NaviDock and copy its token; it does not expire, and deleting the client revokes it. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

A Gotify client token can read every message and app of its user, so use a client made only for NaviDock. NaviDock only reads: it asks for the messages, the list of apps (to name them) and the current user (for **Test**). It sends the token only to the server address of the connection, in the `X-Gotify-Key` header, and never in a link.

## Options

### `gotify.messages`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Gotify server | required |
| `appId` | The number of one app, to show only its messages | all apps |
| `limit` | How many messages to show, 1 to 20 | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `gotify.messages` | every minute |

## What guests see

Guests see nothing of this integration's cards. Notifications often hold private details, so `gotify.messages` is for signed-in users only (everyone sees it while login is off): Sign in to see this card applies to it, and NaviDock asks your server nothing for guests. Guests never see the connection's address or token (see [Connections and secrets](../integrations.md#connections-and-secrets)).
