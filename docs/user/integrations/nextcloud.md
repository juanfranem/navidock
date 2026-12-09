# Nextcloud

**Category:** [Apps](../integrations.md#apps)

How busy your Nextcloud server is and how loaded it is, from its Server info app. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Nextcloud: usage

![The Nextcloud usage card: four big numbers, active users, files, shares and apps with updates](../../images/cards/nextcloud.stats.png)

`nextcloud.stats`: How many people used your Nextcloud in the last 24 hours, how many files and shares it holds and how many apps have an update waiting, with numbers written the way your language writes them. The Glance style shows the active users. A number the server does not report is left out. ([in the gallery](../cards.md#nextcloudstats))

### Nextcloud: system

![The Nextcloud system card: round meters for memory, swap and CPU load](../../images/cards/nextcloud.system.png)

`nextcloud.system`: Round meters for how full the server's memory and swap are (with the gigabytes in use in the middle) and its CPU load (the last minute's load over the number of CPUs, with the load itself in the middle). A meter turns yellow from 75 % and red from 90 %. The swap meter is left out on a server without swap. Nextcloud does not report the total size of its disk, so there is no storage meter. ([in the gallery](../cards.md#nextcloudsystem))

## Connect

Add a "Nextcloud server" in **Connections** with the address you open Nextcloud at (a sub-path such as `/nextcloud` works) and a token. The token is not an app password: pick any long random text, set it on the server with `occ config:app:set serverinfo token --value YOUR_TOKEN` (the Server info app is installed by default) and type the same text in NaviDock. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

NaviDock only reads. The token only opens the Server info numbers (counts and load): it gives no access to files, users or settings. It does not expire; replace it with the same `occ` command if it leaks.

## Options

### `nextcloud.stats`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Nextcloud server | required |

### `nextcloud.system`

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Nextcloud server | required |

## Refresh

| Card | Refreshed |
|---|---|
| `nextcloud.stats` | every 10 minutes (asking for the app updates makes Nextcloud contact the app store) |
| `nextcloud.system` | every minute while the board is open |

## What guests see

Guests must sign in to see these cards: how many people use your Nextcloud and which apps are out of date are private, so Nextcloud cards are only shown to signed-in users (everyone while login is off). Guests never see the cards or their numbers; they show "Sign in to see this card".
