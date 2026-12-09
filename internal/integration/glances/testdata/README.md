# Glances fixtures

Handcrafted from the Glances RESTful API documentation
(https://glances.readthedocs.io/en/latest/api/restful.html; the v5 page, whose
plugins have the same fields in v4): `GET /api/<v>/cpu`, `/mem`, `/memswap`,
`/load` and `/fs`. Only the fields the integration reads matter; the others
are there as Glances sends them. Host names and mount points are made up; no
real data.

- `cpu.json`: `total` is the CPU use in percent.
- `mem.json`: `percent`, `used` and `total` in bytes.
- `memswap.json`, `memswap-none.json`: swap in use, and a host without swap
  (`total` 0).
- `load.json`: load averages and `cpucore`.
- `fs.json`: file systems, unsorted; one has `size` 0 and one is over 95 %.
