# 0021 — External plugins: package, source, versions, storage and live catalog

Status: accepted. The maintainer answered the M8 security questions in [#43](https://github.com/juanfranem/navidock/issues/43) on 2026-12-07 with `1A 2A 3B 4A 5A 6B 7A 8A 8.1(a)`, the recommended options:
- **Q1 = A**: declarative plugins only; no third-party code runs ([ADR 0022](0022-declarative-plugin-runtime.md) is accepted).
- **Q2 = A**: nothing from a plugin runs in the browser; plugins render only through host views. CSP unchanged.
- **Q3 = B**: only a signed-in user may install, update, roll back or remove plugins (`403 login_required` while nobody is signed in, even with login off). Plugin routes are write class for every method.
- **Q4 = A**: trust on install, pinned: the user confirms the exact package SHA-256 shown in the preview; it is stored and re-checked at every start.
- **Q5 = A**: requests reach only the hosts the plugin declares plus the origin of a `url` field the user typed in that card, on top of the `internal/outbound` rules, checked on every redirect hop.
- **Q6 = B**: secrets only through M4d connections, injected by the host into requests to that connection's origin. Until M4d is merged (#35), plugins have no secrets, and the install preview warns that a plugin's text fields are stored in plain text in `config.json` and its export.
- **Q7 = A**: updates are manual and on demand; the previous version is kept for one-click rollback.
- **Q8 = A, 8.1(a)**: GitHub releases only (https), never pre-releases.

The original question text is kept in [spec M8a](../specs/m8a-plugin-package.md#open-questions-for-the-maintainer).

## Context
M8 lets users "install cards/integrations from a GitHub repo URL (like Jellyfin plugin repositories)". ADR 0014 fixed that external plugins use **the same contract as built-ins**: the manifest JSON, field schema (ADR 0015), host views and value validation (ADR 0017), cache and values API (ADR 0016), outbound client and access classes (ADR 0018). M8 only adds an adapter `Integration` plus loading. ADR 0014 also left open "whether uninstalled plugin types are kept as placeholders".

Constraints: one static Go binary (`CGO_ENABLED=0`, Docker images linux/amd64 + arm64), idle RAM < 50 MB, initial JS < 150 kB gzip, standard library first, strict config validation (ADR 0004), secrets never in `config.json` or its export (ADR 0003/0005), the integration registry is built once at start-up today (`cmd/navidock/main.go`) and handed to `config.Store`, `server` and the `Fetcher`.

Prior art:
- **Jellyfin**: a *repository* is a URL to a `manifest.json` listing plugins, each with `guid`, `name`, `owner`, `category` and `versions[]` (`version`, `changelog`, `targetAbi`, `sourceUrl`, `checksum`, `timestamp`); the server installs a .NET assembly in-process and needs a restart ([plugins](https://jellyfin.org/docs/general/server/plugins/), [repository format](https://jellyfin.org/posts/plugin-updates/)).
- **HACS** (Home Assistant): one GitHub repository = one item, `hacs.json` in the root, the remote version is the latest GitHub **release** tag ("just publishing tags is not enough"), minimum host version in the manifest ([publish](https://www.hacs.xyz/docs/publish/start/)).
- **GitHub REST**: `GET /repos/{owner}/{repo}/releases` lists releases with `tag_name`, `draft`, `prerelease` and `assets[]` (`name`, `browser_download_url`, `digest`); unauthenticated clients get 60 requests per hour ([releases](https://docs.github.com/en/rest/releases/releases), [rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api)).
- **Go `plugin`** needs cgo and the identical toolchain, so native in-process plugins are not possible for a static binary (ADR 0014).

## Decision 1 — Source and versions: one GitHub repository = one plugin, versions are GitHub releases
Status of this decision: GitHub releases as the only source is **pending Q8 ([#43](https://github.com/juanfranem/navidock/issues/43)), recommended A**. The source and version formats below are needed whatever the answer and are implemented in M8a.

Options:
1. **HACS model**: the user pastes a repository URL; each published (non-draft) release whose tag is a semantic version and that carries the asset `navidock-plugin.json` is an installable version. *Chosen.*
2. **Jellyfin model**: the user adds an index URL (any https host) listing many plugins and their download URLs. One URL gives many plugins, but authors must maintain a second file, and fetching from arbitrary hosts widens the outbound surface (that is Q8 B).
3. **Default branch**: install whatever is on `main`. No versions, no rollback target, the code changes under the user.

Details:
- Accepted input forms: `https://github.com/<owner>/<repo>`, `github.com/<owner>/<repo>`, `<owner>/<repo>`, each optionally ending in `/` or `.git`. Canonical form `github.com/<owner>/<repo>`; owner `^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`, repo `^[A-Za-z0-9._-]{1,100}$` and not `.`/`..`.
- Version = release tag without a leading `v`, which must be `MAJOR.MINOR.PATCH` with an optional `-prerelease` (semver 2.0 precedence, build metadata refused). An in-house comparison (~60 lines, table-tested) instead of `golang.org/x/mod/semver`, because only this subset is needed.
- Drafts are never offered; pre-releases are not offered unless Q8.1 says otherwise.
- At most the 30 newest releases are read (one API call, `per_page=30`); install and update are each at most two GitHub requests (list + download), all on demand, never in the background (unless Q7 = B).
- Hosts: `api.github.com` for the list, `github.com` + `*.githubusercontent.com` for the asset download redirect; https only. The base URL is an unexported constructor parameter so tests point it at `httptest` (the ADR 0018 AEMET pattern).

## Decision 2 — Package: one JSON document per version
Options:
1. **A single release asset `navidock-plugin.json`** (≤ 256 KiB): the ADR 0014 manifest plus a small envelope. Parsed with `encoding/json`, no archive handling, easy to review on GitHub. *Chosen.* If Q1 = B (WebAssembly), a second asset `navidock-plugin.wasm` is added and the JSON pins its SHA-256; nothing else changes.
2. **A zip archive** (manifest, translations, code). Familiar, but needs zip-bomb limits and path-traversal checks for no benefit while the package is data.
3. **The repository tree itself** (files read from the tagged commit). No build step for authors, but many requests per install against a 60/hour limit.

Format (`format: 1`):
```json
{
  "format": 1,
  "runtime": "declarative",
  "minHost": "1.0.0",
  "nameKey": "plugin.name",
  "descriptionKey": "plugin.description",
  "permissions": { "hosts": ["api.example.org"] },
  "manifest": {
    "id": "pihole", "version": "1.2.0", "contract": 1,
    "cards": [ { "type": "pihole.summary", "labelKey": "card.summary", "fields": [ … ],
                 "view": "list", "stat": true, "ttlSec": 300, "w": 2, "h": 2,
                 "fetch": { … runtime-specific … } } ],
    "i18n": { "en": { … }, "es": { … } }
  }
}
```
- `manifest` is exactly the JSON `GET /api/integrations` serves (ADR 0014) plus, per card, the runtime-specific `fetch` block. The loader parses it into `integration.Manifest` (it now needs to unmarshal `ttlSec`/`w`/`h`, the inverse of `CardSpec.MarshalJSON`).
- Checks: everything `NewRegistry` checks for built-ins, with two relaxations for third-party authors: only `en` is mandatory (`es` optional; the UI already falls back to `en`, ADR 0015), and `nameKey`/`descriptionKey` must exist in `en`. `manifest.version` must equal the release version; `contract` must equal `integration.ContractVersion`; every card's `view` must be one this host renders (so a plugin built for a later host with new views is refused as `unsupported_view`, not half-shown); `minHost` (optional) ≤ this NaviDock's version (development builds skip the check); `runtime` must be one the host implements; `permissions` and `fetch` are checked by that runtime.
- Plugin ids live in the same namespace as built-ins; a plugin whose id is a built-in id is refused (`id_taken`), at install and again at start-up (a later NaviDock may add a built-in with that id: the built-in wins and the plugin is reported as broken).

## Decision 3 — Storage: data dir, not the config document
Options:
1. **`<data>/plugins/`**, separate from `config.json` and never exported: `state.json` (`0600`, shared atomic writer) lists installed plugins `{id, source, version, sha256, installedAt, previous?: {version, sha256}}`; packages are stored as `<data>/plugins/<id>/<version>.json` (current and previous only). *Chosen.*
2. **In `config.json`** (`plugins: [...]`). One file, but importing a config would install code from the network, and the export would carry it.
3. **Re-download on every start.** Nothing on disk, but start-up needs GitHub and a deleted release breaks a working dashboard.

At start-up each installed package is read, its SHA-256 compared with `state.json`, and checked as at install time. A plugin that fails is **not fatal** (unlike a bad built-in): it is left out of the catalog and reported with an error code in the plugins list; its cards show `plugin_error`. A start flag `-no-plugins` (env `NAVIDOCK_NO_PLUGINS=1`) starts without loading any plugin, as a recovery path like `-reset-auth` and `?safe`.

## Decision 4 — Live catalog instead of restart-to-install
Options:
1. **Swappable catalog**: `integration.Catalog` holds the current immutable `*Registry` in an `atomic.Pointer` plus a generation counter; install/update/rollback/remove build a new registry (built-ins + loaded plugins) and swap it. `config.Store`, the server handlers and the `Fetcher` read `Catalog.Current()` per call. *Chosen.*
2. **Restart required** (Jellyfin). Simplest, but NaviDock cannot restart its own container, so "everything configurable from the panel" breaks.
3. **Mutable registry with locks.** Works, but every reader takes a lock and a half-applied change is possible; immutable snapshots are simpler to reason about.

- The cache key (ADR 0016) also includes the integration's `Manifest.Version`, so values from an old plugin version are never served after an update; when the catalog generation changes the values handler rebuilds its card index and calls `Retain`, as it does on a config change.
- `GET /api/integrations` serves `Current()`; the UI reloads the catalog after any plugin action.

## Decision 5 — Cards of plugins that are not installed
Options:
1. **Config validity never depends on installed plugins.** A card whose type is `<id>.<name>` (the ADR 0014 pattern) with an `id` that is not a built-in id is an *external card*: accepted by `config.Validate` whether or not the plugin is installed; `options` must be a JSON object ≤ 8 KiB (re-encoded canonically), `variant` `compact` or `stat`. Its options are checked against the plugin's fields **at fetch time** (`invalid_options`) and live in the edit form (the shared TS validator). *Chosen.*
2. **Strict while installed, lenient while not.** Catches bad options on save, but installing, updating or removing a plugin could turn a stored config invalid, and `config.Load` would then refuse to start.
3. **Refuse unknown types (today).** Uninstalling a plugin, or importing a config from another instance, would fail.

Consequences of 1: a typo in a hand-edited built-in-looking type (e.g. `nwes.feed`) is accepted and shown as "plugin `nwes` is not installed" instead of `unknown_type` at load; acceptable and visible. Built-in card types stay strictly validated on save. This changes what a valid config is, so it bumps `config.CurrentVersion` (no data migration: every v7 file stays valid) and `SCHEMA_VERSION` in `web/e2e/helpers.ts`.

New value error codes (ADR 0017, translated by the UI): `not_installed` (no plugin with that id), `plugin_error` (installed but failed to load), `invalid_options` (options do not match the installed version's fields).

## Consequences
- M8 is split into M8a–M8e (roadmap): package format and versions (M8a) and the live catalog with external cards (M8b) need no maintainer answer; the runtime (M8c), install/update from GitHub (M8d) and the UI (M8e) wait for the M8 questions.
- Plugins cost no RAM when none is installed; each installed declarative plugin is a parsed manifest (a few KiB). The UI gains one "Plugins" dialog (lazy-loaded, outside the initial bundle).
- Nothing in this design runs third-party code; whether any ever does is Q1.
- Config export/import never carries plugins; an imported config with plugin cards shows them as "not installed" until the owner installs the plugin.
