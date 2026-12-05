# docker

The `docker` role installs Docker Engine with its buildx and compose plugins, from Docker's apt
repository, and writes `/etc/docker/daemon.json`. The role holds mise config and a spec of ws's
units ([The frame](../frame/README.md)):

| File | What it holds |
| --- | --- |
| [`mise.guest.toml`](mise.guest.toml) | Docker's apt source, the packages, and the units of every guest. |
| [`mise.host.toml`](mise.host.toml) | The same for a host, less iptables and the forward policy, with the DNS rule. |
| [`units.toml.tmpl`](units.toml.tmpl) | The units: the route check, the resolver, the slice, a guest's containerd, Docker's service, the forward policy, the mirrors, and the check of `docker0`. |
| [`files/`](files) | The templates and files that the units write. |

mise takes Docker's apt key only where its primary fingerprint is the one that the source pins,
`9DC8 5822 9FC7 DD38 854A E2D8 8D81 803C 0EBF CD88`: a changed key fails the run. mise writes the
source as `/etc/apt/sources.list.d/mise-docker.sources`, with the key inline. apt refuses one
repository with two keys, so a machine that holds Docker's source already, as its install guide
writes it with `Signed-By: /etc/apt/keyrings/docker.asc`, fails its first bootstrap at apt. On such
a machine, as a cloud image with Docker, remove each file of `/etc/apt/sources.list.d` but mise's
that names `download.docker.com` before `ws ubuntu guest setup`: `docker.sources` or `docker.list`.

## Logs and restarts

`daemon.json` rotates each container's log at 10 MB and keeps 3 files. A container keeps the log
settings Docker created it with. Containers keep running while Docker restarts (`live-restore`).
`daemon.json` and docker.service's drop-in are parts of one unit, so a change to both restarts
Docker once. `dockerd --validate` checks a new `daemon.json`, and a refused one leaves the live file
and the restart owed. `WS_DOCKER_LOG_MAX_SIZE` and `WS_DOCKER_LOG_MAX_FILE` set other sizes.

## The slice

`dockerd` and every container run in `docker.slice`, capped at half the RAM and half the CPUs, with
no swap. `WS_DOCKER_MEMORY_MAX`, `WS_DOCKER_CPU_QUOTA` and `WS_DOCKER_MEMORY_SWAP_MAX` set other limits,
in systemd's syntax (`16G`, `400%`). A running container moves into the slice when it next starts.
`containerd`, which pulls and unpacks images, stays outside the slice's limits.

## Names

Containers resolve names as the host does. The `dns` of `daemon.json` is the default bridge's
address, `172.17.0.1` (`WS_DOCKER_BRIDGE_IP`), where systemd-resolved listens too. A running
container takes the new `dns` when it next starts.

`docker0` takes a new `WS_DOCKER_BRIDGE_IP` or `WS_DOCKER_BRIDGE_PREFIX_LENGTH` only when Docker starts
with no container running, as after a reboot. Until then lookups to a new address get no answers,
and the run stops after it restarts Docker. Reboot, or stop every container and restart Docker,
then run the bootstrap again. Its plan shows the move. Both run as
[the runbook](../../runbook.md) writes them.

## The address pool

Docker takes each new network's subnet, a `/20`, from `172.16.0.0/12` (`WS_DOCKER_ADDRESS_POOL`). A
network created before the pool moves keeps its subnet until created again, as by
`docker compose down` and `up`.

Docker leaves out of the pool only the subnets of the main routing table's on-link routes. So the
run stops, before it writes `daemon.json`, on any other route into the pool, such as one a VPN
keeps in a table of its own. It stops on any route into the default bridge's subnet too. It reads
the routes as they stand during the run: a VPN that is down shows none.

## Published ports

A port published without an address, as in `-p 8080:80` or compose's `"8080:80"`, goes on
`127.0.0.1` (`WS_DOCKER_PUBLISH_IP`) rather than on every address. The `ip` of `daemon.json` sets that
for the default bridge, and `default-network-opts` for each network created afterwards. A network
created before keeps publishing on every address until created again, as by
`docker compose down` and `up`. The default bridge takes `ip` when Docker starts with no container
running, as after a reboot. A port published on another address, as in `-p 0.0.0.0:8080:80`, is
open to every network the machine is on.

