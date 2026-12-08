# NaviDock

A lightweight, self-hosted dashboard for your homelab: shortcuts, *arr apps, Jellyfin, Home Assistant, Frigate cameras, Unraid, weather, news and more — all configurable from the web UI.

> 🚧 Early development. See the [roadmap](docs/ROADMAP.md).

Inspired by Heimdall, Homarr, Dashy and Glance.

## Data & permissions
NaviDock keeps its configuration in one file, `config.json`, inside the data directory (`-data` flag or `NAVIDOCK_DATA_DIR`; `/data` in the Docker image, `./data` otherwise). Each save keeps the previous version as `config.json.bak` (one level of undo, not a backup).

The Docker image runs as the non-root user `65532`. If you mount a host folder owned by another user (on Unraid, shares are owned by `99:100`), either run the container with `--user 99:100` or give the folder to `65532` (`chown -R 65532:65532 <folder>`). NaviDock refuses to start if it cannot write its data directory.

Installed plugins live in `plugins/` inside the data directory (never in `config.json`). Each one is re-checked at start-up; one that fails is left out and its cards show an error. If a plugin gets in the way, start with `-no-plugins` (or `NAVIDOCK_NO_PLUGINS=1`): only the built-in integrations load and nothing in `plugins/` changes at start-up (you can still remove the plugin; changes load at the next start without the flag). Installing or updating a plugin needs a signed-in user (or one named by your trusted proxy) and outbound HTTPS to `api.github.com`, `github.com` and `*.githubusercontent.com`; a dashboard that already has its plugins never contacts GitHub.

## Integrations
Integration cards show live data; add them in edit mode with **+ Add card**.

