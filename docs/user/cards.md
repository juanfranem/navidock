# Card gallery

Every card type NaviDock can show, with a picture of it, what it is for and its options. Each picture is the card at its default look, drawn from made-up data. To add a card, choose **Edit**, then **+ Add card** (see [Dashboards](dashboards.md#edit-mode)). The connection steps for each service (address, key, permissions) are in [Integrations](integrations.md).

Options marked "required" must be filled in. A card's **Style** and **Size** (width × height, picked on a grid) work the same way for every card, so they are not repeated below. A card type is written as in `config.json`, for example `jellyfin.latest`.

- Your own services and small widgets: [`link`](#link) · [`clock`](#clock) · [`countdown`](#countdown) · [`embed`](#embed) · [`note`](#note) · [`bookmarks`](#bookmarks) · [`search`](#search)
- News and weather: [`news.feed`](#newsfeed) · [`youtube.videos`](#youtubevideos) · [`aemet.forecast`](#aemetforecast) · [`aemet.hourly`](#aemethourly) · [`aemet.warnings`](#aemetwarnings) · [`openmeteo.forecast`](#openmeteoforecast) · [`openmeteo.air-quality`](#openmeteoair-quality) · [`github.releases`](#githubreleases) · [`images.releases`](#imagesreleases)
- Media: [`jellyfin.latest`](#jellyfinlatest) · [`jellyfin.latest-posters`](#jellyfinlatest-posters) · [`jellyfin.now-playing`](#jellyfinnow-playing) · [`jellyfin.libraries`](#jellyfinlibraries) · [`emby.latest`](#embylatest) · [`emby.now-playing`](#embynow-playing) · [`emby.libraries`](#embylibraries) · [`plex.now-playing`](#plexnow-playing) · [`plex.latest`](#plexlatest) · [`plex.libraries`](#plexlibraries) · [`audiobookshelf.latest`](#audiobookshelflatest) · [`audiobookshelf.libraries`](#audiobookshelflibraries) · [`audiobookshelf.in-progress`](#audiobookshelfin-progress) · [`navidrome.now-playing`](#navidromenow-playing) · [`navidrome.library`](#navidromelibrary) · [`navidrome.recent`](#navidromerecent) · [`nowplaying.sessions`](#nowplayingsessions) · [`tdarr.queue`](#tdarrqueue) · [`tdarr.savings`](#tdarrsavings) · [`qbittorrent.torrents`](#qbittorrenttorrents) · [`transmission.torrents`](#transmissiontorrents) · [`sabnzbd.queue`](#sabnzbdqueue) · [`downloads.queue`](#downloadsqueue) · [`sonarr.queue`](#sonarrqueue) · [`sonarr.calendar`](#sonarrcalendar) · [`sonarr.health`](#sonarrhealth) · [`radarr.queue`](#radarrqueue) · [`radarr.calendar`](#radarrcalendar) · [`radarr.health`](#radarrhealth) · [`lidarr.queue`](#lidarrqueue) · [`lidarr.calendar`](#lidarrcalendar) · [`lidarr.health`](#lidarrhealth) · [`arr.upcoming`](#arrupcoming) · [`prowlarr.health`](#prowlarrhealth) · [`prowlarr.indexers`](#prowlarrindexers) · [`jackett.summary`](#jackettsummary) · [`jackett.indexers`](#jackettindexers) · [`bazarr.health`](#bazarrhealth) · [`bazarr.wanted`](#bazarrwanted) · [`tautulli.activity`](#tautulliactivity) · [`tautulli.history`](#tautullihistory) · [`tautulli.recently-added`](#tautullirecently-added) · [`seerr.requests`](#seerrrequests) · [`seerr.recent`](#seerrrecent)
- Photos and documents: [`immich.stats`](#immichstats) · [`immich.storage`](#immichstorage) · [`paperless.stats`](#paperlessstats) · [`paperless.recent`](#paperlessrecent)
- Home and server: [`calendar.events`](#calendarevents) · [`homeassistant.entities`](#homeassistantentities) · [`homeassistant.history`](#homeassistanthistory) · [`homeassistant.camera`](#homeassistantcamera) · [`frigate.events`](#frigateevents) · [`frigate.camera`](#frigatecamera) · [`frigate.stats`](#frigatestats) · [`unraid.array`](#unraidarray) · [`unraid.docker`](#unraiddocker) · [`unraid.vms`](#unraidvms) · [`unraid.system`](#unraidsystem) · [`unraid.load`](#unraidload) · [`unraid.shares`](#unraidshares) · [`unraid.ups`](#unraidups) · [`unraid.notifications`](#unraidnotifications) · [`proxmox.nodes`](#proxmoxnodes) · [`proxmox.guests`](#proxmoxguests) · [`portainer.environments`](#portainerenvironments) · [`portainer.containers`](#portainercontainers) · [`docker.containers`](#dockercontainers) · [`wud.updates`](#wudupdates) · [`nextcloud.stats`](#nextcloudstats) · [`nextcloud.system`](#nextcloudsystem) · [`speedtest.latest`](#speedtestlatest) · [`speedtest.history`](#speedtesthistory) · [`uptimekuma.monitors`](#uptimekumamonitors) · [`glances.system`](#glancessystem) · [`glances.history`](#glanceshistory) · [`glances.disks`](#glancesdisks) · [`ntfy.messages`](#ntfymessages) · [`gotify.messages`](#gotifymessages) · [`gatus.endpoints`](#gatusendpoints) · [`healthchecks.checks`](#healthcheckschecks) · [`beszel.systems`](#beszelsystems) · [`scrutiny.disks`](#scrutinydisks) · [`adguard.summary`](#adguardsummary) · [`adguard.blocked`](#adguardblocked) · [`adguard.activity`](#adguardactivity) · [`pihole.summary`](#piholesummary) · [`pihole.blocked`](#piholeblocked) · [`pihole.activity`](#piholeactivity) · [`technitium.summary`](#technitiumsummary) · [`technitium.activity`](#technitiumactivity) · [`dns.summary`](#dnssummary) · [`unifi.devices`](#unifidevices) · [`unifi.clients`](#unificlients) · [`unifi.gateway`](#unifigateway) · [`unifi.wan`](#unifiwan) · [`opnsense.gateways`](#opnsensegateways) · [`opnsense.traffic`](#opnsensetraffic) · [`traefik.overview`](#traefikoverview) · [`traefik.problems`](#traefikproblems)

## Card styles

A card can be drawn in more than one **Style**, chosen in the card's editor, and a section can use the **List** layout. Here are the four looks side by side, each drawn from made-up data. More in [Dashboards](dashboards.md#card-styles-and-list-sections).

| Compact | Tile | Glance | List section |
|---|---|---|---|
| ![Two link cards in the Compact style: a small icon beside the label and a green dot](../images/styles/compact.png) | ![Two link cards in the Tile style: a large icon above the label](../images/styles/tile.png) | ![Two cards in the Glance style: one big value with a unit and a label](../images/styles/stat.png) | ![A section in the List layout: one dense row per card](../images/styles/list-section.png) |
| The default of every card: the icon beside the label. Use it for a row of links. | Link cards only: the icon above the label, in a bigger card. Use it for the few services you open most. | Integration cards that boil down to a number: one big value with a unit and a label, such as new items in the last 24 hours. Not every card offers it. | A section **Layout**, not a card style: one full-width row per card. Use it to keep a long list of links short. |

Plugin authors: the views a plugin card can use are shown in the [views gallery](../plugins/views.md).

## `link`

![A link card: an icon, the label "Router" and a green dot saying the service is online](../images/cards/link.png)

**Link.** A button that opens one of your services, with an icon and, if you want, a dot that shows whether the service is online. It needs no connection. See [Link cards](dashboards.md#link-cards) and [Status checks](dashboards.md#status-checks).

| Option | Meaning | Default |
|---|---|---|
| `label` | The name shown on the card | required |
| `url` | Where the card goes (`http://` or `https://`) | required |
| `icon` | An emoji or short text, or the address of an image; empty shows the first letter of the label | empty |
| `newTab` | Open the address in a new browser tab | off |
| `status` | Show a dot that says whether the service answers | off |
| `insecureTls` | For the status check only: accept a self-signed certificate | off |

## `clock`

![A clock card: the label "Madrid", the time 11:00 in large digits and the date below it](../images/cards/clock.png)

**Clock and date.** The time and, if you want, the date in any time zone. It needs no connection and no server: your browser draws it and keeps it current, once a second with seconds on and once a minute otherwise. See [Clock and note cards](dashboards.md#clock-and-note-cards).

| Option | Meaning | Default |
|---|---|---|
| `timeZone` | A time zone name such as `Europe/Madrid`; empty shows each viewer's own time zone | empty |
| `hour` | `auto` follows the language, `12` or `24` forces the format | `auto` |
| `showDate` | Show the weekday and date under the time | on |
| `showSeconds` | Show the seconds | off |
| `label` | A short name above the time, up to 60 characters | empty |
| `zones` | World clocks: up to 6 cities, each with a `timeZone` (required) and a `label` (up to 60 characters; empty shows the city part of the zone name). The card then shows one row per city and `timeZone` must be empty | empty |

## `countdown`

![A countdown card: the title "Holidays", then 42 days and 3h 0m in large digits](../images/cards/countdown.png)

**Countdown.** The time left until a date and time, as days, hours and minutes, and "Done" once it has passed. It needs no connection and no server: your browser works it out and refreshes it once a minute. See [Clock, world clock, countdown and note cards](dashboards.md#clock-and-note-cards).

| Option | Meaning | Default |
|---|---|---|
| `title` | A short name above the time, up to 60 characters | empty |
| `target` | The date and time as `YYYY-MM-DDTHH:MM`, for example `2027-07-01T09:30` | required |
| `timeZone` | The time zone `target` is read in, such as `Europe/Madrid`; empty reads it in each viewer's own time zone | empty |

## `embed`

![An embedded page card: the title "Status page" above a small status page showing three services as operational](../images/cards/embed.png)

**Embedded page.** Another web page shown inside the card, for example a Grafana panel, an Uptime Kuma status page or a camera page. Only `http://` and `https://` addresses work. IPv6 addresses (such as `http://[fd00::1]/`) cannot be embedded; use a host name instead. The page is shown in a sandbox (it may run scripts, keep its own login, submit forms and open pop-ups, but it cannot navigate NaviDock away, and it is not told where NaviDock is). Only embed pages you trust: they run their own scripts. See [Embedded pages](dashboards.md#embedded-pages).

| Option | Meaning | Default |
|---|---|---|
| `title` | A short caption above the page, up to 60 characters | empty |
| `url` | The address of the page, up to 2048 characters, with no user name or password in it | required |
| `public` | `true` lets guests see the card; otherwise guests see "Sign in to see this card" and never receive the address | off |

## `note`

![A note card: the title "Maintenance" and three lines of text](../images/cards/note.png)

**Note.** A short text note. It needs no connection. The text is shown exactly as typed, with its line breaks; it is never read as HTML or links. A long note scrolls inside the card. See [Clock and note cards](dashboards.md#clock-and-note-cards).

| Option | Meaning | Default |
|---|---|---|
| `title` | A heading above the text, up to 60 characters | empty |
| `text` | The note, up to 2000 characters | required |

## `bookmarks`

![A bookmarks card: the title "Media" above a list of links, each with an icon and a name](../images/cards/bookmarks.png)

**Bookmarks.** Several links in one card: a list of up to 20 links with an optional title. It needs no connection and has no status check. Each link opens in the same tab, and a long list scrolls inside the card. Remote icons follow the **Load icons from other sites** setting, as in the link card. See [Bookmarks cards](dashboards.md#bookmarks-cards).

| Option | Meaning | Default |
|---|---|---|
| `title` | A heading above the list, up to 60 characters | empty |
| `links` | The links, 1 to 20. Each has a `label` (up to 60 characters), a `url` (`http://` or `https://`) and an optional `icon` (an emoji or short text, or the address of an image; empty shows the first letter of the label) | required |

## `search`

![A web search card: a search box with the hint "Search with Brave" and a search button](../images/cards/search.png)

**Web search.** A search box: type, press Enter, and the search engine you chose opens with your text. It needs no connection. What you type goes straight from your browser to the search engine: it is never sent to NaviDock and is not saved. The card does not suggest anything while you type. See [Web search cards](dashboards.md#web-search-cards).

| Option | Meaning | Default |
|---|---|---|
| `engine` | One of `duckduckgo`, `google`, `bing`, `brave`, `startpage`, `kagi`, `qwant`, `ecosia`, or `custom` for your own address | `duckduckgo` |
| `url` | Only with `engine` `custom`: the search address, `http://` or `https://`, with `%s` exactly once in the path or the query where the text goes (for example `https://search.example.com/?q=%s`), up to 500 characters | required with `custom` |
| `newTab` | Open the results in a new browser tab; off opens them in this tab | on |
| `placeholder` | The hint shown in the empty box, up to 60 characters | "Search the web" |

## `news.feed`

![The News card: a list of headlines, each with its source and how long ago it was published, and a small picture when the feed offers one](../images/cards/news.feed.png)

**News.** The newest items of your RSS or Atom feeds, merged and sorted by date, with a small picture next to an item when its feed offers one (see [Icons and privacy](dashboards.md#icons-and-privacy)). Setup: [News](integrations/news.md).

| Option | Meaning | Default |
|---|---|---|
| `sources` | Feed addresses, one per line, up to 10 | required |
| `limit` | How many items to show | 10 |

## `youtube.videos`

![The YouTube card: the newest videos of a few channels, each with the channel name and when it was published](../images/cards/youtube.videos.png)

**YouTube.** The newest videos of your channels or playlists, from YouTube's public feeds. No account or key is needed. Setup: [YouTube](integrations/youtube.md).

| Option | Meaning | Default |
|---|---|---|
| `channels` | `@handles`, channel IDs (start with `UC`), channel addresses or playlists, one per line, up to 50 | required |
| `limit` | How many videos to show | 15 |
| `hideShorts` | Leave YouTube Shorts out | on |

## `aemet.forecast`

![The AEMET forecast card: four days with the sky, the lowest and highest temperature and the chance of rain](../images/cards/aemet.forecast.png)

**AEMET forecast.** The weather forecast of a Spanish town for the coming days, from the Spanish weather service. Setup: [AEMET forecast](integrations/aemet.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your AEMET account (the connection holding your key) | required |
| `municipality` | The town, picked by name in the form; stored as its 5-digit INE code (28079 for Madrid) | required |

## `aemet.hourly`

![The AEMET hourly forecast card: one row per hour with the sky, the temperature and the chance of rain](../images/cards/aemet.hourly.png)

**AEMET hourly forecast.** The next hours of the weather of a Spanish town, one row each. Setup: [AEMET forecast](integrations/aemet.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your AEMET account (the connection holding your key) | required |
| `municipality` | The town, picked by name in the form; stored as its 5-digit INE code | required |
| `hours` | How many hours to show, 12 to 48 | 24 |

## `aemet.warnings`

![The AEMET weather warnings card: active warnings with their level, phenomenon, zone and start](../images/cards/aemet.warnings.png)

**AEMET weather warnings.** The active weather warnings of a region of Spain, most severe first. Setup: [AEMET forecast](integrations/aemet.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your AEMET account (the connection holding your key) | required |
| `area` | The region, or all of Spain (`esp`), chosen from a list | required |

## `openmeteo.forecast`

![The Open-Meteo forecast card: five days with the sky, the lowest and highest temperature and the chance of rain](../images/cards/openmeteo.forecast.png)

**Open-Meteo forecast.** The weather forecast of any place in the world for the coming days, with no account or key. Setup: [Open-Meteo forecast](integrations/openmeteo.md). Weather data by [Open-Meteo.com](https://open-meteo.com) (CC BY 4.0).

| Option | Meaning | Default |
|---|---|---|
| `name` | A label shown on the card, up to 60 characters | empty |
| `latitude` | Latitude in degrees, with a dot, from -90 to 90, for example 40.4168 | required |
| `longitude` | Longitude in degrees, with a dot, from -180 to 180, for example -3.7038 | required |
| `units` | `metric` (°C) or `imperial` (°F) | `metric` |
| `days` | How many days to show, 1 to 7 | 5 |

## `openmeteo.air-quality`

![The Open-Meteo air quality card: the air quality band and index, PM2.5, PM10 and the UV index with its band](../images/cards/openmeteo.air-quality.png)

**Open-Meteo air quality & UV.** The current air quality of any place in the world (European AQI with its band from good to extremely poor, PM2.5 and PM10 in µg/m³) and the UV index with its band from low to extreme, with no account or key. Every band is written out, and from moderate upwards a warning marker is added, so colour is never the only signal. Setup: [Open-Meteo forecast](integrations/openmeteo.md). Air quality data by [Open-Meteo.com](https://open-meteo.com) (CC BY 4.0).

| Option | Meaning | Default |
|---|---|---|
| `name` | A label shown on the card, up to 60 characters | empty |
| `latitude` | Latitude in degrees, with a dot, from -90 to 90, for example 40.4168 | required |
| `longitude` | Longitude in degrees, with a dot, from -180 to 180, for example -3.7038 | required |

## `github.releases`

![The GitHub releases card: one row per repository with its latest version and the date it was published](../images/cards/github.releases.png)

**GitHub releases.** The latest release of up to 10 GitHub repositories, one row each with the version and how long ago it was published; a row links to the repository's latest release page. A repository with no release, or one GitHub did not answer for, shows a warning marker with a dash instead of a version. Setup: [GitHub releases](integrations/github.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your GitHub connection (its access token is optional) | required |
| `repos` | Repositories as `owner/name`, for example `jellyfin/jellyfin`, up to 10 | required |

## `images.releases`

![The image releases card: one row per image with its newest version and, for Docker Hub, when it was pushed](../images/cards/images.releases.png)

**Container image releases.** The newest version tag of up to 10 public container images on Docker Hub or GHCR, one row each; Docker Hub rows also show how long ago it was pushed. Pre-releases and tags that are not versions (`latest`, `sha-…`) are skipped. An image with no version tag, or one the registry did not answer for, shows a warning marker with a dash. Only public images work. Setup: [Container image releases](integrations/images.md).

| Option | Meaning | Default |
|---|---|---|
| `images` | Images as `nginx`, `linuxserver/jellyfin` or `ghcr.io/owner/name`, with no tag, up to 10 | required |

## `jellyfin.latest`

![The Jellyfin recently added card: new movies, episodes and albums with when they were added](../images/cards/jellyfin.latest.png)

**Jellyfin: recently added.** The newest items of your whole Jellyfin server, each linking to Jellyfin. Setup: [Jellyfin](integrations/jellyfin.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |
| `kind` | What to show: everything, movies, episodes or music albums | everything |
| `limit` | How many items to show | 10 |

## `jellyfin.latest-posters`

![The Jellyfin recently added (covers) card: a grid of movie and show posters and a square album cover, each with its title and when it was added](../images/cards/jellyfin.latest-posters.png)

**Jellyfin: recently added (covers).** The newest items of your whole Jellyfin server as a grid of covers, each linking to Jellyfin. Only signed-in users see the covers; guests see the same tiles with the title where the cover would be. Setup: [Jellyfin](integrations/jellyfin.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |
| `kind` | What to show: everything, movies, episodes or music albums | everything |
| `limit` | How many items to show, 1 to 20 | 12 |

## `jellyfin.now-playing`

![The Jellyfin now playing card: two streams, each with its cover, title, the app, a progress bar and its state](../images/cards/jellyfin.now-playing.png)

**Jellyfin: now playing.** What your Jellyfin server is playing right now, with a progress bar and a cover. Setup: [Jellyfin](integrations/jellyfin.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |
| `showUsers` | Show who is watching and on which device; turn it on only if everyone who sees the board may know | off |
| `covers` | Show the poster or album cover beside each stream; only signed-in users see it | on |

## `jellyfin.libraries`

![The Jellyfin libraries card: four big numbers, one per library, such as Movies and Shows](../images/cards/jellyfin.libraries.png)

**Jellyfin: libraries.** How much each of your Jellyfin libraries holds. Setup: [Jellyfin](integrations/jellyfin.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jellyfin server | required |

## `emby.latest`

![The Emby recently added card: new movies, episodes and albums with when they were added](../images/cards/emby.latest.png)

**Emby: recently added.** The newest items of your whole Emby server, each linking to Emby. Setup: [Emby](integrations/emby.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Emby server | required |
| `kind` | What to show: everything, movies, episodes or music albums | everything |
| `limit` | How many items to show, 1 to 20 | 10 |

## `emby.now-playing`

![The Emby now playing card: two streams, each with its title, the app, a progress bar and its state](../images/cards/emby.now-playing.png)

**Emby: now playing.** What your Emby server is playing right now, with a progress bar. Setup: [Emby](integrations/emby.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Emby server | required |
| `showUsers` | Show who is watching and on which device; turn it on only if everyone who sees the board may know | off |

## `emby.libraries`

![The Emby libraries card: four big numbers, one per library, such as Movies and Shows](../images/cards/emby.libraries.png)

**Emby: libraries.** How much each of your Emby libraries holds. Setup: [Emby](integrations/emby.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Emby server | required |

## `nowplaying.sessions`

![The Now playing card: streams from a Jellyfin, a Plex and an Emby server in one list, each row naming its server](../images/cards/nowplaying.sessions.png)

**Now playing (Jellyfin, Plex, Emby).** What the servers you choose are playing right now, in one list with a progress bar per stream; each row starts its second line with the name of its connection. If one server does not answer, its row at the top says so and the others are still shown. Only signed-in users see it. Setup: [Now playing (Jellyfin, Plex, Emby)](integrations/nowplaying.md).

| Option | Meaning | Default |
|---|---|---|
| `jellyfin` | The Jellyfin server, or "Not used" | not used |
| `plex` | The Plex server, or "Not used" | not used |
| `emby` | The Emby server, or "Not used" | not used |
| `showUsers` | Show who is watching and on which device; turn it on only if everyone who sees the board may know | off |
| `limit` | How many items to show | 10 |

## `audiobookshelf.latest`

![The Audiobookshelf recently added card: new books and podcasts with their author and when they were added](../images/cards/audiobookshelf.latest.png)

**Audiobookshelf: recently added.** The newest books and podcasts of all libraries the token's user can see, each linking to Audiobookshelf. Setup: [Audiobookshelf](integrations/audiobookshelf.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Audiobookshelf server | required |
| `limit` | How many items to show, 1 to 20 | 10 |

## `audiobookshelf.libraries`

![The Audiobookshelf libraries card: one big number per library, such as Audiobooks and Podcasts](../images/cards/audiobookshelf.libraries.png)

**Audiobookshelf: libraries.** How many items each of your Audiobookshelf libraries holds. Setup: [Audiobookshelf](integrations/audiobookshelf.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Audiobookshelf server | required |

## `audiobookshelf.in-progress`

![The Audiobookshelf listening card: two items with a progress bar each](../images/cards/audiobookshelf.in-progress.png)

**Audiobookshelf: listening.** What the token's user has started and not finished, with a progress bar. Signed-in users only. Setup: [Audiobookshelf](integrations/audiobookshelf.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Audiobookshelf server | required |

## `navidrome.now-playing`

![The Navidrome now playing card: two tracks, each with its title, artist and album, and the app playing it](../images/cards/navidrome.now-playing.png)

**Navidrome: now playing.** What your Navidrome server is playing right now: the track, the artist and album and the app. Navidrome does not report a position, so there is no progress bar. Setup: [Navidrome](integrations/navidrome.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Navidrome server | required |
| `showUsers` | Show who is listening; turn it on only if everyone who sees the board may know | off |

## `navidrome.library`

![The Navidrome library card: three big numbers, Artists, Albums and Songs](../images/cards/navidrome.library.png)

**Navidrome: library.** How many artists, albums and songs your Navidrome server holds. Setup: [Navidrome](integrations/navidrome.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Navidrome server | required |

## `navidrome.recent`

![The Navidrome recently added card: new albums with their artist and when they were added](../images/cards/navidrome.recent.png)

**Navidrome: recently added.** The newest albums of your Navidrome server, each linking to Navidrome. Setup: [Navidrome](integrations/navidrome.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Navidrome server | required |
| `limit` | How many albums to show, 1 to 20 | 10 |

## `tdarr.queue`

![The Tdarr queue card: files waiting for transcoding, waiting for a health check and failed](../images/cards/tdarr.queue.png)

**Tdarr: queue.** How many files wait to be transcoded, how many wait for a health check and how many failed. Setup: [Tdarr](integrations/tdarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Tdarr server | required |

## `tdarr.savings`

![The Tdarr space saved card: gigabytes saved and files processed](../images/cards/tdarr.savings.png)

**Tdarr: space saved.** How much disk space transcoding has saved, in GB, and how many files were processed (transcoded or not required). Setup: [Tdarr](integrations/tdarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Tdarr server | required |

## `qbittorrent.torrents`

![The qBittorrent card: three torrents with a progress bar, their speed and when they finish](../images/cards/qbittorrent.torrents.png)

**qBittorrent: torrents.** The unfinished downloads (downloading first, then error, queued, paused, done; the most complete first within each), with progress, state and the total download speed. Setup: [qBittorrent](integrations/qbittorrent.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The qBittorrent server | required |
| `show` | Downloads in progress, or all torrents | downloading |
| `limit` | How many items to show | 10 |

## `plex.now-playing`

![The Plex now playing card: three streams, each with its cover, title, the app, a progress bar and its state](../images/cards/plex.now-playing.png)

**Plex: now playing.** What your Plex server is playing right now, with a progress bar and a cover. For signed-in users only: guests see "Sign in to see this card". Setup: [Plex](integrations/plex.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Plex server | required |
| `showUsers` | Show who is watching and on which device; turn it on only if everyone who sees the board may know | off |
| `covers` | Show the poster or album cover beside each stream; only signed-in users see it | on |

## `plex.latest`

![The Plex recently added card: a grid of movie and show posters and a square album cover, each with its title and when it was added](../images/cards/plex.latest.png)

**Plex: recently added.** The newest items of your Plex libraries as a grid of covers. Only signed-in users see the covers; guests see the same tiles with the title where the cover would be. Setup: [Plex](integrations/plex.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Plex server | required |
| `kind` | What to show: everything, movies, episodes or music albums | everything |
| `limit` | How many items to show, 1 to 24 | 12 |

## `plex.libraries`

![The Plex libraries card: three big numbers, one per library, such as Movies and TV Shows](../images/cards/plex.libraries.png)

**Plex: libraries.** How much each of your Plex libraries holds. Setup: [Plex](integrations/plex.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Plex server | required |

## `transmission.torrents`

![The Transmission card: three torrents with a progress bar, their speed and when they finish](../images/cards/transmission.torrents.png)

**Transmission: torrents.** The unfinished downloads (downloading first, then error, warning, queued, paused, done; the most complete first within each), with progress, state and the total download speed. Setup: [Transmission](integrations/transmission.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Transmission server | required |
| `show` | Downloads in progress, or all torrents | downloading |
| `limit` | How many items to show | 10 |

## `sabnzbd.queue`

![The SABnzbd queue card: three downloads with a progress bar and when they finish](../images/cards/sabnzbd.queue.png)

**SABnzbd: queue.** The downloads in SABnzbd's queue, in its own order, with progress, state, when each ends and the total download speed. Setup: [SABnzbd](integrations/sabnzbd.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The SABnzbd server | required |
| `limit` | How many items to show | 10 |

## `nzbget.queue`

![The NZBGet queue card: three downloads with a progress bar and when they finish](../images/cards/nzbget.queue.png)

**NZBGet: queue.** The downloads in NZBGet's queue (downloading and processing first, then queued, paused; the most complete first within each), with progress, state, when each ends and the current download speed. Setup: [NZBGet](integrations/nzbget.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The NZBGet server | required |
| `limit` | How many items to show | 10 |

## `deluge.torrents`

![The Deluge card: three torrents with a progress bar, their speed and when they finish](../images/cards/deluge.torrents.png)

**Deluge: torrents.** The unfinished torrents (downloading first, then error, queued, paused; the most complete first within each), with progress, state, when each ends and the current download speed. Setup: [Deluge](integrations/deluge.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Deluge server | required |
| `show` | Downloads in progress, or all torrents | downloading |
| `limit` | How many items to show | 10 |

## `downloads.queue`

![The Downloads card: torrents and Usenet downloads from three clients in one list, each row naming its client](../images/cards/downloads.queue.png)

**Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge).** What the clients you choose are downloading, in one list, most relevant first; each row starts its second line with the client's name. The number is the total download speed, with the total upload speed beside it. If one client does not answer, its row at the top says so and the others are still shown. Setup: [Downloads (qBittorrent, Transmission, SABnzbd, NZBGet, Deluge)](integrations/downloads.md).

| Option | Meaning | Default |
|---|---|---|
| `qbittorrent` | The qBittorrent server, or "Not used" | not used |
| `transmission` | The Transmission server, or "Not used" | not used |
| `sabnzbd` | The SABnzbd server, or "Not used" | not used |
| `nzbget` | The NZBGet server, or "Not used" | not used |
| `deluge` | The Deluge server, or "Not used" | not used |
| `show` | Downloads in progress, or all torrents | downloading |
| `limit` | How many items to show | 10 |

## `sonarr.queue`

![The Sonarr queue card: episodes being downloaded with a progress bar and when they finish](../images/cards/sonarr.queue.png)

**Sonarr: queue.** The episodes Sonarr is downloading, with progress and state. Setup: [Sonarr](integrations/sonarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |
| `limit` | How many items to show | 10 |
| `covers` | Show the poster beside each item | on |

## `sonarr.calendar`

![The Sonarr calendar card: the episodes that air soon, soonest first](../images/cards/sonarr.calendar.png)

**Sonarr: calendar.** The monitored episodes that air in the next days. Setup: [Sonarr](integrations/sonarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |
| `covers` | Show the poster beside each item | on |

## `sonarr.wanted`

![The Sonarr wanted card: two numbers, how many items are missing and how many are below the quality cutoff](../images/cards/sonarr.wanted.png)

**Sonarr: wanted.** How many monitored episodes are missing and how many are below the quality cutoff. Setup: [Sonarr](integrations/sonarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |

## `sonarr.disk`

![The Sonarr disk space card: one row per root folder with a bar showing how full it is, one of them nearly full](../images/cards/sonarr.disk.png)

**Sonarr: disk space.** How full each root folder is. Setup: [Sonarr](integrations/sonarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |

## `sonarr.health`

![The Sonarr health card: two problems reported by Sonarr, a warning and a notice](../images/cards/sonarr.health.png)

**Sonarr: health.** The problems Sonarr reports under System, Status, Health. Setup: [Sonarr](integrations/sonarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Sonarr server | required |

## `radarr.queue`

![The Radarr queue card: movies being downloaded with a progress bar and when they finish](../images/cards/radarr.queue.png)

**Radarr: queue.** The movies Radarr is downloading, with progress and state. Setup: [Radarr](integrations/radarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |
| `limit` | How many items to show | 10 |
| `covers` | Show the poster beside each item | on |

## `radarr.calendar`

![The Radarr calendar card: the movies that come out soon, each with the kind of release](../images/cards/radarr.calendar.png)

**Radarr: calendar.** The monitored movies that come out in the next days, each once at its first release date. Setup: [Radarr](integrations/radarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |
| `release` | Which release dates count: any, in cinemas, digital or physical | any |
| `covers` | Show the poster beside each item | on |

## `radarr.wanted`

![The Radarr wanted card: two numbers, how many items are missing and how many are below the quality cutoff](../images/cards/radarr.wanted.png)

**Radarr: wanted.** How many monitored movies are missing and how many are below the quality cutoff. Setup: [Radarr](integrations/radarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |

## `radarr.disk`

![The Radarr disk space card: one row per root folder with a bar showing how full it is, one of them nearly full](../images/cards/radarr.disk.png)

**Radarr: disk space.** How full each root folder is. Setup: [Radarr](integrations/radarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |

## `radarr.health`

![The Radarr health card: two problems reported by Radarr, an error and a notice](../images/cards/radarr.health.png)

**Radarr: health.** The problems Radarr reports under System, Status, Health. Setup: [Radarr](integrations/radarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Radarr server | required |

## `lidarr.queue`

![The Lidarr queue card: albums being downloaded with a progress bar](../images/cards/lidarr.queue.png)

**Lidarr: queue.** The albums Lidarr is downloading, with progress and state. Setup: [Lidarr](integrations/lidarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |
| `limit` | How many items to show | 10 |
| `covers` | Show the album cover beside each item | on |

## `lidarr.calendar`

![The Lidarr calendar card: the albums that come out soon, each with its artist](../images/cards/lidarr.calendar.png)

**Lidarr: calendar.** The monitored albums that come out in the next days, with their artist. Setup: [Lidarr](integrations/lidarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |
| `covers` | Show the album cover beside each item | on |

## `lidarr.wanted`

![The Lidarr wanted card: two numbers, how many items are missing and how many are below the quality cutoff](../images/cards/lidarr.wanted.png)

**Lidarr: wanted.** How many monitored albums are missing and how many are below the quality cutoff. Setup: [Lidarr](integrations/lidarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |

## `lidarr.disk`

![The Lidarr disk space card: one row per root folder with a bar showing how full it is, one of them nearly full](../images/cards/lidarr.disk.png)

**Lidarr: disk space.** How full each root folder is. Setup: [Lidarr](integrations/lidarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |

## `lidarr.health`

![The Lidarr health card: one warning reported by Lidarr](../images/cards/lidarr.health.png)

**Lidarr: health.** The problems Lidarr reports under System, Status, Health. Setup: [Lidarr](integrations/lidarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Lidarr server | required |

## `arr.upcoming`

![The Upcoming card: episodes, movies and albums of the next days from Sonarr, Radarr and Lidarr in one list, each row naming its app](../images/cards/arr.upcoming.png)

**Upcoming (Sonarr, Radarr, Lidarr).** The episodes, movies and albums of the next days from the apps you choose, in one list, soonest first; each row starts its second line with the app's name. If one app does not answer, its row at the top says so and the others are still shown. Setup: [Upcoming (Sonarr, Radarr, Lidarr)](integrations/arr.md).

| Option | Meaning | Default |
|---|---|---|
| `sonarr` | The Sonarr server to read, or "Not used" | not used |
| `radarr` | The Radarr server to read, or "Not used" | not used |
| `lidarr` | The Lidarr server to read, or "Not used" | not used |
| `days` | How many days ahead to look | 7 |
| `limit` | How many items to show | 10 |

At least one of `sonarr`, `radarr` and `lidarr` must be chosen.

## `prowlarr.health`

![The Prowlarr health card: one warning reported by Prowlarr](../images/cards/prowlarr.health.png)

**Prowlarr: health.** The problems Prowlarr reports under System, Status, Health. Setup: [Prowlarr](integrations/prowlarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Prowlarr server | required |

## `prowlarr.indexers`

![The Prowlarr indexers card: how many indexers are enabled and how many are paused](../images/cards/prowlarr.indexers.png)

**Prowlarr: indexers.** How many indexers are enabled and how many Prowlarr has paused after failures. Setup: [Prowlarr](integrations/prowlarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Prowlarr server | required |

## `jackett.summary`

![The Jackett indexers card: how many indexers are set up and how many report an error](../images/cards/jackett.summary.png)

**Jackett: indexers.** How many indexers are set up in Jackett and how many currently report an error. Setup: [Jackett](integrations/jackett.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jackett server | required |

## `jackett.indexers`

![The Jackett indexer status card: one row per indexer with OK or error](../images/cards/jackett.indexers.png)

**Jackett: indexer status.** Every configured indexer with its state, failing ones first. Signed-in users only. Setup: [Jackett](integrations/jackett.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Jackett server | required |

## `bazarr.health`

![The Bazarr health card: one warning reported by Bazarr](../images/cards/bazarr.health.png)

**Bazarr: health.** The problems Bazarr reports, shown as warnings. Setup: [Bazarr](integrations/bazarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Bazarr server | required |

## `bazarr.wanted`

![The Bazarr wanted card: how many episodes and movies miss subtitles and how many providers are paused](../images/cards/bazarr.wanted.png)

**Bazarr: wanted.** How many episodes and movies still miss subtitles, and how many subtitle providers are paused. Setup: [Bazarr](integrations/bazarr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Bazarr server | required |

## `seerr.requests`

![The Seerr requests card: the number of pending requests, with approved, processing, available and declined counts](../images/cards/seerr.requests.png)

**Seerr: requests.** How many requests wait for approval in Seerr, Jellyseerr or Overseerr, and how many are approved, being processed, available or declined. At its default size, one row tall, it shows just the pending requests; make it taller to see every count. Only signed-in users see it. Setup: [Seerr (Jellyseerr, Overseerr)](integrations/seerr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Seerr server | required |

## `seerr.recent`

![The Seerr recent requests card: the titles requested last, with year, 4K mark and when each was requested](../images/cards/seerr.recent.png)

**Seerr: recent requests.** The titles requested last, newest first, each with its year, a 4K mark and when it was requested, linking to the title in Seerr. Only signed-in users see it. Setup: [Seerr (Jellyseerr, Overseerr)](integrations/seerr.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Seerr server | required |
| `filter` | Which requests: waiting for approval, or all | waiting for approval |
| `limit` | How many requests to show, 1 to 10 | 5 |
| `showUsers` | Show the name of the user who asked, when you hover the title | off |

## `immich.stats`

![The Immich library card: three big numbers, photos, videos and the library size in GiB](../images/cards/immich.stats.png)

**Immich: library.** How many photos and videos your Immich server holds and how much space they take, in GiB. Setup: [Immich](integrations/immich.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Immich server | required |

## `immich.storage`

![The Immich disk card: a ring showing how full the disk is, with the space used in GiB](../images/cards/immich.storage.png)

**Immich: disk.** How full the disk Immich stores its library on is, as a ring with the space used in GiB. Setup: [Immich](integrations/immich.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Immich server | required |

## `paperless.stats`

![The Paperless-ngx library card: big numbers for documents, inbox, correspondents, tags and document types](../images/cards/paperless.stats.png)

**Paperless-ngx: library.** How many documents Paperless-ngx holds, how many wait in the inbox, and how many correspondents, tags and document types you have. Only signed-in users see it. Setup: [Paperless-ngx](integrations/paperless.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Paperless-ngx server | required |

## `paperless.recent`

![The Paperless-ngx recent documents card: the newest documents with when each was added](../images/cards/paperless.recent.png)

**Paperless-ngx: recent.** The documents added last, newest first, each linking to the document in Paperless-ngx. Only signed-in users see it. Setup: [Paperless-ngx](integrations/paperless.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Paperless-ngx server | required |
| `limit` | How many documents to show, 1 to 20 | 5 |

## `homeassistant.entities`

![The Home Assistant entities card: five rows, each with an icon, a name and its state, one with an on and off switch](../images/cards/homeassistant.entities.png)

**Home Assistant entities.** The state of up to 20 things in your Home Assistant, such as sensors, lights and doors. Lights, switches and a few others can be switched from the card; thermostats show their temperature, target and what they are doing, and covers how far open they are (read-only). Setup: [Home Assistant entities](integrations/homeassistant.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Home Assistant | required |
| `entities` | Entity ids, one per line, for example `sensor.living_room_temperature`, up to 20 | required |

## `homeassistant.history`

![The Home Assistant history card: one small temperature line over the last day with its last value](../images/cards/homeassistant.history.png)

**Home Assistant history.** A small line for each of up to four numeric sensors over the last hours, from Home Assistant's own history. Setup: [Home Assistant](integrations/homeassistant.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Home Assistant | required |
| `entities` | Entity ids of numeric sensors, one per line, for example `sensor.living_room_temperature`, from one to four | required |
| `hours` | How many hours back the lines go, 1 to 48 | 24 |

## `homeassistant.camera`

![The Home Assistant camera card: the latest picture of one camera, a front yard with a house](../images/cards/homeassistant.camera.png)

**Home Assistant camera.** The latest picture of one camera of your Home Assistant, refreshed while the page is open. Only signed-in users see it. Setup: [Home Assistant](integrations/homeassistant.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Home Assistant | required |
| `entity` | The camera's entity id, for example `camera.front_door` (listed in Settings → Entities) | required |

## `calendar.events`

![The Upcoming events card: a dentist visit today, a birthday tomorrow, a stand-up, a meeting, a school trip and a dinner, each with its place and when](../images/cards/calendar.events.png)

**Upcoming events.** The next events of up to five calendars you share as private iCal addresses, merged and soonest first, each with its place and when it starts. A calendar that cannot be read shows as a warning row while the others stay. Only signed-in users see it. Setup: [Calendar](integrations/calendar.md).

| Option | Meaning | Default |
|---|---|---|
| `calendar` | Your Calendar connection | required |
| `calendar2` | A second Calendar connection (a connection can be chosen once per card) | none |
| `calendar3` | A third Calendar connection | none |
| `calendar4` | A fourth Calendar connection | none |
| `calendar5` | A fifth Calendar connection | none |
| `days` | How many days ahead to look, 1 to 30 | 7 |
| `limit` | How many events to show, 1 to 30 | 8 |
| `timeZone` | A time zone name such as `Europe/Madrid`; empty uses the server's time zone | the server's |
| `hideName` | Leave the connection's name out of the place of each event (it is shown when more than one calendar is chosen) | off |

## `agenda.events`

![The Agenda card: a dentist visit, a new episode, a film release and a bin day from four sources in one list, each row saying where it comes from](../images/cards/agenda.events.png)

**Agenda (calendar, Sonarr, Radarr, Lidarr, Home Assistant).** What is coming up in the next days from the sources you choose, merged and soonest first; each row starts its second line with where it comes from. If one source does not answer, its row at the top says so and the others are still shown. Only signed-in users see it. Setup: [Agenda (calendar, Sonarr, Radarr, Lidarr, Home Assistant)](integrations/agenda.md).

| Option | Meaning | Default |
|---|---|---|
| `calendar` | Your Calendar (iCal address) connection, or "Not used" | not used |
| `sonarr` | The Sonarr server, or "Not used" | not used |
| `radarr` | The Radarr server, or "Not used" | not used |
| `lidarr` | The Lidarr server, or "Not used" | not used |
| `homeassistant` | The Home Assistant, or "Not used" | not used |
| `haCalendars` | The Home Assistant calendar entity ids, up to 10 (needed with `homeassistant`) | none |
| `days` | How many days ahead to look, 1 to 30 | 7 |
| `limit` | How many items to show, 1 to 50 | 10 |
| `timeZone` | A time zone name such as `Europe/Madrid`; empty uses the server's time zone | the server's |

## `frigate.events`

![The Frigate events card: the latest detections, each with a small picture, what was seen, the camera and when](../images/cards/frigate.events.png)

**Frigate events.** The latest detections of your Frigate camera system in the last 24 hours, with a small picture of each. Only signed-in users see it. Setup: [Frigate](integrations/frigate.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Frigate | required |
| `cameras` | Camera names as in Frigate's config, one per line, up to 10; empty means all cameras | all cameras |
| `labels` | Objects to show, such as `person` or `car`, up to 10; empty means all objects | all objects |
| `limit` | How many events to show | 10 |

## `frigate.camera`

![The Frigate camera card: the latest picture of one camera, a front yard with a house](../images/cards/frigate.camera.png)

**Frigate camera.** The latest picture of one camera, refreshed while the page is open; click it for a live view. Only signed-in users see it. Setup: [Frigate](integrations/frigate.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Frigate | required |
| `camera` | The camera name as in Frigate's config, for example `front_door` | required |

## `frigate.stats`

![The Frigate stats card: each camera's frame rate in fps, one camera marked unavailable, and each detector's inference speed in ms](../images/cards/frigate.stats.png)

**Frigate stats.** The frame rate of each camera and the inference speed of each detector, so you can see at a glance when a camera has stopped delivering frames. Only signed-in users see it. Setup: [Frigate](integrations/frigate.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | Your Frigate | required |

## `unraid.array`

![The Unraid array card: the array's used space, then each disk with its state, used space and temperature](../images/cards/unraid.array.png)

**Unraid: array.** The state and used space of your Unraid array, and every parity, data and cache disk with its state, space and temperature. Setup: [Unraid](integrations/unraid.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

## `unraid.docker`

![The Unraid Docker card: a list of containers, each with its state; most are running, one paused and one stopped](../images/cards/unraid.docker.png)

**Unraid: Docker containers.** Every Docker container of your Unraid server with its state, and a link to its web page when it has one. Signed-in users can also start and stop containers. Setup: [Unraid](integrations/unraid.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

## `unraid.vms`

![The Unraid virtual machines card: three virtual machines, two running and one stopped](../images/cards/unraid.vms.png)

**Unraid: virtual machines.** Every virtual machine of your Unraid server with its state. Signed-in users can also start and stop them. Setup: [Unraid](integrations/unraid.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

## `unraid.system`

![The Unraid system card: round meters for CPU and memory, with the time the server has been up under them](../images/cards/unraid.system.png)

**Unraid: system.** Round meters for the CPU and memory in use of your Unraid server, and how long it has been up. Setup: [Unraid](integrations/unraid.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

## `unraid.load`

![The Unraid history card: two lines, CPU and memory in use, over the last hours](../images/cards/unraid.load.png)

**Unraid: CPU and memory history.** The CPU and memory in use of your Unraid server as two small lines. NaviDock keeps the history in memory while a board with this card is open, so it has gaps and starts empty after a restart. Setup: [Unraid](integrations/unraid.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

## `unraid.shares`

![The Unraid shares card: five shares, each with its used space](../images/cards/unraid.shares.png)

**Unraid: shares.** Every share of your Unraid server with its used space. Only signed-in users see it. Setup: [Unraid](integrations/unraid.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

## `proxmox.nodes`

![The Proxmox nodes card: three nodes, two online with their memory in use and one offline](../images/cards/proxmox.nodes.png)

**Proxmox: nodes.** Every node of your Proxmox VE server or cluster with its state and the memory it is using. Only signed-in users see this card (everyone while login is off). Setup: [Proxmox VE](integrations/proxmox.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Proxmox VE server | required |

## `proxmox.guests`

![The Proxmox guests card: virtual machines and containers, the running ones first with their memory in use](../images/cards/proxmox.guests.png)

**Proxmox: virtual machines and containers.** Every virtual machine and LXC container (not templates) with its state and, while it runs, its memory in use. Setup: [Proxmox VE](integrations/proxmox.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Proxmox VE server | required |
| `show` | `all` or only the `running` ones | all |
| `kind` | `all`, only virtual machines (`qemu`) or only containers (`lxc`) | all |
| `node` | Only the guests of the node with exactly this name | empty (every node) |

## `portainer.environments`

![The Portainer environments card: three Docker environments, two up and one down](../images/cards/portainer.environments.png)

**Portainer: environments.** Every Docker environment of your Portainer server with its state and a link to it in Portainer. Setup: [Portainer](integrations/portainer.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Portainer server | required |

## `portainer.containers`

![The Portainer containers card: Docker containers of one environment, most running, one unhealthy, one paused and one stopped](../images/cards/portainer.containers.png)

**Portainer: containers.** The Docker containers of one environment with their state, each linked to its page in Portainer. Setup: [Portainer](integrations/portainer.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Portainer server | required |
| `environment` | The number of the environment, as in Portainer's address bar | required |
| `show` | `all` containers or only the `running` ones | all |

## `unraid.ups`

![The Unraid UPS card: two round meters: the battery charge at 100 % and the load at 31 % with 186 W in the middle](../images/cards/unraid.ups.png)

**Unraid: UPS.** The battery charge and the load of the UPS your Unraid server reports, as round meters, with the estimated runtime. Needs Unraid's built-in UPS service. Setup: [Unraid](integrations/unraid.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |

## `peanut.ups`

![The NUT UPS card: two round meters: the battery charge at 100 % and the load at 25 % with 150 W in the middle](../images/cards/peanut.ups.png)

**NUT (PeaNUT): UPS.** The battery charge and the load of a UPS served by Network UPS Tools, as round meters, with the runtime left and the UPS status. Needs the PeaNUT web interface. Setup: [NUT (PeaNUT)](integrations/peanut.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The PeaNUT server | required |
| `ups` | The name of the UPS in NUT (starts with a letter or digit, then letters, digits, `.`, `_`, `-`) | the first UPS PeaNUT lists |

## `truenas.pools`

![The TrueNAS pools card: three pools with their space used, one of them with a warning](../images/cards/truenas.pools.png)

**TrueNAS: pools.** The health and the space used of every storage pool, with how many are healthy. Setup: [TrueNAS](integrations/truenas.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The TrueNAS server | required |

## `truenas.disks`

![The TrueNAS disks card: five disks with their state and temperature](../images/cards/truenas.disks.png)

**TrueNAS: disks.** The disks of your pools, including cache, log and spare disks, with their state and temperature. Setup: [TrueNAS](integrations/truenas.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The TrueNAS server | required |

## `truenas.alerts`

![The TrueNAS alerts card: three alerts, newest first, with an error, a warning and an info icon](../images/cards/truenas.alerts.png)

**TrueNAS: alerts.** The alerts of your TrueNAS server that are not dismissed, newest first, with their level. Only signed-in users see it. Setup: [TrueNAS](integrations/truenas.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The TrueNAS server | required |
| `limit` | How many to show (1 to 20) | 10 |

## `synology.system`

![The Synology system card: round meters for the CPU at 22 % and the memory at 41 %](../images/cards/synology.system.png)

**Synology: system.** Round meters for the CPU and memory in use of your Synology NAS. Needs a dedicated administrator user without 2FA. Setup: [Synology DSM](integrations/synology.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Synology DSM server | required |

## `synology.volumes`

![The Synology volumes card: two volumes, each with its state and used space](../images/cards/synology.volumes.png)

**Synology: volumes.** Every volume of your Synology NAS with its state and used space. Setup: [Synology DSM](integrations/synology.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Synology DSM server | required |

## `openmediavault.system`

![The OpenMediaVault system card: round meters for the CPU at 18 % and the memory at 40 %, with the time the server has been up under them](../images/cards/openmediavault.system.png)

**OpenMediaVault: system.** Round meters for the CPU and memory in use of your OpenMediaVault server, and how long it has been up. Setup: [OpenMediaVault](integrations/openmediavault.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The OpenMediaVault server | required |

## `openmediavault.filesystems`

![The OpenMediaVault file systems card: two mounted file systems with their used space and one that is not mounted](../images/cards/openmediavault.filesystems.png)

**OpenMediaVault: file systems.** Every file system of your OpenMediaVault server with its state and used space. Setup: [OpenMediaVault](integrations/openmediavault.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The OpenMediaVault server | required |

## `unraid.notifications`

![The Unraid notifications card: four unread notifications, newest first, with an error, two warnings and a notice icon](../images/cards/unraid.notifications.png)

**Unraid: notifications.** The unread notifications of your Unraid server, newest first, with their importance. Only signed-in users see it. Setup: [Unraid](integrations/unraid.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Unraid server | required |
| `show` | All unread notifications, or warnings and alerts only | all unread |
| `limit` | How many to show (1 to 20) | 10 |

## `docker.containers`

![The Docker containers card: containers of one host, most running, one unhealthy, one paused and one stopped](../images/cards/docker.containers.png)

**Docker: containers.** The Docker containers of a host with their state, read through a Docker socket proxy you run. Setup: [Docker](integrations/docker.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Docker socket proxy | required |
| `show` | `all` containers or only the `running` ones | all |

## `wud.updates`

![The What's Up Docker card: containers with a newer image, each with its image and the current and new version](../images/cards/wud.updates.png)

**What's Up Docker: updates.** The containers that have a newer image, with the version they run and the one available, and how many there are. Only signed-in users see this card. Setup: [What's Up Docker](integrations/wud.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The What's Up Docker server | required |

## `nextcloud.stats`

![The Nextcloud usage card: four big numbers, active users, files, shares and apps with updates](../images/cards/nextcloud.stats.png)

**Nextcloud: usage.** Active users in the last 24 hours, files, shares and apps with an update waiting. Setup: [Nextcloud](integrations/nextcloud.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Nextcloud server | required |

## `nextcloud.system`

![The Nextcloud system card: round meters for memory, swap and CPU load](../images/cards/nextcloud.system.png)

**Nextcloud: system.** How full the memory and swap are and how loaded the CPU is, as round meters. Setup: [Nextcloud](integrations/nextcloud.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Nextcloud server | required |

## `speedtest.latest`

![The Speedtest last test card: download and upload in Mbps and ping in milliseconds](../images/cards/speedtest.latest.png)

**Speedtest: last test.** Download, upload and ping of the last speed test. Setup: [Speedtest Tracker](integrations/speedtest.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Speedtest Tracker server | required |

## `speedtest.history`

![The Speedtest history card: two lines, download and upload, over the last tests](../images/cards/speedtest.history.png)

**Speedtest: history.** Download and upload of the last tests as two small lines. Setup: [Speedtest Tracker](integrations/speedtest.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Speedtest Tracker server | required |

## `uptimekuma.monitors`

![The Uptime Kuma monitors card: a summary row with the status page's title and one row per monitor, each with its state](../images/cards/uptimekuma.monitors.png)

**Uptime Kuma: monitors.** The monitors of one of your Uptime Kuma status pages as up or down rows, with a summary of the page on top. Setup: [Uptime Kuma](integrations/uptimekuma.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Uptime Kuma status page | required |
| `show` | All monitors, or only those that are not up | all |

## `glances.system`

![The Glances system card: four rings for CPU, memory, swap and load](../images/cards/glances.system.png)

**Glances: system.** The CPU, memory, swap and load of a host as four rings. Setup: [Glances](integrations/glances.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Glances server | required |

## `glances.history`

![The Glances history card: two lines, CPU and memory use, over the last hours](../images/cards/glances.history.png)

**Glances: history.** The CPU and memory use as two lines. NaviDock keeps the samples in memory, so the chart starts again after a restart. Setup: [Glances](integrations/glances.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Glances server | required |

## `glances.disks`

![The Glances disks card: one row per file system with how full it is](../images/cards/glances.disks.png)

**Glances: disks.** How full each file system of a host is, one row per mount point. Only signed-in users see this card. Setup: [Glances](integrations/glances.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Glances server | required |

## `ntfy.messages`

![The ntfy messages card: the latest notifications of a topic, each with its time and a marker for important ones](../images/cards/ntfy.messages.png)

**ntfy: messages.** The newest messages of one ntfy topic as plain text. Only signed-in users see this card. Setup: [ntfy](integrations/ntfy.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The ntfy server | required |
| `topic` | The topic name: letters, digits, `_` and `-`, up to 64 characters | required |
| `hours` | How far back to read messages, 1 to 168 hours | 24 |
| `limit` | How many messages to show, 1 to 20 | 10 |

## `gotify.messages`

![The Gotify messages card: the latest notifications, each with its app, its time and a marker for important ones](../images/cards/gotify.messages.png)

**Gotify: messages.** The newest messages of a Gotify server as plain text, from every app or from one. Only signed-in users see this card. Setup: [Gotify](integrations/gotify.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Gotify server | required |
| `appId` | The number of one app, to show only its messages | all apps |
| `limit` | How many messages to show, 1 to 20 | 10 |

## `gatus.endpoints`

![The Gatus endpoints card: every endpoint with an up or down marker and the count of endpoints that are up](../images/cards/gatus.endpoints.png)

**Gatus: endpoints.** The endpoints Gatus monitors as up or down, from the newest result of each. Only signed-in users see this card. Setup: [Gatus](integrations/gatus.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Gatus server | required |
| `show` | All endpoints, or only those that are not up | all |

## `beszel.systems`

![The Beszel systems card: every system with an up, down or paused marker and the count of systems that are up](../images/cards/beszel.systems.png)

**Beszel: systems.** The systems Beszel monitors as up, down or paused. Only signed-in users see this card. Setup: [Beszel](integrations/beszel.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Beszel hub | required |
| `show` | All systems, or only those that are not up | all |

## `healthchecks.checks`

![The Healthchecks checks card: every check with its state and the count of checks that are up](../images/cards/healthchecks.checks.png)

**Healthchecks: checks.** The checks of a Healthchecks project with their state: up, late, down, paused or new. Only signed-in users see this card. Setup: [Healthchecks](integrations/healthchecks.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Healthchecks project | required |
| `show` | All checks, or only those that are late, down or new | all |

## `scrutiny.disks`

![The Scrutiny disks card: one row per disk with its health and temperature](../images/cards/scrutiny.disks.png)

**Scrutiny: disks.** Every disk Scrutiny watches with its SMART health (OK, warning or error) and its temperature, failing disks first. Only signed-in users see this card. Setup: [Scrutiny](integrations/scrutiny.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Scrutiny server | required |

## `tautulli.activity`

![The Tautulli activity card: two streams, each with its cover, title, the app, a progress bar and its state](../images/cards/tautulli.activity.png)

**Tautulli: activity.** What Plex is playing right now, read through Tautulli: the cover, title, the app, a progress bar, playing or paused and when it ends. Only signed-in users see this card. Setup: [Tautulli](integrations/tautulli.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Tautulli server | required |
| `showUsers` | Show who is watching and on which player; turn it on only if everyone who sees the board may know | off |
| `covers` | Show the poster or album cover beside each stream | on |

## `tautulli.history`

![The Tautulli history card: the last things watched, each with how much of it was watched and when](../images/cards/tautulli.history.png)

**Tautulli: history.** What was watched last, newest first, with how much of each was watched and when, each linking to Tautulli. Only signed-in users see this card. Setup: [Tautulli](integrations/tautulli.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Tautulli server | required |
| `limit` | How many items to show, 1 to 25 | 10 |
| `showUsers` | Show who watched each item; turn it on only if everyone who sees the board may know | off |

## `tautulli.recently-added`

![The Tautulli recently added card: a grid of movie and show posters and a square album cover, each with its title and when it was added](../images/cards/tautulli.recently-added.png)

**Tautulli: recently added.** What was added to your Plex server as a grid of covers, each linking to Tautulli. Only signed-in users see this card. Setup: [Tautulli](integrations/tautulli.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Tautulli server | required |
| `kind` | What to show: everything, movies, TV shows or music | everything |
| `limit` | How many items to show, 1 to 24 | 12 |

## `pihole.summary`

![The Pi-hole summary card: today's queries, blocked, cached and forwarded counts, with the share blocked](../images/cards/pihole.summary.png)

**Pi-hole: summary.** Today's DNS queries, how many were blocked, cached and forwarded, the unique domains, the active clients and the size of the blocklist; the Glance style shows the share blocked. Setup: [Pi-hole](integrations/pihole.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Pi-hole server | required |

## `pihole.blocked`

![The Pi-hole blocked card: a ring showing the share of today's queries that were blocked](../images/cards/pihole.blocked.png)

**Pi-hole: blocked.** A ring with the share of today's queries that were blocked, and whether blocking is on. Setup: [Pi-hole](integrations/pihole.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Pi-hole server | required |

## `pihole.activity`

![The Pi-hole activity card: two lines, queries and blocked, over the last 24 hours](../images/cards/pihole.activity.png)

**Pi-hole: activity.** The last 24 hours of queries and blocked queries as small lines. Setup: [Pi-hole](integrations/pihole.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Pi-hole server | required |
| `series` | Queries and blocked, only queries or only blocked | both |

## `adguard.summary`

![The AdGuard Home summary card: the share of blocked queries and the counts of queries, blocked, safe browsing, parental control, safe search and the average time](../images/cards/adguard.summary.png)

**AdGuard Home: summary.** The DNS queries AdGuard Home answered and how many it blocked, replaced by safe browsing, parental control and safe search, and the average time to answer in milliseconds; the compact style shows the share of blocked queries. Setup: [AdGuard Home](integrations/adguard.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The AdGuard Home server | required |

## `adguard.blocked`

![The AdGuard Home blocked card: a ring showing the percentage of blocked queries](../images/cards/adguard.blocked.png)

**AdGuard Home: blocked.** The share of blocked queries as a ring; a warning when protection is off or paused, an error when AdGuard Home is not running. Setup: [AdGuard Home](integrations/adguard.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The AdGuard Home server | required |

## `adguard.activity`

![The AdGuard Home activity card: a chart of the queries and the blocked queries over time](../images/cards/adguard.activity.png)

**AdGuard Home: activity.** The queries and the blocked queries over time as a chart, one point per hour or day depending on AdGuard Home's statistics setting. Setup: [AdGuard Home](integrations/adguard.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The AdGuard Home server | required |
| `series` | Which lines: queries and blocked, queries only, or blocked only | both |

## `technitium.summary`

![The Technitium DNS summary card: the share of blocked queries and the counts of queries, blocked, name not found, server failures, cached and clients](../images/cards/technitium.summary.png)

**Technitium DNS: summary.** The DNS queries Technitium answered in the last 24 hours and how many it blocked, answered "name not found", failed, served from the cache, and how many clients asked; the compact style shows the share of blocked queries. Setup: [Technitium DNS](integrations/technitium.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Technitium DNS server | required |

## `technitium.activity`

![The Technitium DNS activity card: a chart of the queries and the blocked queries hour by hour](../images/cards/technitium.activity.png)

**Technitium DNS: activity.** The queries and the blocked queries of the last 24 hours as a chart, one point per hour. Setup: [Technitium DNS](integrations/technitium.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Technitium DNS server | required |
| `series` | Which lines: queries and blocked, queries only, or blocked only | both |

## `dns.summary`

![The DNS card: the share blocked of a Pi-hole, an AdGuard Home and a Technitium DNS server added up, with a total row and one row per server](../images/cards/dns.summary.png)

**DNS (Pi-hole, AdGuard Home, Technitium).** DNS queries and blocked queries of your Pi-hole, your AdGuard Home and your Technitium DNS added up (Technitium's cover the last 24 hours): the number is the share blocked, with a "Total" row and one row per server (queries · blocked · share blocked). If one server does not answer, its row at the top says so and the other is still shown. Setup: [DNS (Pi-hole, AdGuard Home, Technitium)](integrations/dns.md).

| Option | Meaning | Default |
|---|---|---|
| `pihole` | The Pi-hole server to read, or "Not used" | not used |
| `adguard` | The AdGuard Home server to read, or "Not used" | not used |
| `technitium` | The Technitium DNS server to read, or "Not used" | not used |

At least one of the three must be chosen.

## `unifi.devices`

![The UniFi devices card: the adopted devices, the ones that need attention first, each with its state](../images/cards/unifi.devices.png)

**UniFi: devices.** The adopted devices of your UniFi Network console with their state, the ones that need attention first; the stat is online/total. Only signed-in users see this card (everyone while login is off). Setup: [UniFi Network](integrations/unifi.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The UniFi Network console | required |
| `site` | The site's name or internal reference; empty uses the only site, or the one called `default` | empty |
| `limit` | The most devices to list, from 1 to 50 | 20 |

## `unifi.clients`

![The UniFi clients card: the number of connected clients, wired, wireless and over VPN](../images/cards/unifi.clients.png)

**UniFi: clients.** How many clients are connected: all, wired, wireless and over VPN. Names and addresses are never read. Only signed-in users see this card (everyone while login is off). Setup: [UniFi Network](integrations/unifi.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The UniFi Network console | required |
| `site` | The site's name or internal reference; empty uses the only site, or the one called `default` | empty |

## `unifi.gateway`

![The UniFi gateway card: two rings with the CPU and memory use of the gateway and how long it has been up](../images/cards/unifi.gateway.png)

**UniFi: gateway.** The CPU and memory use of the gateway as two rings and how long it has been up. Only signed-in users see this card (everyone while login is off). Setup: [UniFi Network](integrations/unifi.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The UniFi Network console | required |
| `site` | The site's name or internal reference; empty uses the only site, or the one called `default` | empty |

## `unifi.wan`

![The UniFi WAN card: a chart of the download and upload of the gateway's internet connection](../images/cards/unifi.wan.png)

**UniFi: WAN traffic.** The download and upload speed of the gateway's internet connection in Mbit/s over time; the stat is the current download. The chart starts empty and a restart empties it. Only signed-in users see this card (everyone while login is off). Setup: [UniFi Network](integrations/unifi.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The UniFi Network console | required |
| `site` | The site's name or internal reference; empty uses the only site, or the one called `default` | empty |

## `opnsense.gateways`

![The OPNsense gateways card: each gateway with its delay and packet loss, the ones that need attention first](../images/cards/opnsense.gateways.png)

**OPNsense: gateways.** Each gateway of your OPNsense firewall with its state, delay and packet loss, the ones that need attention first; the stat is online/total. Only signed-in users see this card (everyone while login is off). Setup: [OPNsense](integrations/opnsense.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The OPNsense firewall | required |

## `opnsense.traffic`

![The OPNsense traffic card: a chart of the download and upload of the WAN interface](../images/cards/opnsense.traffic.png)

**OPNsense: traffic.** The download and upload speed of one interface in Mbit/s over time; the stat is the current download. The chart starts empty and a restart empties it. Only signed-in users see this card (everyone while login is off). Setup: [OPNsense](integrations/opnsense.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The OPNsense firewall | required |
| `interface` | The interface's lowercase identifier, up to 32 letters, digits or `_` | `wan` |

## `traefik.overview`

![The Traefik overview card: the number of routers, services and middlewares, and how many have warnings or errors](../images/cards/traefik.overview.png)

**Traefik: overview.** How many routers, services and middlewares Traefik runs, and how many warnings and errors there are; the stat is the number of routers. Only signed-in users see this card (everyone while login is off). Setup: [Traefik](integrations/traefik.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Traefik API | required |

## `traefik.problems`

![The Traefik problems card: the routers and services that are not working, errors first](../images/cards/traefik.problems.png)

**Traefik: problems.** The routers and services that are disabled, have a warning or have servers down, errors first; the stat is how many there are. Error texts can name hosts. Only the first 100 entries of each list are read. Only signed-in users see this card (everyone while login is off). Setup: [Traefik](integrations/traefik.md).

| Option | Meaning | Default |
|---|---|---|
| `connection` | The Traefik API | required |
| `limit` | The most routers and services to list, from 1 to 50 | 10 |