## The forward policy

Docker sets the FORWARD policy to drop where it turns forwarding on itself. It does so on a first
run, as mise installs Docker's package before any unit runs, so it starts with forwarding off.
`daemon.json` sets `ip-forward-no-drop`, so that no start sets the policy again, and a boot keeps
accept. That does not undo a policy that the first start set, so the unit
`state/docker-forward-policy` sets it back to accept, once Docker runs, where it finds drop. So a
first run leaves what a reboot would. The
unit is a guest's alone: a host's ufw drops what it routes unless a rule allows it, and the host's
route rules count on that.

## The DNS rule

A host's ufw denies what comes in, so `state/docker-dns` lets Docker's networks reach the resolver
on the bridge address, `WS_DOCKER_BRIDGE_IP`, port 53. It lets in `docker0` and `br-+`, whatever the
networks' subnets. A guest holds no filter, so it has no such unit, and `docker-slice` follows the
rule on a host.

## Telemetry

A container sends OTLP to the machine's collector on the bridge address, port 4317, by gRPC alone.
[otelcol](../otelcol/README.md#dockers-containers) holds the socket, the host's rule and the
variables a container sets.

## Where the data lives

A guest keeps Docker's data on a volume of its own, mounted at `/var/lib/docker`, whose size is the
guest's `docker` value ([the Docker volume](../incus/storage.md#the-docker-volume)). Docker's
containerd image store keeps images and snapshots in containerd's root, not in `data-root`. So a
guest's containerd runs with `--root /var/lib/docker/containerd`, by `service/containerd`'s drop-in,
`/etc/systemd/system/containerd.service.d/ws.conf`, and Docker starts after it. A host's Docker data
stays where Docker puts it.

## Build cache

BuildKit drops build cache that no build has used for 90 days (`WS_DOCKER_BUILD_CACHE_KEEP_DAYS`). It
collects when Docker starts and after each build, so idle cache goes at the next build or restart.
As Docker's own policy does, it also drops the least used cache, down to 10% of the disk, which
is the volume on a guest. It does
so while the disk has less than 20% free or the cache takes more than 80% of it.
`WS_DOCKER_BUILD_CACHE_RESERVED_SPACE`, `WS_DOCKER_BUILD_CACHE_MAX_USED_SPACE` and
`WS_DOCKER_BUILD_CACHE_MIN_FREE_SPACE` set other sizes, in the format of `daemon.json`: `50G`, `50GB`
or `50GiB`, but not `50Gi`. Cache that an image shares frees no space until the image is removed.
`dockerd --validate` skips the cache's section, so ws's check of the values refuses a size of
another format, and an age past 99999 days. A build's cache can go to the host's registry for the
guests' build cache instead, which a fork reads too ([The build
cache](../registry/README.md#the-build-cache)).

## The image store and the mirrors

`daemon.json` turns on the containerd image store (`features.containerd-snapshotter`) on both sides.
Docker reads a registry's settings from `/etc/docker/certs.d/REGISTRY/hosts.toml` for that store
alone. Images that the older overlay2 store holds stay on disk but hide until a pull brings them
back.

A guest pulls through the [mirrors](../registry/README.md) of its host.
`state/docker-mirrors`, after the forward policy, runs `ws ubuntu guest docker mirrors`. It writes a
`hosts.toml` for each mirror of `/etc/ws/registry/mirrors.toml`, which the host pushes. The mirror's
address on the guest's loopback is the first host. The registry's own server is the last, so a
mirror that fails costs a pull its fallback and no more. The mirror takes `pull` and `resolve`,
never a push. Docker reads the file on each pull, so no restart follows. A `hosts.toml` for
`docker.io` replaces `registry-mirrors`, so that key stays unset. ws removes the file of a mirror
that the list lacks where it wrote the file, and leaves any other. A private image never enters a
mirror, as Docker asks its registry for it. The host's own Docker pulls direct.
