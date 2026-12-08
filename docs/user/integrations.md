# Integrations

Integration cards show live data from your services; add them in edit mode with **+ Add card**. Each section below names the card types (as stored in `config.json`, e.g. `jellyfin.latest`), what to type, which permissions the key needs, how often the data is refreshed and what guests see. Plugins add more card types (see [Plugins](plugins.md)).

- [Connections and secrets](#connections-and-secrets)
- [News](#news) · [AEMET forecast](#aemet-forecast) · [Open-Meteo forecast](#open-meteo-forecast) · [Home Assistant entities](#home-assistant-entities) · [Frigate](#frigate) · [Jellyfin](#jellyfin)
- [Sonarr](#sonarr) · [Radarr and Lidarr](#radarr-and-lidarr) · [Prowlarr](#prowlarr) · [Bazarr](#bazarr) · [Unraid](#unraid) · [YouTube](#youtube)

## Connections and secrets
Most integrations talk to a service of yours. You describe that service once as a **connection** (**Edit** → **Connections**: its name, address and key), and then pick it in any card of that integration. Several cards share one connection.

![The Connections dialog listing one connection per service, each with its address and a saved key](../images/connections.png)

A card's form then asks which connection to use, plus the card's own options:

![The form of a Jellyfin "now playing" card: the server, whether to show user names, style and size](../images/card-form.png)

- **Keys are write-only.** A key (API key, token) is typed once and kept in `secrets.json` in the data directory (readable only by NaviDock), never in `config.json` and never in an export. The web UI never shows it again: a saved key shows as **Saved · Replace · Remove**.
- **A key only goes to the address it was saved for.** NaviDock adds it to requests to that connection's address (scheme, host and port) and nowhere else, not even after a redirect to another address. If you change the connection's address, its cards show "Key missing" until you type the key again ("Saved for another address — enter it again").
- **Test** (in the connection's form) makes one cheap request with the typed or saved key and says "Connection works" or what failed, e.g. "The service rejected the key (wrong or expired)".
- **Plain http:** a connection address starting with `http://` while a key is set shows "The key will be sent unencrypted". Fine inside your home network; use `https://` for anything that crosses the internet.
- **TLS:** a connection to your own service with a self-signed certificate can skip certificate verification. It then trusts any certificate, including a fake one.
- **Network:** NaviDock's server makes these requests, not your browser. Addresses in your own network (private LAN IPs, `.local`/`.lan` names) work; link-local and cloud-metadata addresses such as `169.254.169.254` are refused.
- **Guests** never see the address or options of a connection, nor the "Connections" button. In the cards they see, links to the connection's server and to addresses in your network are removed, and the server's address in a text shows as the connection's name (network IPs as "…"); titles, counts and states stay. A card whose connection was deleted or whose key is missing says so instead of showing data.

## News
Card: `news.feed` (no connection).

The newest items of up to 10 RSS 2.0 or Atom 1.0 feeds, merged and sorted by date, as plain-text links. The compact "Glance" style shows how many arrived in the last 24 hours. Feeds on your own network work too; a public feed that redirects into your network is refused. Refreshed every 15 minutes. Guests see it.

## AEMET forecast
Card: `aemet.forecast` · connection: "AEMET OpenData account".

The 7-day forecast of a Spanish municipality (sky, min/max, chance of rain) from [AEMET OpenData](https://opendata.aemet.es); the compact style shows today's maximum. Add an "AEMET OpenData account" in **Connections** with your free API key (keys expire every 3 months), then a card with the 5-digit INE municipality code (e.g. 28079 for Madrid). Refreshed every 30 minutes. Guests see it.

## Open-Meteo forecast
Card: `openmeteo.forecast` · no connection, no key.

The forecast of any place in the world (sky, min/max, chance of rain, 1 to 7 days) from [Open-Meteo](https://open-meteo.com); the compact style shows today's maximum. Type the place's latitude and longitude as decimal degrees with a dot (for example 40.4168 and -3.7038; right-click a place on a map to copy them), an optional name for the card, and metric (°C) or imperial (°F). There is no search by name. Only the coordinates are sent to `api.open-meteo.com`. Refreshed every 30 minutes, which keeps a homelab far below the daily request cap of Open-Meteo's free service, which is for non-commercial use. Guests see it. In Spain, [AEMET forecast](#aemet-forecast) is an alternative.

Weather data by [Open-Meteo.com](https://open-meteo.com), licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).

## Home Assistant entities
Card: `homeassistant.entities` · connection: "Home Assistant".

Up to 20 entities of your Home Assistant with their icon, name and state (words such as "Closed" or "Detected" in your language, numbers in your locale with their unit), refreshed about every 15 seconds while the board is open. Type the entity ids on the card (e.g. `sensor.living_room_temperature`, listed in Settings → Entities). The compact style shows the first numeric entity, or the first row.

**Controls.** Lights, switches, input booleans and fans get an on/off switch, scenes an **Activate**, scripts a **Run** and buttons (and input buttons) a **Press** button; locks, alarms, covers, climate and valves stay read-only, and NaviDock never sends anything but switching one of the card's own entities. This allow-list is fixed: every other domain and service is refused by the server.

- While login is off anyone who can reach NaviDock can use these controls, so **never expose NaviDock to the internet without turning login on** (see [Login](login.md)); with login on only signed-in users can, never guests.
- Each action is written to the log with who did it, and a card accepts at most one action per second.

**Connection.** Add a "Home Assistant" connection in **Connections** with its address (e.g. `http://homeassistant.local:8123`; a sub-path behind a reverse proxy works) and a long-lived access token from your Home Assistant profile → Security. **Use a dedicated Home Assistant user**: the token can do anything that user can, though NaviDock only uses it to read the card's entities and switch the ones listed above.

Guests see the states, without controls.

## Frigate
Cards: `frigate.events` (Frigate events) and `frigate.camera` (Frigate camera) · connection: "Frigate". Needs Frigate 0.14 or newer.

**Frigate events**: the latest detections of your Frigate NVR in the last 24 hours: what was seen (person, car… in your language), on which camera and in which zones, and when, with a small thumbnail of each event; the compact style shows how many events there were in the last 24 hours. Optionally limit the card to some cameras and objects (e.g. `front_door`, `person`). Refreshed every minute.

**Frigate camera**: the latest snapshot of one Frigate camera (its name as in Frigate's config, e.g. `front_door`), refreshed every 10 seconds while the page is open. Click the snapshot for a **live view**: a dialog with the snapshot refreshed every 2 seconds while it is open and the page is visible, with Pause/Resume. However many people watch, NaviDock fetches at most one snapshot per camera every 2 seconds. Images are fetched by NaviDock and served from its own address, so your browser never needs to reach Frigate; only JPEG, PNG and WebP images up to 2 MiB are shown.

**Connection.** Add a "Frigate" connection in **Connections** with its address: **port 5000 (e.g. `http://frigate.local:5000`) needs no login but gives full access to Frigate, so keep it inside your home network**; for port 8971 or a proxy that checks a token, also paste a bearer token of a Frigate user with the viewer role (Frigate login tokens expire after `auth.session_length`, 24 hours by default).

**Private.** Frigate cards are only shown to signed-in users (everyone while login is off). Guests never see these cards, their cameras or their thumbnails: they show "Sign in to see this card".

## Jellyfin
Cards: `jellyfin.latest`, `jellyfin.now-playing`, `jellyfin.libraries` · connection: "Jellyfin server".

Add a "Jellyfin server" in **Connections** with the address you open Jellyfin at (a sub-path such as `/jellyfin` behind a reverse proxy works) and an API key from Jellyfin's Dashboard → API Keys; NaviDock only reads. Guests see these cards.

- **Jellyfin: recently added** (`jellyfin.latest`): the newest movies, episodes or music albums of your Jellyfin server, with when they were added, each linking to the item in Jellyfin's web client. The card shows the whole server's items, not one user's. Refreshed every 10 minutes.
- **Jellyfin: now playing** (`jellyfin.now-playing`): what your Jellyfin server is playing right now — title, the app it plays on, a progress bar, playing or paused and when it ends — refreshed about every 30 seconds while the board is open. User and device names are hidden unless you turn on "Show user and device names" (only if everyone who sees the board may know who watches what). The compact style shows the number of streams.
- **Jellyfin: libraries** (`jellyfin.libraries`): how much each of your Jellyfin libraries holds — movies, shows, music albums, books… — under the names you gave them, with numbers written the way your language writes them. Counts the whole server, refreshed every 30 minutes.

## Sonarr
Cards: `sonarr.queue`, `sonarr.calendar`, `sonarr.health` · connection: "Sonarr server".

**Sonarr: queue** / **Sonarr: calendar** / **Sonarr: health**: the episodes being downloaded (progress bar, downloading/paused/queued/warning/error/done, when it ends; the compact style shows how many items are queued, refreshed about every 30 seconds), the monitored episodes airing in the next 1–30 days (default 7) soonest first (refreshed every 30 minutes), and the problems Sonarr reports with a marker for notice, warning or error (the compact style counts warnings and errors; refreshed every 5 minutes). Each links to the series page in Sonarr.

Add a "Sonarr server" in **Connections** with the address you open Sonarr at (including its URL Base, if you set one) and the API key from Sonarr's Settings → General → Security; NaviDock only reads. Guests see these cards.

## Radarr and Lidarr
Cards: `radarr.queue`, `radarr.calendar`, `radarr.health`, `lidarr.queue`, `lidarr.calendar`, `lidarr.health` · connections: "Radarr server", "Lidarr server".

**Radarr: queue** / **Radarr: calendar** / **Radarr: health** and **Lidarr: queue** / **Lidarr: calendar** / **Lidarr: health**: the same three cards as [Sonarr](#sonarr) for movies and music, refreshed as often. The Radarr calendar lists the monitored movies coming out in the next 1–30 days, once each at its first release date; its "Release" option picks which dates count (any, in cinemas, digital or physical). The Lidarr calendar lists the monitored albums with their artist. Radarr items link to the movie page, Lidarr items to the artist page.

Add a "Radarr server" or "Lidarr server" in **Connections** the same way as for Sonarr; NaviDock only reads. Guests see these cards.

## Prowlarr
Cards: `prowlarr.health`, `prowlarr.indexers` · connection: "Prowlarr server".

**Prowlarr: health** / **Prowlarr: indexers**: the problems Prowlarr reports with a marker for notice, warning or error (the compact style counts warnings and errors), and how many indexers are enabled and how many of them Prowlarr has paused after failures. Both refreshed every 5 minutes.

Add a "Prowlarr server" in **Connections** with the address you open Prowlarr at (including its URL Base, if you set one) and the API key from Prowlarr's Settings → General → Security; NaviDock only reads. Guests see these cards.

## Bazarr
Cards: `bazarr.health`, `bazarr.wanted` · connection: "Bazarr server".

**Bazarr: health** / **Bazarr: wanted**: the problems Bazarr reports (as warnings; the compact style counts them; refreshed every 5 minutes), and how many episodes and movies still miss subtitles plus how many subtitle providers are paused, each linking to its page in Bazarr (refreshed every 15 minutes).

Add a "Bazarr server" in **Connections** with the address you open Bazarr at (including its Base URL, if you set one) and the API key from Bazarr's Settings → General → Security; NaviDock only reads. Guests see these cards.

## Unraid
Cards: `unraid.array`, `unraid.docker`, `unraid.vms` · connection: "Unraid server". Needs Unraid 7.2 or later (or the Unraid Connect plugin). All refreshed every minute.

- **Unraid: array** (`unraid.array`): the array's state and used space, then every parity, data and cache disk with its state, used space and temperature (sizes and states in your language); the compact style shows the array's used %.
- **Unraid: Docker containers** (`unraid.docker`) / **Unraid: virtual machines** (`unraid.vms`): every container or VM with its state (sorted by name), and a link to each container's web UI when its template has one (`[IP]`/`[PORT:n]` placeholders are filled with the address of the Unraid connection; anything that is not a plain http(s) link is left out); the compact style shows running/total. With VMs (or Docker) turned off the card shows the service as stopped.

**Start and Stop.** While login is on, signed-in users get **Start** / **Stop** buttons on containers and VMs — only those two actions, nothing else (no restart, pause or removal). Stop asks first: docker gives a container 10 seconds before killing it, and **Unraid forces a VM off if it has not shut down after about 10 seconds**. The key then also needs `DOCKER:UPDATE_ANY` and `VMS:UPDATE_ANY` — keep it read-only if you do not want the buttons. Guests, and everyone while login is off, only see the states.

**Connection.** Add an "Unraid server" in **Connections** with the address your browser ends at when you open Unraid (e.g. the `*.myunraid.net` one if `http://tower` redirects there) and an API key. Create a read-only key in the Unraid terminal with

```sh
unraid-api apikey --create --name navidock --permissions "ARRAY:READ_ANY,DISK:READ_ANY,DOCKER:READ_ANY,VMS:READ_ANY,INFO:READ_ANY"
```

(or in Settings → Management Access → API Keys); NaviDock only sends read queries (and, from the buttons, start and stop) but does not check the key's rights.

## YouTube
Card: `youtube.videos` (no connection, no account or key).

The newest videos of up to 50 channels or playlists, from YouTube's public feeds, as plain-text links with the channel name and time; Shorts are hidden unless you untick "Hide Shorts". The compact style shows how many videos arrived in the last 24 hours. Refreshed every 30 minutes. Guests see it.

- List channel IDs (copy one from the channel page: description → "Share channel" → "Copy channel ID"), `youtube.com/channel/…` or playlist addresses; @handles are not accepted.
- "Import from Google Takeout" fills the list from the `subscriptions.csv` of your Google Takeout export (read in your browser; only the channel IDs are kept, up to 50 per card).
- Each video shows a small thumbnail while **Load icons from other sites** is on; the browser downloads it from `i.ytimg.com` (see [Icons and privacy](dashboards.md#icons-and-privacy)). With the setting off no thumbnail is shown and the browser never contacts YouTube.
