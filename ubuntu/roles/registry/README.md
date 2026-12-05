# registry

The `registry` role runs distribution's registry on a host, as a pull-through mirror of each
registry of `WS_REGISTRY`. A fork starts with an empty Docker, so each would pull every image from
the internet again: a guest's Docker reads the host's mirrors instead. This part installs the
binary. The datasets, the units that serve the mirrors and the handles that lead a guest to them
come with the parts of [the plan](https://github.com/zadykian/ws/issues/1937). The role is the
units of [its spec](units.toml.tmpl), whose lines sit in `mise.host.toml`
([The frame](../frame/README.md)).

| Unit | What it does |
| --- | --- |
| `tree/registry` | Unpacks the pinned release of distribution's registry into `/usr/local/lib/ws/registry`. |

## The binary

The release is v3.1.3, a `tar.gz` for each architecture, whose SHA-256 the spec pins. The kind
`tree` checks it before it unpacks, and replaces the directory whole by a new pin. The program is
`/usr/local/lib/ws/registry/registry`.
