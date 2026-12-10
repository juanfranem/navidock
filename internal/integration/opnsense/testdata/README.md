# OPNsense fixtures

Handcrafted from the sources of OPNsense core, not recorded from a real firewall (fictional names, RFC 5737 addresses):

- `src/opnsense/scripts/routes/gateway_status.php` (answer of `GET /api/routes/gateway/status`): `gateways.json` (one gateway per status, one with `~` texts, one pending), `gateways-failed.json`.
- `src/opnsense/scripts/interfaces/traffic_stats.php` (answer of `GET /api/diagnostics/traffic/interface`): `traffic-1.json`, `traffic-2.json` (30 s later, WAN +10 Mbit/s down, +1 Mbit/s up), `traffic-reset.json` (smaller counters), `traffic-strings.json` (numbers where the others have strings).
- `login-page.html`: what a proxy or the web interface answers when the API is not reached.
