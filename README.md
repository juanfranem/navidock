<h1 align="center">
  <img src="docs/assets/logo.png" alt="NaviDock logo" width="88" height="88"><br>
  NaviDock
</h1>

<p align="center">
  <strong>A lightweight, self-hosted dashboard for your homelab.</strong><br>
  One small binary or Docker image, no database, everything set up from the browser.
</p>

<p align="center">
  <a href="https://github.com/juanfranem/navidock/releases/latest"><img src="https://img.shields.io/github/v/release/juanfranem/navidock?sort=semver" alt="Latest release"></a>
  <a href="https://github.com/juanfranem/navidock/actions/workflows/ci.yml"><img src="https://github.com/juanfranem/navidock/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/juanfranem/navidock" alt="MIT licence"></a>
  <a href="https://juanfranem.github.io/navidock/"><img src="https://img.shields.io/badge/docs-juanfranem.github.io-0d6bff" alt="Documentation site"></a>
</p>

<p align="center">
  <a href="#try-it">Try it</a> ·
  <a href="docs/user/tour.md">Tour</a> ·
  <a href="https://juanfranem.github.io/navidock/">Documentation</a> ·
  <a href="docs/user/integrations.md">Integrations</a> ·
  <a href="docs/plugins/README.md">Write a plugin</a> ·
  <a href="docs/ROADMAP.md">Roadmap</a>
</p>

![A NaviDock board with media, home, server, link and news cards](docs/images/dashboard-light.png)

NaviDock puts your services on one page: shortcuts with online checks, and live cards for the *arr apps, Jellyfin, Home Assistant, Frigate cameras, Unraid, weather and news. You build the page in the browser, with drag and drop. Inspired by Heimdall, Homarr, Dashy and Glance.

