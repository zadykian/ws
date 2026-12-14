# ws

ws sets up one development server from code, for one user, root, and the Mac that works
on it. These are the words its code and its docs use, for the server's side and for the Mac's.

## Language

**Account**:
root as the server knows it: its name, its home, its uid and its primary gid.
_Avoid_: owner, ids

**Cache**:
apt-cacher-ng on a host, on its loopback, which serves Ubuntu's archive from the host's mirrors
([aptcache](ubuntu/roles/aptcache/README.md)).
_Avoid_: mirror, proxy

**Probe**:
apt's `Proxy-Auto-Detect` script, which names the cache for Ubuntu's archive where it answers, else
`DIRECT` ([aptcache](ubuntu/roles/aptcache/README.md#limits)).

**Frame**:
What each role of mise's config leans on: the config that every role shares, the plugin
`plugins/ws`, the machine's miserc and the role `frame` ([The frame](ubuntu/roles/frame/README.md)).
_Avoid_: skeleton, scaffold

**Fork**:
A copy-on-write clone of a guest that one agent session works in, kept by the host's fork service
([fork](ubuntu/roles/fork/README.md)). A guest lists its forks, and a fork lists its own.
_Avoid_: branch, snapshot, sandbox

**Ancestor**:
A fork's parent, and its parent's, up to the listed guest.

**Root ancestor**:
The listed guest above a fork. A fork's handles of secrets lead to its root ancestor's
([fork](ubuntu/roles/fork/README.md#a-forks-devices)).

**Label**:
A fork's `--label`, unique among its parent's own forks. It stands where the fork's name does, and
a create that names a label held returns that fork.
_Avoid_: alias, tag

**Fork mark**:
The file `/etc/ws/fork` that a fork's create leaves in the fork: its own name. A listed guest
holds none, so a guest's roles tell a fork by it
([fork](ubuntu/roles/fork/README.md#the-mark)).
_Avoid_: flag, marker

**Forked session**:
A Rex session whose shell runs claude in a fork of its own, which goes as claude ends
([rex](ubuntu/roles/rex/README.md#forked-sessions)).
_Avoid_: remote session

**Guard**:
What a fork holds that its birth did not, in the repositories that its commands started in:
commits that no remote holds, and paths changed since its birth. A fork whose guard finds none is
clean ([The guard](ubuntu/roles/fork/README.md#the-guard)).
_Avoid_: lock, dirty

**Idle**:
A running fork where no command of `fork exec` or `fork run` has run for `WS_FORKS` idle, a
detached one included. The service then stops it, or removes it where clean and holding no
fork ([Idle forks](ubuntu/roles/fork/README.md#idle-forks)).
_Avoid_: inactive, unused

**Semaphore**:
A name and a count of the host's `WS_FORKS_SEMAPHORES`, which the fork service holds for every guest
and fork of the host. A command waits for one of its slots, first come first served
([Semaphores](ubuntu/roles/fork/README.md#semaphores)).
_Avoid_: lock, weight

**Lease**:
A slot of a semaphore, held while the connection that took it stays open. A client's exit, crash
or kill frees it, as does a restart of the service.
_Avoid_: lock, token

**Guest**:
A machine that `ws ubuntu guest setup` sets up: a system container under a host, whose roles hold
a `mise.guest.toml`. It holds no firewall of its own, and sends its telemetry to its host's
SigNoz.
_Avoid_: server, node

**Handle**:
What a host gives a guest to reach a service of the host's, as the agent, the git proxy and the
fork service. That service holds the secret that the guest never does, or the state that it
keeps for the guest. The handle is a proxy device, whose guest end is a socket or a port on the
guest's loopback ([A guest's handles](ubuntu/roles/incus/README.md#the-handles)).
_Avoid_: sidecar, gateway

**Home file**:
A file below the account's home, `/root`, that ws reads or writes by a path under the home. No
link lies on the way to it.
_Avoid_: user file, plain file

**Host**:
The machine that runs the guests, bare metal or a cloud VM, which `ws ubuntu host setup` sets up.
Its roles hold a `mise.host.toml`, and it filters by ufw. It has the hardware's roles, `fans`, `cable`
and `wifi`, which stay off by their facts where it lacks the hardware, as a cloud VM does. A unit
that the host alone runs holds `when = { side = "host" }`.
_Avoid_: hypervisor, server

**Input**:
One of mise's secret inputs, which a role's `mise.secrets.toml` declares for a host. Its name is its
variable's and fnox's. A unit seals it or writes a secret file from it, or ws reads it from the
run's env. A guest takes none ([Secret inputs](ubuntu/roles/frame/README.md#secret-inputs)).
_Avoid_: entry

**Kind**:
A resource type that ws writes once in Go, for what mise's own parts lack, such as `file` or
`deb`. It names no role's word ([kind](engine/core/kind/README.md)).
_Avoid_: plugin, module

**Mirror**:
A pull-through proxy of an image registry on a host, one for each registry of `WS_REGISTRY`, which
a guest's Docker reads by a handle ([registry](ubuntu/roles/registry/README.md)). It holds no
credential.
_Avoid_: cache, proxy

**Build cache registry**:
The one writable registry of a host, on its loopback. A guest's build pushes its images and
BuildKit's cache there, and any guest reads them. It proxies nothing, so no mirror
([registry](ubuntu/roles/registry/README.md#the-build-cache)).
_Avoid_: mirror

**Secrets key**:
A host's age identity, sealed by `systemd-creds`, which opens its guests' secrets. Its recipient
is the one the Mac seals the host's profile to
([The secrets key](ubuntu/roles/secrets/README.md#the-secrets-key)).
_Avoid_: keeper, vault key, master key

**Fleet key**:
The age identity that every host holds, beside its secrets key, which opens the shared values of
`fnox.toml`. The Mac keeps it in the secrets' repository, sealed to the Nano and the backup alone
([The fleet key](ubuntu/roles/secrets/README.md#the-fleet-key)).
_Avoid_: shared key, group key

**Maintainer**:
`zadykian <me@zadykian.dev>`, the owner of `@zadykian`: each commit's author and committer on the
Mac, and its committer and co-author on ws. A guest's `sign.pub` is a signing key on `@zadykian`,
so GitHub verifies the commit
([The signing key](ubuntu/roles/devtools/README.md#the-signing-key)).
_Avoid_: committer address, bot address

**App's bot**:
`ws-author[bot]`, the GitHub App's bot, each commit's author on ws. The reviewer guest's author
is the reviewer App's bot, `ws-review[bot]`. The Mac's config sets none
([Signing](ubuntu/roles/git/README.md#signing)).
_Avoid_: machine account

**GitHub App**:
The GitHub App `ws-author`, whose installation tokens ws's git and gh act by in every guest but
the reviewer's. Its private key is the secret input `WS_GITHUB_APP_PRIVATE_KEY`, from which the
host's git proxy mints a token ([gh](ubuntu/roles/devtools/README.md#gh)).
_Avoid_: service account

**Upkeep App**:
The GitHub App `ws-upkeep`, which commits `make pins`' moves and opens their weekly pull request
on ws alone. Its private key is the Actions secret `WS_UPKEEP_PRIVATE_KEY`
([The pins](.github/workflows/README.md#the-pins)).
_Avoid_: pins bot

**Reviewer guest**:
The guest whose own values on the host take `WS_REVIEW`, one of a host at most: `review` by default.
Its git proxy mints the tokens of the reviewer App `ws-review`, from the secret input
`WS_GITHUB_REVIEW_APP_PRIVATE_KEY`
([gitproxy](ubuntu/roles/gitproxy/README.md#the-reviewers-token)).
_Avoid_: review VM

**Round**:
One review of a pull request by the reviewer [R], at the pull request's head, in its fork of the
reviewer guest. A mark ends its review on GitHub, which holds the round's count and head
([review](ubuntu/roles/review/README.md)).
_Avoid_: pass, iteration

**Pinned file**:
A file of a release that ws fetches at the version a role pins, for the machine's architecture as
dpkg names it. ws checks it against a SHA-256 that the role pins or the unit finds as it plans. A
binary is the pinned file at its destination; a package and a tree take one as their source.
_Avoid_: download, release asset, artifact

**Profile**:
One server's values in the repository of ws's secrets, `fnox.HOSTNAME.toml`, by its hostname
([The files](ubuntu/roles/secrets/README.md#the-files)). ikeward's VPN profile differs: its
files go in a host's profile as values. The Mac's VPN profile differs too: macOS's configuration
profile `ws.vpn.NAME`, which ws builds from those files ([vpn](macos/roles/vpn/README.md)).
_Avoid_: host file

**Recipient**:
A public key that fnox's age provider encrypts each value to. The provider `age` of `fnox.toml`
names each: `nano` the Nano's, `backup` the backup key's and `fleet` the fleet key's. A host's
hostname names its secrets key in its profile's provider `host` alone
([The recipients](ubuntu/roles/secrets/README.md#the-recipients)).
_Avoid_: reader

**Spec**:
A role's `units.toml.tmpl`: TOML over the machine's values that names the role's units, a table a
kind and a key a unit.
_Avoid_: manifest

**Secrets repository**:
The private repository that `WS_SECRETS_REPO` names: `fnox.toml`, the values that every server
shares, and a profile per server, its own
([The repository](ubuntu/roles/secrets/README.md#the-repository)). A change lands on its
`main` by a pull request ([How a change lands](macos/roles/secrets/README.md#how-a-change-lands)).
_Avoid_: vault, store

**Tailnet**:
The network of nodes under one Tailscale policy. A host is a node of it, tagged `tag:ws-host`
([The policy](ubuntu/roles/tailscale/README.md#the-policy)).
_Avoid_: VPN

**Unit**:
One resource of a kind, named `KIND/NAME`, as `file/sshd`, that a spec names. It plans and applies
as a step does, which `ws unit` runs for mise ([ws unit](engine/core/kind/README.md#ws-unit)).
_Avoid_: package, step

## The Mac's side

**User's file**:
A whole file below the Mac's home that ws writes as the user, not root, such as Zed's
`~/.config/zed/global_settings.json`. The `file` kind writes it, with the user as its `owner`.
On the server, root writes a home file.
_Avoid_: dotfile

**User's lines**:
ws's lines in a user's file that holds other text too, such as `Include /etc/ws/ssh_config` at the
top of `~/.ssh/config`. A run adds them once, at the top or the end, and keeps the old file beside
it. At a link that lacks them, or lines out of place, the unit stops.
_Avoid_: include line

**Apps' env**:
The mise env `apps`, which loads each role's `mise.apps.toml` and no other run does. Setup runs it
last, and CI drops it ([The apps' env](macos/roles/frame/README.md#the-apps-env)).
_Avoid_: apps stage

**Trial**:
One of the tries of `macos/checks` that only a clean macOS 27 settles, which none has run
([The Mac's checks](macos/checks/README.md)).
_Avoid_: test

**Server's name**:
What `--server` takes on the Mac, and the name of the directory that holds the server's file. ssh
reaches the guest `main` by it, and the host by `host.NAME`.

**Slot**:
A host's number, `WS_SLOT`, in its values and in the Mac's file of the server, which no other host
of the tailnet takes. It picks the subnet that the host advertises to the tailnet, which its
guests' addresses fall in. `ws macos servers add` writes it to both, the smallest that no other
server of the Mac holds.

**Slot address**:
The host's own address in its slot, `10.99.H.B`, B the last byte of the bridge's address, which no
guest takes. The host answers its names under `NAME.internal` there
([names](ubuntu/roles/names/README.md)).

**The host's root**:
The CA that a host makes once, for the names under `NAME.internal` alone, whose key stays sealed
on the host. Caddy signs the host's sites under it, and each device of the tailnet trusts it by
hand ([caddy](ubuntu/roles/caddy/README.md)).
_Avoid_: the CA, Caddy's root

**ws's directory**:
`/etc/ws` on both sides, root's: the files that ws writes for the machine, such as git's config.
Only sudo writes it on the Mac.
_Avoid_: config directory
