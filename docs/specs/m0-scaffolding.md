# M0 — Scaffolding

## Goal
A developer can clone the repo, run one command to get a single Go binary that serves the SvelteKit UI and a health endpoint, and every PR is checked by CI (tests, lint, build, vulnerability scans).

## Scope
- In: Go module + HTTP server, SvelteKit static app embedded in the binary, health endpoint, i18n skeleton (en/es), `Makefile`, golangci-lint, eslint/prettier, Vitest + Playwright, multi-arch non-root Dockerfile, GitHub Actions CI, Dependabot, format hook script, Commands section in `CLAUDE.md`.
- Out (explicitly deferred): any dashboard feature (M1), config persistence (M1), image publishing to GHCR and release automation (M9), auth (M3).

## Acceptance criteria
- [x] AC1: `GET /api/health` returns `200` with JSON `{"status":"ok","version":"<version>"}`; other methods return `405`.
- [x] AC2: The binary serves the embedded frontend: `/` returns `index.html`; existing static assets are served with their content type; unknown non-API paths fall back to `index.html` (SPA routing); unknown `/api/*` paths return `404` JSON.
- [x] AC3: The server builds without a built frontend (placeholder page), so `go test ./...` works on a fresh clone.
- [x] AC4: `navidock -healthcheck` exits `0` when the local server answers `/api/health` with 200 and non-zero otherwise (used by the Docker `HEALTHCHECK`, since the runtime image has no shell or curl).
- [x] AC5: i18n: the UI picks `es` or `en` from the browser language (fallback `en`); a missing key in `es` falls back to `en`; `en` and `es` dictionaries have the same keys (tested).
- [x] AC6: The home page shows the translated app title and the backend health status (Playwright smoke test against the real binary).
- [x] AC7: `make test`, `make lint`, `make build` work; the Docker image builds for `linux/amd64` and `linux/arm64` and runs as a non-root user.
- [x] AC8: CI runs on PRs and `main`: Go tests with `-race`, golangci-lint, govulncheck, frontend lint/check/Vitest/build, `npm audit --audit-level=high`, Playwright smoke, Docker build. `GITHUB_TOKEN` is read-only and every action is pinned to a commit SHA. Dependabot covers gomod, npm and github-actions.

## Design notes
- Layout: `cmd/navidock` (main), `internal/server` (HTTP handlers), `web/` (SvelteKit app; `web/embed.go` embeds `web/build`).
- Embedding: `//go:embed all:build` in package `web`. `web/build/.gitkeep` is tracked so the directory always exists; if `index.html` is missing the server serves a small placeholder telling the developer to run `make build`. See ADR 0001.
- Version: `main.version` set via `-ldflags "-X main.version=..."`, default `dev`.
- Listen address: `-addr` flag, default `:8080`; env `NAVIDOCK_ADDR` overrides the default (handy in Docker). Graceful shutdown on SIGINT/SIGTERM.
- i18n: tiny in-house store (Svelte store + JSON dictionaries), no dependency. See ADR 0002.
- Docker: `node` stage on `$BUILDPLATFORM` builds the UI, `golang` stage on `$BUILDPLATFORM` cross-compiles with `GOOS/GOARCH` from `TARGETPLATFORM`, runtime `gcr.io/distroless/static-debian12:nonroot`. No QEMU needed.

## Security considerations
- No user input beyond URL paths; static files come from `embed.FS` (no filesystem access, no path traversal).
- Basic hardening headers on every response: `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY` (CSP comes with M2 when custom CSS exists).
- Server timeouts set (`ReadHeaderTimeout` etc.) to avoid slowloris.
- CI: least-privilege token, pinned actions, no secrets used.
- No open security decisions.

## Risks / open questions
- Local dev on Windows has no `make`; the Makefile targets are thin wrappers around `go`/`npm` commands, documented in `CLAUDE.md`.
