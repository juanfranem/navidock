# Integrations

Integration cards show live data from your services; add them in edit mode with **+ Add card**. Each integration has its own page with the same sections: its cards, how to connect it, which key permissions it needs, its options, how often it refreshes and what guests see. Plugins add more card types (see [Plugins](plugins.md)); the card types of all integrations, with pictures, are in the [card gallery](cards.md).

<!-- markdownlint-disable MD030 MD033 -->
<!-- The tiles use the grid-cards syntax of the docs theme: "-   " items in a div. -->

## Media

<div class="grid cards" markdown>

-   **[Jellyfin](integrations/jellyfin.md)**

    ---

    What is new, what is playing and how big your libraries are on your Jellyfin server.

    ![The jellyfin.latest card](../images/cards/jellyfin.latest.png)

    `jellyfin.latest` · `jellyfin.latest-posters` · `jellyfin.now-playing` · `jellyfin.libraries`

    Guests: see them

-   **[Emby](integrations/emby.md)**

    ---

    What is new, what is playing and how big your libraries are on your Emby server.

    ![The emby.latest card](../images/cards/emby.latest.png)

    `emby.latest` · `emby.now-playing` · `emby.libraries`

    Guests: see them

-   **[Audiobookshelf](integrations/audiobookshelf.md)**

    ---

    What was added lately, how big your libraries are and what you are listening to on your Audiobookshelf server.

    ![The audiobookshelf.latest card](../images/cards/audiobookshelf.latest.png)

    `audiobookshelf.latest` · `audiobookshelf.libraries` · `audiobookshelf.in-progress`

    Guests: see recently added and libraries; must sign in for listening

-   **[Navidrome](integrations/navidrome.md)**

    ---

    What is playing, how big your library is and what was added lately on your Navidrome server.

    ![The navidrome.now-playing card](../images/cards/navidrome.now-playing.png)

    `navidrome.now-playing` · `navidrome.library` · `navidrome.recent`

    Guests: see them

-   **[Tdarr](integrations/tdarr.md)**

    ---

    How long your transcode queue is and how much disk space transcoding has saved.

    ![The tdarr.queue card](../images/cards/tdarr.queue.png)

    `tdarr.queue` · `tdarr.savings`

    Guests: see them

-   **[Plex](integrations/plex.md)**

    ---

    What is playing, what was added lately and how big your libraries are on your own Plex Media Server.

    ![The plex.now-playing card](../images/cards/plex.now-playing.png)

    `plex.now-playing` · `plex.latest` · `plex.libraries`

    Guests: see recently added and libraries; must sign in for now playing

-   **[Now playing (Jellyfin, Plex, Emby)](integrations/nowplaying.md)**

    ---

    What your Jellyfin, Plex and Emby servers are playing right now, in one list that names the server of each stream.

    ![The nowplaying.sessions card](../images/cards/nowplaying.sessions.png)

    `nowplaying.sessions`

    Guests: must sign in

-   **[Tautulli](integrations/tautulli.md)**

    ---

    What your Plex server is playing now, what was watched last and what was added recently, read through Tautulli.

    ![The tautulli.activity card](../images/cards/tautulli.activity.png)

    `tautulli.activity` · `tautulli.history` · `tautulli.recently-added`

    Guests: must sign in

-   **[Seerr (Jellyseerr, Overseerr)](integrations/seerr.md)**

    ---

    How many media requests wait for approval in Seerr, Jellyseerr or Overseerr, and which titles were requested last.

    ![The seerr.requests card](../images/cards/seerr.requests.png)

    `seerr.requests` · `seerr.recent`

    Guests: must sign in

</div>

## Media management (\*arr)

<div class="grid cards" markdown>

-   **[Sonarr](integrations/sonarr.md)**

    ---

    The download queue, the upcoming episodes, what is wanted, the disk space and the health of your Sonarr.

    ![The sonarr.queue card](../images/cards/sonarr.queue.png)

    `sonarr.queue` · `sonarr.calendar` · `sonarr.health` · `sonarr.wanted` · `sonarr.disk`

    Guests: see them

-   **[Radarr](integrations/radarr.md)**

    ---

    The download queue, the upcoming movies, what is wanted, the disk space and the health of your Radarr.

    ![The radarr.queue card](../images/cards/radarr.queue.png)

    `radarr.queue` · `radarr.calendar` · `radarr.health` · `radarr.wanted` · `radarr.disk`

    Guests: see them

