# Integrations

Integration cards show live data from your services; add them in edit mode with **+ Add card**. Each integration has its own page with the same sections: its cards, how to connect it, which key permissions it needs, its options, how often it refreshes and what guests see. Plugins add more card types (see [Plugins](plugins.md)); the card types of all integrations, with pictures, are in the [card gallery](cards.md).

| Integration | Cards | Connection | Guests |
|---|---|---|---|
| [News](integrations/news.md) | `news.feed` | none | see it |
| [AEMET forecast](integrations/aemet.md) | `aemet.forecast`, `aemet.hourly`, `aemet.warnings` | AEMET OpenData account | see it |
| [Open-Meteo forecast](integrations/openmeteo.md) | `openmeteo.forecast` | none | see it |
| [Calendar (Upcoming events)](integrations/calendar.md) | `calendar.events` | the private iCal address of a calendar | must sign in |
| [Home Assistant entities](integrations/homeassistant.md) | `homeassistant.entities` | Home Assistant | see states, no controls |
| [Frigate](integrations/frigate.md) | `frigate.events`, `frigate.camera`, `frigate.stats` | Frigate | must sign in |
| [Jellyfin](integrations/jellyfin.md) | `jellyfin.latest`, `jellyfin.now-playing`, `jellyfin.libraries` | Jellyfin server | see them |
| [qBittorrent](integrations/qbittorrent.md) | `qbittorrent.torrents` | qBittorrent server | must sign in |
| [Plex](integrations/plex.md) | `plex.now-playing`, `plex.latest`, `plex.libraries` | Plex server (its token reaches your whole Plex account) | see recently added and libraries; must sign in for now playing |
| [Transmission](integrations/transmission.md) | `transmission.torrents` | Transmission server | must sign in |
| [SABnzbd](integrations/sabnzbd.md) | `sabnzbd.queue` | SABnzbd server | must sign in |
| [Sonarr](integrations/sonarr.md) | `sonarr.queue`, `sonarr.calendar`, `sonarr.health`, `sonarr.wanted`, `sonarr.disk` | Sonarr server | see them |
| [Radarr](integrations/radarr.md) | `radarr.queue`, `radarr.calendar`, `radarr.health`, `radarr.wanted`, `radarr.disk` | Radarr server | see them |
| [Lidarr](integrations/lidarr.md) | `lidarr.queue`, `lidarr.calendar`, `lidarr.health`, `lidarr.wanted`, `lidarr.disk` | Lidarr server | see them |
| [Upcoming (Sonarr, Radarr, Lidarr)](integrations/arr.md) | `arr.upcoming` | the Sonarr, Radarr and Lidarr ones you already have | see it |
| [Prowlarr](integrations/prowlarr.md) | `prowlarr.health`, `prowlarr.indexers` | Prowlarr server | see them |
| [Bazarr](integrations/bazarr.md) | `bazarr.health`, `bazarr.wanted` | Bazarr server | see them |
| [Seerr (Jellyseerr, Overseerr)](integrations/seerr.md) | `seerr.requests`, `seerr.recent` | Seerr server | must sign in |
| [Immich](integrations/immich.md) | `immich.stats`, `immich.storage` | Immich server | see them |
| [Paperless-ngx](integrations/paperless.md) | `paperless.stats`, `paperless.recent` | Paperless-ngx server | must sign in |
| [Unraid](integrations/unraid.md) | `unraid.array`, `unraid.docker`, `unraid.vms`, `unraid.system`, `unraid.load`, `unraid.ups`; `unraid.shares` and `unraid.notifications` need sign-in | Unraid server | see states, no buttons; not shares or notifications |
| [Proxmox VE](integrations/proxmox.md) | `proxmox.nodes`, `proxmox.guests` | Proxmox VE server | see the guests, nodes need sign-in |
| [Portainer](integrations/portainer.md) | `portainer.environments`, `portainer.containers` | Portainer server | see them |
| [Docker](integrations/docker.md) | `docker.containers` | Docker socket proxy you run, no key | see it |
| [YouTube](integrations/youtube.md) | `youtube.videos` | none | see it |
| [Nextcloud](integrations/nextcloud.md) | `nextcloud.stats`, `nextcloud.system` | Nextcloud server | must sign in |
| [Speedtest Tracker](integrations/speedtest.md) | `speedtest.latest`, `speedtest.history` | Speedtest Tracker server | see them |
| [Tautulli](integrations/tautulli.md) | `tautulli.activity`, `tautulli.history`, `tautulli.recently-added` | Tautulli server | must sign in |
| [Pi-hole](integrations/pihole.md) | `pihole.summary`, `pihole.blocked`, `pihole.activity` | Pi-hole server | see them |
| [AdGuard Home](integrations/adguard.md) | `adguard.summary`, `adguard.blocked`, `adguard.activity` | AdGuard Home server | see them |
| [Uptime Kuma](integrations/uptimekuma.md) | `uptimekuma.monitors` | Uptime Kuma status page (address and slug) | see it |
| [Glances](integrations/glances.md) | `glances.system`, `glances.history`, `glances.disks` | Glances server | see system and history; disks need sign-in |

