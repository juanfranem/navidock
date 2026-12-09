# Test data

Handcrafted from the official Nextcloud serverinfo app, never recorded from a real server:

- `info.json`, `info-minimal.json`, `info-loaded.json`: shape of `GET /ocs/v2.php/apps/serverinfo/api/v1/info?format=json` from
  https://github.com/nextcloud/serverinfo (README sample; `lib/Controller/ApiController.php` for the `nextcloud.system`,
  `nextcloud.storage`, `nextcloud.shares` and `activeUsers` blocks; `lib/SystemStatistics.php` for the keys and the KiB unit of
  `mem_*`/`swap_*`, `-1` meaning unknown; `lib/ShareStatistics.php` for `num_shares*`). Values are invented.
- `no-data.json`: an OCS answer whose `data` is not an object.
- `login-page.html`: what a reverse proxy login page looks like.
