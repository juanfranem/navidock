# Test data

Handcrafted, never recorded from a real host. Names and ids are invented.

- `containers.json`: `GET /containers/json` as a Docker socket proxy returns it, the `ContainerSummary` of the Docker Engine API v1.43
  (https://docs.docker.com/reference/api/engine/version/v1.43/): every `State` the card maps (running, paused, restarting, exited, dead,
  created, removing), an unhealthy container, a state the card does not know and an entry whose `Id` is not hex (it must be skipped).
- `containers-running.json`: the same answer for `?all=false`, running containers only.
- `containers-empty.json`: a host with no containers.
- `forbidden.txt`: the body of a refused section, `403 Forbidden`, as Tecnativa's docker-socket-proxy (https://github.com/Tecnativa/docker-socket-proxy)
  and LinuxServer's socket-proxy (https://docs.linuxserver.io/images/docker-socket-proxy/) answer a section that is off.
