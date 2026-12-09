# Plugin reference

Every key, view field, limit and problem code of a `navidock-plugin.json` package, format 1, contract 1. The [author guide](README.md) explains how they fit together; the [examples](examples/README.md) are complete packages.

These tables are checked against NaviDock's code by its test suite (`internal/plugin/reference_test.go`): a key, limit or code that is not listed here does not exist, and everything listed here is what the loader accepts. Write keys exactly as listed: outside `manifest` they are case-sensitive; inside it a key in another letter case may be accepted, so do not rely on that. Unknown keys are refused at the top level of the package, in `permissions`, in `fetch` blocks and in mappings, and ignored inside `manifest`: do not rely on that, a later contract may give them a meaning.

## Package envelope

<!-- ref:envelope -->
| Key | Type | Required | Meaning |
|---|---|---|---|
| `format` | number | yes | Always `1`. Any other value is `unsupported_format` and nothing else is checked. |
| `runtime` | text | yes | Always `"declarative"`. |
| `minHost` | text | no | Oldest NaviDock release the plugin works with, a semantic version such as `"1.2.0"`. Older releases refuse the package (`host_too_old`); development builds ignore it. |
| `nameKey` | text | yes | Key of the plugin's name in `manifest.i18n` (`en` required). |
| `descriptionKey` | text | yes | Key of its one-paragraph description in `manifest.i18n` (`en` required). |
| `permissions` | object | no | Fixed hosts the plugin's requests may go to, see [Permissions](#permissions). |
| `manifest` | object | yes | What the plugin offers, see [Manifest](#manifest). |

## Permissions

<!-- ref:permissions -->
| Key | Type | Required | Meaning |
|---|---|---|---|
| `hosts` | array of text | no | Up to 20 host names (`api.example.org`), IP addresses or `*.` + a host name (`*.example.org`, its subdomains only). No scheme, port or path. Requests to these hosts may use ports 80 and 443 only. |

Requests may also go to the address a user types into a card's `url` field and to the address of the card's [connection](#connection); those need no entry here.

## Manifest

The **Plugins** column says whether a plugin may use the key. A key marked *built-ins only* exists for NaviDock's built-in integrations; a package that sets it is refused with `unsupported_feature`.

<!-- ref:manifest -->
| Key | Type | Plugins | Required | Meaning |
|---|---|---|---|---|
| `id` | text | yes | yes | Plugin id, `a-z`, digits and `-`, 2–31 characters, starting with a letter. Must not be the id of a built-in integration or of another installed plugin (`id_taken`). |
| `version` | text | yes | yes | Semantic version `MAJOR.MINOR.PATCH`, without `v`; must equal the release tag (`version_mismatch`). |
| `contract` | number | yes | yes | Always `1`. |
| `cards` | array | yes | yes | The card types the plugin adds, see [Card](#card). |
| `i18n` | object | yes | yes | Locale → key → text. `en` holds every key the manifest names; `es` and other locales (`xx` or `xx-YY`) are optional and may be partial. |
| `connection` | object | yes | no | A connection its cards share (server address and secret), see [Connection](#connection). |
| `private` | boolean | built-ins only | — | Hides an integration's values from guests (cameras). Plugin cards cannot be made private. |
| `category` | text | built-ins only | — | The kind of service (`media`, `arr`, `downloads`, …) the docs and the card picker group a built-in integration under. Plugins do not set it. |

## Card

<!-- ref:card -->
| Key | Type | Plugins | Required | Meaning |
|---|---|---|---|---|
| `type` | text | yes | yes | `<id>.<name>`, the name `a-z`, digits and `-`, up to 31 characters, starting with a letter. Unique in the manifest. |
| `labelKey` | text | yes | yes | Key of the card type's name, shown in **+ Add card**. |
| `fields` | array | yes | no | The card's options, see [Field](#field). A card using the connection has exactly one `connection` field. |
| `view` | text | yes | yes | One of the [views](#views): `list`, `forecast`, `progress`, `counts`, `gauge`, `chart`. |
| `stat` | boolean | yes | no | `true` lets the card show the compact stat style; the `fetch` block then may have a `stat` mapping. |
| `private` | boolean | built-ins only | — | Makes one card type signed-in only inside a public integration. Plugin cards cannot be made private. |
| `ttlSec` | number | yes | no | Seconds a value is cached. Raised to 5 minutes and cut to 24 hours. |
| `remoteImages` | boolean | built-ins only | — | Lets a `list` card show pictures from other sites (news thumbnails). Plugin cards cannot use it. |
| `w` | number | yes | yes | Default width of a new card, 1–4 grid units. |
| `h` | number | yes | yes | Default height of a new card, 1–4 grid units. |
| `fetch` | object | yes | yes | The request and the mapping, see [Fetch](#fetch). |

## Field

<!-- ref:field -->
| Key | Type | Plugins | Required | Meaning |
|---|---|---|---|---|
| `key` | text | yes | yes | `a-z` then letters and digits, up to 32 characters (`apiPath`). Unique in the card. |
| `type` | text | yes | yes | One of the [field types](#field-types). |
| `labelKey` | text | yes | yes | Key of the field's label. |
| `helpKey` | text | yes | no | Key of a hint shown under the field. |
| `required` | boolean | yes | no | The card cannot be saved without a value. A `connection` field must be required. |
| `maxLength` | number | yes | no | `text` and lists of text: longest value in characters, 1–2048 (default 200). |
| `min` | number | yes | for `number` | Smallest value of a `number`. |
| `max` | number | yes | for `number` | Largest value of a `number`, at least `min`. |
| `choices` | array | yes | for `select` | 1–50 `{"value": "…", "labelKey": "…"}`, values unique and not empty. |
| `items` | text | yes | for `list` | `"text"` or `"url"`. |
| `maxItems` | number | yes | for `list` | 1–50. |
| `import` | text | built-ins only | — | Fills a list from a file (YouTube subscriptions). |
| `search` | text | built-ins only | — | Lets the user find a value by name in a built-in list (AEMET municipalities). |
| `integration` | text | built-ins only | — | On a `connection` field: the built-in integration whose connections it accepts (the \*arr upcoming card). Plugins use the connection of their own manifest. |
| `default` | any | yes | no | Value of a new card; must be valid for the field (`invalid_default`). |

## Field types

<!-- ref:field-types -->
| Key | Placeholder | Meaning |
|---|---|---|
| `text` | yes | One line of text. |
| `url` | yes, at the start of `url` only | An absolute `http` or `https` address, its host in ASCII (punycode). |
| `number` | yes | A whole number between `min` and `max`. |
| `select` | yes | One of `choices`. |
| `boolean` | no | A switch. It cannot be sent anywhere, so it is of little use to a plugin. |
| `list` | no | Up to `maxItems` texts or addresses. It cannot be sent anywhere. |
| `connection` | no | The connection the card uses: one per card, required, only when the manifest has a `connection`. |

## Connection

<!-- ref:connection -->
| Key | Type | Plugins | Required | Meaning |
|---|---|---|---|---|
| `labelKey` | text | yes | yes | Key of the connection kind's name in **Connections**. |
| `fields` | array | yes | yes | Up to 10 [fields](#field) (no `connection` type); one is the `url` field below. |
| `urlField` | text | yes | yes | Key of a required `url` field: the address the user types. Its origin is where the secret goes. |
| `origin` | text | built-ins only | — | A fixed server address. Plugins always use the address the user types. |
| `insecureTls` | boolean | yes | no | `true` offers the user a switch to skip certificate checks for this connection (self-signed certificates). Only requests to the connection's own address skip them. |
| `secret` | object | yes | no | A secret the user types (API key, token), see [Secret](#secret). |
| `testable` | boolean | built-ins only | — | Set by NaviDock for integrations with a **Test** button. Plugin connections have none. |
| `actionSwitch` | boolean | built-ins only | — | Set by NaviDock for built-in integrations whose connection has the **Allow actions** switch (ADR 0073). Not available to plugins: a manifest that declares it is refused, and plugins never act. |

## Secret

<!-- ref:secret -->
| Key | Type | Plugins | Required | Meaning |
|---|---|---|---|---|
| `labelKey` | text | yes | yes | Key of the secret's label in **Connections**. |
| `helpKey` | text | yes | no | Key of a hint, e.g. where to create the key. |
| `in` | text | yes | yes | `"header"` or `"query"`. The values `"basic"` and `"session"` (a password the host signs in with) and `"address"` (the whole address is the secret, for example a private calendar link) are for built-in integrations only: a package that sets any of them is refused with `unsupported_feature`. |
| `name` | text | yes | yes | The header name (an RFC 9110 token, not one of the [denied headers](#denied-headers) except `Authorization`) or the query parameter (`A-Z`, `a-z`, digits, `_`, `.`, `-`, up to 64). |
| `prefix` | text | yes | no | Header only: text before the secret, e.g. `"Bearer "`. Up to 32 printable ASCII characters. |
| `suffix` | text | yes | no | Header only: text after the secret. Up to 32 printable ASCII characters. |
| `optional` | boolean | yes | no | Requests go out without a secret when none is saved, instead of failing with `missing_secret`. |
| `userField` | text | built-ins only | — | Key of a text field holding the user name that goes with a password secret. |
| `session` | object | built-ins only | — | How the host signs in with a password and keeps the session: `login` (a form or JSON body to a fixed path), `value` (the session id from a cookie or from a JSON pointer in the answer), `send` (a cookie or a header), `expired` (statuses meaning "sign in again"), `referer` and `logout` (a `DELETE` that frees the session when the host drops it). Plugins use a key in a header or the query; a package that sets any of these is refused. |

## Fetch

<!-- ref:fetch -->
| Key | Type | Required | Meaning |
|---|---|---|---|
| `url` | text | yes | The address to `GET`, with [placeholders](README.md#request-templates). Starts with `https://` or `http://` and a host from `permissions.hosts`, or with a `url` field placeholder. |
| `query` | object | no | Query parameters, name → template. A parameter whose placeholder is empty is left out. Values are query-escaped. |
| `headers` | object | no | Request headers, name → template, not one of the [denied headers](#denied-headers). A header whose placeholder is empty is left out. |
| `maxBytes` | number | no | Largest response read, 1 byte to 2 MiB (default 256 KiB). A larger response is `invalid_response`. |
| `data` | object | yes | The mapping onto the card's [view](#views). |
| `stat` | object | no | The mapping onto the [stat](#stat); only when the card has `"stat": true`. |

## Expressions

An expression is a JSON Pointer string (`"/a/b/0"`) or one of these objects. Each object form allows only its own keys.

<!-- ref:expressions -->
| Key | Form | Meaning |
|---|---|---|
| `path` | `{"path": "/a"}` | The value at the pointer, like the string form. With `type`, `map` or nothing else. |
| `type` | `{"path": "/a", "type": "int"}` | Converts: `text` (numbers and booleans to text), `int` (numbers and numeric text, rounded), `time` (RFC 3339, `YYYY-MM-DD` or Unix time to RFC 3339). |
| `unit` | `{"path": "/t", "type": "time", "unit": "ms"}` | Unix time unit for `time`: `s` (default) or `ms`. |
| `map` | `{"path": "/code", "map": {"0": "clear"}}` | Replaces the value (as text) by the mapped text; up to 100 keys. Absent when not in the map and no `default`. |
| `default` | `{"path": "/code", "map": {…}, "default": "unknown"}` | Text used when the value is not in `map`. An absent value (no such key, or `null`) stays absent. |
| `const` | `{"const": "MB"}` | A fixed text or number. |
| `count` | `{"count": "/items"}` | The length of the array at the pointer. |
| `concat` | `{"concat": ["/a", {"const": " · "}, "/b"]}` | Joins up to 8 expressions (no `concat` inside) as text; absent if any part is absent. |
| `each` | `{"each": "/items", …}` | Array mappings only: the array to make items from. Item expressions are relative to each element. |
| `max` | `{"each": "/items", "max": 10, …}` | Array mappings only: at most this many items (up to the view's limit). In `forecast` days a non-number `max` is the temperature field. |

## Views

Each view's `data` mapping has these keys. Array keys take an array mapping (`each`); `items[].title` is the `title` key inside it. A **Type** of *integer* takes a number or numeric text, rounded; *number* takes a number or numeric text, finite and not rounded; *date* takes `YYYY-MM-DD` or an RFC 3339 time (its date is used). Texts are cut to the view's lengths and cleaned of control characters; addresses must be `http` or `https`.

### `list`

<!-- ref:view-list -->
| Key | Type | Required | Meaning |
|---|---|---|---|
| `items` | array (up to 50) | yes | The rows. |
| `items[].title` | text | yes | Row text, up to 300 characters. A row without one is skipped. |
| `items[].url` | text (address) | no | Opens when the row is clicked. |
| `items[].source` | text | no | Small text before the time, up to 100 characters. |
| `items[].time` | text (RFC 3339 time) | no | Shown as "5 min ago"; use `"type": "time"` to convert. |
| `items[].timeStyle` | text | no | `dayTime` writes `time` as weekday, day, month and hour in the viewer's zone; `day` writes the weekday, day and month of its UTC date (for all-day things). Anything else is dropped and the relative time is shown. |
| `items[].summary` | text | no | Second line, up to 500 characters. |
| `items[].level` | text | no | `info`, `warning` or `error`: a coloured mark. Anything else is dropped. |

### `forecast`

<!-- ref:view-forecast -->
| Key | Type | Required | Meaning |
|---|---|---|---|
| `place` | text | no | Place name, up to 100 characters. |
| `issuedAt` | text (RFC 3339 time) | no | When the forecast was made; use `"type": "time"`. |
| `days` | array (up to 7) | yes | One entry per day, at least one. |
| `days[].date` | date | yes | The day. A day without it is skipped. |
| `days[].condition` | text | yes | One of `clear`, `partly-cloudy`, `cloudy`, `overcast`, `fog`, `drizzle`, `rain`, `showers`, `thunderstorm`, `snow`, `sleet`, `hail`, `windy`, `unknown`; use `map` with `"default": "unknown"`. Any other value makes the whole value `invalid_value`. |
| `days[].min` | integer | yes | Lowest temperature, whole degrees, −130 to 140. |
| `days[].max` | integer | yes | Highest temperature, whole degrees, −130 to 140. |
| `days[].precipProb` | integer | no | Chance of precipitation, 0–100. |

### `progress`

<!-- ref:view-progress -->
| Key | Type | Required | Meaning |
|---|---|---|---|
| `items` | array (up to 50) | yes | The rows. |
| `items[].title` | text | yes | Up to 300 characters. A row without one is skipped. |
| `items[].subtitle` | text | no | Up to 300 characters. |
| `items[].summary` | text | no | Up to 500 characters. |
| `items[].url` | text (address) | no | Opens when the row is clicked. |
| `items[].progress` | integer | no | Percent done, 0–100; otherwise no bar. |
| `items[].state` | text | no | `active`, `paused`, `queued`, `warning`, `error` or `done`. Anything else is dropped. |
| `items[].eta` | text (RFC 3339 time) | no | When it will be done; use `"type": "time"`. |

### `counts`

<!-- ref:view-counts -->
| Key | Type | Required | Meaning |
|---|---|---|---|
| `items` | array (up to 20) | yes | The tiles. |
| `items[].value` | integer | yes | 0 to 2⁵³−1. A negative value makes the whole value `invalid_value`; a tile whose value is absent or not a number is skipped. |
| `items[].label` | text | no | Tile label from the response, up to 100 characters. |
| `items[].labelKey` | text | no | Or a key of the plugin's own `i18n`, so the label is translated; use `const`. Never both `label` and `labelKey`. |
| `items[].url` | text (address) | no | Opens when the tile is clicked. |

A tile without a label is skipped.

### `gauge`

Round meters: one ring per item, with the label and either the percentage or a value with its unit in the middle (NaviDock versions before 1.2.0 refuse a package that declares `gauge` or `chart`, with `unsupported_view`).

<!-- ref:view-gauge -->
| Key | Type | Required | Meaning |
|---|---|---|---|
| `items` | array (up to 8) | yes | The meters. |
| `items[].percent` | integer | yes | How full the ring is, 0 to 100. A number outside that range makes the whole value `invalid_value`; an item whose percent is absent or not a number is skipped. |
| `items[].label` | text | no | Meter name from the response, up to 100 characters. |
| `items[].labelKey` | text | no | Or a key of the plugin's own `i18n`, so the name is translated; use `const`. Never both `label` and `labelKey`. |
| `items[].value` | number | no | Shown in the middle instead of the percentage, formatted in the reader's language; at most 10¹⁵ in size. Not a number: dropped, with its `unit`. |
| `items[].unit` | text | no | Up to 16 characters, e.g. `GB`; only shown with a `value`. |
| `items[].level` | text | no | `info`, `warning` or `error`: colours the ring. NaviDock never derives it from `percent`; map it yourself. Anything else is dropped. |

An item without a label is skipped.

### `chart`

One small history line with its last value. A chart needs an upstream that already returns its history: the plugin maps those points, it cannot record readings.

<!-- ref:view-chart -->
| Key | Type | Required | Meaning |
|---|---|---|---|
| `label` | text | no | Name of the line, up to 100 characters; without one the card title is used. |
| `labelKey` | text | no | Or a key of the plugin's own `i18n`; use `const`. Never both `label` and `labelKey`. |
| `unit` | text | no | Up to 16 characters, shown after the last value. |
| `min` | number | no | Fixed bottom of the scale. Used only when `max` is given too and `min` is lower. |
| `max` | number | no | Fixed top of the scale. |
| `points` | array (up to 150) | yes | The samples, oldest first. Of a longer answer the **last** ones are kept. |
| `points[].t` | text (RFC 3339 time) | yes | When it was measured; use `"type": "time"` to convert Unix time. A point without it is skipped. |
| `points[].v` | number | yes | The reading, at most 10¹⁵ in size. A point without a number is skipped. |

Points must be in time order: a point not later than the one before it is dropped.

## Stat

The summary a card with `"stat": true` shows in the compact stat style. When `value` is absent from the response, the value has no stat.

<!-- ref:stat -->
| Key | Type | Required | Meaning |
|---|---|---|---|
| `value` | text | yes | The big number or word, up to 16 characters. Numbers are written as text. |
| `unit` | text | no | Up to 8 characters, e.g. `°C`, `GB`. |
| `label` | text | no | Up to 100 characters. |
| `condition` | text | no | A weather condition from the `forecast` list, drawn as an icon. |

## Denied headers

A plugin cannot set these request headers (compared without letter case), nor the header the NaviDock host trusts from its reverse proxy (`-auth-header`). A name ending in `*` is a prefix. A connection's secret header follows the same list, except `Authorization`.

<!-- ref:denied-headers -->
| Header | Why |
|---|---|
| `host` | Set by NaviDock from the address. |
| `cookie` | Would carry credentials. |
| `authorization` | Credentials: use a connection secret. |
| `connection` | Hop-by-hop. |
| `keep-alive` | Hop-by-hop. |
| `te` | Hop-by-hop. |
| `trailer` | Hop-by-hop. |
| `transfer-encoding` | Hop-by-hop. |
| `upgrade` | Hop-by-hop. |
| `user-agent` | NaviDock sends its own. |
| `content-length` | Requests have no body. |
| `accept-encoding` | Set by NaviDock's client. |
| `forwarded` | Would claim a client address. |
| `x-real-ip` | Would claim a client address. |
| `x-user` | Names a user to an auth proxy. |
| `x-email` | Names a user to an auth proxy. |
| `x-username` | Names a user to an auth proxy. |
| `proxy-*` | Proxy credentials. |
| `sec-*` | Reserved for browsers. |
| `x-forwarded-*` | Would claim a client address or scheme. |
| `remote-*` | Names a user to an auth proxy (Authelia and others). |
| `x-remote-*` | Names a user to an auth proxy. |
| `x-authentik-*` | Names a user to authentik. |
| `x-auth-request-*` | Names a user to oauth2-proxy. |
| `x-webauth-*` | Names a user to Grafana-style proxy auth. |
| `cf-access-*` | Cloudflare Access identity. |
| `x-pomerium-*` | Pomerium identity. |

## Limits

<!-- ref:limits -->
| What | Limit | Meaning |
|---|---|---|
| `navidock-plugin.json` | 256 KiB | Size of the package file, the release asset with exactly this name. |
| `fetch` | 16 KiB | Size of one card's `fetch` block as written. |
| `maxBytes` | 2 MiB | Largest `maxBytes`. |
| `maxBytes default` | 256 KiB | Response size read when `maxBytes` is absent. |
| `concat` | 8 | Parts of one `concat`. |
| `map` | 100 | Keys of one `map`. |
| `ttlSec min` | 5 min | Shortest cache time of a plugin card; `ttlSec` below it is raised. |
| `ttlSec max` | 24 h | Longest cache time. |
| `name` | 60 characters | The plugin name (`nameKey`) in every locale. |
| `text` | 500 characters | Every other i18n text, the description included. |
| `releases` | 30 | Newest releases of the repository NaviDock reads. |
| `permissions.hosts` | 20 | Entries of `permissions.hosts`. |
| `installed plugins` | 20 | Plugins one NaviDock can have installed. |
| `list.items` | 50 | Rows of a `list`. |
| `forecast.days` | 7 | Days of a `forecast`. |
| `progress.items` | 50 | Rows of a `progress`. |
| `counts.items` | 20 | Tiles of a `counts`. |
| `gauge.items` | 8 | Meters of a `gauge`. |
| `chart.points` | 150 | Points of a `chart`; the last ones are kept. |

## Problem codes

What `navidock -check-plugin` and the install dialog report, with the package path (`manifest.cards[0].fetch.url: invalid_placement`), and what to change.

<!-- ref:problems -->
| Code | What to change |
|---|---|
| `too_large` | The package is over 256 KiB, or a `fetch` block over 16 KiB. Shorten it. |
| `invalid_json` | The file is not valid JSON, or a value has the wrong JSON type at that path (text instead of number…). |
| `unsupported_format` | `format` must be `1`. |
| `unknown_field` | A key that does not exist there: check spelling and letter case. |
| `required` | Add the missing key or value. |
| `invalid_format` | The value has the wrong form: an id or key pattern, an empty or bad header name, a `fetch` or mapping that is not an object, a `counts`, `gauge` or `chart` mapping with both `label` and `labelKey`, `urlField` not naming a required `url` field, a secret whose `in` is not `header` or `query`, whose `name` is a header NaviDock owns (`Host`, `Cookie`…) or a bad query name, or a `prefix`/`suffix` on a query secret. |
| `version_mismatch` | `manifest.version` must equal the release tag (without `v`). |
| `unsupported_contract` | `manifest.contract` must be `1`. |
| `host_too_old` | `minHost` is newer than this NaviDock: users must upgrade, or lower `minHost`. |
| `unsupported_runtime` | `runtime` must be `"declarative"`. |
| `id_taken` | A built-in integration or another installed plugin has this id: pick another `manifest.id`. |
| `too_long` | A text, `prefix` or `suffix` is over its [limit](#limits). |
| `invalid_text` | A text holds control or invisible formatting characters (bidirectional overrides, zero-width spaces). Remove them. |
| `invalid_key` | A locale is not `xx` or `xx-YY`, or an i18n key is not 1–100 of `A-Z a-z 0-9 . _ -`. |
| `unsupported_feature` | A key marked *built-ins only*, such as a connection `origin`: remove it. |
| `too_many` | More than 20 `permissions.hosts`, more than 10 connection fields, or more list items than `maxItems`. |
| `out_of_range` | A number outside its range: `w`/`h` 1–4, `maxBytes`, an array `max` above the view's limit, `select` choices, `maxLength`, `maxItems`, a `number` without `min` ≤ `max`. |
| `invalid_host` | A `permissions.hosts` entry is not a host name, an IP address or `*.` + a host name. |
| `host_not_permitted` | The `url` host is not in `permissions.hosts`: add it, or start the url with a `url` field. |
| `invalid_url` | The `url` is not `http(s)://host/…` once filled in, carries a user name, or a connection `origin` is not a canonical https origin. |
| `invalid_template` | A `{{` that is not `{{options.<key>}}` or `{{connection.<key>}}`. |
| `unknown_option` | The placeholder names a field the card (or its connection) does not have; `{{connection.…}}` needs a `connection` field on the card. |
| `invalid_option_type` | Only `text`, `number`, `select` and `url` fields can be placeholders. |
| `invalid_placement` | A placeholder in the host part, a `url` field not at the very start or not followed by `/`, `?` or nothing, a placeholder after `?` or `#` in `url`, or a connection card whose `url` does not start with `{{connection.<urlField>}}`. |
| `denied_header` | A [denied header](#denied-headers) in `headers` or as the secret's `name`. |
| `invalid_expression` | An expression that is none of the [forms](#expressions), a bad JSON Pointer (`~` not followed by `0` or `1`), a `concat` inside `concat`, or an array key without `each`. |
| `each_not_allowed` | `each` where the view has no array (or inside an item). |
| `stat_not_allowed` | A `stat` mapping on a card without `"stat": true`. |
| `invalid_source` | Not a GitHub repository (`owner/repo` or `https://github.com/owner/repo`). |
| `source_not_found` | The repository does not exist or is private. |
| `version_not_found` | No published release with that version and a `navidock-plugin.json` asset. |
| `github_rate_limited` | GitHub's limit for anonymous requests; the user tries again later. |
| `github_unavailable` | GitHub did not answer, or answered something unexpected. |
| `download_blocked` | The asset download was redirected away from `github.com` / `*.githubusercontent.com`. |
| `digest_mismatch` | The downloaded asset does not match the SHA-256 digest GitHub lists for it: upload it again. |
| `already_installed` | A plugin with this id is installed: update it instead. |
| `not_installed` | The plugin to update, roll back or remove is not installed (also a card's value error). |
| `no_previous` | There is no previous version to roll back to. |
| `not_newer` | An update must be to a newer version. |
| `checksum_mismatch` | An installed package file was changed on disk; install it again. |
| `missing_package` | An installed package file is missing; install it again. |
| `id_mismatch` | An installed package file holds another plugin's id. |
| `unsupported_view` | `view` is not one of `list`, `forecast`, `progress`, `counts`, `gauge`, `chart`. |
| `missing_label` | A `labelKey`, `helpKey`, `nameKey`, `descriptionKey` or constant `counts`, `gauge` or `chart` `labelKey` has no `en` text. |
| `unknown_type` | An unknown field type, a `list` with other `items`, an `import`, or a `connection` field without a manifest `connection` (or inside it). |
| `invalid_default` | `default` is not a valid value for its field. |
| `duplicate` | Two cards with the same `type`, two fields with the same `key`, two `choices` with the same value, or two `connection` fields on a card. |
| `non_ascii_host` | A typed address must name its host in ASCII (punycode `xn--…`); reported for card values, not packages. |

## Value errors

What a plugin card shows instead of its value. The code is in `GET /api/values` and the card's tooltip.

<!-- ref:value-errors -->
| Code | Meaning |
|---|---|
| `not_configured` | The card type is not offered by any installed integration. |
| `not_installed` | The plugin is not installed (removed, or the dashboard was imported elsewhere). |
| `plugin_error` | The plugin is installed but failed to load (see the plugin list for the problem code). |
| `invalid_options` | The card's options or its connection no longer fit the plugin's fields; nothing was sent. |
| `missing_secret` | The connection needs a secret and none is saved for this plugin, repository and address; nothing was sent. |
| `blocked_address` | The request or a redirect went somewhere the plugin may not go (an undeclared host, another port, outside the connection's path) or an address NaviDock blocks. |
| `upstream_unreachable` | The server could not be reached (DNS, connection refused, TLS). |
| `upstream_timeout` | The server did not answer in time. |
| `upstream_unauthorized` | The server answered 401 or 403: check the secret. |
| `upstream_rate_limited` | The server answered 429. |
| `upstream_status` | The server answered another non-2xx status. |
| `invalid_response` | The answer is not one JSON value, or is larger than `maxBytes`. |
| `invalid_value` | The mapped value does not fit the view (no `items`, a bad forecast day, counts value or gauge percent), is too large, or contains the connection's secret. |
