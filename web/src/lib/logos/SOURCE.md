# Source of the logos

The files in `svg/` are copied, unmodified, from
[homarr-labs/dashboard-icons](https://github.com/homarr-labs/dashboard-icons)
(Apache License 2.0, see `LICENSE`), folder `svg/`.

- Commit: `a3b1928ca23eb004d33577c7473474aeb0d58bef`
- Vendored on: 2026-12-10
- Upstream has no `NOTICE` file at that commit.
- Each file is renamed to the id of the NaviDock integration it identifies.
  The logo is a trademark of its owner; see "Trademarks and services" in
  `docs/about/licenses.md` and [ADR 0087](../../../../docs/adr/0087-service-logos.md).

| Our file             | Upstream file        |
| -------------------- | -------------------- |
| `adguard.svg`        | `adguard-home.svg`   |
| `audiobookshelf.svg` | `audiobookshelf.svg` |
| `bazarr.svg`         | `bazarr.svg`         |
| `beszel.svg`         | `beszel.svg`         |
| `deluge.svg`         | `deluge.svg`         |
| `docker.svg`         | `docker.svg`         |
| `emby.svg`           | `emby.svg`           |
| `frigate.svg`        | `frigate.svg`        |
| `gatus.svg`          | `gatus.svg`          |
| `github.svg`         | `github.svg`         |
| `glances.svg`        | `glances.svg`        |
| `healthchecks.svg`   | `healthchecks.svg`   |
| `homeassistant.svg`  | `home-assistant.svg` |
| `immich.svg`         | `immich.svg`         |
| `jackett.svg`        | `jackett.svg`        |
| `jellyfin.svg`       | `jellyfin.svg`       |
| `lidarr.svg`         | `lidarr.svg`         |
| `nextcloud.svg`      | `nextcloud.svg`      |
| `ntfy.svg`           | `ntfy.svg`           |
| `nzbget.svg`         | `nzbget.svg`         |
| `openmediavault.svg` | `openmediavault.svg` |
| `opnsense.svg`       | `opnsense.svg`       |
| `paperless.svg`      | `paperless-ngx.svg`  |
| `peanut.svg`         | `peanut.svg`         |
| `pihole.svg`         | `pi-hole.svg`        |
| `plex.svg`           | `plex.svg`           |
| `portainer.svg`      | `portainer.svg`      |
| `prowlarr.svg`       | `prowlarr.svg`       |
| `proxmox.svg`        | `proxmox.svg`        |
| `qbittorrent.svg`    | `qbittorrent.svg`    |
| `radarr.svg`         | `radarr.svg`         |
| `sabnzbd.svg`        | `sabnzbd.svg`        |
| `scrutiny.svg`       | `scrutiny.svg`       |
| `seerr.svg`          | `seerr.svg`          |
| `sonarr.svg`         | `sonarr.svg`         |
| `synology.svg`       | `synology.svg`       |
| `tautulli.svg`       | `tautulli.svg`       |
| `tdarr.svg`          | `tdarr.svg`          |
| `technitium.svg`     | `technitium.svg`     |
| `traefik.svg`        | `traefik.svg`        |
| `transmission.svg`   | `transmission.svg`   |
| `truenas.svg`        | `truenas.svg`        |
| `unifi.svg`          | `unifi.svg`          |
| `unraid.svg`         | `unraid.svg`         |
| `uptimekuma.svg`     | `uptime-kuma.svg`    |
| `youtube.svg`        | `youtube.svg`        |

## Integrations without a logo

They show the glyph of their category, or the first letter of their name.

| Integration                                                                                                        | Reason                                                                                                                  |
| ------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------- |
| `gotify`                                                                                                           | The upstream file contains `<foreignObject`, which the guard test rejects.                                              |
| `wud`                                                                                                              | The upstream file (`whats-up-docker.svg`) is 96 kB, over the 48 kB limit.                                               |
| `navidrome`                                                                                                        | The upstream file spins forever (`<animateTransform>`), which ignores reduced motion; the guard test rejects animation. |
| `arr`, `aemet`, `openmeteo`, `speedtest`, `agenda`, `calendar`, `news`, `images`, `downloads`, `dns`, `nowplaying` | No upstream logo for them, or merged cards that are not one service.                                                    |
| Plugins                                                                                                            | Plugins cannot bring a logo in this milestone.                                                                          |

## Updating

A new commit, new files and the diff reviewed like code; update this file in
the same change (the guard test `logos.spec.ts` checks the table).
