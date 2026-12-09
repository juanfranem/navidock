# Test data

Handcrafted, never recorded from a real server. Names and numbers are invented.

- `endpoints.json`: shape of `GET /api/endpoints` from the `Endpoint` and `DockerSnapshot` structs in
  https://github.com/portainer/portainer/blob/develop/api/portainer.go (`Id`, `Name`, `Type` 1 Docker, 2 Agent, 4 Edge agent,
  5 Kubernetes; `Status` 1 up, 2 down; 3 is an invented value that must show as unknown). Includes a status the card does not know and a Kubernetes environment.
- `containers.json`: `GET /api/endpoints/{id}/docker/containers/json` as the Portainer Docker proxy returns it, the
  `ContainerSummary` of the Docker Engine API v1.43 (https://docs.docker.com/reference/api/engine/version/v1.43/): several states
  and an unhealthy container.
