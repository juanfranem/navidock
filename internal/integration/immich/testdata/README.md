# Immich fixtures

Handcrafted from the official Immich OpenAPI description
(`open-api/immich-openapi-specs.json` in https://github.com/immich-app/immich,
rendered at https://api.immich.app): schemas `ServerStatsResponseDto`,
`UsageByUserDto`, `ServerStorageResponseDto` and `ServerAboutResponseDto`, the
`x-api-key` header scheme and the permissions `server.statistics` (admin only),
`server.storage` and `server.about`. No real data; names and ids are made up.

- `server-statistics.json`: GET /api/server/statistics.
- `server-storage.json`: GET /api/server/storage.
- `server-about.json`: GET /api/server/about (used by the connection test).
- `server-statistics-incomplete.json`: statistics without the usage fields.
- `login-page.html`: what a reverse proxy login page looks like.