-   **[Lidarr](integrations/lidarr.md)**

    ---

    The download queue, the upcoming albums, what is wanted, the disk space and the health of your Lidarr.

    ![The lidarr.queue card](../images/cards/lidarr.queue.png)

    `lidarr.queue` · `lidarr.calendar` · `lidarr.health` · `lidarr.wanted` · `lidarr.disk`

    Guests: see them

-   **[Upcoming (Sonarr, Radarr, Lidarr)](integrations/arr.md)**

    ---

    One list of what is coming from your Sonarr, Radarr and Lidarr.

    ![The arr.upcoming card](../images/cards/arr.upcoming.png)

    `arr.upcoming`

    Guests: see it

-   **[Prowlarr](integrations/prowlarr.md)**

    ---

    The health and the indexers of your Prowlarr.

    ![The prowlarr.health card](../images/cards/prowlarr.health.png)

    `prowlarr.health` · `prowlarr.indexers`

    Guests: see them

-   **[Jackett](integrations/jackett.md)**

    ---

    How many of your Jackett indexers work and which ones fail.

    ![The jackett.summary card](../images/cards/jackett.summary.png)

    `jackett.summary` · `jackett.indexers`

    Guests: see the summary; must sign in for the indexer list

-   **[Bazarr](integrations/bazarr.md)**

    ---

    The health and the missing subtitles of your Bazarr.

    ![The bazarr.health card](../images/cards/bazarr.health.png)

    `bazarr.health` · `bazarr.wanted`

    Guests: see them

</div>

## Downloads

<div class="grid cards" markdown>

-   **[qBittorrent](integrations/qbittorrent.md)**

    ---

    The torrents you are downloading, with progress, speed and when they finish.

    ![The qbittorrent.torrents card](../images/cards/qbittorrent.torrents.png)

    `qbittorrent.torrents`

    Guests: must sign in

-   **[Transmission](integrations/transmission.md)**

    ---

    The torrents you are downloading, with progress, speed and when they finish.

    ![The transmission.torrents card](../images/cards/transmission.torrents.png)

    `transmission.torrents`

    Guests: must sign in

-   **[SABnzbd](integrations/sabnzbd.md)**

    ---

    The downloads in SABnzbd's queue, with progress and when they finish.

    ![The sabnzbd.queue card](../images/cards/sabnzbd.queue.png)

    `sabnzbd.queue`

    Guests: must sign in

-   **[NZBGet](integrations/nzbget.md)**

    ---

    The downloads in NZBGet's queue, with progress and when they finish.

    ![The nzbget.queue card](../images/cards/nzbget.queue.png)

    `nzbget.queue`

    Guests: must sign in

-   **[Deluge](integrations/deluge.md)**

    ---

    The torrents you are downloading, with progress, speed and when they finish.

    ![The deluge.torrents card](../images/cards/deluge.torrents.png)

    `deluge.torrents`

    Guests: must sign in

-   **[Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)](integrations/downloads.md)**

    ---

    Everything you are downloading from your clients, in one list.

    ![The downloads.queue card](../images/cards/downloads.queue.png)

    `downloads.queue`

    Guests: must sign in

</div>

## Network

<div class="grid cards" markdown>

-   **[Pi-hole](integrations/pihole.md)**

    ---

    How your Pi-hole is doing: today's DNS queries and how many were blocked, whether blocking is on, and the last 24 hours as a chart.

    ![The pihole.summary card](../images/cards/pihole.summary.png)

    `pihole.summary` · `pihole.blocked` · `pihole.activity`

    Guests: see them

-   **[AdGuard Home](integrations/adguard.md)**

    ---

    How many DNS queries AdGuard Home answered and blocked, whether its protection is on, and the queries over time.

    ![The adguard.summary card](../images/cards/adguard.summary.png)

    `adguard.summary` · `adguard.blocked` · `adguard.activity`

    Guests: see them

-   **[UniFi Network](integrations/unifi.md)**

    ---

    The devices of your UniFi Network console with their state, how many clients are connected, the gateway's load and the traffic of its internet connection.

    ![The unifi.devices card](../images/cards/unifi.devices.png)

    `unifi.devices` · `unifi.clients` · `unifi.gateway` · `unifi.wan`

    Guests: nothing, sign-in needed

-   **[OPNsense](integrations/opnsense.md)**

    ---

    The state of your OPNsense firewall's gateways, with their delay and packet loss, and the traffic of one interface over time.

    ![The opnsense.gateways card](../images/cards/opnsense.gateways.png)

    `opnsense.gateways` · `opnsense.traffic`

    Guests: nothing, sign-in needed

