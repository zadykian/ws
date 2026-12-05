# registry

The `registry` role runs distribution's registry on a host, as a pull-through mirror of each
registry of `WS_REGISTRY`. A fork starts with an empty Docker, so each would pull every image from
the internet again: a guest's Docker reads the host's mirrors instead. This part installs the
binary, makes the dataset that holds the mirrors, and runs a mirror for each registry. The last
section tells how a guest reaches them.
The role is the units of [its spec](units.toml.tmpl), whose lines sit in `mise.host.toml`
([The frame](../frame/README.md)). Its commands are `ws ubuntu host registry`.

| Unit | What it does |
| --- | --- |
| `tree/registry` | Unpacks the pinned release of distribution's registry into `/usr/local/lib/ws/registry`. |
| `state/registry-datasets` | Makes the datasets `ws/registry`, `ws/registry/mirrors` and `ws/registry/cache`, and sets the last two's sizes. |
| `service/registry-mount` | Mounts `ws/registry/mirrors` at `/var/lib/registry/mirrors`. |
| `service/registry-cache-mount` | Mounts `ws/registry/cache` at `/var/lib/registry/cache`. |
| `service/registry` | Writes `ws-registry.target` and `ws-registry@.service`, and restarts the target, so every instance, where a file changed or a running instance's binary is not the tree's. |
| `state/registry-instances` | Writes each mirror's config and keeps its unit running, then writes the file that names the mirrors. |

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
snapshots never take theirs, as for a guest's disk. `ws/registry/cache` is the build cache's, and
its own unit, [var-lib-registry-cache.mount](files/var-lib-registry-cache.mount), mounts it the
same way, at `/var/lib/registry/cache`: its size is `WS_REGISTRY`'s `cache`, 100GiB by default. A
run sets a changed size at once, and a size that the pool cannot reserve fails there.

## The mirrors

`WS_REGISTRY` lists the registries, `docker.io`, `ghcr.io` and `mcr.microsoft.com` by default. Each
gets `ws-registry@NAME.service`, a proxy on the host's loopback whose config is
`/etc/ws/registry/NAME.yml`. A mirror listens at port `14400+N`, and its debug server, which answers
`/debug/vars` with its counters, at `14500+N`. A first run gives the Nth registry the Nth number. A
mirror keeps its number, which `mirrors.toml` holds, while the list holds it. So a registry dropped
or reordered moves no other, and a new one takes the lowest free number. A guest whose Docker still
names a dropped registry's port reaches the new one there until its setup rewrites its file. The
list holds 99 at most. Each mirror fetches from its registry anonymously and caches what a pull asks
for: a manifest or a blob goes after the TTL of 7 days. No setting holds a credential, so a private
image never enters a mirror: Docker goes to its registry for it. The host's own Docker uses no
mirror. A registry that the list lacks has its unit stopped and its config and data removed.

The unit holds no capability, opens no unix socket, so that a guest which breaks the proxy finds
none of the host's, and dials no private address. It writes nothing outside the dataset, but runs as
root, so it reads what root owns. A new pin of the binary, or a changed unit file, restarts each
instance once: `service/registry` compares what each runs with the tree's binary.

`/etc/ws/registry/mirrors.toml` names each mirror for the guests: its upstream, the upstream's
server and its address, as `http://127.0.0.1:14401`. It holds no credential. `state/incus-guests`
runs after `state/registry-instances`, pushes the file to every guest and fails where the host lacks
it. Each guest holds a device for each mirror ([The links to the
mirrors](../incus/handles.md#the-links-to-the-mirrors)).
