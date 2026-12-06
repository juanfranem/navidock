# 0001 — Embed the static frontend in the Go binary

## Context
NaviDock ships as one binary and one Docker image. The SvelteKit app is built with `adapter-static` into `web/build`. Go's `embed` cannot reach parent directories, and `web/build` is a build artifact (gitignored), so a fresh clone has no frontend to embed and `go build` / `go test` would fail.

## Decision
- Package `web` (`web/embed.go`) embeds `all:build` and exposes it as an `fs.FS`.
- `web/build/.gitkeep` is tracked so the directory always exists; everything else in `web/build` stays ignored.
- The server serves files from that FS. If `index.html` is missing it serves a short placeholder page ("frontend not built, run `make build`"), so backend work and tests never depend on Node.
- Unknown non-`/api` paths fall back to `index.html` for client-side routing; `/api/*` never falls back.

## Consequences
- `go test ./...` and `go build` work on a fresh clone; `make build` builds the UI first to produce the real binary.
- The release binary contains the UI; no runtime filesystem access for static files (no path traversal surface).
