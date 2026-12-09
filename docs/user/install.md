# Install

NaviDock is one program: a small web server with the dashboard built in. It runs as a Docker container (the usual way, also on Unraid and a Raspberry Pi) or as a plain binary. It needs no database: everything it keeps is in one data directory (see [Data directory](configuration.md#data-directory)).

- [Requirements](#requirements)
- [Docker](#docker)
- [Docker Compose](#docker-compose)
- [Unraid](#unraid)
- [Plain binary](#plain-binary)
- [Building from source](#building-from-source)
- [Checking the version](#checking-the-version)

After installing, open `http://<your server>:8080`. **Login is off at first: anyone who can reach NaviDock can view and change the dashboard.** Turn it on before exposing NaviDock beyond your home network (see [Login](login.md)), and list the host names you open it by (see [Host names](login.md#host-names)).

## Requirements
Any 64-bit or 32-bit ARM board (Raspberry Pi 3 or newer), x86-64 machine or NAS that runs Docker, or Linux, macOS or Windows for the binary. Measured for 1.0 (budgets in brackets):

| What | Size |
|---|---|
| Memory when idle, empty dashboard | about 6 MB (< 50 MB) |
| Memory when idle, the 17-card board of the screenshots | about 6 MB (< 50 MB) |
| JavaScript the browser loads first (gzip) | 64 kB (< 150 kB) |
| Binary | 9.6 MB (linux/arm64) to 10.7 MB (windows/amd64) |
| Docker image, compressed | 4.5 MB (arm64), 4.8 MB (arm/v7), 4.9 MB (amd64) |

Memory grows with the number of integration cards being polled and the size of their data; it stays far below the budget on a typical homelab board.

## Docker

```sh
docker run -d --name navidock \
  -p 8080:8080 \
  -v navidock-data:/data \
  --restart unless-stopped \
  ghcr.io/juanfranem/navidock:1
```

### Image tags
The image is `ghcr.io/juanfranem/navidock`. Pick how far it may move on its own:

| Tag | Follows | Use it when |
|---|---|---|
| `1` (recommended) | every 1.x.y release | you want fixes and new features, never a breaking change |
| `1.0` | every 1.0.x release | you want fixes only |
| `1.0.0` (exact) | nothing | you upgrade by hand |
| `latest` | the newest stable release, including future major versions | you accept breaking changes |

Pre-releases (`1.1.0-rc.1`) only get their exact tag. There are no `edge` or per-commit tags.

### Platforms
The image runs on `linux/amd64`, `linux/arm64` (Raspberry Pi 4/5 with a 64-bit OS) and `linux/arm/v7` (32-bit Raspberry Pi OS); Docker pulls the right one. The registry page also lists an `unknown/unknown` platform per release: those are the build attestations (provenance and SBOM), not an image to run.

### Data volume and user
- Mount a volume or a host folder at `/data`. It holds the dashboard, users, sessions, connection secrets and plugins; keep it (see [Backup](troubleshooting.md#backup)).
- The container runs as the non-root user `65532`. If you mount a host folder owned by another user (on Unraid, shares are owned by `99:100`), either run the container with `--user 99:100` or give the folder to `65532` (`chown -R 65532:65532 <folder>`). NaviDock refuses to start if it cannot write its data directory.

### Port
NaviDock listens on port `8080` inside the container. To publish it elsewhere, change only the host side (`-p 3000:8080`). To change the port inside the container, set `NAVIDOCK_ADDR` (for example `-e NAVIDOCK_ADDR=:9000`), not the `-addr` flag: the image's healthcheck reads the variable too.

### Healthcheck
The image has a built-in healthcheck (`navidock -healthcheck` every 30 s), so `docker ps` shows the container as `healthy` once the server answers.

## Docker Compose

```yaml
services:
  navidock:
    image: ghcr.io/juanfranem/navidock:1
    container_name: navidock
    restart: unless-stopped
    ports:
      - "8080:8080"
    volumes:
      - navidock-data:/data
    environment:
      NAVIDOCK_ALLOWED_HOSTS: navidock.home.lan   # the names you open NaviDock by
      # NAVIDOCK_SECURE_COOKIES: "true"          # behind an HTTPS reverse proxy

volumes:
  navidock-data:
```

Run `docker compose up -d`; upgrade with `docker compose pull && docker compose up -d`. A named volume is owned by the container's user automatically; to use a host folder instead (`./navidock-data:/data`), create it first and either `chown -R 65532:65532 ./navidock-data` or add `user: "<uid>:<gid>"` of the folder's owner. Every setting is listed in [Configuration](configuration.md).

## Unraid
Once NaviDock is listed in Community Applications, search for **NaviDock** in the **Apps** tab and choose **Install**. The template fills in everything below; set the host port and, under **Allowed host names**, the names you open NaviDock by. The advanced settings (secure cookies, trusted proxies, auth header) are for a reverse proxy: otherwise leave them empty (secure cookies `false`). Removing the container keeps `/mnt/user/appdata/navidock`.

The template lives in this repository ([`templates/navidock.xml`](https://github.com/juanfranem/navidock/blob/main/templates/navidock.xml)). To add the container by hand instead, in the **Docker** tab choose **Add Container** and fill in:

| Field | Value |
|---|---|
| Name | `navidock` |
| Repository | `ghcr.io/juanfranem/navidock:1` |
| Network Type | `bridge` |
| Extra Parameters | `--user 99:100` (Unraid shares are owned by `99:100`) |
| WebUI | `http://[IP]:[PORT:8080]/` |
| Port (Add another Path, Port, Variable…) | container port `8080`, host port of your choice |
| Path | container path `/data`, host path `/mnt/user/appdata/navidock` |
| Variable (optional) | `NAVIDOCK_ALLOWED_HOSTS` = the names you open NaviDock by, e.g. `tower.local,navidock.home.lan` |

Apply; Unraid pulls the image and starts it. To show your Unraid server on the dashboard, see [Unraid](integrations/unraid.md).

## Plain binary
Each release has binaries for Linux (`amd64`, `arm64`, `armv7`), macOS (`amd64`, `arm64`) and Windows (`amd64`), named `navidock-<version>-<os>-<arch>` (`.exe` on Windows), plus a `SHA256SUMS` file.

1. Download the binary for your system and `SHA256SUMS` from the [releases page](https://github.com/juanfranem/navidock/releases).
2. Check it: `sha256sum --ignore-missing -c SHA256SUMS` (macOS: `shasum -a 256 --ignore-missing -c SHA256SUMS`) must print `OK` for your file.
3. Make it executable and run it: `chmod +x navidock-* && ./navidock-1.0.0-linux-amd64 -data /var/lib/navidock`.

Without `-data`, the data directory is `./data` next to where you start it. On macOS the binaries are not notarized: remove the download quarantine once with `xattr -d com.apple.quarantine navidock-*`.

### Running as a systemd service
Install the binary as `/usr/local/bin/navidock`, then create `/etc/systemd/system/navidock.service`:

```ini
[Unit]
Description=NaviDock dashboard
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/navidock -data /var/lib/navidock
Environment=NAVIDOCK_ADDR=:8080
DynamicUser=yes
StateDirectory=navidock
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

`DynamicUser` runs NaviDock as an unprivileged user and `StateDirectory` creates `/var/lib/navidock` writable by it. Start it with `systemctl daemon-reload && systemctl enable --now navidock`; read its log with `journalctl -u navidock`.

## Building from source
You need Go (the version in `go.mod`) and Node.js 22:

```sh
git clone https://github.com/juanfranem/navidock.git
cd navidock
make build            # builds the web UI, then bin/navidock
./bin/navidock -data ./data
```

Without `make` (Windows): `cd web && npm ci && npm run build`, then `go build -o bin/navidock ./cmd/navidock` from the repository root. `make docker` builds the image locally. A build from source reports its version as `dev` (`make build` embeds `dev-<commit>`, or the release version when building a clean release tag).

## Checking the version
The footer of the dashboard shows "Server online · version …". On the command line, `navidock -version` (Docker: `docker run --rm ghcr.io/juanfranem/navidock:1 -version`) prints it and exits: `1.2.3` for a release, `dev-<commit>` for other builds.
