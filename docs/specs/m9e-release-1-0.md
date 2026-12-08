# M9e — Release 1.0: release checklist and the 1.0.0 tag

Design: [ADR 0051](../adr/0051-versioning.md), [ADR 0052](../adr/0052-release-automation.md), [ADR 0053](../adr/0053-ghcr-image-and-binaries.md). Depends on M8f, M9a, M9b, M9c, M9d (every other milestone `done`).

## Goal
NaviDock 1.0.0 is published: a GitHub Release with notes, binaries and checksums, and a public multi-arch image `ghcr.io/juanfranem/navidock:1.0.0` (also `1.0`, `1`, `latest`) that installs as the docs say.

## Scope
- In: final repo polish for 1.0 (README, SECURITY.md, issue template), budget measurements, a release candidate, the maintainer's one-time GHCR visibility step, the `chore(release): 1.0.0` PR, the `v1.0.0` tag, post-release verification, roadmap closed.
- Out: announcements outside GitHub, Unraid Community Applications submission, any feature or fix not needed to pass this checklist (those go to 1.0.1/1.1.0 through the normal cycle).

## Acceptance criteria
- [x] AC1: polish PR (`docs: prepare 1.0`): README drops "Early development" and the "first release not out yet" line, adds a release badge and GHCR install line; SECURITY.md "Supported versions" = latest minor release (ADR 0051); the bug-report issue template asks for the NaviDock version (UI footer or `-version`), install method and platform; `docs/user/install.md` matches ADR 0053 (tags, platforms, `unknown/unknown` entries).
- [x] AC2 *(budgets)*: measured on the `main` build and recorded in the polish PR body and in `docs/user/install.md` "Requirements": idle RSS after start with an empty config and with the screenshot board (< 50 MB), initial JS gzip (< 150 kB), binary size per platform, compressed image size per platform. A number over budget blocks the release (fix first).
- [ ] AC3 *(release candidate)*: `make release-tag RELEASE_VERSION=1.0.0-rc.1` on `main` → the release workflow publishes a **pre-release** `v1.0.0-rc.1` with notes generated from all commits, six binaries + `SHA256SUMS`, and the image tag `1.0.0-rc.1` only (no `latest`, `1`, `1.0`). Checked with `gh release view v1.0.0-rc.1` and `docker buildx imagetools inspect ghcr.io/juanfranem/navidock:1.0.0-rc.1` (three platforms plus attestation manifests).
- [ ] AC4 *(GHCR public, maintainer)*: a `needs-maintainer` issue (not a security question) asks the maintainer to set the `navidock` package to public in its settings and confirm it is linked to the repository; after the answer, an anonymous `docker pull ghcr.io/juanfranem/navidock:1.0.0-rc.1` (logged out) works. The milestone is `blocked` on this issue only after AC1–AC3 are done.
- [ ] AC5 *(rc smoke test)*: with the rc image on amd64 (CI runner or local) and arm64 (local or `docker run --platform linux/arm64` under emulation): container starts with an empty volume, healthcheck becomes healthy, `/api/health` reports `1.0.0-rc.1`, `-version` prints it, a config from before 1.0 (the `internal/config/testdata` oldest version) is migrated with its `.bak`, `-reset-auth` works. The linux-amd64 binary passes `sha256sum -c SHA256SUMS` and starts. Results in a comment on the release PR.
- [ ] AC6 *(release PR)*: `make release-prepare RELEASE_VERSION=1.0.0` on a `release/v1.0.0` branch; `CHANGELOG.md` 1.0.0 section has a short hand-written "Highlights" paragraph above the generated groups; PR `chore(release): 1.0.0`; CI green; squash-merged.
- [ ] AC7 *(1.0.0)*: `make release-tag` → workflow publishes release `v1.0.0` (not a pre-release, marked latest) with the CHANGELOG section as notes, six binaries, `SHA256SUMS`; image tags `1.0.0`, `1.0`, `1`, `latest` point to the same digest; anonymous pull works; `/api/health` of the pulled image reports `1.0.0`.
- [ ] AC8: roadmap: M9 and M9a–M9e `done`, M9 section lists the release link; the `v1.0.0-rc.1` pre-release is kept (history) and its image tag left as is.

## Design notes
- Order: AC1 + AC2 (one PR) → AC3 (tag) → AC4 (issue, wait) → AC5 → AC6 (PR) → AC7 (tag) → AC8 (roadmap PR).
- #92 = A (ADR 0052 amendment): the maintainer sets the `v*` tag ruleset and pushes every release tag (`make release-tag`); the agent prepares the release PR and asks for the tag through a `needs-maintainer` issue (AC3, AC7), then verifies and smoke-tests what the workflow published.
- If a check fails at AC3/AC5, fix it through a normal `fix:` PR and publish `v1.0.0-rc.2`; never move or reuse a published tag.

## Security considerations
Releasing publishes artifacts built only by `release.yml` from a commit on `main` (ADR 0052). Making the package public exposes nothing beyond the public repository. The smoke test uses a fresh volume, no real services.

## Test strategy
Everything automated is already tested in M9a–M9d; this milestone runs the real pipeline twice (rc, final) and checks its outputs with `gh` and `docker buildx imagetools`.

## Risks / open questions
- If the maintainer has not answered the AC4 issue, the agent waits with `scripts/wait-maintainer.sh` (nothing else is left in the roadmap).
