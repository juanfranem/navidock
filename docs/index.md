# NaviDock

A lightweight, self-hosted dashboard for your homelab: shortcuts, *arr apps, Jellyfin, Home Assistant, Frigate cameras, Unraid, weather, news and more, all set up from the browser. One small binary or Docker image, no database, comfortable on a Raspberry Pi or Unraid. MIT licensed.

![A NaviDock board with media, home, server, link and news cards](images/dashboard-light.png)

## Get started in one minute

```sh
docker run -d --name navidock -p 8080:8080 -v navidock-data:/data \n  --restart unless-stopped ghcr.io/juanfranem/navidock:1
```

Open `http://<your server>:8080` and choose **Edit**. **Login is off at first**: turn it on in **Settings → Users and login** before exposing NaviDock beyond your home network. Docker Compose, Unraid, the plain binary and systemd are in [Install](user/install.md).

## Watch the tour

<video controls muted playsinline preload="metadata" poster="images/dashboard-light.png" width="100%">
  <source src="images/tour.mp4" type="video/mp4">
  <a href="images/tour.mp4">Watch the tour (MP4, one minute)</a>
</video>

The real interface with invented data: the board, edit mode, connections and themes. The [tour](user/tour.md) shows the same screens one by one.

## Find your way

| I want to… | Read |
|---|---|
| See what NaviDock looks like | [Tour](user/tour.md) |
| Install NaviDock, upgrade it or back it up | [Install](user/install.md), [Backup, upgrade and troubleshooting](user/troubleshooting.md) |
| See every flag and environment variable | [Configuration](user/configuration.md) |
| Build boards, sections and cards | [Dashboards](user/dashboards.md) |
| Change the colours, make or share a theme, add my own CSS | [Themes](user/themes.md) |
| Show Jellyfin, Sonarr, Home Assistant, Unraid… | [Integrations](user/integrations.md) |
| Add users, guests, single sign-on or proxy sign-in | [Login](user/login.md) |
| Install a plugin someone published | [Plugins](user/plugins.md) |
| Write my own plugin | [Plugin author guide](plugins/README.md), [reference](plugins/reference.md), [examples](plugins/examples/README.md) |
| Understand how NaviDock is built | [Architecture and stack](about/architecture.md), [How it works](about/how-it-works.md), [HTTP API](about/api.md), [architecture decisions](adr/README.md) |
| Check the licences | [Licences](about/licenses.md) |
| Contribute | [Contributing](https://github.com/juanfranem/navidock/blob/main/CONTRIBUTING.md), [roadmap](ROADMAP.md), [maintaining the documentation](about/documentation.md) |

## Features
- **Boards, sections and link cards** with drag and drop (mouse, touch and keyboard), card styles and list sections.
- **Status checks** that show whether each service is online.
- **Themes**: light/dark, a colour editor, ten ready-made themes, themes from a web address and custom CSS.
- **Integrations** for News (RSS/Atom), AEMET, Open-Meteo, Calendar (iCal), Home Assistant, Frigate, Jellyfin, Sonarr, Radarr, Lidarr, Prowlarr, Bazarr, Unraid, Proxmox VE, Portainer, Docker, Nextcloud, Speedtest Tracker and YouTube, with keys kept out of the config.
- **Controls**: Home Assistant switches and scenes, Unraid container and VM start/stop, a live camera view.
- **Login** with users, a read-only guest view, reverse-proxy sign-in and single sign-on (OIDC).
- **Plugins**: declarative card types installed from GitHub; no third-party code runs.
- **Privacy**: a strict Content-Security-Policy and an option to never load icons from other sites.
- **English and Spanish** interface, following the browser's language.

The [documentation site](https://juanfranem.github.io/navidock/) describes the latest release; the same files on GitHub's `main` branch may describe changes not released yet. The screenshots and recordings use invented data.
