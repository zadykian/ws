# incus

The `incus` role runs the guests as Incus's system containers, on a host. It installs `incus` and
`zfsutils-linux` from Zabbly's `lts-7.0` repository, not Ubuntu's archive, and makes the objects
that the guests need, from code and with no preseed. The role holds mise config and a spec of ws's
units ([The frame](../frame/README.md)):

| File | What it holds |
| --- | --- |
| [`mise.host.toml`](mise.host.toml) | Zabbly's apt source, the packages, root's ID range and the units' lines. |
| [`units.toml.tmpl`](units.toml.tmpl) | The units, which run `ws ubuntu host incus OBJECT`. |
| [`files/`](files) | The table of sources and its service's unit file. |
| [`object/`](object) | The package that reads, compares and writes one of Incus's objects. |
| [`handles.md`](handles.md) | A guest's handles: how it reaches the host's services by a socket. |

mise takes Zabbly's key only where its primary fingerprint is the one that the source pins,
`4EFC 5906 96CB 15B8 7C73 A3AD 82CC 8797 C838 DCFD`: a changed key fails the
run. The package is Incus, not LXD.

## The ID range

`/etc/subuid` and `/etc/subgid` hold `root:1000000:1000000000` and nothing else, written before the
packages, so that Incus reads the range as it first starts. A guest's root maps from it. A
host's other users take no range from these files.

## The objects

Each unit runs a command of ws's. It reads the object from Incus and compares the keys that ws
declares with it. Then it creates or edits the object by YAML on the standard input of `incus`.
Incus fills other keys, such as `volatile.*`, which the comparison never reads and an edit keeps.
A command's `--check` fails where a change is due, and its plan shows the change's YAML or diff.

