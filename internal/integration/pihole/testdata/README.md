# Pi-hole fixtures

Handcrafted from the Pi-hole FTL v6 API documentation and its OpenAPI files, with fictional numbers. No real answer, address or credential is in them.

Sources:

- <https://docs.pi-hole.net/api/> and <https://docs.pi-hole.net/api/auth/>
- <https://github.com/pi-hole/FTL/tree/master/src/api/docs/content/specs>: `auth.yaml` (`POST /auth`, `DELETE /auth`), `stats.yaml` (`GET /stats/summary`), `history.yaml` (`GET /history`), `dns.yaml` (`GET /dns/blocking`), `main.yaml` (the `error` object)

| File | Answer to |
|---|---|
| `auth-ok.json` | `POST /api/auth` with the right password (200, `session.sid`) |
| `auth-wrong.json` | `POST /api/auth` with a wrong password (401) |
| `auth-no-sid.json` | `POST /api/auth` on a Pi-hole without a password (200, `sid` null) |
| `summary.json` | `GET /api/stats/summary` |
| `summary-partial.json` | the same with a missing, a null and a negative number |
| `blocking-enabled.json`, `blocking-disabled.json`, `blocking-failed.json` | `GET /api/dns/blocking` |
| `history.json` | `GET /api/history`: 144 slots of 10 minutes |
| `history-bad-rows.json` | the same with rows out of order, a null and a negative timestamp, and negative counts |
| `error-401.json` | any request without a valid session (401) |
