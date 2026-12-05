# registry

The `registry` role runs distribution's registry on a host, as a pull-through mirror of each
registry of `WS_REGISTRY`. A fork starts with an empty Docker, so each would pull every image from
the internet again: a guest's Docker reads the host's mirrors instead. This part installs the
binary and makes the dataset that holds the mirrors. The units that serve them and the handles that
lead a guest to them come with the parts of [the plan](https://github.com/zadykian/ws/issues/1937).
The role is the units of [its spec](units.toml.tmpl), whose lines sit in `mise.host.toml`
([The frame](../frame/README.md)). Its commands are `ws ubuntu host registry`.

| Unit | What it does |
| --- | --- |
| `tree/registry` | Unpacks the pinned release of distribution's registry into `/usr/local/lib/ws/registry`. |
| `state/registry-datasets` | Makes the datasets `ws/registry` and `ws/registry/mirrors`, and sets the second's size. |
| `service/registry-mount` | Mounts `ws/registry/mirrors` at `/var/lib/registry/mirrors`. |

## The binary

The release is v3.1.3, a `tar.gz` for each architecture, whose SHA-256 the spec pins. The kind
`tree` checks it before it unpacks, and replaces the directory whole by a new pin. The program is
`/usr/local/lib/ws/registry/registry`.

## The datasets

The pool is the one of [incus](../incus/README.md), `ws`, which holds Incus's datasets and these
beside them. `ws/registry` holds no files. `ws/registry/mirrors` is a legacy mount, so that its
own unit, [var-lib-registry-mirrors.mount](files/var-lib-registry-mirrors.mount), mounts it after
Incus starts, which imports the pool. Its `refquota` and its `refreservation` are
`WS_REGISTRY`'s `mirror`, 100GiB by default: the mirrors never take a guest's space, and a guest's
snapshots never take theirs, as for a guest's disk. A run sets a changed size at once, and
a size that the pool cannot reserve fails there.
