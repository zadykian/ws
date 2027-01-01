# registry

The `registry` role runs distribution's registry on a host: a pull-through mirror of each registry
of `WS_REGISTRY`, and one writable registry for the guests' build cache. A fork starts with an
empty Docker, so without them each fork would pull every image from the internet again, and build
from no cache.

## Use

Set the role's values in the host's `/etc/ws/values.yml` where their defaults do not suit:

- `WS_REGISTRY` lists the registries to mirror, `docker.io`, `ghcr.io` and `mcr.microsoft.com` by
  default, at most 99. It sets the size of the mirrors' dataset, `mirror`, and of the build
  cache's, `cache`, each 5% of Incus's pool by default. A size is a share of the pool, as `5%`, or
  bytes, as `100GiB`, [as a guest's is](../incus/README.md#the-pool).

### The mirrors

A guest's Docker reads the mirrors through its [handles](../incus/README.md#the-handles), with no
setting of yours. Each mirror fetches anonymously, and drops what it fetched 7 days later, as no
later pull renews it. The first pull of a layer waits until the mirror holds it whole.

### The build cache

A project opts in to the build cache by its own flags, which BuildKit takes under the containerd
image store:

```sh
docker buildx build --cache-to type=registry,ref=127.0.0.1:14400/NAME,mode=max,ignore-error=true \
    --cache-from type=registry,ref=127.0.0.1:14400/NAME .
```

Every guest and fork reaches it at `127.0.0.1:14400`, so a build in one warms the next. Keep
`ignore-error=true`: without it, a failed export of the cache fails the build.

## Limits

- A private image never enters a mirror, as no mirror holds a credential: Docker goes to its
  registry for it. The host's own Docker uses no mirror.
- A layer that takes a mirror over 5 minutes to fetch never enters it. Each pull of that layer waits
  those 5 minutes, and then Docker takes it from its registry.
- A mirror keeps its port while the list names it, so a registry dropped or reordered moves no
  other. A registry taken off the list loses its mirror's data.
- Anyone on a guest or a fork pushes to the build cache and pulls from it. A blob is by content, but
  a tag is shared: two sessions that push `app:dev`, or one cache `ref`, overwrite each other. Put
  the project's name in a tag.
- BuildKit trusts the records of a `ref` that it reads, so a guest that pushes to another's `ref`
  picks the layers that the other's build finds cached. Share a `ref` among guests that trust each
  other alone.
- Each registry runs as root, with no capability, and dials no private address. It writes its own
  dataset alone, but reads what root owns.

### The wipe

A registry keeps no time of use, and its garbage collection wants it read-only. So every 15
minutes, a timer empties each dataset that passes 80% of its quota, whole.

- The builds after a wipe are cold, and a mirror pulls again from its registry.
- A push or a pull in flight through a registry that the wipe stops fails, and so does an export of
  the cache.
- A full dataset fails each push until the next wipe.
- A wiped registry starts again once its dataset is under the mark, a minute at most after the
  removal. ZFS frees the removed files over the next seconds, and a push meanwhile would exceed
  the quota.
- `ws ubuntu host registry wipe` by hand wipes only past the mark, as the timer does.

## See also

- [incus](../incus/README.md#the-handles), whose handles lead a guest to the registries.
- [docker](../docker/README.md), which names the mirrors to a guest's Docker.
