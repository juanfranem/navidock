# M8d — Plugins: install, update, roll back & remove from GitHub (server)

Design: [ADR 0021](../adr/0021-external-plugins-architecture.md) Decisions 1, 3 and 4. Depends on M8c. Maintainer answers ([#43](https://github.com/juanfranem/navidock/issues/43)): **Q3 = B, Q4 = A, Q7 = A, Q8 = A, 8.1(a)**, the answers the ACs below were written for.

## Goal
Through the API, an authorised user can preview a plugin from a GitHub repository URL, install the exact version they previewed, check for and apply updates, roll back to the previous version and remove a plugin, all without restarting NaviDock.

## Scope
- In: GitHub releases client (list + asset download) on the host outbound client; release selection; `<data>/plugins/` writes (atomic, `0600`/`0700`); catalog swap after each change; routes below with their access classes; one plugin operation at a time.
- Out: UI (M8e); background update checks (only if Q7 = B); signatures/allow-lists (only if Q4 = B/C); non-GitHub sources (only if Q8 = B).

## API (all *write* class for every method, `writeOnly`, as secret routes in ADR 0018; CSRF as other unsafe methods)
| Route | Does |
|---|---|
| `GET /api/plugins` | installed plugins: `{id, source, version, previousVersion?, installedAt, nameKey?, error?}` plus `i18n` for names |
| `POST /api/plugins/preview` `{source}` | lists installable versions (newest first) and the full preview of the newest compatible one: id, name, description, version, release date, hosts (`permissions.hosts`), card types, `sha256`; or `{source, version}` for a specific version |
| `POST /api/plugins` `{source, version, sha256}` | installs exactly that digest (else `409 digest_changed`) |
| `POST /api/plugins/{id}/check` | newer compatible versions of an installed plugin (no change) |
| `POST /api/plugins/{id}/update` `{version, sha256}` | replaces the current version, keeps the old one as `previous` |
| `POST /api/plugins/{id}/rollback` | swaps current and previous |
| `DELETE /api/plugins/{id}` | removes files and state entry; cards stay as external cards (`not_installed`) |

## Acceptance criteria
- [x] AC1 *(independent)*: route table lists every `/api/plugins…` route as *write* for every method; other methods → `405` with `Allow`; with a gate denying *write*, `401`/`403`; guests never reach them (route-table and gate tests).
- [x] AC2 *(Q3)*: with Q3 = B, every plugin route answers `403 {"error":"login_required"}` when the request has no signed-in user (login off and no trusted header), even though the gate allows *write*; with a session or trusted header user it proceeds. (Q3 = A: AC dropped; Q3 = C: `404` unless `NAVIDOCK_PLUGINS=on`.)
- [x] AC3 *(Q8)*: GitHub client against an `httptest` server standing in for `api.github.com` (base URL injected): `GET /repos/{o}/{r}/releases?per_page=30` with `Accept: application/vnd.github+json` and the NaviDock `User-Agent`; drafts and (8.1 (a)) pre-releases skipped; tags that are not semver skipped; releases without an asset named exactly `navidock-plugin.json` skipped; result sorted by semver, newest first. `404` → `source_not_found`, `403`/`429` with rate-limit headers → `github_rate_limited`; response bodies capped (list ≤ 1 MiB). Fixtures handcrafted from the GitHub REST docs in `internal/plugin/testdata/github/`.
- [x] AC4 *(Q8, Q4)*: download follows the asset's `browser_download_url` through redirects only to `https` hosts `github.com` / `*.githubusercontent.com` (test overrides the allowed hosts to the `httptest` host); body ≤ 256 KiB; if the release listed `digest: "sha256:<hex>"` for the asset it must match (`digest_mismatch`); the package is checked with `plugin.Parse` (expected version = tag) and the runtime before anything is written.
- [x] AC5 *(Q4)*: preview returns the newest version that passes `Parse` and the host's compatibility checks (older ones listed with their refusal code, e.g. `host_too_old`); install with a `sha256` different from the downloaded bytes → `409 digest_changed`, nothing written.
- [x] AC6 *(independent)*: install writes `plugins/<id>/<version>.json` then `state.json` (shared atomic writer; dir `0700`, files `0600`), then swaps the catalog; a failure at any step leaves the previous state and catalog intact (injected write failure test). Installing an id already installed → `409 already_installed`; an id equal to a built-in → `409 id_taken`; a second plugin from another source with the same id → `409 id_taken`.
- [x] AC7 *(Q7)*: `check` returns newer compatible versions only (one GitHub request, no state change); `update` installs the given version+digest, keeps the old file as `previous` (deleting any older one), swaps the catalog; `rollback` swaps current and previous (and `409 no_previous` without one); after update and rollback `/api/values` fetches with the new code path (cache key includes the version, M8b).
- [x] AC8 *(independent)*: `DELETE` removes the plugin's files and state entry and swaps the catalog; stored cards are untouched and report `not_installed`; the config ETag does not change.
- [x] AC9 *(independent)*: one plugin operation at a time (a second concurrent mutation → `409 busy`); preview/check/install each run under one 30 s deadline; at most 20 plugins installed (`too_many`); every outbound request goes through `outbound.NewClient` (a link-local redirect is refused).

## Design notes
- Files: `internal/plugin/github.go` (client, release selection), `internal/plugin/store.go` (`state.json`, files, `Install/Update/Rollback/Remove` returning the new plugin set), `internal/server/plugins.go` (handlers; calls `Catalog.Swap` with built-ins + plugins).
- Sources are compared case-insensitively (GitHub owner and repository names are case-insensitive): `plugin.ParseSource` keeps the case as typed, so matching an installed plugin, a second install from "another source" (AC6) and update checks compare canonical sources with `strings.EqualFold`; `state.json` stores the source as first installed.
- The GitHub client never sends credentials (unauthenticated, 60 requests/hour is ample for on-demand use); no GitHub token setting in M8.
- Release JSON fields used: `tag_name`, `draft`, `prerelease`, `published_at`, `assets[].name`, `assets[].browser_download_url`, `assets[].size`, `assets[].digest` (optional).
- Error responses use the existing `{"error": code}` shape (ADR 0005); package problems return `422 {"error":"invalid_plugin","problems":[{path,code}]}` so the author can see what failed.

Choices made during implementation (closest to the spec and ADR 0021):
- **Release selection**: a tag that is a semver pre-release (`v1.4.0-beta.1`) is skipped even when GitHub does not flag the release as a pre-release (Q8.1 (a)); if two tags give the same version (`v1.0.0`, `1.0.0`) the first one listed wins. A `digest` other than `sha256:` is ignored.
- **Preview** walks the releases newest first, downloading and parsing each until one is accepted: the newer ones are listed with the code they were refused with, the older ones are listed without one (not downloaded). No compatible version → `422 {"error":"no_compatible_version","versions":[…]}`. With `version`, a refused package is `422 invalid_plugin`. The answer is `{source, versions:[{version, publishedAt, error?}], plugin:{id, version, publishedAt, sha256, nameKey, descriptionKey, hosts, cards:[{type, labelKey}], i18n}}`, `i18n` holding only the name, description and card label texts. M8e added derived fields: `hostRisks` (`{<host>: "loopback"|"private"|"wide_wildcard"}`, risky entries only; local-only names such as `*.home.arpa` are `private`), per card `host` (a fixed host, with its `scheme`) or `urlField` (`{key, labelKey}`) plus `fields` (`[{key, labelKey}]`, the other fields sent), with those field labels in `i18n`; the list items carry the installed version's `hosts`.
- **Check** is one API request and downloads nothing, so it lists newer versions by semver only; their compatibility is shown when the UI previews `{source, version}` to get the digest for `update`.
- **Update** only moves to a newer version (`409 not_newer`); going back is `rollback`. A source maps to one plugin: installing a source that is already installed (whatever its id) is `409 already_installed`.
- **Answers**: install `201`, update and rollback `200`, each with the `GET /api/plugins` body; `DELETE` `204`. The list's `i18n` is `{<id>: {<locale>: {<nameKey>: text}}}` (ids may share key names). An installed plugin's `error` is its load code, or `not_loaded` when the catalog does not serve it (started with `-no-plugins`).
- **Status codes**: `404` `source_not_found`, `version_not_found`, `not_installed`; `409` `digest_changed`, `already_installed`, `id_taken`, `too_many`, `no_previous`, `not_newer`, `busy`; `422` `invalid_source`, `invalid_request` (missing field), `invalid_plugin`, `no_compatible_version`; `429` `github_rate_limited` with `Retry-After` and `resetAt` when GitHub sent the reset time; `502` `github_unavailable`, `download_blocked`, `digest_mismatch`.
- **Who**: the signed-in check runs before the body is read. With login off a leftover session cookie does not count; only a trusted proxy's header names a user.
- **`-no-plugins`**: the routes still work (so a bad plugin can be removed); changes are checked and written, but the catalog keeps the built-ins only until a restart.
- **Hosts**: the list request may only go to the API host, the download and each redirect hop only to `DownloadHosts`, all https, checked before connecting, on top of the outbound client (`NoLocalAfterPublic`, one client per request). `internal/plugin/github.go` is host code: it builds its client with `outbound.NewClient` and wraps the transport with the GitHub host guard; only the line declaring the injectable client (`GitHub.NewClient`) carries a `//nolint:forbidigo`.
- **Package files during a change**: a change never deletes a file the previous `state.json` still lists. Updating to the version kept as `previous` (after a rollback) keeps that file; if the change fails, whatever was at the new file's path (e.g. the previous version, or older bytes of a re-published release) is written back instead of deleted. `state.json` is the commit point; a crash between the package write and the state write can leave such a previous file with the new bytes, which start-up reports as `checksum_mismatch` for that version only when it is rolled back to (accepted: rare, visible, and recoverable by updating again). `ReadState` checks `previous.version` like `version`, since it names files.
- **Previews** run one at a time (a second concurrent one gets `409 busy`, without contacting GitHub): each can download up to 30 releases against the anonymous 60/hour quota. Previews have their own lock, so they do not block changes.
- **Audit**: `digest_changed` and `digest_mismatch` refusals are logged at Warn with id (update), source, version, the confirmed digest, the actual digest (and the listed one for `digest_mismatch`), the caller and the client IP; successful changes are logged at Info as before.
- A plugin with id `preview` is removed with `DELETE /api/plugins/preview` (that path is the preview route; it hands `DELETE` to removal).

## Security considerations
- Fixed, https-only hosts for every download (Q8 = A); bodies capped; the outbound rules apply (no local addresses reachable through GitHub redirects since they are https to public GitHub hosts and "no local after public" applies).
- The user confirms a specific digest; nothing installs or updates without an explicit request (Q7 = A).
- State and packages live in the data dir (never in config export); start-up re-checks digests (M8c).
- Who may call these routes is Q3; recovery with `-no-plugins`.

## Test strategy
`httptest` servers impersonating the GitHub API and asset host with handcrafted fixtures (releases list with a draft, a pre-release, a non-semver tag, a release without the asset, a digest), temp data dirs, injected write failures, server tests through `server.New`. Never the network.

## Risks / open questions
- GitHub may change the asset download redirect host; the allowed-host list is one constant and tests pin today's behaviour.
- Unauthenticated rate limit is per IP; shared IPs (CGNAT) could hit it. `github_rate_limited` is shown with the reset time.
