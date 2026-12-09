# Tautulli fixtures

Handcrafted from the [Tautulli API reference](https://docs.tautulli.com/api-reference)
(`get_tautulli_info`, `get_activity`, `get_history`, `get_recently_added`). Titles,
users and ids are fictional. Tautulli returns many numbers as strings; some fields
here are strings and some numbers on purpose, as the parser accepts both.

- `info.json`: `get_tautulli_info`.
- `activity.json`: three sessions (movie playing, episode paused, track buffering).
- `activity-empty.json`: nobody is watching.
- `history.json`: four rows (one has `stopped` 0 and falls back to `date`, one has no
  rating key, one has no title).
- `recently-added.json`: movie, episode, season and album.
- `error-key.json`: the answer to a wrong API key (`result: "error"`).
- `cover.jpg`: a 1x1 JPEG standing for the image `pms_image_proxy` returns.
