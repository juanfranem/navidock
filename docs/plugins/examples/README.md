# Plugin examples

Complete plugin packages that NaviDock's tests install and run. Copy the one closest to what you need, then change the id, texts, address and mapping; the [guide](../README.md) explains every part.

| Example | Shows |
|---|---|
| [`public-api.json`](public-api.json) | A public API on a declared host (Hacker News search), a `list` view with a stat, `select` and `number` options, `concat`, Unix times. |
| [`with-connection.json`](with-connection.json) | A self-hosted service (Paperless-ngx) through a connection: the user's address and API token, `{{connection.url}}`, a `counts` view. |
| [`forecast.json`](forecast.json) | A `forecast` view (wttr.in) with `map` onto the weather conditions, a placeholder in the path, array indexes in pointers. |

Each example has a `<name>.response.json` next to it: the upstream answer NaviDock's tests map with it ([`public-api.response.json`](public-api.response.json), [`with-connection.response.json`](with-connection.response.json), [`forecast.response.json`](forecast.response.json)).
