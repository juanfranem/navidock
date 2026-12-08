# <img src="docs/assets/logo.png" alt="NaviDock logo" width="40" height="40" align="top"> NaviDock

[![Latest release](https://img.shields.io/github/v/release/juanfranem/navidock?sort=semver)](https://github.com/juanfranem/navidock/releases/latest) [![CI](https://github.com/juanfranem/navidock/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/juanfranem/navidock/actions/workflows/ci.yml)

A lightweight, self-hosted dashboard for your homelab: shortcuts, *arr apps, Jellyfin, Home Assistant, Frigate cameras, Unraid, weather, news and more — all configurable from the web UI. One small binary or Docker image, no database, comfortable on a Raspberry Pi or Unraid. Inspired by Heimdall, Homarr, Dashy and Glance. MIT licensed.

![A NaviDock board with media, home, server, link and news cards](docs/images/dashboard-light.png)

Install: `docker pull ghcr.io/juanfranem/navidock:1` (amd64, arm64, arm/v7) or a binary from the [releases page](https://github.com/juanfranem/navidock/releases). The docs on `main` may describe unreleased changes; the docs of each release are at its tag: `https://github.com/juanfranem/navidock/tree/vX.Y.Z/docs/user`.

## Features
- **Boards, sections and link cards** with drag and drop (mouse, touch and keyboard), card styles and list sections — [Dashboards](docs/user/dashboards.md)
- **Status checks** that show whether each service is online — [Status checks](docs/user/dashboards.md#status-checks)
- **Themes**: light/dark, a colour editor, themes from a web address and custom CSS — [Themes](docs/user/themes.md)
- **Integrations** for News (RSS/Atom), AEMET, Home Assistant, Frigate, Jellyfin, Sonarr, Radarr, Lidarr, Prowlarr, Bazarr, Unraid and YouTube, with keys kept out of the config — [Integrations](docs/user/integrations.md)
- **Controls**: Home Assistant switches and scenes, Unraid container and VM start/stop, a live camera view — [Integrations](docs/user/integrations.md)
- **Login** with users, a read-only guest view, reverse-proxy sign-in and single sign-on (OIDC) — [Login](docs/user/login.md)
- **Plugins**: declarative card types installed from GitHub, no third-party code runs — [Plugins](docs/user/plugins.md)
- **Privacy**: a strict Content-Security-Policy and an option to never load icons from other sites — [Icons and privacy](docs/user/dashboards.md#icons-and-privacy)
- **English and Spanish** interface

<p>
  <img src="docs/images/dashboard-dark.png" alt="The same board in the dark theme" width="68%">
  <img src="docs/images/mobile.png" alt="The board on a phone" width="22%">
</p>

The screenshots use invented data; `make screenshots` regenerates them.

## Quick start

### Docker
```sh
docker run -d --name navidock -p 8080:8080 -v navidock-data:/data \
  --restart unless-stopped ghcr.io/juanfranem/navidock:1
```

### Docker Compose
```yaml
services:
  navidock:
    image: ghcr.io/juanfranem/navidock:1
    restart: unless-stopped
    ports:
      - "8080:8080"
    volumes:
      - navidock-data:/data
volumes:
  navidock-data:
```

### Binary
Download the binary for your system and `SHA256SUMS` from the [releases page](https://github.com/juanfranem/navidock/releases), check it with `sha256sum --ignore-missing -c SHA256SUMS`, then run `./navidock-<version>-linux-amd64 -data ./data`.

Then open `http://<your server>:8080`. **Login is off at first: anyone who can reach NaviDock can view and change the dashboard.** Turn it on in **Edit → Users & login** before exposing it beyond your home network, and list the names you open it by in `NAVIDOCK_ALLOWED_HOSTS`. Unraid, systemd, tags and platforms: [Install](docs/user/install.md).

## Documentation
The documentation of the latest release is published at **[juanfranem.github.io/navidock](https://juanfranem.github.io/navidock/)**, with search. The same pages are in [`docs/`](docs/index.md):

- [User guide](docs/user/README.md): [install](docs/user/install.md), [configuration](docs/user/configuration.md) (every flag and variable), [dashboards](docs/user/dashboards.md), [integrations](docs/user/integrations.md), [login](docs/user/login.md), [themes](docs/user/themes.md), [plugins](docs/user/plugins.md), [backup, upgrade and troubleshooting](docs/user/troubleshooting.md)
- [Plugin author guide](docs/plugins/README.md): writing, checking and publishing a plugin, with the [reference](docs/plugins/reference.md) and [examples](docs/plugins/examples/README.md)
- [Architecture and stack](docs/about/architecture.md), [licences](docs/about/licenses.md)
- Contributing: [CONTRIBUTING.md](CONTRIBUTING.md), [roadmap](docs/ROADMAP.md), [architecture decisions](docs/adr/README.md)
- Security: [SECURITY.md](SECURITY.md)

## License
[MIT](LICENSE)
