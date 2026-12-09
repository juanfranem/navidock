# Uptime Kuma fixtures

Handcrafted from the sources of Uptime Kuma (https://github.com/louislam/uptime-kuma):
`server/routers/status-page-router.js` (`GET /api/status-page/:slug` and
`GET /api/status-page/heartbeat/:slug`), `server/model/status_page.js` and the
status constants of `src/util.ts` (0 down, 1 up, 2 pending, 3 maintenance).
Names and ids are made up; no real data.

- `page.json`: the status page: two groups, monitor 2 listed in both.
- `page-2x.json`: the same shape with the `incidents` key of Uptime Kuma 2.x.
- `heartbeat.json`: heartbeats per monitor id, oldest first. Monitor 1 up, 2 down
  (was up), 3 pending, 4 maintenance, 5 up (was down), 6 has none.
