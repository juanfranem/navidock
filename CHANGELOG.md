# Changelog

All notable changes to NaviDock are documented in this file. The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and NaviDock follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html) as described in [ADR 0051](docs/adr/0051-versioning.md). Sections are written at release time by `make release-prepare` from the Conventional Commits on `main` and may be edited in the release PR.

## [1.5.0] - 2026-12-11

### Features

- M22m quick search (Ctrl+K) ([#225](https://github.com/juanfranem/navidock/pull/225))
- M22l toasts on save and on errors ([#224](https://github.com/juanfranem/navidock/pull/224))
- M22o resize by dragging ([#223](https://github.com/juanfranem/navidock/pull/223))
- M22k edit mode with real cards and duplicate ([#222](https://github.com/juanfranem/navidock/pull/222))
- M22j card editor panel ([#221](https://github.com/juanfranem/navidock/pull/221))
- M22i card polish ([#220](https://github.com/juanfranem/navidock/pull/220))
- M22h add card in two steps ([#219](https://github.com/juanfranem/navidock/pull/219))

## [1.4.0] - 2026-12-10

### Features

- M22g connections by service ([#215](https://github.com/juanfranem/navidock/pull/215))
- M22n background picture upload ([#214](https://github.com/juanfranem/navidock/pull/214))
- M22f settings page users, connections and plugins ([#213](https://github.com/juanfranem/navidock/pull/213))
- M22e settings page ([#211](https://github.com/juanfranem/navidock/pull/211))
- M22d service logos ([#210](https://github.com/juanfranem/navidock/pull/210))
- M22c section icons ([#209](https://github.com/juanfranem/navidock/pull/209))
- M22b style refresh ([#208](https://github.com/juanfranem/navidock/pull/208))
- M22a motion ([#207](https://github.com/juanfranem/navidock/pull/207))

### Bug fixes

- Build with Go 1.27.5 (GO-2026-7052) ([#217](https://github.com/juanfranem/navidock/pull/217))

## [1.3.0] - 2026-12-10

### Features

- M20d embedded page card ([#199](https://github.com/juanfranem/navidock/pull/199))
- M19f3 OPNsense integration ([#197](https://github.com/juanfranem/navidock/pull/197))
- M19f4 Traefik integration ([#198](https://github.com/juanfranem/navidock/pull/198))
- M19e1 Beszel integration ([#196](https://github.com/juanfranem/navidock/pull/196))
- M19b Deluge integration (JSON-RPC session sign-in) ([#195](https://github.com/juanfranem/navidock/pull/195))
- M19d2 Synology DSM and OpenMediaVault integrations ([#193](https://github.com/juanfranem/navidock/pull/193))
- M19d1 TrueNAS integration (JSON-RPC over WebSocket) ([#194](https://github.com/juanfranem/navidock/pull/194))
- M19f2 UniFi Network integration ([#192](https://github.com/juanfranem/navidock/pull/192))
- M19f1 Technitium DNS integration ([#191](https://github.com/juanfranem/navidock/pull/191))
- M19d1 PeaNUT (NUT) UPS card and M19d design ([#189](https://github.com/juanfranem/navidock/pull/189))
- M20e container image releases card ([#188](https://github.com/juanfranem/navidock/pull/188))
- M19a2 Navidrome integration ([#186](https://github.com/juanfranem/navidock/pull/186))
- M19e1 Gatus and Healthchecks integrations ([#185](https://github.com/juanfranem/navidock/pull/185))
- M19e2 Scrutiny and What's Up Docker integrations ([#184](https://github.com/juanfranem/navidock/pull/184))
- M19b NZBGet integration ([#182](https://github.com/juanfranem/navidock/pull/182))
- M20a latest GitHub releases card ([#178](https://github.com/juanfranem/navidock/pull/178))
- M17e start, stop and restart containers ([#177](https://github.com/juanfranem/navidock/pull/177))
- M19g ntfy and Gotify integrations ([#176](https://github.com/juanfranem/navidock/pull/176))
- M20b air quality and UV card ([#174](https://github.com/juanfranem/navidock/pull/174))
- M17d approve and decline Seerr requests ([#175](https://github.com/juanfranem/navidock/pull/175))
- M20c countdown and world clocks ([#173](https://github.com/juanfranem/navidock/pull/173))
- M18d one now playing card over Jellyfin, Plex and Emby ([#172](https://github.com/juanfranem/navidock/pull/172))
- M19c Jackett and Tdarr integrations ([#171](https://github.com/juanfranem/navidock/pull/171))
- M17c pause DNS blocking for a while ([#170](https://github.com/juanfranem/navidock/pull/170))
- M19a3 Audiobookshelf integration ([#169](https://github.com/juanfranem/navidock/pull/169))
- M17b pause and resume downloads ([#168](https://github.com/juanfranem/navidock/pull/168))
- M19a1 Emby integration ([#166](https://github.com/juanfranem/navidock/pull/166))
- M17a action permissions per connection ([#164](https://github.com/juanfranem/navidock/pull/164))
- M18c one agenda over iCal, *arr and Home Assistant ([#163](https://github.com/juanfranem/navidock/pull/163))
- M18b one DNS card for Pi-hole and AdGuard ([#162](https://github.com/juanfranem/navidock/pull/162))
- M16c add-card picker grouped by category ([#161](https://github.com/juanfranem/navidock/pull/161))
- M18a merged downloads card ([#160](https://github.com/juanfranem/navidock/pull/160))
- M16a integration catalog page ([#158](https://github.com/juanfranem/navidock/pull/158))

### Bug fixes

- clear Allow actions switches when login is turned on ([#181](https://github.com/juanfranem/navidock/pull/181))

## [1.2.0] - 2026-12-09

### Highlights

A large batch of new cards and integrations: clock, notes, bookmarks, web search, Open-Meteo and AEMET forecasts, and a calendar from up to five iCal addresses (with repeating events). New services: Pi-hole, AdGuard Home, qBittorrent, Transmission, SABnzbd, Plex, Tautulli, Seerr, Proxmox, Portainer, Docker (through a socket proxy), Uptime Kuma, Glances, Unraid, Immich, Paperless-ngx, Nextcloud and Speedtest Tracker; Home Assistant gains cameras, history, thermostats and covers. Cards can show posters, sparkline charts and gauges, with chart history kept by the server, and one "upcoming" card covers all the \*arr apps. The config format moves to version 13; older configs are migrated automatically, and a config saved by this release is not read by 1.1.x.

### Features

- M11e4 calendar card with up to 5 calendars ([#154](https://github.com/juanfranem/navidock/pull/154))
- M11e3 calendar recurring events & Windows time zones ([#153](https://github.com/juanfranem/navidock/pull/153))
- M11e2 calendar card from an iCal address ([#152](https://github.com/juanfranem/navidock/pull/152))
- M14e2 Uptime Kuma and Glances integrations ([#151](https://github.com/juanfranem/navidock/pull/151))
- M14b2 AdGuard Home integration ([#150](https://github.com/juanfranem/navidock/pull/150))
- M14f Docker containers through a socket proxy ([#147](https://github.com/juanfranem/navidock/pull/147))
- M14b1 Pi-hole integration with JSON sign-in and logout ([#146](https://github.com/juanfranem/navidock/pull/146))
- M12b *arr posters, wanted counts and disk space ([#143](https://github.com/juanfranem/navidock/pull/143))
- M13b2 Unraid UPS and notifications cards ([#145](https://github.com/juanfranem/navidock/pull/145))
- M14a2 HTTP Basic sign-in, Transmission and SABnzbd ([#141](https://github.com/juanfranem/navidock/pull/141))
- M11e1 secret addresses ([#140](https://github.com/juanfranem/navidock/pull/140))
- M14d Plex integration ([#142](https://github.com/juanfranem/navidock/pull/142))
- M14e1 Proxmox and Portainer integrations ([#138](https://github.com/juanfranem/navidock/pull/138))
- M13a2 Home Assistant history, thermostats and cover position ([#139](https://github.com/juanfranem/navidock/pull/139))
- M14c2 Tautulli integration ([#137](https://github.com/juanfranem/navidock/pull/137))
- M13d2 YouTube handles and Frigate stats card ([#135](https://github.com/juanfranem/navidock/pull/135))
- M14c1 Seerr integration ([#134](https://github.com/juanfranem/navidock/pull/134))
- M14a1 host sign-in with a session and qBittorrent ([#128](https://github.com/juanfranem/navidock/pull/128))
- M13b1 Unraid system, load and shares cards ([#133](https://github.com/juanfranem/navidock/pull/133))
- M12a posters view and Jellyfin covers ([#131](https://github.com/juanfranem/navidock/pull/131))
- M13d1 news thumbnails ([#130](https://github.com/juanfranem/navidock/pull/130))
- M13a1 Home Assistant camera card ([#132](https://github.com/juanfranem/navidock/pull/132))
- M11c web search card ([#127](https://github.com/juanfranem/navidock/pull/127))
- M12c upcoming card across the *arr apps ([#125](https://github.com/juanfranem/navidock/pull/125))
- M14g2 Nextcloud and Speedtest Tracker integrations ([#124](https://github.com/juanfranem/navidock/pull/124))
- M14g1 Immich and Paperless-ngx integrations ([#123](https://github.com/juanfranem/navidock/pull/123))
- M13c AEMET municipality search, hourly forecast and warnings ([#121](https://github.com/juanfranem/navidock/pull/121))
- M11b bookmarks group card ([#120](https://github.com/juanfranem/navidock/pull/120))
- M12e chart history kept by the host ([#118](https://github.com/juanfranem/navidock/pull/118))
- M11a clock/date and note cards ([#115](https://github.com/juanfranem/navidock/pull/115))
- M12d chart (sparkline) and gauge views ([#116](https://github.com/juanfranem/navidock/pull/116))
- M11d Open-Meteo forecast card (no key) ([#114](https://github.com/juanfranem/navidock/pull/114))

### Bug fixes

- **integration:** data race between a stored session and the waiters of its login ([#136](https://github.com/juanfranem/navidock/pull/136))

## [1.1.1] - 2026-12-08

### Highlights

Themes now change the shape of the interface, not only its colours: corners, cards, buttons, spacing, font and background, each picked from a short list in the theme dialog. Ten ready-made themes are published in `themes/` and can be imported by URL. The config format moves to version 10; older configs are migrated automatically, and a config saved by this release is not read by 1.1.0.

### Features

- theme style options and ten ready-made themes ([#106](https://github.com/juanfranem/navidock/pull/106))

## [1.1.0] - 2026-12-08

### Highlights

NaviDock gets its own logo and brand colours, and a reworked documentation site: a visual tour with a video, diagrams of how it works, and a page for the HTTP API.

### Features

- **ui:** NaviDock logo and brand colours ([#103](https://github.com/juanfranem/navidock/pull/103))

## [1.0.0] - 2026-12-08

### Highlights

The first release. NaviDock is a self-hosted homelab dashboard in one small binary or Docker image (`ghcr.io/juanfranem/navidock:1`, amd64, arm64 and arm/v7), configured entirely from the web UI: boards with drag and drop, link cards with status checks, themes, custom CSS, and integrations for News, AEMET, Home Assistant (with switches and scenes), Frigate (events, snapshots and a live view), Jellyfin, Sonarr, Radarr, Lidarr, Prowlarr, Bazarr, Unraid (with container and VM start/stop) and YouTube. Keys stay out of the config and are only sent to the address they were saved for. Login with users, a guest view, reverse-proxy sign-in and single sign-on (OIDC). Declarative plugins installed from GitHub add more card types without running third-party code. About 6 MB of memory when idle. Start with the [install guide](https://github.com/juanfranem/navidock/blob/v1.0.0/docs/user/install.md).

### Features

- M9d versioning, release automation, GHCR image and binaries ([#91](https://github.com/juanfranem/navidock/pull/91))
- M8f plugin connections and secrets ([#74](https://github.com/juanfranem/navidock/pull/74))
- M6e live camera view ([#85](https://github.com/juanfranem/navidock/pull/85))
- M7d Unraid start and stop for containers and VMs ([#84](https://github.com/juanfranem/navidock/pull/84))
- M6d camera snapshots ([#83](https://github.com/juanfranem/navidock/pull/83))
- M6b Home Assistant toggles and actions ([#80](https://github.com/juanfranem/navidock/pull/80))
- M6c Frigate connection and events ([#79](https://github.com/juanfranem/navidock/pull/79))
- M5e Radarr and Lidarr ([#77](https://github.com/juanfranem/navidock/pull/77))
- M7e YouTube thumbnails ([#78](https://github.com/juanfranem/navidock/pull/78))
- M5f Prowlarr and Bazarr ([#76](https://github.com/juanfranem/navidock/pull/76))
- M6a Home Assistant read-only entities ([#71](https://github.com/juanfranem/navidock/pull/71))
- M5d arr base and Sonarr ([#73](https://github.com/juanfranem/navidock/pull/73))
- M5c Jellyfin libraries and counts view ([#70](https://github.com/juanfranem/navidock/pull/70))
- M7c Unraid Docker containers and VMs ([#69](https://github.com/juanfranem/navidock/pull/69))
- M7b Unraid connection, status view and array card ([#68](https://github.com/juanfranem/navidock/pull/68))
- M5b Jellyfin now playing, progress view and live cards ([#67](https://github.com/juanfranem/navidock/pull/67))
- M7f import YouTube subscriptions from Google Takeout ([#66](https://github.com/juanfranem/navidock/pull/66))
- M7a YouTube channel videos ([#62](https://github.com/juanfranem/navidock/pull/62))
- M5a Jellyfin connection and recently added card ([#63](https://github.com/juanfranem/navidock/pull/63))
- M4f AEMET forecast integration ([#59](https://github.com/juanfranem/navidock/pull/59))
- M4d3 connections dialog ([#58](https://github.com/juanfranem/navidock/pull/58))
- **auth:** ask for the password before linking single sign-on ([#57](https://github.com/juanfranem/navidock/pull/57))
- M4d2 connection secrets (store, API, injection) ([#56](https://github.com/juanfranem/navidock/pull/56))
- M4e news integration (RSS/Atom) ([#55](https://github.com/juanfranem/navidock/pull/55))
- M4d1 integration connections in the config ([#52](https://github.com/juanfranem/navidock/pull/52))
- M3e OIDC single sign-on ([#50](https://github.com/juanfranem/navidock/pull/50))
- M8e plugins dialog ([#49](https://github.com/juanfranem/navidock/pull/49))
- M8d install, update, roll back and remove plugins from GitHub ([#47](https://github.com/juanfranem/navidock/pull/47))
- M8c declarative plugin runtime and start-up loading ([#46](https://github.com/juanfranem/navidock/pull/46))
- M8b live plugin catalog and cards of missing plugins ([#45](https://github.com/juanfranem/navidock/pull/45))
- M8a plugin package format and versions ([#44](https://github.com/juanfranem/navidock/pull/44))
- M3c manage users ([#41](https://github.com/juanfranem/navidock/pull/41))
- M4c integration cards UI ([#39](https://github.com/juanfranem/navidock/pull/39))
- M4b integration fetching, cache and values API ([#38](https://github.com/juanfranem/navidock/pull/38))
- M4a integration contract, field schema and catalog ([#37](https://github.com/juanfranem/navidock/pull/37))
- M3d reverse-proxy header auth ([#34](https://github.com/juanfranem/navidock/pull/34))
- M3b2 login page, user menu and login settings ([#33](https://github.com/juanfranem/navidock/pull/33))
- M3b1 login, sessions and first admin (server) ([#31](https://github.com/juanfranem/navidock/pull/31))
- M3a access-control seam (and M3 auth design) ([#29](https://github.com/juanfranem/navidock/pull/29))
- import themes from a web address (M2d) ([#25](https://github.com/juanfranem/navidock/pull/25))
- M2c custom CSS with safe mode and per-request CSP ([#24](https://github.com/juanfranem/navidock/pull/24))
- M2b card variants and list sections ([#23](https://github.com/juanfranem/navidock/pull/23))
- M2a light/dark themes and theme editor ([#22](https://github.com/juanfranem/navidock/pull/22))
- M1e remote icons setting and Content-Security-Policy ([#18](https://github.com/juanfranem/navidock/pull/18))
- M1d link status indicator ([#16](https://github.com/juanfranem/navidock/pull/16))
- M1c edit mode with drag and drop ([#14](https://github.com/juanfranem/navidock/pull/14))
- M1b dashboard view, import and export ([#12](https://github.com/juanfranem/navidock/pull/12))
- allowed host names to block DNS rebinding ([#11](https://github.com/juanfranem/navidock/pull/11))
- M1a config storage and API ([#10](https://github.com/juanfranem/navidock/pull/10))
- M0 scaffolding ([#4](https://github.com/juanfranem/navidock/pull/4))

### Bug fixes

- hide links to the connection from guests in card values ([#89](https://github.com/juanfranem/navidock/pull/89))
- hide connection addresses and private card options from guests ([#86](https://github.com/juanfranem/navidock/pull/86))
- **auth:** count login failures of global IPv6 addresses per /64 ([#48](https://github.com/juanfranem/navidock/pull/48))
- block NAT64 and Alibaba Cloud metadata addresses in status checks ([#19](https://github.com/juanfranem/navidock/pull/19))