## Connections and secrets
Most integrations talk to a service of yours. You describe that service once as a **connection** (**Edit** → **Connections**: its name, address and key), and then pick it in any card of that integration. Several cards share one connection.

![The Connections dialog listing one connection per service, each with its address and a saved key](../images/connections.png)

A card's form then asks which connection to use, plus the card's own options:

![The form of a Jellyfin "now playing" card: the server, whether to show user names, style and size](../images/card-form.png)

- **Keys are write-only.** A key (API key, token) is typed once and kept in `secrets.json` in the data directory (readable only by NaviDock), never in `config.json` and never in an export. The web UI never shows it again: a saved key shows as **Saved · Replace · Remove**.
- **Passwords:** a few services (qBittorrent, Pi-hole, Transmission, AdGuard Home, and Glances when it has a password) have no key, so the connection asks for a password (and a user name where the service has one). NaviDock signs in with it itself and sends it only to the connection's own address. qBittorrent and Pi-hole give a session, which NaviDock keeps only in memory (never on disk); where the service limits sessions (Pi-hole) it signs the session out when it drops it. For Transmission, AdGuard Home and Glances NaviDock sends the user name and password as HTTP Basic. The password is write-only like a key.
- **Secret addresses:** a calendar published as a private iCal address has no separate key: the whole address is the secret, because anyone who has it can read the calendar. It is typed once in the connection, kept like a key (never in `config.json` or an export, never shown again, only fetched by NaviDock's server) and stays bound to the connection and its integration. Only the Calendar integration uses one.
- **A key only goes to the address it was saved for.** NaviDock adds it to requests to that connection's address (scheme, host and port) and nowhere else, not even after a redirect to another address. If you change the connection's address, its cards show "Key missing" until you type the key again ("Saved for another address — enter it again").
- **Test** (in the connection's form) makes one cheap request with the typed or saved key and says "Connection works" or what failed, e.g. "The service rejected the key (wrong or expired)".
- **Plain http:** a connection address starting with `http://` while a key is set shows "The key will be sent unencrypted". Fine inside your home network; use `https://` for anything that crosses the internet.
- **TLS:** a connection to your own service with a self-signed certificate can skip certificate verification. It then trusts any certificate, including a fake one.
- **Network:** NaviDock's server makes these requests, not your browser. Addresses in your own network (private LAN IPs, `.local`/`.lan` names) work; link-local and cloud-metadata addresses such as `169.254.169.254` are refused.
- **Guests** never see the address or options of a connection, nor the "Connections" button. In the cards they see, links to the connection's server and to addresses in your network are removed, and the server's address in a text shows as the connection's name (network IPs as "…"); titles, counts and states stay. A card whose connection was deleted or whose key is missing says so instead of showing data.

## News

The `news.feed` card, no connection: see [News](integrations/news.md).

## AEMET forecast

The `aemet.forecast`, `aemet.hourly` and `aemet.warnings` cards, with an "AEMET OpenData account" connection: see [AEMET forecast](integrations/aemet.md).

## Open-Meteo forecast

The `openmeteo.forecast` card, no connection and no key: see [Open-Meteo forecast](integrations/openmeteo.md).

## Calendar

The `calendar.events` card, with a "Calendar (iCal address)" connection whose private address is a secret: see [Calendar (Upcoming events)](integrations/calendar.md).

## Home Assistant entities

The `homeassistant.entities` card, with a "Home Assistant" connection: see [Home Assistant entities](integrations/homeassistant.md).

## Frigate

The `frigate.events`, `frigate.camera` and `frigate.stats` cards, with a "Frigate" connection: see [Frigate](integrations/frigate.md).

## Jellyfin

The `jellyfin.latest`, `jellyfin.now-playing` and `jellyfin.libraries` cards, with a "Jellyfin server" connection: see [Jellyfin](integrations/jellyfin.md).

## qBittorrent

The `qbittorrent.torrents` card, with a "qBittorrent server" connection that signs in with a user name and password: see [qBittorrent](integrations/qbittorrent.md).

## Plex

The `plex.now-playing`, `plex.latest` and `plex.libraries` cards, with a "Plex server" connection and a Plex token, which reaches your whole Plex account: see [Plex](integrations/plex.md).

## Transmission

The `transmission.torrents` card, with a "Transmission server" connection that sends a user name and password as HTTP Basic: see [Transmission](integrations/transmission.md).

## SABnzbd

The `sabnzbd.queue` card, with a "SABnzbd server" connection and its API key: see [SABnzbd](integrations/sabnzbd.md).

## Sonarr

The `sonarr.queue`, `sonarr.calendar`, `sonarr.health`, `sonarr.wanted` and `sonarr.disk` cards, with a "Sonarr server" connection: see [Sonarr](integrations/sonarr.md).

## Radarr and Lidarr

The same three cards for movies and music, each with its own connection: see [Radarr](integrations/radarr.md) and [Lidarr](integrations/lidarr.md).

## Upcoming (Sonarr, Radarr, Lidarr)
The `arr.upcoming` card, which uses the Sonarr, Radarr and Lidarr connections you already made: see [Upcoming (Sonarr, Radarr, Lidarr)](integrations/arr.md).

## Prowlarr

The `prowlarr.health` and `prowlarr.indexers` cards, with a "Prowlarr server" connection: see [Prowlarr](integrations/prowlarr.md).

## Bazarr

The `bazarr.health` and `bazarr.wanted` cards, with a "Bazarr server" connection: see [Bazarr](integrations/bazarr.md).

## Seerr (Jellyseerr, Overseerr)

The `seerr.requests` and `seerr.recent` cards, with a "Seerr server" connection: see [Seerr (Jellyseerr, Overseerr)](integrations/seerr.md).

## Immich

The `immich.stats` and `immich.storage` cards, with an "Immich server" connection: see [Immich](integrations/immich.md).

## Paperless-ngx

The `paperless.stats` and `paperless.recent` cards, with a "Paperless-ngx server" connection: see [Paperless-ngx](integrations/paperless.md).

## Unraid

The array, Docker, VMs, system, history, shares, UPS and notifications cards, with an "Unraid server" connection: see [Unraid](integrations/unraid.md).

## Proxmox VE

The `proxmox.nodes` and `proxmox.guests` cards, with a "Proxmox VE server" connection: see [Proxmox VE](integrations/proxmox.md).

## Portainer

The `portainer.environments` and `portainer.containers` cards, with a "Portainer server" connection: see [Portainer](integrations/portainer.md).

## Docker

The `docker.containers` card, with a "Docker socket proxy" connection (an address, no key): see [Docker](integrations/docker.md).

## YouTube

The `youtube.videos` card, no connection, account or key: see [YouTube](integrations/youtube.md).

## Nextcloud

The `nextcloud.stats` and `nextcloud.system` cards, with a "Nextcloud server" connection: see [Nextcloud](integrations/nextcloud.md).

## Speedtest Tracker

The `speedtest.latest` and `speedtest.history` cards, with a "Speedtest Tracker server" connection: see [Speedtest Tracker](integrations/speedtest.md).

## Tautulli

The `tautulli.activity`, `tautulli.history` and `tautulli.recently-added` cards, with a "Tautulli server" connection: see [Tautulli](integrations/tautulli.md).

## Pi-hole

The `pihole.summary`, `pihole.blocked` and `pihole.activity` cards, with a "Pi-hole server" connection that signs in with a password or an app password: see [Pi-hole](integrations/pihole.md).

## AdGuard Home

The `adguard.summary`, `adguard.blocked` and `adguard.activity` cards, with an "AdGuard Home server" connection that sends a user name and password as HTTP Basic: see [AdGuard Home](integrations/adguard.md).

## Uptime Kuma

The `uptimekuma.monitors` card, with an "Uptime Kuma status page" connection (the address and the slug of a status page, no key): see [Uptime Kuma](integrations/uptimekuma.md).

## Glances

The `glances.system`, `glances.history` and `glances.disks` cards, with a "Glances server" connection that sends a user name and password as HTTP Basic when Glances has a password: see [Glances](integrations/glances.md).
