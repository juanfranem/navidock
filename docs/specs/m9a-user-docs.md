# M9a — Release 1.0: user documentation

Design: [ADR 0054](../adr/0054-documentation-layout-and-checks.md) (Markdown in `docs/`, offline checks), [ADR 0051](../adr/0051-versioning.md) (versions shown to users), [ADR 0053](../adr/0053-ghcr-image-and-binaries.md) (image name, platforms, tags). Depends on M8e. Plugin connections (M8f) are added to the plugins page in M9c.

## Goal
A self-hoster can install, configure, use, back up, upgrade and recover NaviDock from documentation alone, starting at the README, and the docs cannot silently fall behind the code's flags, environment variables and built-in cards.

## Scope
- In: a short README; `docs/user/` pages; the link/anchor/image checker and the two coverage tests; moving (not losing) every section of today's README; the `new-integration` skill's "document the card" step pointing at `docs/user/integrations.md`; CONTRIBUTING links to the developer docs.
- Out: screenshots (M9b; this milestone references no image), the plugin author guide (M9c), release/upgrade commands that depend on M9d (the install page uses the image name and tags of ADR 0053; the README says the first release is not out yet until M9e removes that line), docs translation, a docs site.

## Acceptance criteria
- [x] AC1: `docs/user/` contains `README.md` (index linking every other page), `install.md`, `configuration.md`, `dashboards.md`, `integrations.md`, `login.md`, `plugins.md`, `troubleshooting.md` with the content listed in Design notes. The link test (AC3) fails if a `.md` file in `docs/user/` is not linked from the index.
- [x] AC2: `README.md` is at most ~120 lines: one-paragraph pitch, feature list (one line per area, linking the page), quick start (`docker run`, Compose snippet, binary), "Documentation" links, license. Every section of the old README (Data & permissions, Integrations, Login + proxy + OIDC, Host names, Status checks, Icons and privacy) exists in `docs/user/` with its warnings intact (reviewed in the PR with a section → page table in the PR body).
- [x] AC3: `internal/docscheck` Go test (offline) walks every tracked `*.md` file (skipping `web/node_modules`, `web/build`): each relative link and image target exists; each `#anchor` (same file or other file) matches a heading slug computed with GitHub's rules (lowercase; drop characters other than letters, digits, spaces, `-`, `_`; spaces → `-`; duplicates get `-1`, `-2`…); each image has non-empty alt text; links inside fenced code blocks and inline code are ignored; no `http(s)` URL is fetched. Table-tested slugger (`"Sign-in through your reverse proxy"` → `sign-in-through-your-reverse-proxy`, `"Single sign-on (OIDC)"` → `single-sign-on-oidc`, duplicate headings). Existing broken links in specs/ADRs found by it are fixed in this PR.
- [x] AC4: a Go test fails unless every card type of `builtin.All()` appears as inline code (`` `jellyfin.latest` ``) in `docs/user/integrations.md` and every built-in integration id has a heading there whose text contains its English name (manifest `nameKey`/card label in `en`).
- [x] AC5: a Go test in `cmd/navidock` fails unless every flag of the command-line flag set (visited with `FlagSet.VisitAll`; the flag set is built by a function the test can call) appears as `` `-name` `` and every `NAVIDOCK_*` variable read by non-test code in `cmd/navidock` and `internal/` (`cmd/release` is a developer tool) (found by a regexp over the source) appears as inline code in `docs/user/configuration.md`.
- [x] AC6: `install.md` covers Docker (`ghcr.io/juanfranem/navidock:1` recommended, tag meanings, platforms, `/data` volume, user `65532` and the Unraid `--user 99:100` case, port and `NAVIDOCK_ADDR`, healthcheck), Docker Compose (full example with volume and restart policy), Unraid (Docker tab, template fields), the plain binary (download, `SHA256SUMS` check, `-data`, running as a systemd service with a minimal unit), building from source, and checking the version (UI footer; the `-version` flag comes with M9d, whose PR documents it because AC5's test requires it).
- [x] AC7: `troubleshooting.md` covers backup (which files in the data dir matter: `config.json`, `auth.json`, `sessions.json`, `secrets.json`, `plugins/`; which hold secrets), upgrading (automatic config migration, `*.bak` copies, no downgrade across schema versions), recovery (`-reset-auth`, `?safe` for custom CSS, `-no-plugins`), reading logs, and "where to report a bug" (issue template, version).
- [x] AC8: the `new-integration` skill's step 6 says "document the card in `docs/user/integrations.md` (the docs test fails otherwise)"; `CONTRIBUTING.md` links `docs/ROADMAP.md`, `docs/adr/`, `docs/specs/_TEMPLATE.md` and the Makefile commands, and drops "early development / available from M0".

## Design notes
- Page content:
  - `configuration.md`: one table per area (server, data, login & sessions, proxy auth, OIDC, host names, plugins) with flag, variable, default and meaning; the settings changed in the UI are listed with where to find them (Edit → …) so readers know what is *not* an env var.
  - `dashboards.md`: boards and sections, link cards and status checks, edit mode (drag and drop with mouse and keyboard), card variants and list sections, themes and the theme editor, custom CSS and `?safe`, themes from a URL, icons and privacy, import/export (what export contains and never contains).
  - `integrations.md`: "Connections and secrets" first (what a connection is, where secrets are stored, Test button, http/TLS warnings), then one `##` per integration in README order (News, AEMET, Home Assistant, Frigate, Jellyfin, Sonarr, Radarr, Lidarr, Prowlarr, Bazarr, Unraid, YouTube) with its cards, what the user types, permissions of the key, refresh rate and guest visibility. Moved from the README, not rewritten.
  - `login.md`: the README's Login, Sign-in through your reverse proxy, Single sign-on, Host names sections.
  - `plugins.md`: what a plugin is (declarative, no code runs), installing from a GitHub URL, reading the preview (hosts, digest), updates and rollback, removal, `-no-plugins`, cards of missing plugins; link to the author guide (M9c fills it).
- The README states which release the docs on `main` describe and links docs at each release tag.
- `internal/docscheck` has only `_test.go` files (package `docscheck_test`); it finds the repository root by walking up to `go.mod`. A small Markdown scanner (headings, `[text](target)`, `![alt](target)`, reference-style links, fenced blocks) is enough; no Markdown dependency.
- Keep examples free of personal data: hosts like `navidock.home.lan`, `dash.example.com`, IPs from `192.0.2.0/24`.

## Security considerations
Docs repeat the warnings that are part of earlier security decisions verbatim in meaning (login off = anyone can edit and use actions; proxy header trust rules; Frigate port 5000; Home Assistant token scope; Unraid key permissions; plugin trust). The PR's section → page table lets the reviewer check none was dropped. No secrets or real hostnames in examples.

## Test strategy
Go tests only (offline): `internal/docscheck` (links, anchors, images, built-in coverage), `cmd/navidock` (flags and variables). Table test for the slugger and the link scanner (inline code, fences, reference links).

## Risks / open questions
- The anchor checker may flag existing ADR/spec links; fixing them is part of AC3 (small). If a historic link points at a removed file, replace it with the current location rather than excluding the file.
