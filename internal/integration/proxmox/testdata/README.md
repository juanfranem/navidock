# Test data

Handcrafted from the Proxmox VE API viewer (https://pve.proxmox.com/pve-docs/api-viewer/), never recorded from a real server.
Names and numbers are invented.

- `version.json`: shape of `GET /api2/json/version` (`version`, `release`, `repoid`).
- `nodes.json`: `GET /api2/json/nodes` with an online node (all statistics), an offline one (no statistics) and an `unknown` one.
- `nodes-no-stats.json`: what a token without `Sys.Audit` may get: nodes listed, no `maxmem`.
- `nodes-empty.json`: an empty node list.
- `resources-vm.json`: `GET /api2/json/cluster/resources?type=vm` with running, stopped, paused and suspended guests, a template,
  a container without a name and a guest in a state the card does not know.
