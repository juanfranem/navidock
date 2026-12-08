# 0053 — Distribution: multi-arch image on GHCR and plain binaries

Status: accepted (M9 design). Permissions are listed for reviewers (see [ADR 0052](0052-release-automation.md)).

## Context
CLAUDE.md: "one Docker image (multi-arch) + plain binary. Must run comfortably on Unraid / a Raspberry Pi." The Dockerfile already builds without emulation (UI and Go on `$BUILDPLATFORM`, Go cross-compiles), runs as `65532` on `distroless/static`, and CI builds `linux/amd64,linux/arm64` without pushing. Nothing is published yet.

Facts ([GHCR docs](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)): a package published from a workflow with `GITHUB_TOKEN` is linked to the repository automatically and inherits its access permissions, but "when you first publish a package, the default visibility is private": the owner must make it public once in the package settings. The `org.opencontainers.image.source` label links an image pushed any other way. BuildKit can attach SLSA provenance and an SPDX SBOM to the pushed image without extra tools ([docker/build-push-action attestations](https://docs.docker.com/build/ci/github-actions/attestations/)).

## Decisions

### 1. Registry and name
`ghcr.io/juanfranem/navidock` only. Docker Hub would add a second account, a long-lived secret and rate limits for pulls; GHCR needs only `GITHUB_TOKEN`. Unraid and Compose pull from GHCR fine.

### 2. Platforms
Image: `linux/amd64`, `linux/arm64`, **`linux/arm/v7`** (32-bit Raspberry Pi OS is still common on Pi 2/3/Zero 2; distroless/static publishes `arm`). The Dockerfile maps `TARGETVARIANT` `v7` → `GOARM=7`; CI builds all three without pushing, so a break shows on the PR, not at release time.
Binaries (release assets): `linux-amd64`, `linux-arm64`, `linux-armv7`, `darwin-amd64`, `darwin-arm64`, `windows-amd64.exe`, named `navidock-<version>-<os>-<arch>[.exe]`, uncompressed (the binary is already `-s -w -trimpath`), plus `SHA256SUMS`. All `CGO_ENABLED=0`, built by `make dist` so local and CI builds match. macOS binaries are not notarized (documented: `xattr -d com.apple.quarantine`).

### 3. Image tags
For a stable release `X.Y.Z`, computed by `go run ./cmd/release tags` from the existing `v*` tags:
| Tag | Pushed when |
|---|---|
| `X.Y.Z` | always |
| `X.Y` | no stable release `X.Y.P` with `P > Z` exists |
| `X` | no stable release `X.M.P` greater than `X.Y.Z` exists |
| `latest` | `X.Y.Z` is the greatest stable release |

So a patch for an older line (`1.0.5` after `1.1.0`) moves `1.0` only. A pre-release (`1.1.0-rc.1`) gets only its exact tag, never `latest`, `X` or `X.Y`. No `v` prefix in image tags (Docker convention), no `sha-…` or `edge` tags (ADR 0052).

### 4. Labels and attestations
OCI labels set by the workflow: `org.opencontainers.image.source=https://github.com/juanfranem/navidock`, `.version`, `.revision`, `.created`, `.licenses=MIT`, `.title`, `.description`; `source`, `licenses` and `title` also as `LABEL` in the Dockerfile so local builds carry them. Pushes use `provenance: mode=max` and `sbom: true` on `docker/build-push-action` (no extra action, no `id-token`). Build arguments are only `VERSION`, so max-mode provenance leaks nothing. Side effect: GHCR lists an extra `unknown/unknown` platform per image (the attestation manifests); documented in the install page.
Not done for 1.0: cosign signatures or GitHub artifact attestations (`actions/attest-build-provenance`), which need `id-token: write` and `attestations: write`; `SHA256SUMS` + BuildKit provenance cover integrity for now.

### 5. Publishing job and permissions
Only the `image` job of `release.yml` has `packages: write` (with `contents: read`); it logs in with `echo "$GITHUB_TOKEN" | docker login ghcr.io -u "$GITHUB_ACTOR" --password-stdin` in a shell step (no `docker/login-action` needed), uses `docker/setup-buildx-action` and `docker/build-push-action` (already used and pinned in `ci.yml`), and builds the three platforms in one push. The token is never passed as a build argument or secret mount; `RUN` steps inside BuildKit containers have no access to the runner's Docker credentials. No QEMU: the Dockerfile cross-compiles.

## Consequences
- One manual step at the first release: the maintainer sets the GHCR package to **public** (package settings) — the agent cannot do it through the API. M9e opens a `needs-maintainer` issue for it (not a security decision; a required click).
- A third platform adds ~1 minute to the CI Docker job (Go cross-compile only; the UI is built once on the build platform).
- Users pin `1` or `1.0` for automatic minor/patch updates, `X.Y.Z` for none, `latest` for everything including future majors (the install docs recommend `1`).
