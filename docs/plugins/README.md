# Writing a NaviDock plugin

A NaviDock plugin adds card types for a service that NaviDock does not support out of the box. This guide takes you from an empty GitHub repository to a plugin people can install, without reading NaviDock's code. Every key, limit and problem code is listed in the [reference](reference.md); complete, tested packages are in [examples](examples/README.md):

| Example | Shows |
|---|---|
| [`public-api.json`](examples/public-api.json) | A public API on a declared host (Hacker News search), a `list` view with a stat, `select` and `number` options, `concat`, Unix times. |
| [`with-connection.json`](examples/with-connection.json) | A self-hosted service (Paperless-ngx) through a connection: the user's address and API token, `{{connection.url}}`, a `counts` view. |
| [`forecast.json`](examples/forecast.json) | A `forecast` view (wttr.in) with `map` onto the weather conditions, a placeholder in the path, array indexes in pointers. |

Each example has a `<name>.response.json` next to it: the upstream answer NaviDock's tests map with it. To see what each view looks like before you choose one, read the [views gallery](views.md).

## What a plugin can and cannot do

A plugin is one JSON file, `navidock-plugin.json`, published as a release asset of a public GitHub repository. It is **declarative**: it says which address to ask and how to read the answer, and NaviDock does the rest.

- Each card makes **one HTTP `GET`** request and reads a **JSON** answer. No `POST`, no request body, no XML or HTML, no several requests per card, no WebSockets.
- The answer is mapped onto one of NaviDock's **own card views**: `list`, `forecast`, `progress`, `counts`, `gauge` or `chart`, optionally with a compact stat. A plugin brings no markup, styles, scripts, images or icons.
- **No plugin code runs**, neither in NaviDock nor in the browser. There is nothing to compile and no expression language beyond the [mapping](#mapping) forms.
- Requests go only to hosts the package declares, to the address a user types into a card, or to the user's [connection](#connections-and-secrets). A connection's secret (an API key) is added by NaviDock; the plugin never sees it.
- Cards cannot act (no buttons that start or stop things), cannot show camera images, and cannot be hidden from guests: those are for built-in integrations.

If the service you want needs more than that, open an issue: it may fit a built-in integration.

## Quick start

1. Create a public GitHub repository, e.g. `you/navidock-weather`.
2. Write `navidock-plugin.json` at its root. Start from an [example](examples/README.md) close to what you need and change the id, texts, address and mapping.
3. Check it offline with any NaviDock binary or image of the version you target:

   ```sh
   navidock -check-plugin navidock-plugin.json
   # or, with Docker:
   docker run --rm -v "$PWD:/p:ro" ghcr.io/juanfranem/navidock:1 -check-plugin /p/navidock-plugin.json
   ```

   It prints `ok <id> <version>` (exit 0), or one `<path>: <code>` line per problem (exit 1), e.g. `manifest.cards[0].fetch.url: host_not_permitted`. [Troubleshooting](#troubleshooting) and the [problem codes](reference.md#problem-codes) say what to change. The check is the one an install runs, with this NaviDock's version and built-in ids; only the repository and the release tag are checked later, at install.
4. Commit, then publish a release whose tag is the manifest's `version` and attach the file **with exactly this name**:

   ```sh
   gh release create v1.0.0 navidock-plugin.json --title "v1.0.0" --notes "First release"
   ```

5. In NaviDock: **Edit** → **Plugins** → **Add plugin**, type `you/navidock-weather`, **Review**, read the preview, **Install**. The card types are in **+ Add card** at once.

## Package envelope

The file is one JSON object ([reference](reference.md#package-envelope)):

```json
{
  "format": 1,
  "runtime": "declarative",
  "minHost": "1.0.0",
  "nameKey": "plugin.name",
  "descriptionKey": "plugin.description",
  "permissions": {"hosts": ["api.example.org"]},
  "manifest": { "id": "weather", "version": "1.0.0", "contract": 1, "cards": [], "i18n": {} }
}
```

- `format` is `1` and `runtime` is `"declarative"`.
- `nameKey` and `descriptionKey` name texts in `manifest.i18n` (see [Translations](#translations)).
- `permissions.hosts` lists the fixed hosts your requests go to (see [Permissions and destinations](#permissions-and-destinations)). Leave it out when every request goes to an address the user types.
- `minHost` (optional) is the oldest NaviDock release your plugin works with; see [Versions and releases](#versions-and-releases).
- Any other top-level key is refused (`unknown_field`). The whole file may be at most 256 KiB.

## Manifest and cards

The `manifest` says what the plugin offers ([reference](reference.md#manifest)):

- `id`: the plugin id, lower case, e.g. `weather`. It names the plugin everywhere, prefixes its card types and cannot be the id of a built-in integration (`aemet`, `jellyfin`, `sonarr`…) or of another installed plugin (`id_taken`). Keep it for the plugin's whole life: it is what ties cards, connections and saved secrets to the plugin.
- `version`: `MAJOR.MINOR.PATCH`, the same as the release tag.
- `contract`: `1`.
- `cards`: the card types.
- `i18n`: the texts.
- `connection` (optional): see [Connections and secrets](#connections-and-secrets).

Each card ([reference](reference.md#card)):

```json
{
  "type": "weather.today",
  "labelKey": "card.today",
  "fields": [],
  "view": "list",
  "stat": true,
  "ttlSec": 900,
  "w": 2,
  "h": 2,
  "fetch": {}
}
```

- `type` is `<id>.<name>`. Cards on users' dashboards refer to it: renaming it breaks them.
- `view` is one of the [views](#views). `stat: true` allows the compact stat style and a `stat` mapping.
- `ttlSec` is how long a value is cached. Plugin cards are refreshed at most every **5 minutes** (a lower value is raised) and at least once a day.
- `w` and `h` are the size of a new card, 1–4 grid units.
- `fetch` is the request and the mapping.

## Fields and options

`fields` are the options a user fills in when adding the card; NaviDock draws the form and checks the values ([reference](reference.md#field)). Types: `text`, `url`, `number` (with `min` and `max`), `select` (with `choices`), `boolean`, `list` and `connection` ([field types](reference.md#field-types)).

```json
"fields": [
  {"key": "place", "type": "text", "labelKey": "f.place", "helpKey": "f.place.help", "required": true, "maxLength": 80},
  {"key": "units", "type": "select", "labelKey": "f.units", "default": "metric",
   "choices": [{"value": "metric", "labelKey": "u.metric"}, {"value": "imperial", "labelKey": "u.imperial"}]},
  {"key": "days", "type": "number", "labelKey": "f.days", "min": 1, "max": 7, "default": 3}
]
```

Only `text`, `number`, `select` and `url` values can be sent in requests; `boolean` and `list` values cannot. A `url` value is an absolute `http`/`https` address whose host is written in ASCII.

Option values are stored in plain text in the dashboard's `config.json` and in its exports. **Never ask for a password or API key in a card field**: use a [connection secret](#connections-and-secrets).

## Request templates

The `fetch` block builds one `GET` request ([reference](reference.md#fetch)):

```json
"fetch": {
  "url": "https://api.example.org/v1/forecast/{{options.place}}",
  "query": {"units": "{{options.units}}", "days": "{{options.days}}", "lang": "en"},
  "headers": {"Accept": "application/json"},
  "maxBytes": 262144,
  "data": {},
  "stat": {}
}
```

**Placeholders.** `{{options.<key>}}` is replaced by the card's value of that field, `{{connection.<key>}}` by a value of the card's connection. Nothing else between `{{` and `}}` is allowed (`invalid_template`); a key the card does not have is `unknown_option`; a `boolean`, `list` or `connection` field is `invalid_option_type`.

**Placement and escaping** (in `url`):

- A **`url` field** may only stand at the very start, followed by `/`, `?` or nothing: `{{options.server}}/api/status`. It supplies the scheme, host and a path prefix (a trailing `/` of the typed address is dropped before a `/`).
- Any other placeholder must be in the **path**, after the host and before `?`. Its value is percent-escaped as **one path segment**: `a/b?c` becomes `a%2Fb%3Fc`, so it can neither add a segment nor start a query.
- A placeholder in the host (`https://{{options.region}}.example.org/`), after a `url` field anywhere but the start, or after `?` is `invalid_placement`. Put changing values in `query` instead.

**Query.** Each `query` entry becomes a parameter, its value query-escaped. Put parameters here, not in `url`. A parameter whose placeholder is empty (an optional field left blank) is left out; one without placeholders is always sent.

**Headers.** `headers` sets request headers the same way (values are not escaped; a header whose placeholder is empty is left out). The [denied headers](reference.md#denied-headers) cannot be set: `Host`, `Cookie`, `Authorization`, `User-Agent`, hop-by-hop headers, `X-Forwarded-*`, `Forwarded` and the headers auth proxies use to name a user (`Remote-User`, `X-Authentik-*`, …), plus whatever header the NaviDock host trusts from its proxy. NaviDock sends its own `User-Agent`. For credentials use a [connection secret](#connections-and-secrets).

**Response size.** NaviDock reads at most `maxBytes` of the answer (default 256 KiB, up to 2 MiB); a larger one is `invalid_response`. Ask the API for only what the card shows (a `limit` parameter, a field filter).

**Status codes.** A 2xx answer is mapped. Otherwise the card shows an error: 401 and 403 are `upstream_unauthorized`, 429 is `upstream_rate_limited`, anything else `upstream_status`. Redirects are followed (up to 3), each hop checked like the first request. See [value errors](reference.md#value-errors).

## Mapping

`data` (and `stat`) maps the JSON answer onto the view: each key of the view gets an **expression** ([reference](reference.md#expressions)).

**JSON Pointer.** The basic expression is an [RFC 6901](https://www.rfc-editor.org/rfc/rfc6901) pointer: `"/location/name"`, `"/days/0/max"` (array index), `""` (the whole document). `~1` stands for `/` and `~0` for `~` inside a key: `"/a~1b"` reads the key `a/b`.

| Expression | Example | Gives |
|---|---|---|
| pointer | `"/main/temp"` | The value there. Text, numbers and booleans become text where the view wants text. |
| `path` | `{"path": "/main/temp"}` | The same. |
| `type: text` | `{"path": "/id", "type": "text"}` | A number or boolean as text. |
| `type: int` | `{"path": "/pop", "type": "int"}` | A number or numeric text, rounded: `"84.6"` → `85`. |
| `type: time` | `{"path": "/dt", "type": "time", "unit": "s"}` | RFC 3339, `YYYY-MM-DD` or Unix time (`s` or `ms`) as an RFC 3339 time. |
| `map` | `{"path": "/code", "map": {"0": "clear", "61": "rain"}, "default": "unknown"}` | The value, as text, looked up in `map`; `default` when not found. |
| `const` | `{"const": "°C"}` | Fixed text or number. |
| `count` | `{"count": "/alerts"}` | The length of an array. |
| `concat` | `{"concat": [{"path": "/points", "type": "text"}, {"const": " points"}]}` | Up to 8 expressions joined as text. |

**Arrays: `each` and `max`.** A view key that is an array (`items`, `days`) takes an object with `each`, the pointer to an array in the answer, and one expression per item key, **relative to each element**:

```json
"items": {
  "each": "/results",
  "max": 10,
  "title": "/name",
  "url": "/link",
  "time": {"path": "/updated", "type": "time"}
}
```

`max` (optional) keeps at most that many items, never more than the view's limit. In `forecast` days, a `max` that is not a number is the day's highest temperature, not the item limit.

**Absent values.** An expression whose pointer leads nowhere, or to `null`, is **absent**: an optional key is left out of the value, an item missing a required key is skipped, a `concat` with an absent part is absent. A `map` with `default` still gives the default for a value that is present but not listed. A view key with nothing usable at all (no `items` array in the answer) gives an empty card, not an error.

## Views

Each view has its own keys ([reference](reference.md#views)) and a picture with an example value in the [views gallery](views.md), and NaviDock cleans every value before showing it: texts are cut to their lengths and lose control characters, addresses must be `http`/`https`, times must be RFC 3339, vocabularies are checked.

- **`list`**: rows with `title` (required), `url`, `source`, `time`, `summary` and a `level` mark (`info`, `warning`, `error`). Up to 50 rows. News, releases, alerts, search results.
- **`forecast`**: `place`, `issuedAt` and up to 7 `days`, each with `date`, `condition`, `min` and `max` (°C, integers) and an optional `precipProb` (0–100). `condition` must be one of NaviDock's conditions: `clear`, `partly-cloudy`, `cloudy`, `overcast`, `fog`, `drizzle`, `rain`, `showers`, `thunderstorm`, `snow`, `sleet`, `hail`, `windy`, `unknown`. Map the service's codes onto them with `map` and `"default": "unknown"`, as [forecast.json](examples/forecast.json) does; any other value makes the whole value `invalid_value`.
- **`progress`**: rows with `title` (required), `subtitle`, `summary`, `url`, `progress` (0–100), `state` (`active`, `paused`, `queued`, `warning`, `error`, `done`) and `eta`. Up to 50. Downloads, backups, jobs.
- **`counts`**: up to 20 tiles with `value` (a whole number ≥ 0, required) and a label: `label` from the answer, or `labelKey`, a key of your own `i18n` so it is translated (`{"const": "c.inbox"}`). Never both. Totals per library, per state, per type.
- **`gauge`**: up to 8 round meters with a `percent` (0–100, required), a label (`label` or `labelKey`, never both) and optionally a `value` and `unit` for the middle and a `level` mark that colours the ring. Use it for how full or how busy something is: CPU, memory, a disk, a blocked-requests rate. NaviDock does not turn a percentage into a level; map it yourself.
- **`chart`**: one small history line: an optional label, `unit`, fixed `min`/`max` scale, and up to 150 `points`, each with a time `t` and a number `v`. Use it when the service already returns its history (readings with times); a plugin cannot record readings itself, so a service that only gives the current number is not a fit. Of a longer history the last 150 points are kept. For several lines, add several cards.

`gauge` and `chart` exist from the NaviDock release after 1.1.1; older versions refuse a package that uses them with `unsupported_view`.

## The stat

With `"stat": true`, a card can be shown in the compact stat style: one big value with a unit and a label. The `stat` mapping fills it from the same answer:

```json
"stat": {
  "value": {"count": "/items"},
  "unit": {"const": "new"},
  "label": {"const": "Releases"},
  "condition": {"path": "/now/code", "map": {"0": "clear"}, "default": "unknown"}
}
```

`value` (up to 16 characters) is required for a stat to show; `unit` up to 8 characters, `label` up to 100, `condition` (a weather condition) draws an icon. See [Stat](reference.md#stat).

## Connections and secrets

Self-hosted services need the user's server address and, usually, an API key. Do not put either in card fields: declare a **connection**. The user creates it once in **Edit** → **Connections** (address and secret) and picks it in each card; the secret is stored apart from the dashboard, never exported, and added to requests by NaviDock. [with-connection.json](examples/with-connection.json) is a complete example.

```json
"connection": {
  "labelKey": "conn.label",
  "urlField": "url",
  "fields": [
    {"key": "url", "type": "url", "labelKey": "conn.url", "helpKey": "conn.url.help", "required": true}
  ],
  "secret": {"labelKey": "conn.token", "helpKey": "conn.token.help", "in": "header", "name": "Authorization", "prefix": "Token "}
}
```

**The manifest's `connection`** ([reference](reference.md#connection)):

- `labelKey`: the name of the connection kind in **Connections**.
- `fields`: up to 10 fields the connection holds (not `connection` fields).
- `urlField` (**required for plugins**): the key of a required `url` field among them, the address the user types. Its origin (scheme, host and port) is where requests with the secret may go. A fixed `origin` is refused for plugins (`manifest.connection.origin: unsupported_feature`): a plugin never chooses where the user's secret goes.
- `secret` (optional, [reference](reference.md#secret)): `in` is `"header"` or `"query"`, `name` the header or query parameter; for a header, `prefix` and `suffix` (e.g. `"Bearer "`) go around the value. `optional: true` lets requests go out without a secret when the user saved none. A secret header name follows the plugin's [header deny list](reference.md#denied-headers), except `Authorization`, which is what secret headers are for (`manifest.connection.secret.name: denied_header`).
- `insecureTls: true` lets users choose to skip certificate checks for their connection (self-signed certificates); only requests to that address skip them.

**The card's `connection` field.** A card that uses the connection has exactly one field of type `connection`, and it must be `required`. Only such a card may use `{{connection.<key>}}`.

**`{{connection.<key>}}` placeholders** follow the same rules as `{{options.<key>}}`: only `text`, `number`, `select` and `url` fields, path values escaped as one segment, query values query-escaped. The connection's url field may only stand at the very start of `url`, followed by `/`, `?` or nothing, and **a connection card's `url` must start with `{{connection.<urlField>}}`** (`invalid_placement` otherwise): its requests always start at the user's address.

```json
"fetch": {"url": "{{connection.url}}/api/statistics/", "data": {}}
```

**Where the secret goes.** NaviDock adds the secret only to requests to the connection's origin, and only under the **path** of the address the user typed: with `http://nas.lan:8000/paperless`, requests to `/paperless/…` carry it, anything else on that server is refused. A `.` or `..` segment (also escaped, `%2e%2e`, or before `;params`), a backslash, or an escape still present after decoding (`%252e`) is refused whatever it would resolve to (`blocked_address`). Redirects are followed hop by hop: a hop to another address loses the secret, and a hop back to the user's server after leaving it is refused, so no other server can choose which path of the user's server receives it. A URL typed without a path allows the whole origin; tell users in your `helpKey` to type the service's path when it has one.

**The plugin never sees the secret.** There is no plugin code to see it; NaviDock adds it to the request after your templates are filled in, replacing any header or query parameter of that name your `fetch` set. If the answer echoes the secret (8 characters or longer, as is, query- or path-escaped) and your mapping copies it into a value, the value is refused with **`invalid_value`**: map only what the card needs.

**No Test button.** Built-in connections can have a **Test** button; plugin connections have none. A wrong address or key shows up as the card's error (`upstream_unreachable`, `upstream_unauthorized`, `missing_secret`).

**How a saved secret is bound.** As the [M8f spec](../specs/m8f-plugin-connections.md) settles it (issue [#75](https://github.com/juanfranem/navidock/issues/75)):

> a secret is bound to the plugin id, its **source repository** and the address.

NaviDock sends a saved secret only for that plugin id installed from the same GitHub repository (letter case aside) and only to the origin it was saved for. Updates and rollbacks keep the repository, so they keep the key. The same id installed from another repository gets `missing_secret` and nothing is sent until the user types the key again. When a new version sends a saved secret elsewhere (header ↔ query parameter, or another name), the install and update previews warn the user before they accept it. Changing `secret.in` or `secret.name` is therefore a visible change for your users; avoid it.

**What this means for your users.** With a connection, your plugin can read anything the user's key can read under that address, through `GET` requests repeated every few minutes, and show it on a card. The preview says so. Ask for the narrowest key the service offers (read-only, scoped) and say so in `conn.token.help`.

## Permissions and destinations

NaviDock checks every request, and every redirect hop, before any connection is made. A request may go to:

1. **A declared host**: a `permissions.hosts` entry (`api.example.org`, an IP address, or `*.example.org` for its subdomains only), on ports 80 and 443. A fixed host in `url` must be one of them (`host_not_permitted`).
2. **The origin of a card's `url` field**: the address the user typed into that card, any port.
3. **The connection's origin**, for a card with a `connection` field, under the typed path as described above.

Anything else is `blocked_address`, including a redirect to another host, port or scheme. NaviDock's own outbound rules apply on top (for example, a redirect from a public address to a local one is refused).

Declare as few hosts as possible. Users see them all in the preview, and local hosts (`localhost`, private addresses, `.lan`, `.local`, `.internal`, `home.arpa`) and wide wildcards (`*.com`, `*.lan`) are marked. If your plugin talks to a server on the user's network, use a `url` field or a connection instead of a host entry.

## Translations

Every key the package names (`nameKey`, `descriptionKey`, card and field `labelKey`/`helpKey`, `choices`, connection and secret labels, constant `labelKey` of `counts`, `gauge` and `chart`) must have an **English** text in `manifest.i18n.en` (`missing_label` otherwise). Other locales are optional and may be partial: NaviDock's UI is in English and Spanish today, so an `es` block is welcome. A missing text falls back to English.

- Locales are `xx` or `xx-YY`; keys are 1–100 characters of `A-Z a-z 0-9 . _ -`.
- The plugin name is at most **60** characters, every other text at most **500**, in every locale.
- Texts must be plain: no control characters, bidirectional overrides or zero-width spaces (`invalid_text`). Zero-width joiners in emoji and scripts that need them are fine.
- Texts from the answer (titles, labels) are shown as they come; NaviDock does not translate them.

## Versions and releases

NaviDock installs from **GitHub releases** of your repository:

- The release **tag is `manifest.version`**, with or without a leading `v` (`v1.2.0` or `1.2.0`); a mismatch is `version_mismatch`. Versions are semantic versions `MAJOR.MINOR.PATCH`.
- The release must have an asset named exactly **`navidock-plugin.json`**.
- **Drafts and pre-releases are never offered**, nor tags with a pre-release part (`1.2.0-beta.1`) or that are not versions. Use them to test with `-check-plugin` and your own instance.
- NaviDock reads the **30 newest releases**. When adding a plugin it offers the newest version that passes the checks on that NaviDock; newer ones that fail are listed with their problem code.
- **`minHost`** is the oldest NaviDock release your package works with. A release older than `minHost` refuses the package (`host_too_old`) and falls back to an older version of your plugin, if one fits. Development builds of NaviDock ignore `minHost`. Set it when you use something a NaviDock release added; NaviDock's [releases](https://github.com/juanfranem/navidock/releases) say what each added.
- **Contract 1** is the only one so far. A future contract 2 would be refused by hosts that do not know it.
- **Ids are shared with built-ins**: if a future NaviDock release adds a built-in integration with your plugin's id, that release refuses your plugin (`id_taken`). Pick a specific id (`paperless-types` rather than `docs`).
- Do not replace the asset of a published release: GitHub lists a SHA-256 digest for each asset and NaviDock refuses a download that does not match it (`digest_mismatch`). Publish a new version instead.

## What users see when installing

Before installing, the preview shows (see [Reading the preview](../user/plugins.md#reading-the-preview)):

- the plugin's name and description (your `en` texts, or the user's language), the repository, version and release date, and the card types;
- **every host in `permissions.hosts`**, with local hosts and wide wildcards marked;
- for each card, **where its request goes** (a host, "the address in “Server”", or "the address in “Server” of the connection") and **which fields are sent**, with a warning when they travel over plain `http`;
- for a connection, that requests go to the address the user types and only under its path, and, for a secret: "The secret “API token” is sent only to that address, in the `Authorization` header; the plugin never sees it. With it, the plugin can read anything that secret allows under that address, through GET requests repeated every few minutes.";
- a warning when this version sends a saved secret elsewhere than where the user typed it;
- the **SHA-256** of the package; what the user approves is exactly that file.

Write `labelKey` texts and the description so this preview makes sense to someone who has never seen your plugin.

## Updates, rollback and the cache

- NaviDock never checks for updates by itself. In **Edit** → **Plugins**, **Check for updates** lists your newer releases; the user reviews the same preview (with hosts new in that version highlighted) and updates. An update must come from the same repository and have a higher version (`not_newer`).
- NaviDock keeps the previous version: **Roll back** switches to it without contacting GitHub.
- Installed packages are kept in NaviDock's data directory and re-checked at every start; a running dashboard never contacts GitHub.
- Card values are cached per card for `ttlSec` (at least 5 minutes). A cached value belongs to a plugin version: after an update or rollback, cards fetch again. After an error, NaviDock waits 5 minutes before trying again, then longer, up to `ttlSec`, while still showing the last good value.
- Keep card `type`s and field `key`s stable across versions: cards on dashboards store them. A card whose options no longer fit the new fields shows `invalid_options` until the user edits it.

## Troubleshooting

Run `navidock -check-plugin navidock-plugin.json` first. The most common problems:

| You see | Change |
|---|---|
| `invalid_json` | The file is not valid JSON (a trailing comma, a missing quote), or a value has the wrong type at that path. |
| `unknown_field` | A misspelt key (write keys exactly as listed), or a key at the wrong level. |
| `missing_label` | Add the text to `manifest.i18n.en`. |
| `version_mismatch` | The release tag and `manifest.version` differ. |
| `host_not_permitted` | Add the `url` host to `permissions.hosts`, or start the url with a `url` field. |
| `invalid_placement` | A placeholder in the host part, or the url field not at the start (followed by `/`, `?` or nothing); move values into the path or `query`. A connection card's url must start with `{{connection.<urlField>}}`. |
| `unknown_option` | The placeholder names a field the card does not have, or uses `{{connection.…}}` on a card without a `connection` field. |
| `denied_header` | That header cannot be set by a plugin; for credentials use a connection secret. |
| `invalid_expression` | Check the [expression forms](reference.md#expressions); arrays need `each`. |
| `unsupported_view` | Use `list`, `forecast`, `progress`, `counts`, `gauge` or `chart`. |
| `unsupported_feature` | Remove the key marked *built-ins only* in the reference. |
| `id_taken` | Pick another `manifest.id`. |

Every code is explained in the [problem codes](reference.md#problem-codes). When the package installs but a card shows an error, see the [value errors](reference.md#value-errors): `invalid_value` usually means a `forecast` condition outside the vocabulary, a negative `counts` value, or an answer that echoes the secret; `blocked_address` a redirect to an address the plugin may not reach.
