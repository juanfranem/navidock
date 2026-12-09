# ntfy

**Category:** [Monitoring](../integrations.md#monitoring)

The latest notifications of one ntfy topic, read from your own ntfy server. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### ntfy: messages

![The ntfy messages card: the latest notifications of a topic, each with its time and a marker for important ones](../../images/cards/ntfy.messages.png)

`ntfy.messages`: The newest messages of one topic, newest first, each with its title (or its text when it has no title), the text as a tooltip, the time and a marker: priority 4 is a warning and priority 5 an error. Messages are shown as plain text: links and formatting inside them are never turned into links or markup, and long texts are cut. Add one card per topic. ([in the gallery](../cards.md#ntfymessages))

## Connect

Add an "ntfy server" in **Connections** with the address of your ntfy server (a sub-path behind a reverse proxy works). The access token is optional: type it only for topics that need a login. Create it in the ntfy web app under **Account, Access tokens** (it starts with `tk_`) and give its user read access to the topic only. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

**Test** checks that the server answers; it cannot check the token, so a wrong token shows on the card as an authorization error.

## Key permissions

NaviDock only reads: it asks ntfy for the messages of the topic you chose (a poll, nothing is subscribed or published) and for the server's health. The token needs read access to that topic. NaviDock sends it only to the server address of the connection, in the `Authorization` header, and never in a link.

## Options

### `ntfy.messages`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The ntfy server | required |
| `topic` | The topic name: letters, digits, `_` and `-`, up to 64 characters | required |
| `hours` | How far back to read messages, 1 to 168 hours | 24 |
| `limit` | How many messages to show, 1 to 20 | 10 |

## Refresh

| Card | Refreshed |
|---|---|
| `ntfy.messages` | every minute |

## What guests see

Guests see nothing of this integration's cards. Notifications often hold private details, so `ntfy.messages` is for signed-in users only (everyone sees it while login is off): Sign in to see this card applies to it, and NaviDock asks your server nothing for guests. Guests never see the connection's address or token (see [Connections and secrets](../integrations.md#connections-and-secrets)).
