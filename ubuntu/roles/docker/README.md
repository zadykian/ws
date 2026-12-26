# docker

The `docker` role installs Docker Engine with its buildx and compose plugins, from Docker's apt
repository, and sets it up for a developer's machine. Containers log within a cap, run in a slice
with limits, resolve names as the machine does, and publish ports on its loopback alone. A guest
pulls through its host's mirrors.

## Use

1. Set the `WS_DOCKER_` keys of the machine's [values file](../frame/README.md#the-values-file),
   or set one by `ws ubuntu guest values set KEY VALUE`. [The defaults](#the-defaults) names
   each key's. Limits take systemd's syntax, as `16G` or `400%`, and the build cache's sizes
   that of `daemon.json`, as `50G`, `50GB` or `50GiB`.
2. Run `ws ubuntu guest setup`, or `ws ubuntu host setup` on a host.
3. After a change of `WS_DOCKER_BRIDGE_IP` or `WS_DOCKER_BRIDGE_PREFIX_LENGTH`, the run stops once
   it restarts Docker. Reboot, or stop every container and restart Docker, as
   [the runbook](../../runbook.md) writes it. Then run the setup again.

On a machine that holds Docker's apt source already, as a cloud image with Docker, remove each
file of `/etc/apt/sources.list.d` but mise's that names `download.docker.com` before the first
setup. apt refuses one repository with two keys.

### The defaults

| Key | Default |
| --- | --- |
| `WS_DOCKER_LOG_MAX_SIZE`, `WS_DOCKER_LOG_MAX_FILE` | `10m`, 3 |
| `WS_DOCKER_MEMORY_MAX` | half the machine's RAM |
| `WS_DOCKER_CPU_QUOTA` | 50% of each of the machine's CPUs |
| `WS_DOCKER_MEMORY_SWAP_MAX` | `0`: no swap |
| `WS_DOCKER_BRIDGE_IP`, `WS_DOCKER_BRIDGE_PREFIX_LENGTH` | `172.17.0.1`, 16 |
| `WS_DOCKER_ADDRESS_POOL`, `WS_DOCKER_ADDRESS_POOL_SIZE` | `172.16.0.0/12`, 20 |
| `WS_DOCKER_PUBLISH_IP` | `127.0.0.1` |
| `WS_DOCKER_BUILD_CACHE_KEEP_DAYS` | 90 |
| `WS_DOCKER_BUILD_CACHE_RESERVED_SPACE` | 10% of Docker's disk |
| `WS_DOCKER_BUILD_CACHE_MAX_USED_SPACE` | 80% of Docker's disk |
| `WS_DOCKER_BUILD_CACHE_MIN_FREE_SPACE` | 20% of Docker's disk |

A share of the disk is in whole GiB, plus one. Where ws grows a host's root
([The pool](../incus/README.md#the-pool)), the run grows it first. A disk that grows later moves the
shares, and the next run then restarts Docker.

## Limits

- A running container keeps its log settings, its slice and its `dns` until it next starts.
- A network created before a change of the pool or of the publish address keeps its own until
  created again, as by `docker compose down` and `up`.
- containerd, which pulls and unpacks images, runs outside the slice's limits.
- The run stops on a route into the pool or the default bridge's subnet that Docker would not
  avoid. A VPN's route in a table of its own is such a route. The run reads the routes of the
  moment: a VPN that is down shows none.
- The build cache's size of another format, as `50Gi`, is refused by ws's check of the values, as
  `dockerd --validate` skips that section.
- Cache that an image shares frees no space until the image goes.
- A container sends OTLP to the machine's collector by gRPC alone
  ([otelcol](../otelcol/README.md#dockers-containers)).

### Published ports

A port published without an address, as in `-p 8080:80`, goes on `127.0.0.1` rather than on every
address. A port published on another address, as in `-p 0.0.0.0:8080:80`, is open to every network
the machine is on.

So a guest's dev server in a container reaches the tailnet only on every address, or the guest's
own: `-p 0.0.0.0:5173:5173` gives `https://GUEST.HOST.DOMAIN:5173` through the host's Caddy
([caddy](../caddy/README.md#the-sites)). On a guest, the ingress ACL lets in the tailnet and
the host itself alone ([incus](../incus/README.md#what-reaches-it)).

### The forward policy

Docker sets the FORWARD policy to drop the first time it turns forwarding on. A guest's run sets it
back to accept, so a first run leaves what a reboot would. A host's ufw drops what it routes
unless a rule allows it, and the host's route rules count on that.

### Where the data lives

A guest keeps Docker's data on a volume of its own, its containerd's root included, as the image
store keeps images there ([the Docker volume](../incus/README.md#the-docker-volume)). A host's
Docker data stays where Docker puts it.

### An upgrade of Docker

[The night's upgrade](../base/README.md#unattended-upgrades) takes each release of Docker's
repository, and one of Docker or containerd restarts it. `live-restore` keeps the containers running
through a patch release alone, so apt's hook stops each running one first and starts the same ones
after, also where the upgrade fails. An upgrade by hand passes the hook too.

- On a host the containers are SigNoz's, and any you run there. While they are down, the
  [collectors](../otelcol/README.md) queue the telemetry and send a batch again for five minutes.
  A batch past that is lost, and so is what comes once the queue is full.
- A container of `docker run --rm` runs on, as Docker deletes one that stops, and so does a paused
  one. Docker may lose hold of either past a minor release: restart it then.
- Where a container does not stop, or a Ctrl-C cuts in, the hook starts them all again and the
  upgrade waits.
- Where one does not start, or Docker does not come up, the rest of the upgrade goes on. The list
  `/var/lib/ws/docker-stopped` keeps each that is down. Mend it, then run
  `ws ubuntu host docker upgrade after`, or `guest` for a guest's, which starts them or says why.
  Each later run of apt and each boot tries too, so `docker rm` one that is to stay down.
- The doctor's check [`reboot`](../doctor/README.md#the-checks) fails while one is left down.
- A power cut amid an upgrade leaves the list too, and `ws-docker-start.service` starts it at the
  next boot.

### The image store and the mirrors

- Docker uses the containerd image store. Images that the older overlay2 store holds stay on disk,
  hidden until a pull brings them back.
- A guest pulls through its host's [mirrors](../registry/README.md), and falls back to the
  registry's own server where a mirror fails. A private image never enters a mirror. The host's own
  Docker pulls direct.
- ws sets no `registry-mirrors`, and leaves each `hosts.toml` that it did not write.

## See also

- `ws ubuntu guest docker --help`: the commands that the role's units and apt's hook run.
- [The build cache](../registry/README.md#the-build-cache): a build's cache in the host's registry.
- [The frame](../frame/README.md): how a role's mise files and units run.
