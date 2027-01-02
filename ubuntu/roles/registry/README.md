# registry

The `registry` role runs distribution's registry on a host, as a pull-through mirror of each registry
of `WS_REGISTRY`. A fork starts with an empty Docker, so without the mirrors each fork would pull
every image from the internet again.

## Use

Set the role's values in the host's `/etc/ws/values.yml` where their defaults do not suit:

- `WS_REGISTRY` lists the registries to mirror, `docker.io`, `ghcr.io` and `mcr.microsoft.com` by
  default, at most 99. Its `mirror` is the size of the mirrors' dataset, 5% of Incus's pool by
  default. A size is a share of the pool, as `5%`, or bytes, as `100GiB`,
  [as a guest's is](../incus/README.md#the-pool).

### The mirrors

A guest's Docker reads the mirrors through its [handles](../incus/README.md#the-handles), with no
setting of yours. Each mirror fetches anonymously, and drops what it fetched 7 days later, as no
later pull renews it. The first pull of a layer waits until the mirror holds it whole.

## Limits

- A private image never enters a mirror, as no mirror holds a credential: Docker goes to its
  registry for it. The host's own Docker uses no mirror.
- A layer that takes a mirror over 5 minutes to fetch never enters it. Each pull of that layer waits
  those 5 minutes, and then Docker takes it from its registry.
- A mirror keeps its port while the list names it, so a registry dropped or reordered moves no
  other. A registry taken off the list loses its mirror's data.
- Each mirror runs as root, with no capability, and dials no private address. It writes the mirrors'
  dataset alone, but reads what root owns.

### The wipe

A registry keeps no time of use, and its garbage collection wants it read-only. So every 15
minutes, a timer empties the mirrors' dataset, whole, where it passes 80% of its quota.

- After a wipe, each mirror pulls again from its registry.
- The mirrors start again once the dataset is under the mark, a minute at most after the removal. ZFS
  frees the removed files over the next seconds, and a mirror's write meanwhile would exceed the
  quota.
- `ws ubuntu host registry wipe` by hand wipes only past the mark, as the timer does.

## See also

- [incus](../incus/README.md#the-handles), whose handles lead a guest to the mirrors.
- [docker](../docker/README.md), which names the mirrors to a guest's Docker.
