# incus

The `incus` role runs a host's guests as Incus's system containers, from Zabbly's `lts-7.0`
repository. It makes the pool, the bridge, the ACLs and the profile from code, with no preseed. Each
guest runs `ws ubuntu guest setup`, and reaches the host's services by its [handles](#the-handles).

## Use

### The guests

1. A host runs the guests `main` and `review` where its `/etc/ws/values.yml` lists none. A list
   replaces both, and `WS_INCUS_GUESTS: []` runs none. Set a host's slot other than 0:

   ```yaml
   ---
   WS_SLOT: 1
   WS_INCUS_GUESTS:
     - {name: main}
     - {name: lab, address: 10.99.1.20, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}
   ```

   | Field | What it holds |
   | --- | --- |
   | `name` | The guest's name and hostname: 1 to 12 lowercase letters, digits and dashes, from a letter. Two names are taken: `host`, the Mac's for the host itself ([ssh](../../../macos/roles/ssh/README.md)), and `signoz`, [SigNoz's site](../signoz/README.md#use). |
   | `address` | The guest's address in [the host's slot](#the-hosts-slot). Write one that no fork holds, a stopped one included. Left out, the guest keeps its NIC's, and a new one takes the lowest free from `.10`. Of the units' files, the hosts files alone ask Incus for it. |
   | `cpu`, `memory` | The core count and the memory limit, with no cap where left out. |
   | `disk`, `docker` | The root disk's quota and the Docker volume's size, in bytes or as a share of the pool ([The pool](#the-pool)). Left out, they take 25% and 10% for `main`, and 10% and 5% for any other name. |

2. Put a guest's own values, where it has any, in `/etc/ws/guests/NAME/values.yml` on the host, root's
   and 600. The host pushes them with [its own keys](../frame/README.md#the-check-of-the-values).
3. Run `ws ubuntu host setup`. It launches each guest that Incus lacks, edits the rest, and sets
   the guests up at once, each where its plan is due. A guest's lines start with its name.

| Command | What it does |
| --- | --- |
| `ws ubuntu host guests list` | Lists the guests with their addresses and states, and each guest of ws's that the list lacks. |
| `ws ubuntu host guests check` | Fails where a guest is down, lists a failed unit or holds what is the host's: the doctor's check `guests` ([doctor](../doctor/README.md)). |
| `ws ubuntu host guests setup NAME` | Pushes to the guest and runs its setup, whatever its plan says. Where the guest holds another `ws`, it [refuses while work runs there](../../work/README.md#a-new-ws). |
| `ws ubuntu host guests remove NAME` | Asks, then deletes a guest that the list leaves out, with its forks, its volumes and its snapshots. Run it again where it failed or was cut off: it removes the rest. |

### The objects

With `WS_INCUS_POOL_SOURCE` unset, the pool takes `ws-pool`, the LVM volume beside root
([The pool](#the-pool)). The installer's host needs no value. A host off that layout names a
device that the pool takes whole, a partition or a disk:

```yaml
---
WS_INCUS_POOL_SOURCE: /dev/disk/by-id/scsi-0HC_Volume_101
```

A cloud VM takes an attached volume by its `/dev/disk/by-id/ID`, as `ls -l /dev/disk/by-id` shows
it: that name holds across a boot, where `/dev/sdb` may not.

### The host's slot

`WS_SLOT`, 0 to 15 and 0 by default, is the host's slot H. Its guests' subnet is `10.99.H.0/24`, the
bridge is at `10.99.H.1`, and a guest's one address is `10.99.H.G`. The host advertises the subnet
([tailscale](../tailscale/README.md#the-routes)), so each host of a tailnet takes a slot of its own.

The setup refuses a slot that a route of the host overlaps: set another, in the Mac's file too
([The server's file](../../../macos/values/README.md#the-servers-file)), as the next add reads it. A
LAN over the whole `10.99.0.0/20` leaves no slot. It refuses a changed slot or address of a guest
that Incus holds too. Set the old one again, or unlist the guest, remove it and list it anew.

### The guests' names

The host's `/etc/hosts` names each guest `GUEST.HOST` at its address, HOST being `/etc/hostname`. So
`ssh GUEST.HOST` reaches it, through the host as a jump. ws writes cloud-init's hosts template too,
as cloud-init writes `/etc/hosts` again at a boot where user data asks it to.

### The handles

A handle is how a guest reaches a service of the host's, which holds the secret, such as a token
or a key, that the guest never does. Each is an Incus proxy device that listens in the guest and
connects from the host as the guest's own id. [`ubuntu/handles`](../../handles/handles.go) lists
each handle, and the roles, the checks and the pages read that list.

A guest finds its handles in `/var/lib/ws/handles`, and on its loopback where a client takes a URL
or a port alone:

| Handle | Its service on the host |
| --- | --- |
| `otlp.sock` | The host's collector, which sends to SigNoz. |
| `ssh-agent.sock` | The agent that holds the guest's signing key. |
| `git-proxy-gh.sock`, `127.0.0.1:14380` | The git proxy, for gh and git, which adds the token. |
| `fork.sock` | The fork service. |
| `127.0.0.1:3142` | The apt cache. |
| `127.0.0.1:14400` and up | The registries' build cache, then a mirror for each registry of `WS_REGISTRY`. |

A host's run adds a handle to a guest that runs, and the guest needs no new image.

### The VPN's floors

On a host whose VPN is on, `ws-egress` leaves the floors out of its drop, so every guest and
fork reaches the VPN's networks through the host ([ikeward](../ikeward/README.md#the-guests)).
The tailnet's membership and each service's own token guard the VPN's services. While the VPN is
down, a packet to a floor fails with "No route to host", and none leaves by the uplink. The drop
leaves out ikeward0's own address, as it comes and goes with the tunnel.

### The host before the guests

Each guest and each fork sits at the cgroup root at the CPU weight 100, beside the host's
`system.slice` and `docker.slice`. A drop-in gives each slice `CPUWeight=1000`, so the host's
services win the CPU when they ask for it, and an idle host lends it all to the guests:

- With two guests and four forks busy, a busy `system.slice` keeps 1000 of 1600, or 62%. With
  `docker.slice` busy too, the two keep 77%, and `docker.slice` stays under its own quota.
- `system.slice` takes `MemoryLow=12.5%` too, and `docker.slice`, which holds dockerd and
  SigNoz's ClickHouse, `MemoryLow=6.25%`, so the kernel reclaims from the guests first.
- Each daemon that ws writes on the host takes `OOMScoreAdjust=-500`, docker's own value, so the
  OOM killer takes a guest's process first. Drop-ins give it tailscaled, the collector, acng and
  the VPN's charon, and SigNoz's casting each container that runs on, as a container starts at 0.
  Docker's package gives dockerd -500 and containerd -999, and sshd holds -1000 and gives each
  session its own back. The node exporter, avahi and fail2ban keep 0: each is small.
- `incus.service` takes no score, as what `incus exec` starts in a guest may inherit it.
- The disk takes no tilt: a guest's heavy writes can slow the host's. The quotas bound space, not
  throughput, and Incus's `limits.disk.priority` writes `io.weight`, which the kernel's iocost
  alone enforces, off by default.

## Limits

### An upgrade of Incus

[The night's upgrade](../base/README.md#unattended-upgrades) restarts Incus, and no guest or fork:

- An idle ssh login or Zed connection to a fork drops, and the bridge's DHCP and DNS may pause.
- An upgrade by hand, as by `apt upgrade`, cuts each open `incus exec`: a `fork exec`, a `fork run`
  with its `--rm` fork, and [a review's round](../review/README.md). See `ws ubuntu host work` first.
- A fix of LXCFS waits for the host's next reboot, as its restart could crash every guest.

### The guests' values

The values refuse a name or an address that two guests share, and a field that Incus could not take.
They refuse a written address on another guest's NIC too. A name that ends in `-N`, or that is `f`
and digits, is a fork's. A guest whose own file does not parse, or holds a key of the host's, fails
its plan, but the host's other units run. A missing file gives the guest its defaults.

### The pool

- Where `WS_INCUS_POOL_SOURCE` is unset, `ws ubuntu host incus lvm` grows root and makes the pool's
  LVM volume, `ws-pool`, beside it. It finds root's group from root's mount, never by its name, as
  the installer names it `ubuntu-vg-1` beside another drive's `ubuntu-vg`. B is an eighth of the
  drive, up to 256 GiB. Root's volume and its ext4 grow online to 2B: B for the host, B for
  [SigNoz's image](../signoz/README.md#the-volume). `ws-pool` takes the group's free rest.
- A root over 2B stays, as ext4 shrinks only unmounted. Root stays 2B, as ZFS keeps its device.
- The step refuses a root on no LVM volume, a group of more than one physical volume, and a root to
  grow that is not ext4. It refuses a group that leaves `ws-pool` under 1 GiB, and a pool that Incus
  holds on another device. A host that sets `WS_INCUS_POOL_SOURCE` skips it.
- Incus passes no `ashift` when it makes the pool, and ZFS takes it from the sector size that the
  device reports, for the pool's life. So ws sets ZFS's floor, `zfs_vdev_min_auto_ashift=12`, before
  the pool: in `/etc/modprobe.d/ws-zfs.conf` and in the loaded module.
- A pool made on another device fails the run, as Incus never moves one and a create wipes the
  device. A loop file would not do, as nothing sets it up at boot.
- The pool reserves each disk's and each Docker volume's quota. A share, as `25%`, resolves at the
  unit to whole MiB of the pool's size by `zpool list`. ZFS keeps 1/32 of a pool that no quota
  reserves. So the values refuse shares over 96% in sum, and the unit sizes over the pool less that
  and 1 GiB. A guest's daily snapshots, kept two weeks, sit in the space that no guest reserves.
- That space, 40% by the defaults, holds the shared volumes and the forks too. A full pool fails a
  snapshot, and a fork's or a shared volume's write, but none to a disk.

### The Docker volume

A guest's Docker data, a named volume's included, sits on a volume of its own at `/var/lib/docker`.
A snapshot or a clone of the guest leaves it out, as Docker's data can be pulled or built again. A
change of `docker` resizes it, and `guests remove` deletes it, on a rerun too.

### The shared volumes

A guest and its forks share two volumes, which the pool alone bounds: `NAME-claude` at
`/var/lib/ws/claude` ([claude](../claude/README.md#shared-with-the-forks)), and `NAME-history` at
`/var/lib/ws/history` ([shell](../shell/README.md#the-history)). A snapshot, copy or delete of an
instance leaves them out, and `guests remove` deletes them once the guest's forks are gone.

### The bridge's filters

The egress ACL drops the private ranges, `100.64.0.0/10`, link-local, multicast, the host's global
addresses and Azure's platform address, then allows the rest of IPv4. So no guest reaches the LAN, a
device of the tailnet, or a provider's metadata, and only [the floors](#the-vpns-floors) of the
private ranges. So the bridge's DHCP hands out public resolvers, `WS_INCUS_BRIDGE_DNS`, `9.9.9.9`
and `1.1.1.1` by default, and the values refuse a private one. A check of a drop needs an open twin,
as a drop proves nothing where nothing listens.
A home host's guest still reaches the host's sshd at the router's `PUBLIC:PORT`: the ACL allows
public IPv4, and the router's loopback returns it. Only the login is open, as the internet has it.

### What reaches it

The ingress ACL allows the tailnet's range to each listed guest's address, never to a fork's. It
allows the host's bridge address to the whole subnet, for an ssh jump and Caddy's proxy. Each NIC
drops the rest, and a guest's replies pass. What Docker's bridges on the host forward into the
guests drops, as Docker masquerades a container as the bridge's own address.

### The guests' way out

A host's ufw lets DHCP in on the bridge from any address, as a guest asks before it holds one. It
routes what the bridge sends, which the egress ACL narrows, and the tailnet's packets to it, and out
`ikeward0` on a host with a VPN. DNS to the host stays shut.

Incus's filters hold a guest to its own MAC and address, in ARP too, and drop its IPv6 but its asks
for a router. The egress ACL allows IPv4 alone, as an allow of every frame would pass a VLAN tag,
which hides the source. `ws_guest_out` lets the bridge reach a floor by `ikeward0` alone, as a LAN in
a floor has the more specific route. ACLs, ufw and Docker decide the rest, so a container reaches the
VPN too. Incus waits for the table, so a failed load keeps every guest down.

### The profile

- A guest is unprivileged, with nesting and IDs of its own, and no `/dev/incus`, whose answers
  hold its instance's config.
- Docker in a guest takes the modules that the profile names. `br_netfilter` is not one, so a
  Docker network with `enable_icc` off, or with the userland proxy off, fails.
- A guest holds no VPN, and none of ikeward's modules.

### A guest's instance

- The image's seed, its network and root's ssh keys, is the create's alone. A changed seed reaches a
  guest made after, never one that exists.
- The seed's keys are the host's `WS_KEYS` of the create. A later change of the list reaches the guest
  by its setup ([SSH](../security/README.md#ssh)).
- An edit keeps the keys that Incus adds, as `volatile.*`. An instance of another profile fails the
  run: ws never turns it into a guest. A guest that is stopping fails the run too: run it again.
- A guest of ws's that the list lacks gets a warning, and no deletion.
- A guest with `WS_NVIDIA_GPU_ENABLED` shares the card with any other, with no memory isolation
  ([nvidia](../nvidia/README.md#a-guests-card)).

### A guest's id

`/etc/subuid` and `/etc/subgid` hold root's range alone, and each guest maps its own part of it.
Each guest has an id on the host, `900000 + n`, as its uid and its gid, which the instance keeps as
`user.ws.uid`. ws never changes it, so a guest's removal moves no other guest's id. It sits below
root's range, so no id that a guest maps meets it. A run fails before any instance changes where a
guest holds an id out of `900001` to `999999`, or two guests hold one: set it back by hand. A new id
fails too while Incus cannot read an instance: run again.

### A guest's directory

Each guest's sockets on the host sit in `/run/ws/guests/NAME`, root's and `0710`, with the guest's
id as its group. So a guest passes its own directory alone. A link or a file at its path fails the
run. The id has no passwd entry, so systemd takes it by number, and a socket unit cannot take it as
`SocketUser=`. The sockets inside are root's and `0666`. `ws ubuntu host guests remove NAME` stops
each socket, then takes the directory away, which stays for a rerun where one does not stop.

### The link to SigNoz

The host's receiver of the guests is TCP on its loopback, which no id gates. So a guest picks the
name that its data carries, another guest's too ([otelcol](../otelcol/README.md#the-guests-data)).
In the guest the socket is `otelcol-contrib`'s alone, so no sender but root's opens it.

### The link to the agent

The guest holds no private key: [git](../git/README.md#signing) signs through the socket, and the
host pushes the key's `.pub` at each setup. A `.pub` that the host lacks fails the guest's setup.

### The links to the git proxy

git's port is open to any process of the guest, as git takes no socket. The git proxy answers git's
routes alone there, so `api.github.com` takes no token by it. A process of the guest can still push,
as the proxy adds the token to git's routes.

### The link to the cache

The port is open to any process of the guest, and the cache serves Ubuntu's archive alone ([What it
serves](../aptcache/README.md#limits)). Where the device is missing, the guest's apt goes direct.

### The link to the fork service

The service names its caller by the guest's directory that holds the socket, never by a name in the
request. [The fork role](../fork/README.md) says what it answers. A guest holds a disk device of each
fork below it, which the service adds, and a host's run keeps.

### The links to the registries

A mirror holds no credential and serves what its registry serves anonymously, so its port is open
to any process of the guest. A registry taken out of `WS_REGISTRY` loses its device at the next run.
Any process of any guest pushes to the build cache and pulls from it
([registry](../registry/README.md#the-build-cache)). A fork's device is its parent's, so a fork's
build warms its parent's next.

### The image's files

The image makes `/var/lib/ws/handles`, as a device makes its socket alone. A guest whose image lacks
it fails to start: drop it from `WS_INCUS_GUESTS`, run `guests remove NAME`, and list it again. The
image empties `/etc/fstab`, as Incus mounts the disks. It masks `console-getty.service`, as no
account has a password, and `tmp.mount`. So `/tmp` is on the pool, not memory, outlives a stop, and
goes into each snapshot and fork. systemd removes files untouched there for 10 days, stopped or not.

### A guest's setup

- The host pushes the guest its `ws`, `mise`, values, signing key's `.pub`, the mirrors' file and
  git's servers' file. A build that names no release pushes the host's tree, where the setup runs.
- A release's setup replaces a tree that a guest took. It and a push both refuse a clone there.
- A guest's root controls what the host reads there. So each command stops after a limit, an answer
  past 64 KiB fails, 8 MiB for a tree's listing, and what it prints loses its control characters.
- A guest runs no secrets task: the host keeps the secrets and serves them by sockets.

## See also

- The roles behind the handles: [otelcol](../otelcol/README.md), [sshagent](../sshagent/README.md),
  [gitproxy](../gitproxy/README.md), [aptcache](../aptcache/README.md), [fork](../fork/README.md)
  and [registry](../registry/README.md).
- The help of `ws ubuntu host guests`.
