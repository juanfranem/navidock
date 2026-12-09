# GitHub releases

**Category:** [News, weather and calendars](../integrations.md#news-weather-and-calendars)

The latest release and its date of up to 10 GitHub repositories, to know when the apps in your homelab have an update. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### GitHub releases

![The GitHub releases card: one row per repository with its latest version and the date it was published](../../images/cards/github.releases.png)

`github.releases`: One row per repository, in the order you typed them, with the version (the release's tag) and how long ago it was published; the row links to the repository's latest release page on github.com. Only full releases count: pre-releases and drafts are skipped, as GitHub does for its "latest release". A repository with no release, or one GitHub did not answer for, shows a warning marker and a dash. ([in the gallery](../cards.md#githubreleases))

For container images (Docker Hub, GHCR) see [Container image releases](images.md).

## Connect

Add a "GitHub" connection in **Connections**; it has no address, and the access token is optional, so you can save it empty. Without a token GitHub allows 60 requests per hour for your whole network; this card makes one request per repository once an hour, so a few cards fit. For more repositories, or if the card says GitHub refused (a limit reached), paste a personal access token: create one at GitHub → Settings → Developer settings → Personal access tokens, with no permissions at all (public data only). The limit is then 5,000 per hour. Tokens can expire; replace it in the connection when the card says it was rejected. **Test** in the connection checks the token. See [Before you connect](../integrations.md#before-you-connect) for the steps every connection shares.

## Key permissions

None for public repositories: a token with no permissions is enough. A token that can read private repositories also shows their releases, to signed-in users only. The token is sent only to `api.github.com`, in a header, and never shown to guests.

## Options

### `github.releases`

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your GitHub connection (its access token is optional) | required |
| `repos` | Repositories as `owner/name`, for example `jellyfin/jellyfin`, up to 10 | required |

## Refresh

| Card | Refreshed |
|---|---|
| `github.releases` | every hour |

## What guests see

Guests must sign in to see this card, because a token with access to private repositories would otherwise show their releases to anyone. Guests never see the connection or the token; the card shows "Sign in to see this card".