-   **[Traefik](integrations/traefik.md)**

    ---

    How many routers, services and middlewares your Traefik reverse proxy runs, and which routers and services are not working.

    ![The traefik.overview card](../images/cards/traefik.overview.png)

    `traefik.overview` · `traefik.problems`

    Guests: nothing, sign-in needed

-   **[Technitium DNS](integrations/technitium.md)**

    ---

    How many DNS queries a Technitium DNS Server answered and blocked in the last 24 hours, and the queries over time.

    ![The technitium.summary card](../images/cards/technitium.summary.png)

    `technitium.summary` · `technitium.activity`

    Guests: see them

-   **[DNS (Pi-hole, AdGuard Home, Technitium)](integrations/dns.md)**

    ---

    The queries and the share blocked of your Pi-hole, AdGuard Home and Technitium DNS added up, with one row per server.

    ![The dns.summary card](../images/cards/dns.summary.png)

    `dns.summary`

    Guests: see it

-   **[Speedtest Tracker](integrations/speedtest.md)**

    ---

    The speed of your internet line, from your own Speedtest Tracker server.

    ![The speedtest.latest card](../images/cards/speedtest.latest.png)

    `speedtest.latest` · `speedtest.history`

    Guests: see them

</div>

## Servers and containers

<div class="grid cards" markdown>

-   **[Unraid](integrations/unraid.md)**

    ---

    The array, the Docker containers, the virtual machines, the CPU and memory, the shares, the UPS and the notifications of your Unraid server.

    ![The unraid.array card](../images/cards/unraid.array.png)

    `unraid.array` · `unraid.docker` · `unraid.vms` · `unraid.system` · `unraid.load` · `unraid.ups` · `unraid.shares` · `unraid.notifications`

    Guests: see states, no buttons; not shares or notifications

-   **[NUT (PeaNUT)](integrations/peanut.md)**

    ---

    The battery charge, load and runtime of a UPS served by Network UPS Tools, read through the PeaNUT web interface.

    ![The peanut.ups card](../images/cards/peanut.ups.png)

    `peanut.ups`

    Guests: see it

-   **[TrueNAS](integrations/truenas.md)**

    ---

    The health and space of your storage pools, the state and temperature of your disks and the alerts of a TrueNAS server (25.04 or later).

    ![The truenas.pools card](../images/cards/truenas.pools.png)

    `truenas.pools` · `truenas.disks` · `truenas.alerts`

    Guests: see pools and disks, not alerts

-   **[Synology DSM](integrations/synology.md)**

    ---

    The processor load, the memory in use and the volumes of your Synology NAS, read with a dedicated user and password.

    ![The synology.system card](../images/cards/synology.system.png)

    `synology.system` · `synology.volumes`

    Guests: see them

-   **[OpenMediaVault](integrations/openmediavault.md)**

    ---

    The processor load, the memory in use, the uptime and the file systems of your OpenMediaVault server, read with a dedicated user and password.

    ![The openmediavault.system card](../images/cards/openmediavault.system.png)

    `openmediavault.system` · `openmediavault.filesystems`

    Guests: see them

-   **[Proxmox VE](integrations/proxmox.md)**

    ---

    The nodes, virtual machines and containers of your Proxmox VE server, with their state and memory in use.

    ![The proxmox.nodes card](../images/cards/proxmox.nodes.png)

    `proxmox.nodes` · `proxmox.guests`

    Guests: see the guests, nodes need sign-in

-   **[Portainer](integrations/portainer.md)**

    ---

    The Docker environments of your Portainer server and the containers of one of them, with their state.

    ![The portainer.environments card](../images/cards/portainer.environments.png)

    `portainer.environments` · `portainer.containers`

    Guests: see them

-   **[Docker](integrations/docker.md)**

    ---

    The Docker containers of a host with their state, for a setup without Portainer or Unraid.

    ![The docker.containers card](../images/cards/docker.containers.png)

    `docker.containers`

    Guests: see it

