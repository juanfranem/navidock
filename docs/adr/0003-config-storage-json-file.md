# 0003 — Store the dashboard config as one JSON file with atomic writes

## Context
M1 needs to persist boards, sections and cards, and later milestones add more state: themes (M2), users and sessions (M3), integration settings and secrets (M4), installed plugins (M8). Constraints: single static binary built with `CGO_ENABLED=0`, idle RAM < 50 MB, runs on a Raspberry Pi and on Unraid (often on slow or USB/flash-backed storage), Go standard library preferred. The config is small (a few hundred cards at most, well under 1 MB), read on every page load and written only when the user saves in edit mode or imports a file. Import/export of the whole config is a product requirement.

Prior art: Dashy keeps everything in one `conf.yml` ([docs](https://dashy.to/docs/configuring)); Glance in one `glance.yml` ([docs](https://github.com/glanceapp/glance/blob/main/docs/configuration.md)); Homarr 1.x moved to a SQL database (SQLite by default, [env vars](https://homarr.dev/docs/advanced/environment-variables/)) because it is multi-user with many relational entities.

## Options
1. **One JSON file in a data directory, written atomically** (temp file in the same directory + `fsync` + `os.Rename`). Standard library only. The file *is* the export format, so import/export is trivial and users can back it up or edit it by hand.
2. **SQLite via a pure-Go driver** (`modernc.org/sqlite`, or `github.com/ncruces/go-sqlite3` on wazero). Transactions and queries for free, but adds a large dependency (several MB of binary, noticeably more RAM at idle), a schema/migration layer, and an export path that has to serialise the tables back to a document anyway. Nothing in M1 needs queries.
3. **Embedded KV store** (`go.etcd.io/bbolt`). Pure Go and small, but still a dependency, a binary file users cannot read, and the same "serialise to export" work; mmap behaviour on 32-bit ARM is an extra risk.

## Decision
Option 1.
- Data directory: flag `-data`, env `NAVIDOCK_DATA_DIR`, default `./data` (binary) and `/data` in the Docker image (declared as a `VOLUME`, owned by the non-root user).
- File: `<data>/config.json`, mode `0600`; directory created with `0700` if missing.
- The server holds the parsed document and its serialised bytes in memory behind a `sync.RWMutex`; reads never touch the disk. Writes are serialised by the same lock.
- Write procedure: write the previous bytes to `config.json.bak` (atomically, same procedure), then write the new bytes to a temp file `.config-*.tmp` in the data dir, `Sync`, `Close`, `os.Rename` over `config.json`, then best-effort `fsync` of the directory (skipped on Windows). `os.Rename` replaces the target atomically on POSIX and uses `MoveFileEx(REPLACE_EXISTING)` on Windows ([os.Rename](https://pkg.go.dev/os#Rename)).
- First start with no file: write the default document (proves the directory is writable; fail fast with a clear log otherwise).
- A file that is not valid JSON or fails validation stops the server with an error naming the file and the first problem. NaviDock never overwrites a config it could not read.

Future state follows the same pattern in **separate files** so the dashboard export never mixes with other data: e.g. `users.json` (M3), `secrets.json` (M4, mode `0600`, never exported). If a later milestone needs relational queries, it can add a store for that data only; this ADR does not need to be reversed.

## Consequences
- Zero new dependencies, tiny RAM, works the same on amd64/arm64/armv7 and Windows dev machines.
- Whole-document writes: fine for a document of this size; no partial-update API is needed (see ADR 0005).
- A single `.bak` gives one level of undo after a bad import; it is not a backup strategy and the docs will say so.
- Unraid users whose share is owned by `99:100` must run the container with `--user 99:100` (or chown the folder to `65532`); this goes in the README.
