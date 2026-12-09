Shared fixtures of the `internal/integration` package, read by Go tests and by
the Vitest specs of the web UI. Per-integration fixtures live in each
package's own `testdata/`.

## Sources of the integration fixtures

Handcrafted from each service's official API documentation, with fictional
names; none is a recorded answer of a real server and none holds a secret.

- `qbittorrent/testdata` (M14a1): the qBittorrent WebUI API,
  https://github.com/qbittorrent/qBittorrent/wiki/WebUI-API-(qBittorrent-5.0)
  (read 2026-12): `torrents/info` (fields `name`, `progress`, `state`, `eta`,
  `dlspeed`, ...; the state list including `pausedDL`/`stoppedDL`, `eta`
  8640000 for "none"), `transfer/info` (`dl_info_speed`), `app/version`, and
  the login answers of `auth/login` (`200` and `Fails.` before 5.2, `204`
  or `401` from 5.2, `403` for a banned address, the `SID` and `QBT_SID_<port>`
  cookie names).
