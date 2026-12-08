# 0050 — Versioning: SemVer tags, one version string embedded at build time

Status: accepted (M9 design).

## Context
NaviDock has no release yet (no tags). The binary already carries a version: `main.version` (default `dev`) set with `-ldflags "-X main.version=…"` by the Makefile (`git describe --tags --always --dirty`) and the Dockerfile (`VERSION` build arg; CI passes the commit SHA). It is served by `GET /api/health` (`{"status":"ok","version":…}`), shown at the bottom of the UI, sent in the `User-Agent` of outbound requests, and used as `Expect.HostVersion` to check a plugin's `minHost` ([ADR 0021](0021-external-plugins-architecture.md) Decision 2: "development builds skip the check", i.e. a version `plugin.ParseVersion` cannot parse).

Problem found while designing M9: `git describe` gives `v1.0.0-3-gabc1234` three commits after a tag. `ParseVersion` strips the `v` and reads it as the **pre-release** `1.0.0-3-gabc1234`, which sorts *before* `1.0.0`, so a local build made after the 1.0.0 tag would refuse a plugin with `"minHost": "1.0.0"`.

## Options
1. **SemVer 2.0 from git tags `vX.Y.Z[-pre]`; the embedded version is exactly `X.Y.Z[-pre]` for a tagged release and a non-SemVer string otherwise.** *Chosen.*
2. **CalVer** (`2026.12.0`, Home Assistant style). Says when, not what changed; plugin `minHost` comparisons still work, but Conventional Commits map naturally onto SemVer, not CalVer.
3. **`git describe` everywhere (today).** No extra logic, but the pre-release ordering problem above, and the `v` prefix leaks into the UI.

## Decision
Option 1.

- **Tags**: `vMAJOR.MINOR.PATCH`, optionally `-<pre-release>` (`v1.0.0-rc.1`), no build metadata; the same subset `plugin.ParseVersion` accepts. Tags are only created on commits that are on `main`.
- **Embedded version** (`main.version`, unchanged mechanism):
  | Build | Version | `minHost` check |
  |---|---|---|
  | Release workflow for tag `v1.2.3` | `1.2.3` | applied |
  | Release workflow for tag `v1.3.0-rc.1` | `1.3.0-rc.1` | applied (pre-release precedence) |
  | `make build` on a commit with an exact release tag | that tag without `v` | applied |
  | `make build` elsewhere | `dev-<short sha>` (`-dirty` if modified) | skipped |
  | CI image build (not published) / `go run` | commit SHA / `dev` | skipped |
- **Shown**: `/api/health` and the UI footer (already), plus a new `-version` flag that prints the version and exits (for bug reports and the Docker healthcheck-free case: `docker run --rm <image> -version`). No new `/api/version` endpoint: `/api/health` already returns it.
- **What SemVer covers** (the public contract; anything else may change in a minor release):
  - the `config.json` format: a newer NaviDock always migrates older configs automatically (schema bumps are *minor*); dropping a migration or refusing a config that used to load is *major*;
  - command-line flags, `NAVIDOCK_*` variables and the files in the data directory;
  - the Docker image contract: `/data` volume, user `65532`, `NAVIDOCK_ADDR`/port 8080, entrypoint and `-healthcheck`;
  - the plugin package (`format`, manifest keys, `contract`, runtime semantics): an incompatible change bumps `integration.ContractVersion` and is *major*;
  - `GET /api/health`'s `status` and `version` fields (used by monitors such as Uptime Kuma).

  The rest of `/api/*` is the private UI ↔ server interface and is not covered.
- **Bump rules** from Conventional Commits since the last stable tag (implemented by the release tool, [ADR 0051](0051-release-automation.md)): a `!` after the type or a `BREAKING CHANGE:` footer → major; `feat` → minor; `fix`, `perf` or `revert` → patch; nothing else → no release. While the major version is 0 a breaking change bumps the minor (SemVer §4). The first release is **1.0.0**, set explicitly.
- **Support**: only the latest minor release gets fixes (SECURITY.md updated in M9e).

## Consequences
- The Makefile's `VERSION` changes from `git describe` to "exact release tag without `v`, else `dev-<sha>`"; developers lose the "3 commits after v1.0.0" hint in the footer but get correct plugin checks.
- Plugin authors can rely on `minHost` against released hosts; edge/dev builds keep skipping it, as documented in the plugin guide.
- Breaking-change discipline now matters in commit messages: the PR-title check of ADR 0051 enforces the format, reviewers enforce the `!`.