- **News**: the newest items of up to 10 RSS 2.0 or Atom 1.0 feeds, merged and sorted by date, as plain-text links. The compact "Glance" style shows how many arrived in the last 24 hours. Feeds on your own network work too; a public feed that redirects into your network is refused.
- **AEMET forecast**: the 7-day forecast of a Spanish municipality (sky, min/max, chance of rain) from [AEMET OpenData](https://opendata.aemet.es); the compact style shows today's maximum. Add an "AEMET OpenData account" in **Connections** with your free API key (keys expire every 3 months), then a card with the 5-digit INE municipality code (e.g. 28079 for Madrid).
- **Home Assistant entities**: up to 20 entities of your Home Assistant with their icon, name and state (words such as "Closed" or "Detected" in your language, numbers in your locale with their unit), refreshed about every 15 seconds while the board is open; read-only, nothing can be switched yet. Add a "Home Assistant" connection in **Connections** with its address (e.g. `http://homeassistant.local:8123`; a sub-path behind a reverse proxy works) and a long-lived access token from your Home Assistant profile → Security. Use a dedicated Home Assistant user: the token can do anything that user can. Type the entity ids on the card (e.g. `sensor.living_room_temperature`, listed in Settings → Entities). The compact style shows the first numeric entity, or the first row.
- **Frigate events**: the latest detections of your Frigate NVR in the last 24 hours: what was seen (person, car… in your language), on which camera and in which zones, and when, with a small thumbnail of each event; the compact style shows how many events there were in the last 24 hours. Add a "Frigate" connection in **Connections** with its address: port 5000 (e.g. `http://frigate.local:5000`) needs no login but gives full access to Frigate, so keep it inside your home network; for port 8971 or a proxy that checks a token, also paste a bearer token of a Frigate user with the viewer role (Frigate login tokens expire after `auth.session_length`, 24 hours by default). Optionally limit the card to some cameras and objects (e.g. `front_door`, `person`). Needs Frigate 0.14 or newer. Guests never see these cards: they show "Sign in to see this card".
- **Frigate camera**: the latest snapshot of one Frigate camera (its name as in Frigate's config, e.g. `front_door`), refreshed every 10 seconds while the page is open. Uses the same "Frigate" connection. Images are fetched by NaviDock and served from its own address, so your browser never needs to reach Frigate; only JPEG, PNG and WebP images up to 2 MiB are shown. Like Frigate events, cameras are only shown to signed-in users (everyone while login is off).
- **Jellyfin: recently added**: the newest movies, episodes or music albums of your Jellyfin server, with when they were added, each linking to the item in Jellyfin's web client. Add a "Jellyfin server" in **Connections** with the address you open Jellyfin at (a sub-path such as `/jellyfin` behind a reverse proxy works) and an API key from Jellyfin's Dashboard → API Keys; NaviDock only reads. The card shows the whole server's items, not one user's.
- **Jellyfin: now playing**: what your Jellyfin server is playing right now — title, the app it plays on, a progress bar, playing or paused and when it ends — refreshed about every 30 seconds while the board is open. User and device names are hidden unless you turn on "Show user and device names" (only if everyone who sees the board may know who watches what). The compact style shows the number of streams. Uses the same "Jellyfin server" connection.
- **Jellyfin: libraries**: how much each of your Jellyfin libraries holds — movies, shows, music albums, books… — under the names you gave them, with numbers written the way your language writes them. Counts the whole server, refreshed every 30 minutes. Uses the same "Jellyfin server" connection.
- **Sonarr: queue** / **Sonarr: calendar** / **Sonarr: health**: the episodes being downloaded (progress bar, downloading/paused/queued/warning/error/done, when it ends; the compact style shows how many items are queued, refreshed about every 30 seconds), the monitored episodes airing in the next 1–30 days (default 7) soonest first, and the problems Sonarr reports with a marker for notice, warning or error (the compact style counts warnings and errors). Each links to the series page in Sonarr. Add a "Sonarr server" in **Connections** with the address you open Sonarr at (including its URL Base, if you set one) and the API key from Sonarr's Settings → General → Security; NaviDock only reads.
- **Radarr: queue** / **Radarr: calendar** / **Radarr: health** and **Lidarr: queue** / **Lidarr: calendar** / **Lidarr: health**: the same three cards for movies and music. The Radarr calendar lists the monitored movies coming out in the next 1–30 days, once each at its first release date; its "Release" option picks which dates count (any, in cinemas, digital or physical). The Lidarr calendar lists the monitored albums with their artist. Radarr items link to the movie page, Lidarr items to the artist page. Add a "Radarr server" or "Lidarr server" in **Connections** the same way as for Sonarr.
- **Prowlarr: health** / **Prowlarr: indexers**: the problems Prowlarr reports with a marker for notice, warning or error (the compact style counts warnings and errors), and how many indexers are enabled and how many of them Prowlarr has paused after failures. Add a "Prowlarr server" in **Connections** with the address you open Prowlarr at (including its URL Base, if you set one) and the API key from Prowlarr's Settings → General → Security; NaviDock only reads.
- **Bazarr: health** / **Bazarr: wanted**: the problems Bazarr reports (as warnings; the compact style counts them), and how many episodes and movies still miss subtitles plus how many subtitle providers are paused, each linking to its page in Bazarr. Add a "Bazarr server" in **Connections** with the address you open Bazarr at (including its Base URL, if you set one) and the API key from Bazarr's Settings → General → Security; NaviDock only reads.
- **Unraid: array**: the array's state and used space, then every parity, data and cache disk with its state, used space and temperature (sizes and states in your language); the compact style shows the array's used %. Needs Unraid 7.2 or later (or the Unraid Connect plugin). Add an "Unraid server" in **Connections** with the address your browser ends at when you open Unraid (e.g. the `*.myunraid.net` one if `http://tower` redirects there) and an API key. Create a read-only key in the Unraid terminal with `unraid-api apikey --create --name navidock --permissions "ARRAY:READ_ANY,DISK:READ_ANY,DOCKER:READ_ANY,VMS:READ_ANY,INFO:READ_ANY"` (or in Settings → Management Access → API Keys); NaviDock only sends read queries but does not check the key's rights.
- **Unraid: Docker containers** / **Unraid: virtual machines**: every container or VM with its state (sorted by name), and a link to each container's web UI when its template has one (`[IP]`/`[PORT:n]` placeholders are filled with the address of the Unraid connection; anything that is not a plain http(s) link is left out); the compact style shows running/total. Same "Unraid server" connection and key as the array card; with VMs (or Docker) turned off the card shows the service as stopped.
- **YouTube**: the newest videos of up to 50 channels or playlists, from YouTube's public feeds (no account or key), as plain-text links with the channel name and time; Shorts are hidden unless you untick "Hide Shorts". The compact style shows how many videos arrived in the last 24 hours. List channel IDs (copy one from the channel page: description → "Share channel" → "Copy channel ID"), `youtube.com/channel/…` or playlist addresses; @handles are not accepted. "Import from Google Takeout" fills the list from the `subscriptions.csv` of your Google Takeout export (read in your browser; only the channel IDs are kept, up to 50 per card).

## Login
Login is off by default: anyone who can reach NaviDock can view and change the dashboard. Turn it on in **Edit → Users & login**, which creates the first admin; you can also let guests view the dashboard without signing in (editing always needs a sign-in). Change your password from the menu with your name. Any signed-in user can add and remove users and set a new password for someone who forgot theirs, in the same dialog (there are no roles: every user can do everything). Users, password hashes (Argon2id) and sessions live in `auth.json` and `sessions.json` in the data directory, never in `config.json`, so exporting the dashboard never includes them. After 5 failed logins in 15 minutes an IP address must wait 15 minutes.

- **Locked out?** Stop NaviDock and run `navidock -reset-auth` (Docker: `docker run --rm -v <data>:/data <image> -reset-auth`). It turns login off, keeps the users and signs everyone out. To also forget every user and password, delete `auth.json` from the data directory instead; turning login on then creates a new first admin.
- **Behind an HTTPS reverse proxy**, set `NAVIDOCK_SECURE_COOKIES=true` (or `-secure-cookies`) so the session cookie is only sent over HTTPS. Direct HTTPS connections get it automatically.

### Sign-in through your reverse proxy
If your reverse proxy already signs people in (Authelia, Authentik, oauth2-proxy…) and passes the user name in a header, NaviDock can trust it:

```sh
NAVIDOCK_TRUSTED_PROXIES=172.18.0.2        # your proxy's IP or CIDR, comma-separated (or -trusted-proxies)
NAVIDOCK_AUTH_HEADER=Remote-User           # the header with the signed-in user (or -auth-header)
```

- The header is believed **only** from the listed proxy addresses. **NaviDock's port must not be reachable except through the proxy**; otherwise anyone could send the header themselves. With Docker, do not publish NaviDock's port, and list the proxy container's own IP, not the Docker network: connections to a published port can appear to come from the network's gateway. `0.0.0.0/0` and `::/0` are refused.
- **The proxy must set or remove the header on every route to NaviDock**, including routes it lets through without signing in (for example Authelia `bypass` rules). A proxy that only adds the header would pass on a value the visitor sent. With nginx, `proxy_set_header Remote-User $user;` replaces whatever the visitor sent. NaviDock ignores the header when it arrives more than once.
- With login on, a user named by the header can view and edit without a NaviDock account or password, including the login settings and the users list. Every user your proxy lets through therefore has full access to NaviDock, and can add NaviDock users whose passwords also work without the proxy. Adding, removing and resetting users is written to the log with who did it. Requests through the proxy without the header still need a NaviDock sign-in.
- With login off, the header changes nothing: everyone can view and edit.
- `NAVIDOCK_TRUSTED_PROXIES` alone (without the header) only makes NaviDock use `X-Forwarded-For` and `X-Forwarded-Proto` from the proxy, so failed-login limits apply to the real visitor and the session cookie is marked secure behind HTTPS. Without it, every visitor behind the proxy shares the proxy's address for those limits.
- These settings are deliberately not editable from the web panel.

### Single sign-on (OIDC)
NaviDock can sign people in through an OpenID Connect provider (Authentik, Keycloak, Authelia, Google…). Create a **confidential** client (with a client secret) at the provider, register this redirect URL exactly, and set:

```sh
NAVIDOCK_OIDC_ISSUER=https://auth.example.lan/application/o/navidock/   # the provider's issuer URL (or -oidc-issuer)
NAVIDOCK_OIDC_CLIENT_ID=navidock                                        # (or -oidc-client-id)
NAVIDOCK_OIDC_CLIENT_SECRET_FILE=/run/secrets/navidock_oidc             # file with the secret (or -oidc-client-secret-file)
# NAVIDOCK_OIDC_CLIENT_SECRET=...                                       # or the secret itself, if you cannot use a file
NAVIDOCK_OIDC_REDIRECT_URL=https://dash.example.lan/api/auth/oidc/callback  # register this at the provider (or -oidc-redirect-url)
NAVIDOCK_OIDC_NAME=Authentik                                            # button label, "Sign in with Authentik" (default "SSO")
```

- Set all four of issuer, client id, secret and redirect URL, or none (single sign-on off). A partial set, an `http://` issuer or redirect URL (only `localhost` and loopback addresses may use http), or a redirect URL not ending in `/api/auth/oidc/callback` stops NaviDock at start-up with a message naming the setting. The secret file is read once at start-up; a trailing newline is ignored. The secret is never logged, stored in the data directory or sent to the browser.
- **Authentik:** create an OAuth2/OpenID provider (confidential client, redirect URI as above) and an application for it; the issuer is `https://<authentik>/application/o/<application slug>/`.
- **Keycloak:** create an OpenID Connect client with *Client authentication* on and the redirect URI as above; the issuer is `https://<keycloak>/realms/<realm>`.
- **Linking an account:** single sign-on needs login on. Each user signs in once with their password, opens the menu with their name and chooses **Link single sign-on**; after signing in at the provider, their NaviDock account is linked to that provider account. From then on **Sign in with …** on the sign-in page signs them in. A provider account that is not linked is refused: nobody gets in without a NaviDock account. **Unlink single sign-on** in the same menu removes the link and signs that user out everywhere else. In **Edit → Users & login** everyone can see which users are linked, and any signed-in user can unlink another user (which signs that user out everywhere), as with password resets; a password reset by another user and deleting the user also remove the link. Each address may start about 10 single sign-on attempts per minute.
- Signing in through the provider gives an ordinary NaviDock session (signing out ends only the NaviDock session). Disabling someone at the provider takes effect at their next sign-in. To lock them out at once, unlink them in **Users & login** (this ends all their sessions), reset their password, or delete them.
- **Recovery:** password sign-in always keeps working, so a provider outage never locks you out, and `-reset-auth` works as above. NaviDock contacts the provider only when someone uses single sign-on, not at start-up. Keep NaviDock's and the provider's clocks in sync: ID tokens are checked against their expiry time.
- The provider is reached with the same rules as integrations (private LAN addresses allowed; link-local and cloud metadata addresses refused). These settings are deliberately not editable from the web panel.

## Host names
NaviDock only answers requests addressed to `localhost`, an IP address, or a host name you allow. This blocks DNS-rebinding attacks from other websites. If you open NaviDock by name (for example `navidock.home.lan` or your reverse-proxy domain), list it once:

```sh
NAVIDOCK_ALLOWED_HOSTS=navidock.home.lan,dash.example.com   # or -allowed-hosts
```

Behind a reverse proxy, NaviDock sees the `Host` the proxy sends: with nginx, use `proxy_set_header Host $host;` (or allow the upstream name). Refused names are logged.

## Status checks
A link card can show whether its service is online. The NaviDock server (not your browser) checks the card's saved URL with a `HEAD` request, at most every 30 s per card, and only while a dashboard showing that card is open. It never follows redirects, never reads the response body, verifies TLS certificates (each card can opt out for self-signed certificates), and refuses link-local and cloud-metadata addresses such as `169.254.169.254` (also through NAT64). Upgrading from a config written before this feature keeps a copy of the old file as `config.v1.bak`.

## Icons and privacy
A card icon given as a web address (`https://…`) is downloaded by each visitor's browser straight from that site, so that site sees the visitor's IP address. To avoid this, turn off **Edit → Dashboard settings → Load icons from other sites**: those cards then show the first letter of their label instead, and no request is made. Every page is also served with a strict Content-Security-Policy (only NaviDock's own scripts run; images may come from any `http`/`https` site so icons keep working).

## License
[MIT](LICENSE)
