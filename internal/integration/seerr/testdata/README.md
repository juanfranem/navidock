# Seerr fixtures

Handcrafted from the OpenAPI documents of Seerr
(https://github.com/seerr-team/seerr/blob/develop/seerr-api.yml) and Overseerr
(https://github.com/sct/overseerr/blob/develop/overseerr-api.yml), which share
these paths: header `X-Api-Key`, `GET /api/v1/request/count`,
`GET /api/v1/request` (`MediaRequest`, `MediaInfo`), `GET /api/v1/movie/{id}`
(`MovieDetails`) and `GET /api/v1/tv/{id}` (`TvDetails`). Titles and people are
made up; no real data.

- `count.json`, `count-partial.json` (a negative and missing numbers): GET /api/v1/request/count.
- `requests-pending.json`: the pending list (a movie, a 4K series, a request
  without `type`).
- `requests-all.json`: every request: a 4K series, a declined movie, one without
  `tmdbId`, one whose title the fake server does not know (9999), one without
  `type`.
- `requests-email.json`: users whose displayName is their e-mail address.
- `requests-empty.json`, `requests-no-results.json`, `login-page.html`,
  `error-403.json`.
- `movie-<id>.json`, `tv-<id>.json`: title lookups.
