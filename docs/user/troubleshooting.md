# Backup, upgrade and troubleshooting

## Backup
Everything NaviDock keeps is in its data directory (`/data` in Docker, `-data` otherwise). Back up the whole directory, ideally while NaviDock is stopped:

| File | Holds | Secret? |
|---|---|---|
| `config.json` | boards, sections, cards, connections (names, addresses, options), theme, custom CSS | no, but connection addresses and plugin card fields are in it |
| `auth.json` | whether login is on, users, password hashes (Argon2id), single sign-on links | **yes** |
| `sessions.json` | who is signed in: hashes of the session tokens, never the tokens | keep it private; the hashes alone do not sign anyone in |
| `secrets.json` | the keys and tokens of your connections | **yes** (plain values, readable only by NaviDock) |
| `background` | the uploaded [background picture](themes.md#background-picture) | no, but anyone who can see the dashboard sees it |
| `plugins/` | installed plugins and their previous versions | no |
| `config.json.bak`, `config.v<N>.bak` | the previous save and copies kept by upgrades | like `config.json` |

Keep backups of the secret files as private as the services their keys open. An **Export config** download (see [Import and export](dashboards.md#import-and-export)) is a handy copy of the dashboard, but not a backup: it has no users, no keys and no plugins.

To restore, stop NaviDock, put the files back into the data directory (owned by the user NaviDock runs as, `65532` in Docker by default) and start it again.

## Upgrading
- **Docker:** pull the new image and recreate the container (`docker compose pull && docker compose up -d`). With the `1` tag you get every 1.x release (see [Image tags](install.md#image-tags)).
- **Binary:** stop NaviDock, replace the binary (check it against `SHA256SUMS`), start it again.

Upgrades need no manual step. When a new version changes the format of `config.json`, NaviDock upgrades the file at start-up and keeps the old one as `config.v<N>.bak` (`N` = the old format version). Back up the data directory before a big upgrade anyway.

**There is no downgrade across format versions:** an older NaviDock refuses to start with a `config.json` written by a newer one. To go back, stop NaviDock, restore the matching `config.v<N>.bak` (or your backup) as `config.json`, and start the older version; changes made since the upgrade are lost.

## Locked out
Stop NaviDock and run `navidock -reset-auth` (Docker: `docker run --rm -v <data>:/data ghcr.io/juanfranem/navidock:1 -reset-auth`, with the same volume or folder). It turns login off, keeps the users and signs everyone out. To also forget every user and password, delete `auth.json` from the data directory instead; turning login on then creates a new first admin. Password sign-in keeps working when a single sign-on provider is down. See [Login](login.md).

## Broken custom CSS
Open the dashboard with `?safe` at the end of the address (`http://navidock.home.lan:8080/?safe`): your custom CSS is turned off while you fix or remove it in **Settings** → **CSS**. See [Themes](themes.md#broken-custom-css).

## A plugin gets in the way
Start NaviDock with `-no-plugins` (or `NAVIDOCK_NO_PLUGINS=1`), remove or roll back the plugin in **Settings** → **Plugins**, then restart without the flag. See [Plugins](plugins.md#when-a-plugin-causes-trouble).

## Reading the logs
NaviDock writes its log to standard error, one line per event with its details as `key=value` pairs: start-up (`msg="navidock listening" addr=… version=…`), refused host names, plugins that did not load, actions on Home Assistant and Unraid cards with who did them, user changes, and errors. Keys and passwords are never logged.

- Docker: `docker logs navidock` (Unraid: the container's **Logs** button).
- systemd: `journalctl -u navidock`.
- Plain binary: the terminal it runs in.

Common messages:
- `request refused: host not allowed (set NAVIDOCK_ALLOWED_HOSTS)`: add the name you open NaviDock by to `NAVIDOCK_ALLOWED_HOSTS` (see [Host names](login.md#host-names)).
- `cannot load auth state` or `cannot load config` with `cannot write data dir` or `permission denied`: the data directory is not writable by the user NaviDock runs as (see [Data volume and user](install.md#data-volume-and-user)).
- `cannot load config` otherwise: `config.json` is damaged or was written by a newer version (see [Upgrading](#upgrading)); restore `config.json.bak` or a backup.
- A card says "Key missing — set it in Connections": type the connection's key again in **Settings** → **Connections** (see [Connections and secrets](integrations.md#connections-and-secrets)).

## Reporting a bug
Open an issue with the [bug report template](https://github.com/juanfranem/navidock/issues/new/choose). Include the NaviDock version (the dashboard footer shows it), how you run it (Docker, Unraid, binary), what you did and what happened, and the relevant log lines. Remove addresses, user names and anything secret from logs and screenshots first. Security problems go privately, as described in [SECURITY.md](https://github.com/juanfranem/navidock/blob/main/SECURITY.md).