-   **[What's Up Docker](integrations/wud.md)**

    ---

    Which of your containers have a newer image, with the version they run and the one available.

    ![The wud.updates card](../images/cards/wud.updates.png)

    `wud.updates`

    Guests: need sign-in

</div>

## Monitoring

<div class="grid cards" markdown>

-   **[Uptime Kuma](integrations/uptimekuma.md)**

    ---

    Which of your monitors are up or down, read from one of your Uptime Kuma status pages.

    ![The uptimekuma.monitors card](../images/cards/uptimekuma.monitors.png)

    `uptimekuma.monitors`

    Guests: see it

-   **[Glances](integrations/glances.md)**

    ---

    How busy a server is, read from its Glances: CPU, memory, swap and load as gauges, their last hours as a chart, and how full each disk is.

    ![The glances.system card](../images/cards/glances.system.png)

    `glances.system` · `glances.history` · `glances.disks`

    Guests: see system and history; disks need sign-in

-   **[ntfy](integrations/ntfy.md)**

    ---

    The latest notifications of one topic on your own ntfy server.

    ![The ntfy.messages card](../images/cards/ntfy.messages.png)

    `ntfy.messages`

    Guests: need sign-in

-   **[Gotify](integrations/gotify.md)**

    ---

    The latest notifications of your own Gotify server, from every app or from one.

    ![The gotify.messages card](../images/cards/gotify.messages.png)

    `gotify.messages`

    Guests: need sign-in

-   **[Gatus](integrations/gatus.md)**

    ---

    The endpoints your own Gatus monitors, each up or down from its newest result.

    ![The gatus.endpoints card](../images/cards/gatus.endpoints.png)

    `gatus.endpoints`

    Guests: need sign-in

-   **[Healthchecks](integrations/healthchecks.md)**

    ---

    The checks of a Healthchecks project, hosted or self-hosted, with their state.

    ![The healthchecks.checks card](../images/cards/healthchecks.checks.png)

    `healthchecks.checks`

    Guests: need sign-in

-   **[Beszel](integrations/beszel.md)**

    ---

    The systems your own Beszel hub monitors, each up, down or paused.

    ![The beszel.systems card](../images/cards/beszel.systems.png)

    `beszel.systems`

    Guests: need sign-in

-   **[Scrutiny](integrations/scrutiny.md)**

    ---

    The SMART health and temperature of your disks, read from your Scrutiny server.

    ![The scrutiny.disks card](../images/cards/scrutiny.disks.png)

    `scrutiny.disks`

    Guests: need sign-in

</div>

## Smart home and cameras

<div class="grid cards" markdown>

-   **[Home Assistant entities](integrations/homeassistant.md)**

    ---

    The state of your Home Assistant entities, with a few controls, and the picture of your cameras.

    ![The homeassistant.entities card](../images/cards/homeassistant.entities.png)

    `homeassistant.entities` · `homeassistant.camera` · `homeassistant.history`

    Guests: see states, no controls

-   **[Frigate](integrations/frigate.md)**

    ---

    The latest detections, camera snapshots and camera and detector stats of your Frigate NVR.

    ![The frigate.events card](../images/cards/frigate.events.png)

    `frigate.events` · `frigate.camera` · `frigate.stats`

    Guests: must sign in

</div>

## Apps

<div class="grid cards" markdown>

-   **[Immich](integrations/immich.md)**

    ---

    How many photos and videos your Immich server holds and how full its disk is.

    ![The immich.stats card](../images/cards/immich.stats.png)

    `immich.stats` · `immich.storage`

    Guests: see them

-   **[Paperless-ngx](integrations/paperless.md)**

    ---

    How many documents your Paperless-ngx server holds and which ones arrived last.

    ![The paperless.stats card](../images/cards/paperless.stats.png)

    `paperless.stats` · `paperless.recent`

    Guests: must sign in

-   **[Nextcloud](integrations/nextcloud.md)**

    ---

    How busy your Nextcloud server is and how loaded it is, from its Server info app.

    ![The nextcloud.stats card](../images/cards/nextcloud.stats.png)

    `nextcloud.stats` · `nextcloud.system`

    Guests: must sign in

</div>

## News, weather and calendars

<div class="grid cards" markdown>

-   **[News](integrations/news.md)**

    ---

    Your RSS and Atom feeds merged into one list.

    ![The news.feed card](../images/cards/news.feed.png)

    `news.feed`

    Guests: see it

-   **[YouTube](integrations/youtube.md)**

    ---

    The newest videos of your channels and playlists, from YouTube's public feeds.

    ![The youtube.videos card](../images/cards/youtube.videos.png)

    `youtube.videos`

    Guests: see it

-   **[AEMET forecast](integrations/aemet.md)**

    ---

    The weather of a Spanish town (daily and hourly forecast) and the weather warnings of a region, from the Spanish weather service.

    ![The aemet.forecast card](../images/cards/aemet.forecast.png)

    `aemet.forecast` · `aemet.hourly` · `aemet.warnings`

    Guests: see it

-   **[Open-Meteo forecast](integrations/openmeteo.md)**

    ---

    The weather forecast of any place in the world, with no account or key.

    ![The openmeteo.forecast card](../images/cards/openmeteo.forecast.png)

    `openmeteo.forecast` · `openmeteo.air-quality`

    Guests: see it

-   **[GitHub releases](integrations/github.md)**

    ---

    The latest release and its date of up to 10 GitHub repositories, to know when your apps have an update.

    ![The github.releases card](../images/cards/github.releases.png)

    `github.releases`

    Guests: must sign in

-   **[Container image releases](integrations/images.md)**

    ---

    The newest version of up to 10 public Docker Hub or GHCR images, to know when the images you run have an update.

    ![The images.releases card](../images/cards/images.releases.png)

    `images.releases`

    Guests: see it

-   **[Calendar (Upcoming events)](integrations/calendar.md)**

    ---

    The next events of a calendar you publish as a private iCal (`.ics`) address, as Google Calendar, iCloud, Nextcloud, Outlook and Fastmail offer.

    ![The calendar.events card](../images/cards/calendar.events.png)

    `calendar.events`

    Guests: must sign in

-   **[Agenda (calendar, Sonarr, Radarr, Lidarr, Home Assistant)](integrations/agenda.md)**

    ---

    What is coming up in one list: your iCal calendar, Sonarr, Radarr and Lidarr releases, and Home Assistant calendars.

    ![The agenda.events card](../images/cards/agenda.events.png)

    `agenda.events`

    Guests: must sign in

</div>

<!-- markdownlint-enable MD030 MD033 -->

## Before you connect

Every integration that talks to a service of yours starts the same way:

- **An address NaviDock can reach.** NaviDock's server makes the requests, not your browser, so the address must work from the machine or container NaviDock runs on. `localhost` there means NaviDock itself; use the service's LAN address or its container name.
- **The fewest rights.** Give NaviDock a key or account that can only read what the cards need. Each page lists what its cards use under **Key permissions**.
- **Add it in Connections.** Open **Settings** → **Connections** and add the service with its address and key (see [Connections and secrets](#connections-and-secrets)).
- **Press Test.** **Test** makes one cheap request and says "Connection works" or what failed.

## Connections and secrets

Most integrations talk to a service of yours. You describe that service once as a **connection** (**Settings** → **Connections**: its name, address and key), and then pick it in any card of that integration. Several cards share one connection.

The Connections page is a grid of services, grouped by category, with the ones you already use first under **Your connections**. Each tile shows the service's logo, how many connections it has and a status as text: **Connected**, **Needs attention** (a key is missing, cannot be read or is waiting to be removed) or **Not connected**. The status comes from the saved key, not from a live check of the service. Type in **Search services** to filter the tiles by the service's name or the name of one of its connections; clearing the box brings back the grid.

![The Connections page: a grid of services with their logo, number of connections and status](../images/connections.png)

- **To add a connection**, click the service's tile. A service with no connection opens a form named after it; fill in the name, address and key, then **Apply**.
- **To see, edit or delete a connection**, click the tile of a connected service: its connections are listed with their address and the state of their key, each with **Edit** (the form has **Delete connection**). **Add another** adds one more connection to the same service. Deleting is blocked while a card uses the connection.
- Nothing is stored until you save the dashboard (**Save**), as before.

A card's form then asks which connection to use, plus the card's own options:

![The form of a Jellyfin "now playing" card: the server, whether to show user names, style and size](../images/card-form.png)

- **Keys are write-only.** A key (API key, token) is typed once and kept in `secrets.json` in the data directory (readable only by NaviDock), never in `config.json` and never in an export. The web UI never shows it again: a saved key shows as **Saved · Replace · Remove**.
- **Passwords:** a few services (qBittorrent, Pi-hole, Deluge, Transmission, NZBGet, AdGuard Home, and Glances when it has a password) have no key, so the connection asks for a password (and a user name where the service has one). NaviDock signs in with it itself and sends it only to the connection's own address. qBittorrent, Pi-hole and Deluge (password only, no user name) give a session, which NaviDock keeps only in memory (never on disk); where the service limits sessions (Pi-hole) it signs the session out when it drops it. For Transmission, NZBGet, AdGuard Home and Glances NaviDock sends the user name and password as HTTP Basic. The password is write-only like a key.
- **Secret addresses:** a calendar published as a private iCal address has no separate key: the whole address is the secret, because anyone who has it can read the calendar. It is typed once in the connection, kept like a key (never in `config.json` or an export, never shown again, only fetched by NaviDock's server) and stays bound to the connection and its integration. Only the Calendar integration uses one.
- **A key only goes to the address it was saved for.** NaviDock adds it to requests to that connection's address (scheme, host and port) and nowhere else, not even after a redirect to another address. If you change the connection's address, its cards show "Key missing" until you type the key again ("Saved for another address — enter it again").
- **Test** (in the connection's form) makes one cheap request with the typed or saved key and says "Connection works" or what failed, e.g. "The service rejected the key (wrong or expired)".
- **Plain http:** a connection address starting with `http://` while a key is set shows "The key will be sent unencrypted". Fine inside your home network; use `https://` for anything that crosses the internet.
- **TLS:** a connection to your own service with a self-signed certificate can skip certificate verification. It then trusts any certificate, including a fake one.
- **Network:** NaviDock's server makes these requests, not your browser. Addresses in your own network (private LAN IPs, `.local`/`.lan` names) work; link-local and cloud-metadata addresses such as `169.254.169.254` are refused.
- **Guests** never see the address or options of a connection, nor the "Connections" button. In the cards they see, links to the connection's server and to addresses in your network are removed, and the server's address in a text shows as the connection's name (network IPs as "…"); titles, counts and states stay. A card whose connection was deleted or whose key is missing says so instead of showing data.

## Actions

A few cards can do something to the service, not only show it: start or stop a container, for example. Who may do it depends on the integration:

- **Home Assistant:** anyone who may change the dashboard (everyone while login is off).
- **Unraid:** signed-in users only, so login has to be on.
- **Integrations with an "Allow actions" switch:** the connection has an **Allow actions** checkbox (off by default) in **Settings** → **Connections**. Actions then need login turned on, a signed-in user *and* the checkbox. Guests never see the controls, and with the checkbox off nobody gets them: NaviDock's server refuses the request (`actions_disabled`) and sends nothing to the service. While login is off anyone who can open NaviDock could have turned the checkbox on, so **turning login on switches every "Allow actions" checkbox off** (one log line per connection, `connection actions ... reason=login_on`). Turn on again the ones you want, signed in.
- **Plugins** never run actions and have no switch.

The download clients ([qBittorrent](integrations/qbittorrent.md), [Transmission](integrations/transmission.md) and [SABnzbd](integrations/sabnzbd.md)) use the switch for **Pause** / **Resume** on each download and **Pause all** / **Resume all** for the queue, on their own cards only (never on the merged [Downloads](integrations/downloads.md) card).

[Pi-hole](integrations/pihole.md) and [AdGuard Home](integrations/adguard.md) use it for **Pause 5 min**, **Pause 30 min**, **Pause until resumed** and **Resume blocking** on their "blocked" card only (never on the merged [DNS](integrations/dns.md) card).

[Seerr](integrations/seerr.md) (and Jellyseerr, Overseerr) uses it for **Approve** and **Decline** on each pending request of its "recent requests" card.

[Portainer](integrations/portainer.md) and [Docker](integrations/docker.md) use it for **Start**, **Stop** and **Restart** on each container of their "containers" card. Docker also needs the socket proxy to allow it: keep `POST=0` and add `ALLOW_START=1`, `ALLOW_STOP=1` and `ALLOW_RESTARTS=1` (`POST=1` also works but lets anything that reaches the proxy create and change containers). Use a proxy only NaviDock can reach.

Stopping, restarting a container or declining a request asks for confirmation first; pausing and resuming downloads or DNS blocking, starting a container and approving a request, does not.

The log keeps two kinds of line, never with a key or an address: `card action` for each action (card, connection, target, action, user, how they signed in, result), and `connection actions` when a saved dashboard turns a connection's switch on or off (connection, integration, `allowed`, user). So the log says who opened the switch.

## News

The `news.feed` card, no connection: see [News](integrations/news.md).

## AEMET forecast

The `aemet.forecast`, `aemet.hourly` and `aemet.warnings` cards, with an "AEMET OpenData account" connection: see [AEMET forecast](integrations/aemet.md).

## Open-Meteo forecast

The `openmeteo.forecast` and `openmeteo.air-quality` cards, no connection and no key: see [Open-Meteo forecast](integrations/openmeteo.md).

## GitHub releases

The `github.releases` card, with a "GitHub" connection whose access token is optional: see [GitHub releases](integrations/github.md).

## Container image releases

The `images.releases` card, no connection and no key: see [Container image releases](integrations/images.md).

## Calendar

The `calendar.events` card, with a "Calendar (iCal address)" connection whose private address is a secret: see [Calendar (Upcoming events)](integrations/calendar.md).

## Agenda (calendar, Sonarr, Radarr, Lidarr, Home Assistant)

The `agenda.events` card, which uses the Calendar, Sonarr, Radarr, Lidarr and Home Assistant connections you already made: see [Agenda (calendar, Sonarr, Radarr, Lidarr, Home Assistant)](integrations/agenda.md).

## Home Assistant entities

The `homeassistant.entities` card, with a "Home Assistant" connection: see [Home Assistant entities](integrations/homeassistant.md).

## Frigate

The `frigate.events`, `frigate.camera` and `frigate.stats` cards, with a "Frigate" connection: see [Frigate](integrations/frigate.md).

## Jellyfin

The `jellyfin.latest`, `jellyfin.now-playing` and `jellyfin.libraries` cards, with a "Jellyfin server" connection: see [Jellyfin](integrations/jellyfin.md).

## qBittorrent

The `qbittorrent.torrents` card, with a "qBittorrent server" connection that signs in with a user name and password: see [qBittorrent](integrations/qbittorrent.md).

## Emby

The `emby.latest`, `emby.now-playing` and `emby.libraries` cards, with an "Emby server" connection: see [Emby](integrations/emby.md).

## Audiobookshelf

The `audiobookshelf.latest`, `audiobookshelf.libraries` and `audiobookshelf.in-progress` cards, with an "Audiobookshelf server" connection and an API token: see [Audiobookshelf](integrations/audiobookshelf.md).

## Navidrome

The `navidrome.now-playing`, `navidrome.library` and `navidrome.recent` cards, with a "Navidrome server" connection (user name and password): see [Navidrome](integrations/navidrome.md). Over plain `http`, anyone who captures one request can reuse it until the password changes, so use `https`.

## Plex

The `plex.now-playing`, `plex.latest` and `plex.libraries` cards, with a "Plex server" connection and a Plex token, which reaches your whole Plex account: see [Plex](integrations/plex.md).

## Now playing (Jellyfin, Plex, Emby)

The `nowplaying.sessions` card, which uses the Jellyfin, Plex and Emby connections you already made: see [Now playing (Jellyfin, Plex, Emby)](integrations/nowplaying.md).

## Transmission

The `transmission.torrents` card, with a "Transmission server" connection that sends a user name and password as HTTP Basic: see [Transmission](integrations/transmission.md).

## SABnzbd

The `sabnzbd.queue` card, with a "SABnzbd server" connection and its API key: see [SABnzbd](integrations/sabnzbd.md).

## NZBGet

The `nzbget.queue` card, with an "NZBGet server" connection that sends a user name and password as HTTP Basic: see [NZBGet](integrations/nzbget.md).

## Deluge

The `deluge.torrents` card, with a "Deluge server" connection that signs in to the Web UI with its password: see [Deluge](integrations/deluge.md).

## Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)

The `downloads.queue` card, which uses the qBittorrent, Transmission, SABnzbd, NZBGet and Deluge connections you already made: see [Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)](integrations/downloads.md).

## Sonarr

The `sonarr.queue`, `sonarr.calendar`, `sonarr.health`, `sonarr.wanted` and `sonarr.disk` cards, with a "Sonarr server" connection: see [Sonarr](integrations/sonarr.md).

## Radarr and Lidarr

The same three cards for movies and music, each with its own connection: see [Radarr](integrations/radarr.md) and [Lidarr](integrations/lidarr.md).

## Upcoming (Sonarr, Radarr, Lidarr)
The `arr.upcoming` card, which uses the Sonarr, Radarr and Lidarr connections you already made: see [Upcoming (Sonarr, Radarr, Lidarr)](integrations/arr.md).

## Prowlarr

The `prowlarr.health` and `prowlarr.indexers` cards, with a "Prowlarr server" connection: see [Prowlarr](integrations/prowlarr.md).

## Jackett

The `jackett.summary` and `jackett.indexers` cards, with a "Jackett server" connection and its API key: see [Jackett](integrations/jackett.md).

## Tdarr

The `tdarr.queue` and `tdarr.savings` cards, with a "Tdarr server" connection and an optional API key: see [Tdarr](integrations/tdarr.md).

## Bazarr

The `bazarr.health` and `bazarr.wanted` cards, with a "Bazarr server" connection: see [Bazarr](integrations/bazarr.md).

## Seerr (Jellyseerr, Overseerr)

The `seerr.requests` and `seerr.recent` cards, with a "Seerr server" connection: see [Seerr (Jellyseerr, Overseerr)](integrations/seerr.md).

## Immich

The `immich.stats` and `immich.storage` cards, with an "Immich server" connection: see [Immich](integrations/immich.md).

## Paperless-ngx

The `paperless.stats` and `paperless.recent` cards, with a "Paperless-ngx server" connection: see [Paperless-ngx](integrations/paperless.md).

## NUT (PeaNUT)

The `peanut.ups` card, with a "PeaNUT server" connection (the address, and a user name and password only if PeaNUT has authentication on): see [NUT (PeaNUT)](integrations/peanut.md).

## TrueNAS

The `truenas.pools`, `truenas.disks` and `truenas.alerts` cards, with a "TrueNAS server" connection (the https address, a user name and an API key): see [TrueNAS](integrations/truenas.md).

## Synology DSM

The `synology.system` and `synology.volumes` cards, with a "Synology DiskStation" connection (the address, and the user name and password of a dedicated administrator without 2FA): see [Synology DSM](integrations/synology.md).

## OpenMediaVault

The `openmediavault.system` and `openmediavault.filesystems` cards, with an "OpenMediaVault server" connection (the address, and the user name and password of a dedicated administrator): see [OpenMediaVault](integrations/openmediavault.md).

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

## UniFi Network

The `unifi.devices`, `unifi.clients`, `unifi.gateway` and `unifi.wan` cards, with a "UniFi Network console" connection that sends an API key (UniFi Network 9.0 or newer): see [UniFi Network](integrations/unifi.md).

## OPNsense

The `opnsense.gateways` and `opnsense.traffic` cards, with an "OPNsense firewall" connection that sends an API key and secret as HTTP Basic: see [OPNsense](integrations/opnsense.md).

## Traefik

The `traefik.overview` and `traefik.problems` cards, with a "Traefik API" connection that sends an optional user name and password as HTTP Basic (an open `api.insecure` port on your LAN needs none): see [Traefik](integrations/traefik.md).

## Technitium DNS

The `technitium.summary` and `technitium.activity` cards, with a "Technitium DNS server" connection that sends an API token as a Bearer header (Technitium 15.0+): see [Technitium DNS](integrations/technitium.md).

## DNS (Pi-hole, AdGuard Home, Technitium)

The `dns.summary` card, which uses the Pi-hole, AdGuard Home and Technitium DNS connections you already made: see [DNS (Pi-hole, AdGuard Home, Technitium)](integrations/dns.md).

## Uptime Kuma

The `uptimekuma.monitors` card, with an "Uptime Kuma status page" connection (the address and the slug of a status page, no key): see [Uptime Kuma](integrations/uptimekuma.md).

## Glances

The `glances.system`, `glances.history` and `glances.disks` cards, with a "Glances server" connection that sends a user name and password as HTTP Basic when Glances has a password: see [Glances](integrations/glances.md).

## ntfy

The `ntfy.messages` card, with an "ntfy server" connection and an optional access token: see [ntfy](integrations/ntfy.md).

## Gotify

The `gotify.messages` card, with a "Gotify server" connection and a client token: see [Gotify](integrations/gotify.md).

## Gatus

The `gatus.endpoints` card, with a "Gatus server" connection and an optional access token: see [Gatus](integrations/gatus.md).

## Healthchecks

The `healthchecks.checks` card, with a "Healthchecks project" connection and a read-only API key: see [Healthchecks](integrations/healthchecks.md).

## Beszel

The `beszel.systems` card, with a "Beszel hub" connection that signs in with an e-mail and password: see [Beszel](integrations/beszel.md).

## Scrutiny

The `scrutiny.disks` card, with a "Scrutiny server" connection (the address, no key): see [Scrutiny](integrations/scrutiny.md).

## What's Up Docker

The `wud.updates` card, with a "What's Up Docker server" connection that sends a user name and password as HTTP Basic when WUD has Basic authentication on: see [What's Up Docker](integrations/wud.md).