| Unit | Object | Keys |
| --- | --- | --- |
| `state/incus-acl` | The ACLs `ws-egress` and `ws-egress-vpn` | Egress: the private ranges, a provider's addresses and the host's own dropped, the rest allowed. `ws-egress-vpn` leaves the floors out ([The VPN's guest](private.md)). |
| `state/incus-ingress` | The ACL `ws-ingress` | Ingress: each guest's tunnel peers allowed in. |
| `state/incus-pool` | The ZFS pool `ws` | `source`, on a create alone: `WS_INCUS_POOL_SOURCE`, a partition or a whole disk. Always `volume.zfs.use_refquota`, `volume.zfs.reserve_space` and `volume.zfs.remove_snapshots`. |
| `state/incus-bridge` | The bridge `incusbr0` | The subnet, DHCP's resolvers, NAT and no IPv6. |
| `state/incus-profile` | The profiles `ws` and `ws-fork` | Unprivileged, nesting, isolated IDs, no `/dev/incus`, an isolated NIC with the ACLs, and the disk. A guest's has autostart and daily snapshots, and a fork's neither. |
| `state/incus-ufw` | ufw's rules | DHCP in on the bridge, and the bridge's routes. |
| `state/incus-image` | The image of the guests | Ubuntu's root tarball, with ws's metadata. |
| `service/incus-sources` | The tables `ws_sources` and `ws_guest_out` | What a guest may not claim as its source, what may leave by a guest's tunnel, and no forward out `ikeward0` but the VPN's guest's. No guest reaches a floor by the uplink. |
| `state/incus-owned` | The sets `owned4` and `vpn4` | Each guest's and running fork's addresses, with the port of its NIC, and the VPN's guest's and its forks'. |
| `state/incus-guests` | Each guest of `WS_INCUS_GUESTS` | Its directory of sockets on the host, its Docker and claude volumes, and its instance, launched or edited, and started. After the last guest, no ACL on the bridge. |

The first five run in that order: the profile names the ACLs, the bridge and the pool. ufw's rules
follow, as a guest's first boot needs DHCP. Then come the image, the table, its set and the guests.

The pool takes its device whole: a partition, or a whole disk. The pool's source is compared
against `volatile.initial_source`, as ZFS's create sets `source` to the pool's name. A pool made on
another device fails the run, as Incus never moves one and a create wipes the device. A host that
holds its pool needs no value. Where the pool is missing and the value empty, the run fails and
names the key:

```yaml
---
WS_INCUS_POOL_SOURCE: /dev/disk/by-partuuid/0a1b2c3d-01
```

The installer's host takes a partition, which the runbook leaves unformatted
([The install](../../runbook.md)). A cloud VM takes an attached volume whole, by its
`/dev/disk/by-id/ID`, as `ls -l /dev/disk/by-id` shows it: a provider's volume keeps that name
across a boot, where `/dev/sdb` may not. A loop file would not do, as nothing sets it up at boot,
so the pool would not import. Only a booted host shows that Incus takes the YAML as written: CI's
`host` job runs the units.

## The bridge

`incusbr0` is managed and NATed, with no IPv6. Its subnet is `WS_INCUS_BRIDGE_ADDRESS`,
`10.100.0.1/24` by default, in the private ranges below and off the tunnel's slots `10.99.0.0/20`
and the cable's `10.77.0.0/30`. Its DHCP hands out `WS_INCUS_BRIDGE_DNS`, as `9.9.9.9` and
`1.1.1.1`, so no guest asks the host's resolver. The ACL drops a resolver in the private ranges, so
one is refused. The bridge holds no ACL: each guest's NIC holds `ws-egress` and `ws-ingress`, with
egress and ingress dropped by default. A drop in the network's chain would be final, so no second
ACL sits beside a NIC's. A bridge that an earlier ws gave ACLs keeps them until `state/incus-guests`
has edited each guest's NIC, which replaces the profile's, and then loses them.

The egress ACL drops `10.0.0.0/8`, `100.64.0.0/10`, `169.254.0.0/16`, `172.16.0.0/12`, `192.168.0.0/16`,
`224.0.0.0/4` and `255.255.255.255`, then allows the rest. So no guest reaches the host's private
addresses or a provider's metadata at `169.254.169.254`. The values refuse a bridge address
outside them, and the cable's /30 sits among them. The drop takes two more. One is each global
address of the host's outside the ranges, as a cloud VM's public one, which the plan reads by
`ip -j -4 address show scope global`. An address that moves edits the ACL at the next run. The
other is Azure's platform address, `168.63.129.16`. waagent's rule lets the host's root alone
reach it, and a guest's forwarded packet never meets that rule. A resolver there is refused, as
one in the ranges is. Incus applies each drop before any allow. A network named `incusbr0` that
is no managed bridge fails the run.

## The ingress ACL

`ws-ingress` holds the allows of what reaches the guests. Each NIC's default for ingress is
drop, so the ACL has allows alone. It holds one for each peer of each guest's tunnel, and none for
a guest with no peers. Each peer passes to the guest's own addresses: its address on the bridge and
the slot's `10.99.N.1`. A peer of `WS_IKEWARD_FORWARD_FROM` takes the same, as the host sends it to
the VPN before the guest sees it ([The VPN's guest](private.md)). The rules name each peer by its
address, which its slot keeps apart from the other tunnels' peers. The unit reads the guests' own
values. It fails where two tunnels share a slot or a port, or a guest sets no slot
([tunnel](../tunnel/README.md#the-guests-tunnels)). Only a booted host shows that Incus applies
the ACL to the packets that the host forwards: CI's `host` job runs it.

## The profile

Each guest takes the profile `ws`: `security.privileged` off, `security.nesting`, and
`security.idmap.isolated`, which gives it a range of root's IDs of its own. `linux.kernel_modules`
names what Docker in a guest needs, which a guest cannot load. No VPN runs in a guest, so none of
ikeward's modules is there. `br_netfilter` is not
one, so a Docker network in a guest with `enable_icc` off, or with the userland proxy off, fails: ws
does not support it. Its NIC joins the bridge with `security.mac_filtering` and `security.port_isolation`,
and its disk is on the pool. It holds no proxy: each guest's own is [the link to SigNoz](handles.md#the-link-to-signoz).
`security.guestapi` is off, so a guest has no `/dev/incus`, whose answers hold its instance's
config and devices. No code of ws's reads it. Incus takes it from a running guest as the profile
changes, so no guest waits for a restart. A fork takes `ws-fork`, the same less autostart and
snapshots, as a fork's own key cannot drop a profile's schedule ([fork](../fork/README.md)).

## The table of sources

Incus's MAC filter holds a guest's MAC, and `security.port_isolation` keeps it from the other
guests' ports. Neither holds its IP address. `ws_sources`, a table in nftables' bridge family,
does: it filters at the bridge, with no `br_netfilter`. It acts on a guest's port.
Its hooks see every bridge of the host, so they take the frames of Incus's bridge alone, and those
of Docker's bridges pass untouched. It drops a frame of any ether type but ARP, IPv4 and IPv6 first:
a VLAN tag would hide a source from the rules, and the host strips the tag. An ARP sender or a
source address in the bridge's subnet or in the tunnel's slots, `10.99.0.0/20`, must be an address
that the port owns. A lease asked from `0.0.0.0` passes. Any other IPv4 source drops: Incus's NAT
rewrites the bridge's subnet alone, so such a source would reach the LAN unchanged. A guest's own
addresses are its address on the bridge and its slot's `10.99.N.1`, which it holds on `eth0`, so
that a peer's replies leave from it.

What comes in by a guest's port takes the guest's mark, 4096 + N, before any accept. The table
`ws_guest_out`, in the `ip` family at the same priority, drops what leaves by `wgN` with another mark
([tunnel](../tunnel/README.md#the-forward)). So a guest cannot send into another guest's tunnel.
Its last rule drops every forward out `ikeward0`, the host's VPN ([ikeward](../ikeward/README.md)),
but the guest of `WS_PRIVATE_NETWORK`'s ([The VPN's guest](private.md)). That covers a guest's, a
container's of Docker's bridges, and a peer's of `wg0` or of a guest's tunnel. It names no source,
so it holds on a host with no VPN too. Ahead of it, any other packet from the bridge to a floor
drops but by a tunnel. It sits at priority -300, as no route rule of ufw's would hold: ws's ufw puts
no route first, and Docker accepts its bridges' forwards before ufw. The host's own packets take the
output hook, which no rule of the table holds, so they still leave by `ikeward0`.

The set `owned4` holds each guest's addresses with its port. The file lists them from
`WS_INCUS_GUESTS` and the guests' own values, so each load fills the set. A boot gives a guest its
address before Incus starts it, and a reload leaves no moment without it. `incus-sources.service`
loads the table before Incus starts a guest, and Incus requires it, so a load that fails keeps Incus
down. A change to the file or to the table in force, hooks included, reloads it, which `nft -c`
checks first. The set's elements are no part of that comparison, so `state/incus-owned` mends one
that a hand edit changed.

A fork's port is `ws-fN`, N its id less 900000. The fork service adds its address and port to
`owned4` as it starts, and destroys them at its stop ([The host's
tables](../fork/README.md#the-hosts-tables)). The file ends with an include of the service's own,
`/run/ws/forks/sets/forks.nft`, which holds each running fork's members. So a reload refills the
sets with them in one transaction. A boot finds no file, which is no error. `state/incus-owned`
reads the sets, then the instances, and wants each running fork's members. A fork not yet running
loses them until its start ends. It destroys one, which a fork's own stop may have done.

## ufw

A host's ufw lets UDP 67 in on `incusbr0` from any address, as a guest asks for a lease before it
holds one. It routes what comes in on the bridge out by any interface, and the ACL narrows that. No
rule routes what goes out on the bridge, as the tunnel's rules name the way in. DNS to the host
stays shut, as the bridge hands out other resolvers.

## The guests

The host's `/etc/ws/values.yml` lists its guests in `WS_INCUS_GUESTS`, a table that stays the file's
to edit by hand:

```yaml
---
WS_INCUS_GUESTS:
  - {name: lab, address: 10.100.0.10, cpu: 4, memory: 8GiB, disk: 200GiB, docker: 100GiB}
```

| Field | What it holds |
| --- | --- |
| `name` | The guest's name and hostname, 1 to 12 lowercase letters, digits and dashes, starting with a letter. The host's name for its NIC is `ws-NAME`, which an interface's 15 bytes bound. `f` and digits is a fork's NIC, `ws-fN`, and a name that ends in `-N` a fork's, so no guest takes either. |
| `address` | The guest's address in the bridge's subnet: a host's address, not the bridge's own. |
| `cpu`, `memory`, `disk`, `docker` | The core count, the memory limit, the root disk's quota and the size of the Docker volume, as `8GiB`. |

The values refuse a name or an address that two guests share. They refuse a field that Incus could
not take. So a name reaches a command, a path or YAML once checked.

A guest's own values sit on the host, in `/etc/ws/guests/NAME/values.yml`, root's and 600. The host
reads each file once, as the guest's values, and the load resolves the guest's tunnel from them or
holds the reason it has none. The guests' unit and the tunnels' list refuse one that does not parse,
as one that holds a key of the host's, such as `WS_SIGNOZ_URL`. The load fails on none, so that
the fans, the cable and SigNoz run with a bad file. A missing file gives the guest its defaults.

## The image

A guest launches from Ubuntu 26.04's cloud root tarball, `ubuntu-26.04-server-cloudimg-ARCH-root.tar.xz`
of the dated release `release-20261108`. ws pins the SHA-256 that the release's `SHA256SUMS` lists for
`amd64` and `arm64`, and checks the download against it before the import, as a moving release
would break the pin. A new release is a new date and two new sums in [image.go](image.go) and
[metadata.go](metadata.go).

The tarball holds no SSH host key, an empty `/etc/netplan`, the name `ubuntu` and an empty machine-id,
and a guest has no `/dev/incus` ([The profile](#the-profile)), so cloud-init finds no datasource. So ws writes
the image's metadata, whose templates write cloud-init's NoCloud seed in
`/var/lib/cloud/seed/nocloud-net` as an instance is created:

| File | What it holds |
| --- | --- |
| `meta-data` | The instance's name, as its id and its `local-hostname`. |
| `user-data`, `vendor-data` | The instance's `cloud-init.user-data` and `cloud-init.vendor-data`, or `#cloud-config` and `{}`. |
| `network-config` | The instance's `cloud-init.network-config`, or DHCP on `eth0`. |

The image holds one more file, `README` in `/var/lib/ws/handles`, so that
[the directory of a guest's handles](handles.md#the-directory-of-handles) exists at its first start.

cloud-init then makes the host keys, the name and the netplan on the first boot. The seed is
written as an instance is created or copied, so a changed key of it reaches a guest that is made
after, not one that exists.

The image's alias is `ws-ubuntu-26.04-RELEASE-ID`, where ID is the digest of the metadata. A changed
template is another image, and a guest keeps the one that made it. Where Incus holds the
alias, the unit does nothing. Otherwise it downloads the tarball into `/var/cache/ws`, writes the
metadata beside it, imports both and drops them. The metadata is a gzip tarball that is the same
for the same input.

## A guest's instance

`state/incus-guests` makes each guest of the list from the image, with `incus launch` and the
instance's YAML on its standard input. An edit reads the instance from `incus list`, compares the
keys and devices that ws declares, and patches those into the writable keys that Incus holds, so the
`volatile.*` and `image.*` keys survive. A whole replace would drop them. An instance that Incus
holds with no profile `ws` fails the run: ws never turns another instance into a guest.

| Key | Value |
| --- | --- |
| `profiles` | `ws` alone. |
| `config` | `limits.cpu` and `limits.memory`, from the list, and `user.ws.uid`, [the guest's id](handles.md#a-guests-id). |
| `devices.eth0` | The profile's NIC, whole, with `host_name` `ws-NAME`, `ipv4.address` from the list, and `ipv4.routes`, the slot's `10.99.N.1/32`. The guest of `WS_PRIVATE_NETWORK` takes `ws-egress-vpn` in place of `ws-egress`. |
| `devices.root` | The profile's disk, whole, with `size`, the quota, from the list. |
| `devices.docker`, `devices.claude` | [The Docker volume](storage.md#the-docker-volume) at `/var/lib/docker` and [the claude volume](storage.md#the-claude-volume) at `/var/lib/ws/claude`, each with no `dependent` key. |
| `devices.otlp` | [The link to SigNoz](handles.md#the-link-to-signoz), whose proxy runs as the guest's id. |
| `devices.ssh-agent` | [The link to the agent](handles.md#the-link-to-the-agent), on every guest, by the guest's own directory. |
| `devices.git-proxy-gh`, `devices.git-proxy-git`, `devices.apt-cache`, `devices.fork`, `devices.registry-cache`, `devices.registry-mirror-N` | On every guest, the build cache's device ([the link to the build cache](handles.md#the-link-to-the-build-cache)), and a mirror's device for each registry of `WS_REGISTRY` ([the links to the mirrors](handles.md#the-links-to-the-mirrors)). [The links to the git proxy](handles.md#the-links-to-the-git-proxy) are gh's socket and git's port. [The link to the cache](handles.md#the-link-to-the-cache) is apt's port, and [the link to the fork service](handles.md#the-link-to-the-fork-service) its socket. |
| `devices.gpu` | `type: gpu` and `vendorid: 10de`, where the guest's own values set `WS_NVIDIA_GPU`. Removed where they do not. |

The card is NVIDIA's, which several guests may hold at once, time-sliced and with no memory
isolation between them ([nvidia](../nvidia/README.md#a-guests-card)). A device that ws declares
absent is removed by the edit, and the others stay.

A device of an instance replaces the profile's device of its name, so each is whole. The NIC's
address is the lease that the bridge's DHCP gives, and the port's name is the one that the set
`owned4` holds with it. A guest that is stopped is started, and `boot.autostart` starts it with the
host. A guest of ws's that the list lacks gets a warning, and no deletion: remove it with
`ws ubuntu host guests remove NAME`. A fork, which names its parent, is the fork service's and none.

The create alone sets the seed. `cloud-init.network-config` holds DHCP on `eth0` and the slot's
address as a host route. `cloud-init.vendor-data` runs `ssh-import-id gh:zadykian` as root, then
checks that root's `authorized_keys` holds a key, as the installer gives a host's root the account's
keys. ws copies no key of the host's. A failed import fails cloud-init, so the guest is not set up,
and cloud-init's log says why. A guest needs a slot from 1 to 15. Another address, or slot 0, the
host's, fails the plan before any instance. So does a guest whose seed holds another slot than its
values. Set the old slot again, or unlist it, remove it with its old slot, then list it with the
new.

## Storage

The pool reserves each volume's quota, and a guest's Docker data has a volume of its own. The
snapshots, the quotas and that volume are in [the storage page](storage.md).

## A guest's setup

After its start, `state/incus-guests` sets each guest up. It pushes `/usr/local/bin/ws`, and the
guest's own values to `/etc/ws/values.yml` where the host holds a file, root's and mode 600. Then
it pushes the `.pub` of the guest's signing key to `/root/.ssh/ws-sign.pub`, root's and 644 ([The
link to the agent](handles.md#the-link-to-the-agent)). The file of the mirrors goes to the same
path as the host's. Each goes where the SHA-256 of the guest's copy differs. It then waits for the
boot and for cloud-init, and asks the guest's own `ws ubuntu guest setup --plan`. Its exit 2, or no
ws in the guest, makes the setup due, and `incus exec` runs it. A second run finds nothing due. A
guest that cloud-init failed in is not set up, and the run fails naming it.

A guest's root controls what the host reads from it. So each exec stops after a limit. A checksum,
the tree's listing and its push take a minute, the boot and the plan 15 minutes, and the setup an
hour. What the guest prints, and what its errors quote, loses its control characters, so that an
escape sequence cannot write the operator's clipboard.

A release's ws checks its own tag out in the guest. A build that names no release has no tag, so the
host's tree goes too, and the guest's plan and setup run with `--in-place`. The tree is what `git -C
/opt/ws ls-files -co --exclude-standard --exclude=mise.local.toml` lists, so `.git`, `.cache` and
each `mise.local.toml` stay behind, and a host's tree that is no checkout fails the plan. The host
compares each path's mode, SHA-256 or link with the guest's `/opt/ws`, which `python3` lists, and
pushes the whole tree where one differs. One tarball, root's with the modes kept, goes through
`incus exec` into a hidden directory beside `/opt/ws`, which then replaces it whole. The guest's own
guard then checks it. A guest that took a tree holds no checkout, so a release's setup fails there
until `/opt/ws` goes by hand.

A guest's setup runs no secrets task: the host keeps its secrets and serves them by sockets
([secrets](../secrets/README.md)).

## By hand

| Command | What it does |
| --- | --- |
| `ws ubuntu host guests list` | Each guest of the list with its address and its state, then each guest of ws's that the list lacks, forks aside. |
| `ws ubuntu host guests setup NAME` | The push, the tree of a build included, and the setup above, whatever the guest's plan says. |
| `ws ubuntu host guests remove NAME` | Asks, then deletes the guest with its disk, its Docker and claude volumes and snapshots, [its directory](handles.md#a-guests-directory), and its tunnel `wgN` on the host with its key and peers ([tunnel](../tunnel/README.md#the-firewall-of-a-host)). It then asks the fork service to drop the guest's listener. It refuses a guest that the list names, and prints `ws macos remove NAME`. |
