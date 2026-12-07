# M8d — Plugins: install, update, roll back & remove from GitHub (server)

Design: [ADR 0021](../adr/0021-external-plugins-architecture.md) Decisions 1, 3 and 4. Depends on M8c. Waits for the maintainer: **Q3** (who), **Q4** (trust/integrity), **Q7** (updates), **Q8** (sources). Questions: [M8a](m8a-plugin-package.md#open-questions-for-the-maintainer). The ACs are written for the recommended answers (`3B 4A 7A 8A 8.1(a)`); ACs marked *(independent)* hold for any answer.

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
- [ ] AC1 *(independent)*: route table lists every `/api/plugins…` route as *write* for every method; other methods → `405` with `Allow`; with a gate denying *write*, `401`/`403`; guests never reach them (route-table and gate tests).
- [ ] AC2 *(Q3)*: with Q3 = B, every plugin route answers `403 {"error":"login_required"}` when the request has no signed-in user (login off and no trusted header), even though the gate allows *write*; with a session or trusted header user it proceeds. (Q3 = A: AC dropped; Q3 = C: `404` unless `NAVIDOCK_PLUGINS=on`.)
- [ ] AC3 *(Q8)*: GitHub client against an `httptest` server standing in for `api.github.com` (base URL injected): `GET /repos/{o}/{r}/releases?per_page=30` with `Accept: application/vnd.github+json` and the NaviDock `User-Agent`; drafts and (8.1 (a)) pre-releases skipped; tags that are not semver skipped; releases without an asset named exactly `navidock-plugin.json` skipped; result sorted by semver, newest first. `404` → `source_not_found`, `403`/`429` with rate-limit headers → `github_rate_limited`; response bodies capped (list ≤ 1 MiB). Fixtures handcrafted from the GitHub REST docs in `internal/plugin/testdata/github/`.
- [ ] AC4 *(Q8, Q4)*: download follows the asset's `browser_download_url` through redirects only to `https` hosts `github.com` / `*.githubusercontent.com` (test overrides the allowed hosts to the `httptest` host); body ≤ 256 KiB; if the release listed `digest: "sha256:<hex>"` for the asset it must match (`digest_mismatch`); the package is checked with `plugin.Parse` (expected version = tag) and the runtime before anything is written.
- [ ] AC5 *(Q4)*: preview returns the newest version that passes `Parse` and the host's compatibility checks (older ones listed with their refusal code, e.g. `host_too_old`); install with a `sha256` different from the downloaded bytes → `409 digest_changed`, nothing written.
- [ ] AC6 *(independent)*: install writes `plugins/<id>/<version>.json` then `state.json` (shared atomic writer; dir `0700`, files `0600`), then swaps the catalog; a failure at any step leaves the previous state and catalog intact (injected write failure test). Installing an id already installed → `409 already_installed`; an id equal to a built-in → `409 id_taken`; a second plugin from another source with the same id → `409 id_taken`.
- [ ] AC7 *(Q7)*: `check` returns newer compatible versions only (one GitHub request, no state change); `update` installs the given version+digest, keeps the old file as `previous` (deleting any older one), swaps the catalog; `rollback` swaps current and previous (and `409 no_previous` without one); after update and rollback `/api/values` fetches with the new code path (cache key includes the version, M8b).
- [ ] AC8 *(independent)*: `DELETE` removes the plugin's files and state entry and swaps the catalog; stored cards are untouched and report `not_installed`; the config ETag does not change.
- [ ] AC9 *(independent)*: one plugin operation at a time (a second concurrent mutation → `409 busy`); preview/check/install each run under one 30 s deadline; at most 20 plugins installed (`too_many`); every outbound request goes through `outbound.NewClient` (a link-local redirect is refused).

## Design notes
- Files: `internal/plugin/github.go` (client, release selection), `internal/plugin/store.go` (`state.json`, files, `Install/Update/Rollback/Remove` returning the new plugin set), `internal/server/plugins.go` (handlers; calls `Catalog.Swap` with built-ins + plugins).
- Sources are compared case-insensitively (GitHub owner and repository names are case-insensitive): `plugin.ParseSource` keeps the case as typed, so matching an installed plugin, a second install from "another source" (AC6) and update checks compare canonical sources with `strings.EqualFold`; `state.json` stores the source as first installed.
- The GitHub client never sends credentials (unauthenticated, 60 requests/hour is ample for on-demand use); no GitHub token setting in M8.
- Release JSON fields used: `tag_name`, `draft`, `prerelease`, `published_at`, `assets[].name`, `assets[].browser_download_url`, `assets[].size`, `assets[].digest` (optional).
- Error responses use the existing `{"error": code}` shape (ADR 0005); package problems return `422 {"error":"invalid_plugin","problems":[{path,code}]}` so the author can see what failed.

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
