# NaviDock

A lightweight, self-hosted dashboard for your homelab: shortcuts, *arr apps, Jellyfin, Home Assistant, Frigate cameras, Unraid, weather, news and more — all configurable from the web UI.

> 🚧 Early development. See the [roadmap](docs/ROADMAP.md).

Inspired by Heimdall, Homarr, Dashy and Glance.

## Data & permissions
NaviDock keeps its configuration in one file, `config.json`, inside the data directory (`-data` flag or `NAVIDOCK_DATA_DIR`; `/data` in the Docker image, `./data` otherwise). Each save keeps the previous version as `config.json.bak` (one level of undo, not a backup).

The Docker image runs as the non-root user `65532`. If you mount a host folder owned by another user (on Unraid, shares are owned by `99:100`), either run the container with `--user 99:100` or give the folder to `65532` (`chown -R 65532:65532 <folder>`). NaviDock refuses to start if it cannot write its data directory.

Until authentication arrives, anyone who can reach NaviDock can change the dashboard: on a shared network, put it behind your reverse proxy's authentication.

## Host names
NaviDock only answers requests addressed to `localhost`, an IP address, or a host name you allow. This blocks DNS-rebinding attacks from other websites. If you open NaviDock by name (for example `navidock.home.lan` or your reverse-proxy domain), list it once:

```sh
NAVIDOCK_ALLOWED_HOSTS=navidock.home.lan,dash.example.com   # or -allowed-hosts
```

Behind a reverse proxy, NaviDock sees the `Host` the proxy sends: with nginx, use `proxy_set_header Host $host;` (or allow the upstream name). Refused names are logged.

## License
[MIT](LICENSE)
