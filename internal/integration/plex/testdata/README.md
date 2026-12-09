# Plex fixtures

Handcrafted from the samples in the official Plex Media Server API docs
(https://developer.plex.tv/pms/); every title, user and player is fictional.
Plex answers XML unless `Accept: application/json` is sent; these are the JSON
forms. No token appears anywhere.

- `sections.json`: `GET /library/sections/all` (movie, show and artist libraries, plus a hidden photo library).
- `section-count-<key>.json`: `GET /library/sections/<key>/all` with `X-Plex-Container-Size: 0`; only `totalSize` matters.
- `section-latest-movies.json`, `-episodes.json`, `-albums.json`: `GET /library/sections/<key>/all?sort=addedAt:desc&type=<n>`; one movie has a thumb that is not a server path, and one episode has none.
- `sessions.json`: `GET /status/sessions` (a movie playing, an episode paused, a track buffering); the avatar address under `User.thumb` is never read.
- `sessions-empty.json`: nothing playing (no `Metadata`).
- `unauthorized.html`: what a server may answer instead of JSON.
- `cover.jpg`: the first bytes of a JPEG, enough for the host's magic-byte check.
