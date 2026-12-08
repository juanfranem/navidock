# NaviDock user guide

Everything a self-hoster needs to install, set up, use, back up and upgrade NaviDock. Start with [Install](install.md), then read the pages you need.

| Page | What it covers |
|---|---|
| [Tour](tour.md) | What NaviDock looks like: the board, phone and tablet, editing, connections, themes, login and plugins |
| [Install](install.md) | Docker, Docker Compose, Unraid, the plain binary (with a systemd unit), building from source, checking the version |
| [Configuration](configuration.md) | Every command-line flag and `NAVIDOCK_*` variable, the data directory, and the settings that live in the web UI instead |
| [Dashboards](dashboards.md) | Boards, sections, link cards and status checks, edit mode, card styles, icons and privacy, import and export |
| [Example dashboards](examples.md) | Three boards to import and make your own (media, home, server), each with a picture and what to fill in |
| [Themes](themes.md) | Changing the colours, creating, publishing and importing a theme, custom CSS |
| [Card gallery](cards.md) | Every card type with a picture, what it is for and its options |
| [Integrations](integrations.md) | Connections and secrets, and one page per integration (`integrations/`): its cards, how to connect it, which key permissions it needs, its options, how often it refreshes and what guests see |
| [Login](login.md) | Turning login on, guests, users, sign-in through your reverse proxy, single sign-on (OIDC), allowed host names |
| [Plugins](plugins.md) | Installing plugins from GitHub, reading the preview, plugin connections and secrets, updates, rollback, removal and recovery |
| [Writing plugins](../plugins/README.md) | For plugin authors: the guide, the [reference](../plugins/reference.md) and [examples](../plugins/examples/README.md) |
| [Troubleshooting](troubleshooting.md) | Backup, upgrading, recovering from a lock-out or broken CSS or plugin, logs, reporting a bug |

Contributors: [architecture and stack](../about/architecture.md), [how it works](../about/how-it-works.md), the [HTTP API](../about/api.md), the [roadmap](../ROADMAP.md), the [architecture decisions](../adr/README.md) and [CONTRIBUTING](https://github.com/juanfranem/navidock/blob/main/CONTRIBUTING.md).
