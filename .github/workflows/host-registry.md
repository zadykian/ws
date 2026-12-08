# The registry cases

[registry-checks.sh](../registry-checks.sh) runs the host job's cases of the registry mirrors
([registry](../../ubuntu/roles/registry/README.md)) as root on the host, after
[host-checks.sh](../host-checks.sh)'s fork cases. The runner's values hold `WS_REGISTRY` with a
`mirror` of 4 GiB and a `cache` of 1 GiB. The pool reserves both beside `ci`'s disk and Docker
volume ([host-docker](host-docker.md)). The mirrors are the default three, `docker.io`, `ghcr.io`
and `mcr.microsoft.com`, the Nth at port 14400 plus N. Each wait is bounded: a pull by 300 seconds,
a push by 120 and a mirror's start by 60.

- `/var/lib/registry/mirrors` is a ZFS mount, and `ghcr.io`'s mirror holds data in it.
- `ws-registry@UPSTREAM.service` is active for each, and only `127.0.0.1` listens at its port.
- `ci`'s devices `registry-mirror-N` listen and connect at that port, as `ci`'s id, and `ci` holds
  the host's `mirrors.toml`, byte for byte.
- `ci` pulls one small image from each upstream, removes it and pulls it again, and the mirror's
  hits at `/debug/vars` go up. Docker Hub's is `hello-world`, ghcr.io's `ghcr.io/jqlang/jq` and
  mcr's `mcr.microsoft.com/mcr/hello-world`, each by its tag.
- With `ws-registry@ghcr.io.service` stopped, `ci` removes the jq image and pulls it again: it
  passes by the upstream's own server. The unit starts again and answers within 60 seconds.
- A `POST` that starts an upload at `127.0.0.1:14401` gets a 4xx from the mirror, and a push of an
  image tagged for it fails: a mirror refuses every write. The case takes any 4xx, as no run has
  shown the status.

[guest-checks.sh](../guest-checks.sh) checks that `ci`'s Docker takes the containerd image store,
and that it holds the `hosts.toml` of Docker Hub's mirror and ghcr.io's. No run has pulled the
two images that the case names for ghcr.io and mcr, so their tags are
[unproved](../../ubuntu/checks/builders.md) until the job runs. `ci` is made with the devices, so
these cases do not prove that Incus adds them to a running guest.

[registry-cache-checks.sh](../registry-cache-checks.sh) runs after them, for the build cache's
registry ([The build cache](../../ubuntu/roles/registry/README.md#the-build-cache)). Each wait is
bounded, a build by 300 seconds.

- `ws-registry@cache.service` is active and only `127.0.0.1` listens at port 14400, its
  `ReadWritePaths` is `/var/lib/registry/cache` alone, and that path is a ZFS mount.
- `ci`'s device `registry-cache` listens and connects at that port, as `ci`'s id.
- `ci` builds a `busybox` image with `--cache-to type=registry` at `127.0.0.1:14400/ci/cache`,
  clears its build cache, and builds again with `--cache-from`: the step that reads `CACHED` is the
  `RUN` step, as the base image may stay in the store. The
  registry then lists the tag `latest` of `ci/cache`. No run has shown that BuildKit exports to
  a registry behind an Incus proxy, so the case is unproved until the job
  runs.
- `ws-registry-wipe.timer` is enabled, and a run of `ws-registry-wipe.service` under the mark keeps
  the cache's repository.
- 850 MiB of noise in the cache's mount passes 80% of its 1 GiB, and 3300 MiB in the mirrors' mount
  passes 80% of their 4 GiB. A run of the service empties each mount and keeps it a ZFS mount. The
  registry answers again within 60 seconds, and the cache's repository is gone, a 404. ZFS takes up
  to 30 seconds to count the bytes, and the case waits that long. The mirrors go last, as no
  later case reads them.
