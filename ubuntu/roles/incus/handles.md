# A guest's handles

This page of the [incus](README.md) role says how a guest reaches the host's services by a socket.
A handle is what a host gives a guest for that: a way to a service of the host's, which holds the
secret that the guest never does.
[`ubuntu/handles`](../../handles/handles.go) lists them: each one's device, its ends in the guest and
on the host, and its socket's owner and mode.

## A guest's id

Each guest has an id on the host, `900000 + n`, n from 1, as its uid and its gid. The instance keeps
it as `user.ws.uid`. A guest that holds none takes the lowest n that no instance holds. ws never
changes one that it holds, so a guest's removal moves no other guest's id. The host's passwd and
group hold no entry for it: Incus and systemd's tmpfiles take it by number. It sits below root's
range, which starts at `1000000` ([The ID range](README.md#the-id-range)), so no id that a guest maps
meets it. A fork's id is of the same range, the highest free one, and so a guest's run never takes
one that a fork holds.

The run fails before it makes or edits any instance where a guest of ws's holds an id out of
`900001` to `999999`. So it does where two guests of ws's hold one id. Set it back by hand.

## A guest's directory

Each guest of ws's has a directory on the host, `/run/ws/guests/NAME`, root's and `0710`, with its
id as its group. It holds the sockets that one guest alone opens: the agent's `ssh-agent.sock` and the
git proxy's `git-proxy-gh.sock` and `git-proxy-git.sock`, the apt cache's `apt-cache.sock` and the
fork service's `fork.sock`, root's and `0666`. A guest's devices
connect as its id, so a guest passes its own directory alone. A socket unit cannot take the id as
`SocketUser=`, as systemd fails a socket whose id has no record.

`state/incus-guests` writes `/etc/tmpfiles.d/ws-guests.conf` whole, before the instances, with a
line `d /run/ws/guests/NAME 0710 0 ID -` a guest. A guest of ws's that the list lacks keeps its
line while it holds an id. The unit then runs `systemd-tmpfiles --create` on the file where a
directory is missing, or holds another mode or owner, which its `--check` reads. `/run` is a tmpfs,
so at boot `systemd-tmpfiles-setup.service` makes the directories again, before any socket starts.
A socket made first makes its directory `0700` and root's, and the `d` line sets the mode and the
group. `ws ubuntu host guests remove NAME` takes the guest's line and its directory away.

The [sshagent](../sshagent/README.md#the-sockets) role's `ws-ssh-agent@NAME.socket` listens at `agent.sock`.
Its unit `state/ssh-agent-keys` starts it before `state/incus-guests`, after it makes `/run/ws/guests`
`0755`. So at a guest's first run the socket makes the guest's directory alone, and the `d` line then
sets it. `guests remove` stops and disables the
socket before it takes the directory.

The [gitproxy](../gitproxy/README.md#the-sockets) role's `ws-git-proxy@NAME.socket` listens at
`git-proxy-gh.sock` and `git-proxy-git.sock`. Its unit `state/git-proxy-guests` starts it before
`state/incus-guests`, as the agent's, so a guest's setup reaches GitHub through it. `guests remove`
stops and disables it too.

The [aptcache](../aptcache/README.md#the-guests) role's `ws-apt-cache@NAME.socket` listens at
`apt-cache.sock`. Its unit `state/aptcache-guests` starts it before `state/incus-guests`, after
`state/ssh-agent-keys`, and `guests remove` stops and disables it too.

## The link to SigNoz

A guest under a host runs no SigNoz, and the host's gives it no address on the LAN to reach. Each
guest's own device `otlp` carries its collector to the host's, which sends to SigNoz:

| Key | Value |
| --- | --- |
| `type`, `bind` | `proxy`, `instance`: the device listens in the guest and connects from the host. |
| `listen` | `unix:/var/lib/ws/handles/otlp.sock`, a socket in the guest. |
| `connect` | `tcp:127.0.0.1:4319`, the host collector's receiver of the guests, on its loopback. |
| `uid`, `gid`, `mode` | `800`, `800` and `0600`: the socket is `otelcol-contrib`'s alone. |
| `security.uid`, `security.gid` | [The guest's id](#a-guests-id) for both: the proxy never runs as the host's root. |

The device is the instance's, not the profile's, as its proxy runs as the guest's id. The
receiver stays TCP on the host's loopback, which no id gates. So a guest picks the name that its
data carries, another guest's too, and what it sends as claude's reaches the remote collector
([otelcol](../otelcol/README.md#the-guests-data)). The device needs no ACL rule and no ufw rule.
The guest's connection ends in its own namespace. The host's side is a new connection on `lo`, which
the bridge's ACL and ufw's input chain never filter. The ACL does not deny the host whole, though:
Incus's own table accepts DNS, DHCP and some ICMP to the host ahead of it, and [ufw](README.md#ufw)
decides those.

**Why a socket.** A port on a guest's loopback would let any process there send to the host's
collector and pass the guest's. No sender's default names a socket file, so none sends to it by mistake.
Root can open the file, on purpose alone. The host keeps `127.0.0.1:4319` open to any local
process, as it does SigNoz's `14317` and `14318`, which Docker publishes as ports. No gate by id
stands on it, though each guest's proxy connects as that guest's id.

**The socket's owner.** The device's own defaults, 0, 0 and 0644, would admit root alone, as a
connect needs write on the socket, and `otelcol-contrib` is not root. So the device sets them by
number. They are the IDs of `handles.OtelcolID`, the same in every guest,
so they are fixed: the guest's role [otelcol](../otelcol/README.md) makes
the account with them before the `.deb`.

**The socket's directory.** The image holds it, as [the directory of handles](#the-directory-of-handles)
says.

## The link to the agent

Each guest's own device `ssh-agent` carries its `ssh-keygen` to the host's agent of the guest's key,
[sshagent](../sshagent/README.md#the-sockets)'s `ws-ssh-agent@NAME.socket`. It stands on every guest, with a
TPM or without, as the host serves the same socket either way:

| Key | Value |
| --- | --- |
| `type`, `bind` | `proxy`, `instance`: the device listens in the guest and connects from the host. |
| `listen` | `unix:/var/lib/ws/handles/ssh-agent.sock`, a socket in the guest. |
| `connect` | `unix:/run/ws/guests/NAME/ssh-agent.sock`, in [the guest's directory](#a-guests-directory). |
| `uid`, `gid`, `mode` | `0`, `0` and `0600`: the socket is root's alone. |
| `security.uid`, `security.gid` | [The guest's id](#a-guests-id), which the guest's directory admits, and no other guest's. |

The device is the instance's, as its `connect` names the guest. The guest holds no private key.
[git](../git/README.md#signing) signs through the socket, and the `.pub` comes from the host: each
setup pushes `/var/lib/ws/keys/guests/NAME/sign.pub` to the guest's `/root/.ssh/ws-sign.pub`. The
host makes the key before a guest's launch, by `state/ssh-agent-keys`. So a `.pub` that the host lacks
fails the guest's setup, naming that unit.

## The links to the git proxy

Each guest's own devices `git-proxy-gh` and `git-proxy-git` carry its gh and its git to the host's
[git proxy](../gitproxy/README.md#the-git-proxy), `ws-git-proxy@NAME.socket`, which adds the token. A
device has one listen, so gh's socket and git's port take one each:

| Key | Value |
| --- | --- |
| `type`, `bind` | `proxy`, `instance`: each device listens in the guest and connects from the host. |
| `listen` | `git-proxy-gh`: `unix:/var/lib/ws/handles/git-proxy-gh.sock`. `git-proxy-git`: `tcp:127.0.0.1:14380`, as git takes no socket. |
| `connect` | `git-proxy-gh`: `unix:/run/ws/guests/NAME/git-proxy-gh.sock`. `git-proxy-git`: `unix:/run/ws/guests/NAME/git-proxy-git.sock`. Both in [the guest's directory](#a-guests-directory). |
| `uid`, `gid`, `mode` | `git-proxy-gh`'s: `0`, `0` and `0600`, root's alone. A port takes none. |
| `security.uid`, `security.gid` | [The guest's id](#a-guests-id), for both. |

gh names the socket as its `http_unix_socket` ([devtools](../devtools/README.md#gh)). The port
stays open to any process of the guest. Its socket reaches git's routes alone, and the git proxy
answers any other Host there with 403, so that `api.github.com` takes no token by it. A process of
the guest can still push by git's routes, as the git proxy adds the token there.

## The link to the cache

Each guest's device `apt-cache` carries its apt to the host's apt cache,
`ws-apt-cache@NAME.socket`, which hands the connection to acng on the host's loopback:

| Key | Value |
| --- | --- |
| `type`, `bind` | `proxy`, `instance`. |
| `listen` | `tcp:127.0.0.1:3142`, on the guest's loopback, as apt's proxy is a URL. |
| `connect` | `unix:/run/ws/guests/NAME/apt-cache.sock`, in [the guest's directory](#a-guests-directory). |
| `uid`, `gid`, `mode` | None: a port takes none. |
| `security.uid`, `security.gid` | [The guest's id](#a-guests-id). |

The guest's probe, which [aptcache](../aptcache/README.md#the-probe) writes, finds the port and
names it as apt's proxy for Ubuntu's archive. Where no device is there, it prints `DIRECT`. Incus
adds the device to a guest that runs, at the next run of `state/incus-guests`, and the image does
not change. The port stays open to any process of the guest, and acng serves Ubuntu's archive
alone ([What it serves](../aptcache/README.md#what-it-serves)). A mirror on the LAN in the host's
sources serves those paths to a guest whose ACLs drop its address, the one narrow pass.

## The link to the fork service

Each guest's device `fork` carries its `fork` command to the host's one service of forks, which
answers every guest and names its caller by the socket:

| Key | Value |
| --- | --- |
| `type`, `bind` | `proxy`, `instance`. |
| `listen` | `unix:/var/lib/ws/handles/fork.sock`, a socket in the guest. |
| `connect` | `unix:/run/ws/guests/NAME/fork.sock`, in [the guest's directory](#a-guests-directory). |
| `uid`, `gid`, `mode` | `0`, `0` and `0600`: the socket is root's alone. |
| `security.uid`, `security.gid` | [The guest's id](#a-guests-id), which the guest's directory admits, and no other guest's. |

The service makes the host's socket itself, in each guest's directory, as no socket unit can add a
listener to a service that runs. So the caller is the guest whose directory holds the socket that
took the connection, never a name in the request. [The fork role](../fork/README.md) says what the
service answers.

A guest holds a disk device `fork-N` of each fork below it, which the service adds and removes
([A fork's disk in its ancestors](../fork/README.md#a-forks-disk-in-its-ancestors)). A host's run
compares the devices that it declares alone, so it keeps them. It writes the whole map from its
read, and the fork role's reload mends a device that the service changed since that read.

## The links to the mirrors

Each guest's devices `registry-mirror-N` carry its Docker to the host's
[mirrors](../registry/README.md#the-mirrors) of the image registries, a device for each registry of
`WS_REGISTRY`, N being the mirror's number:

| Key | Value |
| --- | --- |
| `type`, `bind` | `proxy`, `instance`. |
| `listen` | `tcp:127.0.0.1:14400+N`, on the guest's loopback, as Docker takes a mirror as a URL. |
| `connect` | `tcp:127.0.0.1:14400+N`, the mirror's listener on the host's loopback. |
| `uid`, `gid`, `mode` | None: a port takes none. |
| `security.uid`, `security.gid` | [The guest's id](#a-guests-id). |

A mirror holds no credential and serves what its registry serves anonymously, so the port is open to
any process of the guest. The devices come after the fixed handles, and a registry removed from the
list has its device taken away at the next run of `state/incus-guests`. The host pushes
`/etc/ws/registry/mirrors.toml` to each guest, with each mirror's address, and a guest's Docker
reads it as [docker](../docker/README.md) says.

## The link to the build cache

Each guest's device `registry-cache` carries its Docker and its BuildKit to the host's
[writable registry](../registry/README.md#the-build-cache), which holds the images that a build
pushes and BuildKit's cache. Its keys are a mirror's, with `127.0.0.1:14400` for `listen` and for
`connect`, as no mirror holds the number 0. Any process of the guest pushes and pulls there, and
so does any other guest: the page of the registry says what that means for a tag. A fork's device is
its parent's, so a fork's build warms its parent's next.

## The directory of handles

A guest's end of each device is a socket in one directory, `/var/lib/ws/handles`, named as the
host's end is:

| Socket | Its device |
| --- | --- |
| `/var/lib/ws/handles/otlp.sock` | `otlp`, [the link to SigNoz](#the-link-to-signoz). |
| `/var/lib/ws/handles/ssh-agent.sock` | `ssh-agent`, [the link to the agent](#the-link-to-the-agent). |
| `/var/lib/ws/handles/git-proxy-gh.sock` | `git-proxy-gh`, [the links to the git proxy](#the-links-to-the-git-proxy). |
| `/var/lib/ws/handles/fork.sock` | `fork`, [the link to the fork service](#the-link-to-the-fork-service). |

[`ubuntu/handles`](../../handles/handles.go) holds the list, which the devices and the image read.
The checks in shell spell each path out, so a move edits them too. git's port, `127.0.0.1:14380`,
and the cache's, `127.0.0.1:3142`, are no sockets. `/root/.ssh/ws-sign.pub` is no socket either:
it stays at the path that the Mac holds too.

A device makes its socket and no directory. A guest whose directory is missing at its start fails
the device, so Incus stops the guest. The directory is not in `/run` or `/tmp`, which a guest
mounts after its devices start, over what Incus binds there. The image holds it, as the template
of a file `README`: Incus makes the directory of a template's path as it creates the instance. So
no device adds it.

A guest made from an image before the one directory lacks `/var/lib/ws/handles`, so its devices
stop its start. Launch it anew from the new image: take it out of `WS_INCUS_GUESTS`, run
`ws ubuntu host guests remove NAME`, and list it again.
