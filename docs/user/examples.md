# Example dashboards

Three ready-made boards you can import and make your own: one for a media server, one for a smart home and one for a home server. Each is a JSON file with the cards already laid out and the connections already named; you only fill in the address and key of each service.

**Importing replaces your whole dashboard.** Use **Export config** first if you want to keep what you have (see [Import and export](dashboards.md#import-and-export)). Sign in first if login is on.

The pictures show each board with made-up values, as it looks once the connections work. Right after importing, its integration cards say "Key missing — set it in Connections" or that the service cannot be reached, until you do the last step below (the clock and the Open-Meteo forecast need no key and work right away).

Every address in the files is a placeholder of the form `http://jellyfin.example.lan:8096`, and the files hold no keys. You replace the addresses and type the keys in the steps below.

## Media

![The Media example: now playing and recently added in Jellyfin, library counts, health of Sonarr, Radarr and Lidarr, download queues, upcoming releases and links to each app](../images/examples/media.png)

A board for a Jellyfin library fed by Sonarr, Radarr and Lidarr:

- **Watching**: what is playing and what was added lately ([Jellyfin](integrations/jellyfin.md)).
- **Library**: Jellyfin library counts, subtitles still wanted ([Bazarr](integrations/bazarr.md)) and indexer counts ([Prowlarr](integrations/prowlarr.md)).
- **Health**: warnings of [Sonarr](integrations/sonarr.md), [Radarr](integrations/radarr.md) and [Lidarr](integrations/lidarr.md).
- **Downloading** and **Coming up**: the download queue and the calendar of the same three apps.
- **Open**: links to the six apps, with a status dot each.

Download: [media.json](https://raw.githubusercontent.com/juanfranem/navidock/main/examples/dashboards/media.json) (open it and save the page as a file).

1. Open **Settings** → **General**, choose **Import config**, pick `media.json` and confirm **Replace dashboard**.
2. Open **Settings** → **Connections**. There are six: Jellyfin, Sonarr, Radarr, Lidarr, Prowlarr and Bazarr.
3. In each, replace the address with the one you open that app at, and type its API key (Jellyfin: Dashboard → API Keys; the others: Settings → General → Security, in Bazarr too). Use **Test** to check it, then save.
4. Change the addresses of the links in **Open** the same way: in edit mode, click a card to edit it. Delete the apps you do not run.

## Home

![The Home example: a clock, a weather forecast, Home Assistant rooms, lights and doors, a note, two Frigate cameras, recent detections and links](../images/examples/home.png)

A board for a house with Home Assistant and Frigate:

- **Now**: a clock and a five-day forecast for Madrid ([Open-Meteo](integrations/openmeteo.md), no key).
- **Rooms** and **Doors and locks**: temperatures, lights, doors and a lock from [Home Assistant](integrations/homeassistant.md).
- **Cameras** and **Recent detections**: two live snapshots and the latest detections from [Frigate](integrations/frigate.md).
- A note, and links to Home Assistant, Frigate, the router and the printer.

Download: [home.json](https://raw.githubusercontent.com/juanfranem/navidock/main/examples/dashboards/home.json) (open it and save the page as a file).

1. Open **Settings** → **General**, choose **Import config**, pick `home.json` and confirm **Replace dashboard**.
2. Open **Settings** → **Connections**. There are two: Home Assistant and Frigate.
3. Replace each address. For Home Assistant, type a long-lived access token (profile → Security). Frigate on port 5000 needs no key; for port 8971 or a proxy, type a token. Use **Test**, then save.
4. The entity ids (`sensor.living_room_temperature`, `light.kitchen`…) and the camera names (`front_yard`, `back_garden`) are examples: click each card and replace them with yours (Home Assistant: Developer tools → States). The forecast is for Madrid: change its coordinates.

## Server

![The Server example: a clock and a maintenance note, the Unraid array, Docker containers and virtual machines, links to the services of the network and a news feed](../images/examples/server.png)

A board for an Unraid server:

- **Array**, **Containers** and **Virtual machines**: disks with their usage and temperature, and the state of each container and VM ([Unraid](integrations/unraid.md)).
- **Services**: eight links with a status dot, to see at a glance which of your services answer.
- A clock, a maintenance note and a [news feed](integrations/news.md).

Download: [server.json](https://raw.githubusercontent.com/juanfranem/navidock/main/examples/dashboards/server.json) (open it and save the page as a file).

1. Open **Settings** → **General**, choose **Import config**, pick `server.json` and confirm **Replace dashboard**.
2. Open **Settings** → **Connections**: there is one, Tower (Unraid).
3. Replace the address with the one your browser ends at when you open Unraid, and type an API key. Use **Test**, then save.
4. Change the addresses of the links in **Services**, and the feed in the news card (`https://news.example.com/unraid/feed.xml` is a placeholder), to your own. Delete what you do not use.

## Make your own

The files are the same format as an export, so you can start from one and change it in edit mode, then **Export config** to keep it. The project's tests check them against the current schema, so they keep importing after an upgrade. How to add and arrange cards: [Dashboards](dashboards.md); every card type: [Card gallery](cards.md).
