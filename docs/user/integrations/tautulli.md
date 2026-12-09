# Tautulli

**Category:** [Media](../integrations.md#media)

What your Plex server is playing now, what was watched last and what was added recently, read through Tautulli. NaviDock never needs a Plex token: it only talks to Tautulli, which already knows your Plex server. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Tautulli: activity

![The Tautulli activity card: two streams, each with its cover, title, the app, a progress bar and its state](../../images/cards/tautulli.activity.png)

`tautulli.activity`: What Plex is playing right now: the cover, title, the app it plays on, a progress bar, playing or paused and when it ends. User and player names are hidden unless you turn on "Show user and player names" (only if everyone who sees the board may know who watches what). Turn off "Show covers" to leave the pictures out. The compact style shows the number of streams. ([in the gallery](../cards.md#tautulliactivity))

### Tautulli: history

![The Tautulli history card: the last things watched, each with how much of it was watched and when](../../images/cards/tautulli.history.png)

`tautulli.history`: What was watched last, newest first, with how much of each was watched (a percentage) and when, each linking to the item in Tautulli. Names of users are hidden unless you turn on "Show user names". Choose how many to show. ([in the gallery](../cards.md#tautullihistory))

### Tautulli: recently added

![The Tautulli recently added card: a grid of movie and show posters and a square album cover, each with its title and when it was added](../../images/cards/tautulli.recently-added.png)

`tautulli.recently-added`: What was added to your Plex server, newest first, as a grid of covers: posters for movies and shows (an episode shows its show's poster), square covers for music. Each tile has the title, the year, episode or artist, and when it was added, and links to the item in Tautulli. An item without a cover keeps its place and shows its title in a grey box. Choose everything, movies, TV shows or music. The covers come from your Plex server through Tautulli, as small copies NaviDock keeps for an hour. ([in the gallery](../cards.md#tautullirecently-added))

## Connect

Add a "Tautulli server" in **Connections** with the address you open Tautulli at (a sub-path set as Tautulli's HTTP root works) and its API key. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares. **Test** asks Tautulli for its version, so it also tells you whether the key works.

You need Tautulli 2.18 or later: NaviDock sends the key in a header, never in the address, so it does not end up in logs. You do not need a Plex token or any Plex account here; Tautulli already holds it.

## Key permissions

In Tautulli, open Settings → Web Interface → API key. NaviDock only reads, but Tautulli has one key for everything: it gives full access to Tautulli, so keep it secret and use **Regenerate** in the same page if it leaks (the old key stops working at once).

## Options

### `tautulli.activity`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Tautulli server | required |
| `showUsers` | Show who is watching and on which player; turn it on only if everyone who sees the board may know | off |
| `covers` | Show the poster or album cover beside each stream | on |

### `tautulli.history`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Tautulli server | required |
| `limit` | How many items to show, 1 to 25 | 10 |
| `showUsers` | Show who watched each item; turn it on only if everyone who sees the board may know | off |

### `tautulli.recently-added`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Tautulli server | required |
| `kind` | What to show: everything, movies, TV shows or music | everything |
| `limit` | How many items to show, 1 to 24 | 12 |

## Refresh

| Card | Refreshed |
|---|---|
| `tautulli.activity` | every 30 seconds while the board is open |
| `tautulli.history` | every 5 minutes |
| `tautulli.recently-added` | every 10 minutes; each cover is kept for an hour |

## What guests see

Guests must sign in to see these cards: who watches what is private, so Tautulli cards are only shown to signed-in users (everyone while login is off). Guests never see the cards, their titles, covers or links; they show "Sign in to see this card". Covers are served only to signed-in users, from your own Plex server through Tautulli.
