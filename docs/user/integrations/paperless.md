# Paperless-ngx

**Category:** [Apps](../integrations.md#apps)

How many documents your Paperless-ngx server holds and which ones arrived last. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Paperless-ngx: library

![The Paperless-ngx library card: big numbers for documents, inbox, correspondents, tags and document types](../../images/cards/paperless.stats.png)

`paperless.stats`: How many documents Paperless-ngx holds, how many of them wait in the inbox, and how many correspondents, tags and document types you have, with numbers written the way your language writes them. Documents and the inbox link to the document list in Paperless-ngx. ([in the gallery](../cards.md#paperlessstats))

### Paperless-ngx: recent

![The Paperless-ngx recent documents card: the newest documents with when each was added](../../images/cards/paperless.recent.png)

`paperless.recent`: The documents added last, newest first, with when each was added, each linking to the document in Paperless-ngx. Choose how many to show. ([in the gallery](../cards.md#paperlessrecent))

## Connect

Add a "Paperless-ngx server" in **Connections** with the address you open Paperless-ngx at (a sub-path behind a reverse proxy works) and an API token. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. **Test** reads the statistics, so it also tells you whether the token works.

## Key permissions

In Paperless-ngx, open your user menu → My Profile and click the circular arrow to create the token. NaviDock only reads, but a Paperless-ngx token acts with all the rights of its user, so create a separate user that can only **view** documents and take the token from that user. The cards then show only what that user may see. Re-creating the token in My Profile revokes the old one.

## Options

### `paperless.stats`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Paperless-ngx server | required |

### `paperless.recent`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Paperless-ngx server | required |
| `limit` | How many documents to show, 1 to 20 | 5 |

## Refresh

| Card | Refreshed |
|---|---|
| `paperless.stats` | every 5 minutes |
| `paperless.recent` | every 5 minutes |

## What guests see

Guests must sign in to see these cards: document titles are private, so Paperless-ngx cards are only shown to signed-in users (everyone while login is off). Guests never see the cards, their titles or links; they show "Sign in to see this card".
