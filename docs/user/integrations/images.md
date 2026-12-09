# Container image releases

**Category:** [News, weather and calendars](../integrations.md#news-weather-and-calendars)

The newest version of up to 10 public container images on Docker Hub or GitHub's registry (GHCR), to know when the images your homelab runs have an update. Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).

## Cards

### Image releases

![The image releases card: one row per image with its newest version and, for Docker Hub, when it was pushed](../../images/cards/images.releases.png)

`images.releases`: One row per image, in the order you typed them, with the newest version tag; Docker Hub rows also show how long ago it was pushed (GHCR does not publish dates). The row links to the image's page on Docker Hub or GitHub. An image with no version tag, a private or missing image, or one the registry did not answer for shows a warning marker and a dash. ([in the gallery](../cards.md#imagesreleases))

**Which names work.** Type the image without a tag:

| You type | Registry |
|---|---|
| `nginx` | Docker Hub, the official image |
| `linuxserver/jellyfin` or `docker.io/linuxserver/jellyfin` | Docker Hub |
| `ghcr.io/home-assistant/home-assistant` | GitHub (GHCR) |

Images from other registries (Quay, `lscr.io`, GitLab, your own) do not work: use the Docker Hub name or the `ghcr.io/linuxserver/…` name of the same image. Only public images work: there is no registry sign-in.

**What counts as the newest version.** The card looks at the tag names and picks the highest one that looks like a version, with no setting:

- `1.27.3` beats `1.27.2` and `1.9.0`; a leading `v` is fine (`v2.4.0`).
- `1.27.3` beats `1.27.3-alpine`, but `1.28.0-alpine` beats `1.27.3`: a flavour of a newer version is still a newer version.
- Four-part versions and linuxserver.io tags work: `4.0.11.2680-ls263` beats `4.0.11.2680-ls99`.
- Pre-releases (`-rc1`, `-beta.2`, `3.14.0a3`, `nightly`) and names that are not versions (`latest`, `sha-…`, `pr-…`) are skipped.
- A date such as `20241201` only counts when the image has no dotted version at all.

**Limits.** For Docker Hub the card reads the 100 most recently updated tags. For GHCR it reads up to 10,000 tags in name order; an image with a huge number of commit or pull request tags may hide its newest version. A project whose stable tags contain a word such as `dev` or `test` shows an older tag or none.

## Connect

No connection needed: the card reads public registry data with no account or key.

## Key permissions

None. Nothing is stored and nothing secret is sent: GHCR gives an anonymous read token for public images, used for that one refresh and sent only to `ghcr.io`.

## Options

### `images.releases`

| Option | Meaning | Default |
|---|---|---|
| `images` | Images as `nginx`, `linuxserver/jellyfin` or `ghcr.io/owner/name`, with no tag, up to 10 | required |

## Refresh

| Card | Refreshed |
|---|---|
| `images.releases` | every 6 hours |

## What guests see

Guests see the card like signed-in users: it shows only public registry data.
