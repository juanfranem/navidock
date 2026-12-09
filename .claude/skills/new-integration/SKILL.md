---
name: new-integration
description: Add a built-in NaviDock integration (a Go package under internal/integration with its own card types). Use when a milestone adds a service such as AEMET, Jellyfin, the *arr apps, Home Assistant or Unraid.
model: sonnet
---

# New built-in integration

The contract is in ADR 0014–0018 and 0023; `internal/integration/news` (M4e) is the worked example. Follow the `milestone` skill for the cycle; this is the recipe for the code.

## 1. Package layout

`internal/integration/<id>/`

- `<id>.go`: `type X struct{}`, `func New() X`, `Manifest()`, `Fetch()`; option struct decoded from `card.Options` (already validated and canonical).
- Parsing in its own file when it is more than a few lines (`parse.go`).
- `<id>_test.go` + `testdata/` fixtures.
- Shared helpers live next to it, not inside it: `integration.StatusError`, `integration.ReadBody`, `integration/textenc` (single-byte encodings → UTF-8).

## 2. Manifest and texts

- `ID` = package name; card types `<id>.<name>`; `Contract: integration.ContractVersion`; `Version` starts at `1.0.0` and is bumped when the value shape or meaning changes (it is part of the cache key).
- Fields use the field schema (ADR 0015): `text`, `url`, `number`, `boolean`, `select`, `list`, `connection`. Defaults in the manifest, never hard-coded in `Fetch` only (but `Fetch` still copes with a missing optional value).
- `View` is `list`, `forecast` or `progress` (ADR 0024: things under way — now playing, download queues — with `title`, `subtitle`, `summary`, `url`, integer `progress` 0–100, `state` from `integration.States`, `eta`); set `Stat: true` only if `Fetch` fills `Value.Stat`. A stat that is just a count leaves `Label` empty: the UI shows the card type's name. Pick `TTL` from the upstream's update rate and rate limits (built-in floor 10 s, plugins 5 min, ADR 0032: go below 5 min only for the user's own LAN services without rate limits or quotas — Home Assistant 15 s, Jellyfin now playing 30 s — never for public APIs; the board polls at the shortest TTL it shows, 10–60 s); default size `W`×`H` in grid units.
- `View` can also be `status` (rows with a state, usage and temperature, ADR 0042: build it with `integration.StatusData`/`StatusRow`, map upstream states onto `integration.StatusStates`, sizes in bytes, unknown → `unknown`; `internal/integration/unraid` is the example); set `Stat: true` only if `Fetch` fills `Value.Stat`. Pick `TTL` from the upstream's update rate and rate limits; default size `W`×`H` in grid units.
- `View` can also be `counts` (a few named numbers, ADR 0024: build it with `integration.CountsData`/`CountItem`, ≤ 20 items, whole `Value` ≥ 0; `Label` is data text such as a name the user chose, `LabelKey` a key of your own manifest's `I18n` for fixed words, never both; the UI formats the numbers in the user's locale; `internal/integration/jellyfin` `libraries.go` is the example, with bounded parallel requests and per-item failures left out).
- `View` can also be `entities` (rows of named things with a state, ADR 0031: build it with `integration.EntitiesData`/`Entity`; map upstream states onto `integration.EntityStates` words (`stateKey`, translated by the UI) or leave the raw `state` + `unit`, kinds `sensor`/`binary`/`toggle` with `on` for the last two, icons from `integration.EntityIcons`; a missing item is a `not_found` row, not a card error; `internal/integration/homeassistant` is the example). Rows are read-only; actions come with ADR 0043.
- `View` can also be `gauge` (round meters, ADR 0059: build it with `integration.GaugeData`/`GaugeItem`, ≤ 8 items; `Percent` a whole 0–100 fills the ring, optional `Value` (a `*float64`, shown in the middle in the user's locale) with `Unit`, optional `Level` from `integration.Levels`: you decide it, the host never derives it from `Percent`; `Label` or `LabelKey`, never both) or `chart` (small history lines, ADR 0059: `integration.ChartData`/`ChartSeries`/`ChartPoint`, ≤ 4 series of ≤ 150 points oldest first, `T` RFC 3339, `V` a `*float64` with nil for a hole, optional fixed `Min`/`Max`; map the history your service already returns, thin it yourself above 150 points; for a service that only gives a current number, call `env.Record("load", n)` in `Fetch` and put the returned points in the series: the host keeps them in memory keyed by the card's cache key and the series name, oldest first with the new point last, a `nil` V where a long pause (> max(3 × TTL, 2 min)) left a hole; at most 150 points per series, 4 series per card (`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$` names), 200 in all (the least recently written is evicted); `Retain` drops removed cards, a restart empties it, so say so in the card's user docs; a sample is taken at each fetch, so the cadence is the card's TTL; `Env.Record` returns just the new point where the host gives no recorder (unit tests, tests of connections, actions, images); plugins cannot use it and return ready-made points). Both may set `Stat: true`; their data is checked by `CheckValueWith` like the other views.
- `list` items may carry a `titleKey` (a key of your own manifest's `I18n`, ADR 0045) to name fixed words such as Frigate's labels in the reader's language; `title` stays required as the fallback.
- `list` items may carry a `level` (`info | warning | error`, ADR 0024) for health-style cards; the UI draws a labelled marker. Map upstream severities onto it (e.g. Servarr `notice` → `info`) and leave `ok` results out.
- Servarr apps (Sonarr, Radarr, Lidarr): build on `internal/integration/arr` (ADR 0027) — `arr.Connection()` + `arr.ConnectionI18n(app, example)`, `arr.TestStatus`, `Client.Health`/`Queue`/`Calendar`, `arr.ListValue`; the app package only maps its embedded items (`internal/integration/sonarr` is the example).
- Card names are lowercase with hyphens (`jellyfin.now-playing`, not `nowPlaying`).
- Names of people (users, device names) in a value are opt-in per card (`showUsers`-style boolean, default off) and left out of the value — not just hidden — when off (ADR 0025 Decision 3; `internal/integration/jellyfin` M5b).
- Every `labelKey`/`helpKey` exists in `I18n["en"]` and `I18n["es"]`. Help texts say what to type, not how the code works.

## 3. Fetch

- All network access through `env.HTTP` with `http.NewRequestWithContext(ctx, …)`; never `http.Get`, never a client of your own. The host's client applies the outbound rules (no link-local/metadata, no local address after a public one, ≤ 3 redirects).
- Map statuses with `integration.StatusError(resp.StatusCode)`; read bodies with `integration.ReadBody(resp, limit)` (pick a limit for the service, close on every path).
- Anything unparseable is `&integration.Error{Code: integration.CodeInvalidResponse, Err: err}`. Leave transport errors as they are: the fetcher turns them into `upstream_unreachable`, `upstream_timeout` or `blocked_address`.
- Return plain text and http/https links only; `integration.CheckValue` cleans and cuts again, and a value over 64 KiB fails, so trim long lists yourself (see `news.listData`).
- RSS/Atom feeds: parse with `internal/integration/feed` (`feed.Parse`, hardened, keeps `Published` and `Updated`); never a parser of your own. `internal/integration/youtube` (M7a) is the example with a fixed origin.
- XML: `Strict = true`, `CharsetReader = textenc.Reader`, `Entity = xml.HTMLEntity` only if the format allows HTML entities; `encoding/xml` never expands DTDs. JSON: decode into small structs.
- Concurrency inside one fetch is bounded (news: 2 at a time) and stops with `ctx`.

## 4. Connections and secrets (ADR 0023)

Only for services with a base URL or credentials shared by several cards: declare `Manifest.Connection` (`URLField` or a fixed `Origin`, optional `Secret`, `InsecureTLS` only if self-signed certificates are expected) and a `connection` field on the card. `Fetch` reads `card.Connection` (options, origin); the host injects the secret header and keeps certificate skipping to that origin. Public services with no key (feeds) need none. `internal/integration/aemet` (M4f) is the worked example:

- **Never read or log the secret**: it is not in `Card` or `Env`. The host adds it to every request whose origin is the connection's, and to no other.
- **Where the secret goes**: `SecretSpec{In: "header", Name, Prefix, Suffix}` or `{In: "query", Name}`. The host sends `Prefix + value + Suffix`; `Prefix` and `Suffix` are header-only constants (≤ 32 printable ASCII), e.g. `Bearer ` or Jellyfin's `MediaBrowser Token="` + `"`. `internal/integration/jellyfin` (M5a) is the example of a user-typed URL: sub-path kept, `InsecureTLS`, links built only from the connection URL plus a validated id.
- **Fixed upstream**: keep the base URL in the struct (`New()` for the real service, an unexported `newWithBase` for tests) and derive `Origin` from it, so tests against `httptest` (http on loopback is accepted) get the key injected too.
- **Follow-up URLs** from a response (AEMET's `datos`) are followed only on the same scheme and host; anything else is `invalid_response` with no request.
- **Optional secret** (`SecretSpec.Optional`, ADR 0045): the connection also works without one (Frigate's port 5000); without a secret bound to it the host sends none.
- **Private integrations** (`Manifest.Private`, ADR 0033 Q7 = B): cameras and similar; guests get `sign_in_required` and the card is not fetched for them (`internal/integration/frigate`).
- **Images** (built-ins only, ADR 0047): implement `integration.Imager` (`ImageTargets` from the saved options and/or the last value, `ImageURL` on the connection's origin, both pure); the host fetches, checks (JPEG/PNG/WebP, ≤ 2 MiB), caches and serves them at `/api/cards/{cardId}/image?target=…`. Use the `image` view for a card that is one image, or `image: "card-image:<target>"` on `list` items (`internal/integration/frigate` `images.go`).
- **Implement `ConnectionTester`** with one cheap request so the dialog's "Test" works; map its errors like `Fetch`.
- **Tests**: run at least one fetch through `integration.NewFetcher` with an in-memory `SecretSource` and assert the header on the `httptest` side, plus one with no secret asserting `missing_secret` and no request.
- Help texts say where the user gets the key and whether it expires.

## 5. Fixtures and tests

- Fixtures are handcrafted or recorded from the service's **official API docs**; cite the doc in the spec's Test strategy. No real responses with personal data, no secrets.
- Serve them with `httptest`; never the network. Build `env.HTTP` with `outbound.NewClient(outbound.Options{…, NoLocalAfterPublic: true})` so tests see the same rules as production; `outbound.SetPublicForTest` (tests only, lint-enforced) simulates a public address for redirect tests.
- Table tests for: the happy path per format/variant, every status mapping, invalid bodies, size cap, redirects, encodings if text, and a `CheckValue` round trip of what `Fetch` returns.
- `TestManifestIsValid`-style test: `integration.NewRegistry(New())` passes and option validation behaves (required, ranges, list limits).

## 6. Registration and end-to-end

- Add `x.New()` to `builtin.All()` (`internal/integration/builtin`); its test checks every manifest.
- A Playwright flow against the real server: add the card through the UI, save, see its value. Serve upstream data from a local server started in the test file (see `web/e2e/news.e2e.ts`), never an external URL.
- Document the integration (the docs tests fail otherwise): a tile in its category of `docs/user/integrations.md` and a page `docs/user/integrations/<id>.md` (template in `docs/about/documentation.md`, "Integration pages"). The page opens with `# Name`, then `**Category:** [<Category title>](../integrations.md#<anchor>)`, then an intro ending with `Add its cards in edit mode with **+ Add card**; the options of every card type are also in the [card gallery](../cards.md).`; its Connect section links `../integrations.md#before-you-connect` (or says "No connection needed"). Then Cards, Key permissions, Options, Refresh (every card type with its TTL) and What guests see.