## Why NaviDock
- **Small.** One Go binary with the web interface inside it, or a Docker image of about 5 MB compressed. Measured for 1.0: about 6 MB of memory when idle and 64 kB of JavaScript on first load ([requirements](docs/user/install.md#requirements)). Comfortable on a Raspberry Pi or Unraid.
- **Nothing else to run.** No database and no second container: the dashboard is one JSON file you can export, import and back up.
- **Set up from the browser.** Boards, cards, connections, themes, users and plugins have no config file to write by hand.
- **Careful with your keys.** API keys stay on the server, apart from the dashboard file, and never reach the browser or an export.
- **Plugins that are data, not code.** A plugin is a JSON package NaviDock checks and shows you before installing; no third-party code runs.

## Try it

```sh
docker run -d --name navidock -p 8080:8080 -v navidock-data:/data \
  --restart unless-stopped ghcr.io/juanfranem/navidock:1
```

Open `http://<your server>:8080` and choose **Edit**.

> [!WARNING]
> **Login is off at first: anyone who can reach NaviDock can view and change the dashboard.** Turn it on in **Settings → Users and login** before exposing it beyond your home network, and list the names you open it by in `NAVIDOCK_ALLOWED_HOSTS` ([Login](docs/user/login.md)).

## See it

| Edit in the browser | Make it yours |
|---|---|
| ![Entering edit mode, dragging a card to a new place and adding a link card](docs/images/demo-edit.gif) | ![Opening the theme dialog, switching to the dark scheme and changing the accent colour](docs/images/demo-theme.gif) |
| Boards, sections and cards with drag and drop: mouse, touch and keyboard. [Dashboards](docs/user/dashboards.md) | Light and dark schemes, a colour editor, shared themes and custom CSS. [Themes](docs/user/themes.md) |

<p align="center">
  <img src="docs/images/dashboard-dark.png" alt="The same board in the dark theme" width="70%">
  <img src="docs/images/mobile.png" alt="The board on a phone" width="22%">
</p>

More in the [tour](docs/user/tour.md), with a short video. Every screenshot and recording shows the real interface with invented data; `make screenshots` and `make docs-media` regenerate them.

## Features
- **Boards, sections and link cards**, card styles and list sections — [Dashboards](docs/user/dashboards.md)
- **Status checks** that show whether each service is online — [Status checks](docs/user/dashboards.md#status-checks)
- **Integration cards** with live data, and **controls**: Home Assistant switches and scenes, Unraid container and VM start/stop, a live camera view — [Integrations](docs/user/integrations.md)
- **Login** with users, a read-only guest view, reverse-proxy sign-in and single sign-on (OIDC) — [Login](docs/user/login.md)
- **Themes** and custom CSS — [Themes](docs/user/themes.md)
- **Plugins** installed from GitHub releases — [Plugins](docs/user/plugins.md)
- **Privacy**: a strict Content-Security-Policy and an option to never load icons from other sites — [Icons and privacy](docs/user/dashboards.md#icons-and-privacy)
- **English and Spanish** interface, following the browser's language

## Integrations

| Service | Cards |
|---|---|
| [Home Assistant](docs/user/integrations/homeassistant.md) | entities, with switches, scenes, scripts and buttons |
| [Jellyfin](docs/user/integrations/jellyfin.md) | recently added, now playing, libraries |
| [Emby](docs/user/integrations/emby.md) | recently added, now playing, libraries |
| [Audiobookshelf](docs/user/integrations/audiobookshelf.md) | recently added, libraries, listening |
| [Navidrome](docs/user/integrations/navidrome.md) | now playing, library, recently added |
| [Tdarr](docs/user/integrations/tdarr.md), [Jackett](docs/user/integrations/jackett.md) | transcode queue and space saved; indexer status |
| [Plex](docs/user/integrations/plex.md) | now playing, recently added, libraries |
| [Sonarr](docs/user/integrations/sonarr.md), [Radarr](docs/user/integrations/radarr.md), [Lidarr](docs/user/integrations/lidarr.md) | queue, calendar, health, wanted, disk space, posters |
| [Prowlarr](docs/user/integrations/prowlarr.md), [Bazarr](docs/user/integrations/bazarr.md) | health, indexers; health, wanted subtitles |
| [Seerr (Jellyseerr, Overseerr)](docs/user/integrations/seerr.md) | pending requests, recent requests |
| [Immich](docs/user/integrations/immich.md), [Paperless-ngx](docs/user/integrations/paperless.md) | library and disk; library and recent documents |
| [Proxmox VE](docs/user/integrations/proxmox.md), [Portainer](docs/user/integrations/portainer.md) | nodes, virtual machines and containers; Docker environments and containers |
| [NUT (PeaNUT)](docs/user/integrations/peanut.md) | battery charge, load and runtime of a UPS served by NUT |
| [TrueNAS](docs/user/integrations/truenas.md) | storage pools, disks (state, temperature) and alerts |
| [Synology DSM](docs/user/integrations/synology.md) | CPU, memory and volumes of a Synology NAS |
| [OpenMediaVault](docs/user/integrations/openmediavault.md) | CPU, memory, uptime and file systems of an OpenMediaVault server |
| [Unraid](docs/user/integrations/unraid.md) | array, Docker containers and VMs (with start and stop), system, shares, UPS, notifications |
| [Docker](docs/user/integrations/docker.md) | containers of a host, through a socket proxy you run |
| [Frigate](docs/user/integrations/frigate.md) | events, camera with a live view |
| [News](docs/user/integrations/news.md), [YouTube](docs/user/integrations/youtube.md) | RSS and Atom feeds, a channel's latest videos |
| [Nextcloud](docs/user/integrations/nextcloud.md) | usage, system load |
| [Speedtest Tracker](docs/user/integrations/speedtest.md) | last test, history |
| [Uptime Kuma](docs/user/integrations/uptimekuma.md), [Glances](docs/user/integrations/glances.md) | monitors of a status page; CPU, memory, swap, load, history and disks |
| [ntfy](docs/user/integrations/ntfy.md), [Gotify](docs/user/integrations/gotify.md) | the latest notifications of a topic or server (signed-in users only) |
| [Gatus](docs/user/integrations/gatus.md), [Healthchecks](docs/user/integrations/healthchecks.md), [Beszel](docs/user/integrations/beszel.md) | up/down state of endpoints, checks and systems (signed-in users only) |
| [Scrutiny](docs/user/integrations/scrutiny.md), [What's Up Docker](docs/user/integrations/wud.md) | disk SMART health and temperature; containers with a newer image (signed-in users only) |
| [Tautulli](docs/user/integrations/tautulli.md) | Plex activity, history, recently added with covers |
| [Pi-hole](docs/user/integrations/pihole.md) | summary, blocked share, 24-hour activity |
| [AdGuard Home](docs/user/integrations/adguard.md) | DNS queries and blocked, protection state, activity chart |
| [Technitium DNS](docs/user/integrations/technitium.md) | DNS queries and blocked in the last 24 hours, activity chart |
| [UniFi Network](docs/user/integrations/unifi.md) | devices and their state, client counts, gateway load, WAN traffic |
| [OPNsense](docs/user/integrations/opnsense.md) | gateway state, delay and loss, interface traffic chart |
| [Traefik](docs/user/integrations/traefik.md) | routers, services and middlewares counted, and the ones that are not working |
| [AEMET](docs/user/integrations/aemet.md) | weather forecast and warnings for Spain |
| [Open-Meteo](docs/user/integrations/openmeteo.md) | weather forecast anywhere, no key |
| [Calendar](docs/user/integrations/calendar.md) | upcoming events from a private iCal address, kept as a secret |

Something missing? [Write a plugin](docs/plugins/README.md): a JSON file, no code.

## Install

| Way | How |
|---|---|
| Docker | the command in [Try it](#try-it); images for amd64, arm64 and arm/v7 |
| Docker Compose, Unraid | [Install](docs/user/install.md#docker-compose) |
| Binary | Linux, macOS and Windows files with `SHA256SUMS` on the [releases page](https://github.com/juanfranem/navidock/releases); run `./navidock-<version>-linux-amd64 -data ./data` |

Tags, platforms, systemd and building from source are in [Install](docs/user/install.md); every flag and variable is in [Configuration](docs/user/configuration.md).

**Stable and `main`.** The image tag `1` and the [latest release](https://github.com/juanfranem/navidock/releases/latest) are the stable version, and the [documentation site](https://juanfranem.github.io/navidock/) describes it. The files on `main`, this README included, may describe changes that are not released yet; the docs of each release are at its tag: `https://github.com/juanfranem/navidock/tree/vX.Y.Z/docs/user`.

## Documentation
- [User guide](docs/user/README.md): [tour](docs/user/tour.md), [install](docs/user/install.md), [configuration](docs/user/configuration.md), [dashboards](docs/user/dashboards.md), [integrations](docs/user/integrations.md), [login](docs/user/login.md), [themes](docs/user/themes.md), [plugins](docs/user/plugins.md), [backup, upgrade and troubleshooting](docs/user/troubleshooting.md)
- [Plugin author guide](docs/plugins/README.md), with the [reference](docs/plugins/reference.md) and [examples](docs/plugins/examples/README.md)
- [Architecture and stack](docs/about/architecture.md), [how it works](docs/about/how-it-works.md) in diagrams, [HTTP API](docs/about/api.md), [licences](docs/about/licenses.md)

## How it is built

```mermaid
flowchart LR
    browser["Browser"] -- "page and /api" --> nd["NaviDock<br/>one Go binary with the<br/>SvelteKit interface inside"]
    nd <--> data[("Data directory<br/>JSON files")]
    nd -- "with the keys it keeps" --> services["Your services"]
```

A Go server, almost only standard library, with a SvelteKit interface embedded in the binary. The browser never talks to your services: the server does, with keys the browser never sees. More in [Architecture and stack](docs/about/architecture.md).

## Contributing
Issues and pull requests are welcome: start with [CONTRIBUTING.md](CONTRIBUTING.md), the [roadmap](docs/ROADMAP.md) and the [architecture decisions](docs/adr/README.md). Report vulnerabilities privately, as [SECURITY.md](SECURITY.md) explains.

## License
[MIT](LICENSE)
