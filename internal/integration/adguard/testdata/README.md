# AdGuard Home fixtures

Handcrafted from the official AdGuard Home OpenAPI description
(`openapi/openapi.yaml` in https://github.com/AdguardTeam/AdGuardHome): schemas
`ServerStatus` and `Stats`, and the HTTP Basic scheme its README describes; the
order of the arrays (oldest first, the last entry is the current hour or day)
comes from `internal/stats/unit.go`. Fictional numbers and addresses.

- `status.json`: GET /control/status, protection on and running.
- `status-disabled.json`: protection switched off.
- `status-paused.json`: protection off for a while (`protection_disabled_duration` in ms).
- `status-not-running.json`: `running` is false.
- `stats-hours.json`: GET /control/stats with 24 hourly entries; it also holds
  top clients and domains, which the integration must never read.
- `stats-days.json`: the same with 30 daily entries.
- `stats-partial.json`: some numbers missing, null or negative.
- `stats-uneven.json`: arrays of different lengths.
