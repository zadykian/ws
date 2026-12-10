# registry

The `registry` role runs distribution's registry on a host, as a pull-through mirror of each
registry of `WS_REGISTRY`, and as one writable registry for the guests' build cache. A fork starts
with an empty Docker, so each would pull every image from the internet again: a guest's Docker reads
the host's mirrors instead. A mirror holds what was pulled and never what was built, so the build
cache has a registry of its own. This part installs the binary, makes the datasets, and runs a
registry for each mirror and for the cache.
The role is the units of [its spec](units.toml.tmpl), whose lines sit in `mise.host.toml`
([The frame](../frame/README.md)). Its commands are `ws ubuntu host registry`.

| Unit | What it does |
| --- | --- |
| `tree/registry` | Unpacks the pinned release of distribution's registry into `/usr/local/lib/ws/registry`. |
| `state/registry-datasets` | Makes the datasets `ws/registry`, `ws/registry/mirrors` and `ws/registry/cache`, and sets the last two's sizes. |
| `service/registry-mount` | Mounts `ws/registry/mirrors` at `/var/lib/registry/mirrors`. |
| `service/registry-cache-mount` | Mounts `ws/registry/cache` at `/var/lib/registry/cache`. |
| `service/registry` | Writes `ws-registry.target` and `ws-registry@.service`, and restarts the target, so every instance, where a file changed or a running instance's binary is not the tree's. |
| `state/registry-instances` | Writes the build cache's config and its drop-in, which narrows the unit to its own dataset and the loopback. Writes each mirror's config, keeps the units running, then writes the file that names the mirrors. |
| `service/registry-wipe` | Writes `ws-registry-wipe.service` and its timer, and keeps the timer running. |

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
or reordered moves no other. A dropped registry's number stays in the file as retired, and goes to
it again if the list names it again. A fork's Docker keeps its parent's file, which no setup
rewrites. So a port that it names never serves another registry: its pulls find no mirror there and
go to the registry. A new mirror takes the lowest number that none holds. Where the 99 are all held,
it takes the number retired first. The list holds 99 at most. Each mirror fetches from its registry
anonymously and caches what a pull asks for: a manifest or a blob goes after the TTL of 7 days. No
setting holds a credential, so a private image never enters a mirror: Docker goes to its registry
for it. The host's own Docker uses no mirror. A registry that the list lacks has its unit stopped
and its config and data removed.

The unit holds no capability, opens no unix socket, so that a guest which breaks the proxy finds
none of the host's, and dials no private address. It writes nothing outside the dataset, but runs as
root, so it reads what root owns. A new pin of the binary, or a changed unit file, restarts each
instance once: `service/registry` compares what each runs with the tree's binary.

`/etc/ws/registry/mirrors.toml` names each mirror for the guests: its upstream, the upstream's
server and its address, as `http://127.0.0.1:14401`. It holds no credential. `state/incus-guests`
runs after `state/registry-instances`, pushes the file to every guest and fails where the host lacks
it. Each guest holds a device for each mirror ([The links to the
mirrors](../incus/handles.md#the-links-to-the-mirrors)).

## The build cache

A build's own images and BuildKit's cache live in a guest's Docker, which a fork starts without.
`ws-registry@cache.service` is one registry with no proxy, so that it takes a push, on the host's
loopback at `127.0.0.1:14400`. Its data is `ws/registry/cache`, mounted at `/var/lib/registry/cache`,
and its config `/etc/ws/registry/cache.yml`, with deletes off. Its drop-in
[ws-registry-cache.conf](files/ws-registry-cache.conf) resets the unit's write path to the cache's
mount. It denies every address but the loopback's, so a push never reaches the mirrors' data. Every
guest and fork holds a device `registry-cache` that leads its own loopback port 14400 there ([The
link to the build cache](../incus/handles.md#the-link-to-the-build-cache)), so a build in one warms
the next.

ws sets no cache flag. A project opts in by its own flags, which BuildKit takes under the containerd
image store:

```sh
docker buildx build --cache-to type=registry,ref=127.0.0.1:14400/NAME,mode=max,ignore-error=true \
    --cache-from type=registry,ref=127.0.0.1:14400/NAME .
```

Docker takes a loopback address as insecure, so no setting names it. Without `ignore-error=true`, a
failed export of the cache fails the build. A wipe stops the registry in the middle of an export,
and a full dataset refuses one.

- Open to all: any guest or fork pushes and pulls, and the registry holds no credential. A blob is
  by content, so no session overwrites another's. A tag is shared: two sessions that push
  `app:dev`, or a cache's `ref`, overwrite each other, so a name carries the project's.
- BuildKit trusts the records of a `ref` that it reads. A guest that pushes to another's `ref`
  picks the layers that the other's build finds cached, so share a `ref` among guests that trust
  each other.
- Not a namespace for a pusher: that takes a proxy that authorizes a guest, which ws does not run.

## The wipe

A registry keeps no time of use, and its garbage collection wants it read-only, so a full dataset is
emptied whole. `ws-registry-wipe.timer` runs `ws ubuntu host registry wipe` 15 minutes after the
timer starts, at the boot or by setup, and every 15 minutes after its last run. The command reads
the bytes that each of `ws/registry/cache` and `ws/registry/mirrors` refers to against its
`refquota`. Its `used` would hold the reservation, which is the quota whole. A dataset past 80% has
its units stopped, as a registry keeps descriptors in memory, and what is below its mount removed,
the mount kept. Then the units start, even where the removal failed. The builds after a wipe are
cold, and a mirror pulls again from its registry. A wipe waits for no transfer: a push or a pull in
flight through a unit that it stops fails. A run by hand wipes only past the mark, as the timer
does. It takes the mirrors' units from `mirrors.toml`, as setup last wrote it, so an edit of the
list changes nothing before setup.

A dataset passes 80% during a build, and a full one fails each push until the next run, so the
period is 15 minutes. The wipe is by size, never by age: the registry has no clock of use to read.
