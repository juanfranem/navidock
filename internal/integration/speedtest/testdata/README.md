# Test data

Handcrafted from the official Speedtest Tracker API documentation (https://docs.speedtest-tracker.dev/api), never recorded
from a real server. Values are invented.

- `latest.json`: a result as `GET /api/v1/results/latest` returns it (a bare object; "Responses > Results": fields `ping`,
  `download`, `upload`, `download_bits`, `upload_bits`, `status`, `created_at`, nested `data`). `download`/`upload` are bytes
  per second and `*_bits` bits per second (943000000 bits = 117875000 bytes, the docs give types but no units).
- `latest-bytes-only.json`: a result with only `download`/`upload` (bytes per second).
- `latest-failed.json`: a failed test, all measurements null.
- `results.json`, `results-empty.json`: the paginated list of `GET /api/v1/results` (`data`, `links`, `meta`), newest first.
- `login-page.html`: what a reverse proxy login page looks like.
