# fork

The `fork` role runs the host's one service of forks, `ws-forks.service`. A fork is a copy-on-write
clone of a guest, in which one agent session works. The service lists forks, holds their bounds,
makes them, runs commands in them, removes them and keeps the host's semaphores. The role is the
units of [its spec](units.toml.tmpl), whose lines sit in `mise.host.toml` and `mise.guest.toml`
([The frame](../frame/README.md)), and the guest's file `/usr/local/bin/fork`. Its Go is in `wire`,
`daemon` and `client`, and [The commands](#the-commands) lists its commands.

| Unit | What it does |
| --- | --- |
| `service/fork` | Writes `ws-forks.service`, enables and starts it, after `state/incus-guests`. |
| `service/fork-prune` | Writes `ws-forks-prune.timer` and its service, which run `ws ubuntu host forks prune` daily. |
| `state/fork-sync` | Reads `WS_FORKS` and `WS_SEMAPHORES` again, and listens for each guest that has a directory. |

## The service

`ws ubuntu host forks serve` listens by itself, as a socket unit cannot add a listener to a service
that runs, and a fork's directory exists only as the service makes it. The service listens at
`fork.sock` in each guest's directory of sockets, at `0666`, in a `0710` directory that the guest's
id alone passes ([A guest's directory](../incus/handles.md#a-guests-directory)). It listens at
`/run/ws/forks-root.sock` too, root's and `0600`, for the host's own commands. A restart of the
service cuts each connection, and a client dials once. The unit is `Type=notify`: the service
signals readiness after its first reconcile, so a restart returns once the sockets are there.

The caller is the listener that took the connection, never a field of the request. The service
reads the instances of `incus list --format json` at each call, and the keys
`user.ws.*` of each. A guest reaches the forks below it. A name that is foreign, a sibling's, a
parent's, the caller's own where the operation takes none, or missing fails alike with `not-found`:
no name leaks. A fork whose parent is gone is an orphan, which the host's root alone sees. Each
operation names the scope it reaches, and one check, `Handle`, runs before its code.

### Starts that Incus makes

Incus starts a fork that ran before the host's reboot, and a fork may stop by itself. The service
reads `incus monitor --type=lifecycle --format=json` while it runs. A fork's `instance-started`
runs the parts' hooks of a start that is over. Its `instance-stopped` or `instance-shutdown` runs
those of a stop. Neither runs them where the service brought the fork so itself, or while it
starts or stops the fork, or where Incus's list no longer shows the fork so. A listed guest's
event runs none of them. Any instance's start, a guest's or a fork's, runs one more hook. It
[shows a fork's disk](#a-forks-disk-in-its-ancestors) again where the instance shows none of it.
The stream starts again after a pause that doubles from 1 second to a minute. Each time, the
parts reconcile what they keep of the forks with Incus's list, as at a reload.

## Create

`create` clones its caller as it runs, by `incus copy --instance-only` on the profile `ws-fork`,
which holds no autostart and no snapshot. ZFS clones the root, which keeps the parent's quota and
reserves none. The fork is `PARENT-N`, its N never given again, a form that no listed guest's
name takes. Its id is the highest free one of the guests' range, as a guest takes the lowest, so
that a guest launched during the copy takes another. It takes the parent's limits and GPU, and an
unreserved, empty Docker volume of the parent's size. A clone keeps its parent's machine-id, so
the service writes a new one before the first start. `create` leaves the fork stopped.

A create that fails at any step leaves no instance, volume, directory or listener. Its undo touches
only an instance of the fork's name that holds the fork's id and parent. The fork's birth,
`user.ws.born`, is the create's last write. As the service starts, it removes each fork with none,
whose create a stop or a crash left halfway, and each fork's Docker volume that has no instance.

A label held by one of the caller's own forks returns that fork. A label stands where a name does,
in every operation: a word that names no fork below the caller is the label of the nearest one
below it. So a label may not end in a dash and digits, the form of a fork's name. `WS_FORKS`
bounds a create by its depth and the forks that run, those in flight counted.
At its total, a create removes the oldest fork that is clean ([The guard](#the-guard)), runs no
command and holds no fork. A create from that fork, or with its label, fails while it goes. With
none, it fails and names the stopped forks below the caller.

### A fork's devices

A fork's devices are its parent's, by their shape. Its `fork` device leads to its own directory,
as its own id, and a `tcp:` proxy runs as its id. Every other socket leads to its root ancestor's,
as that guest's id: only that id passes that guest's directory, which holds the sockets of secrets.

The part `claude` gives the fork its root guest's claude volume as its device `claude`, at any
depth. Transcripts, memory and the login are then the tree's
([claude](../claude/README.md#shared-with-the-forks)). A create fails where that guest holds no
such device, and a fork's removal leaves the volume.

### A fork's address

The copy names the fork's port `ws-fN`, N its id less 900000, and drops its parent's address and
route. Each start gives a fork that holds none the lowest free address of the bridge: not the
bridge's own, no listed guest's, and none that a NIC holds. Each stop frees it.

### The host's tables

A fork's NIC takes its root guest's `security.acls` at each start, as that guest may have become the
VPN's since the copy. The service then adds the fork's address and port to `owned4`, and its address
to `vpn4` where its root's NIC holds `ws-egress-vpn` ([The table of
sources](../incus/README.md#the-table-of-sources)). It does so before Incus starts the fork, so its
boot drops no packet, and again once it runs, for a start by Incus. A stop destroys them. Each time,
it first writes `/run/ws/forks/sets/forks.nft` whole, at `0600`, which the table's file includes, so
a reload keeps the running forks. The parts' reconcile writes it from Incus's list, gives each
running fork its root's ACLs again, and destroys the members of a fork whose stop it missed. A host
run that moved the VPN fails its `forks reload --check` on stale ACLs, so its reload mends them.

### A fork's disk on the host

Each fork has a directory, `/var/lib/ws/forks/NAME`, with an empty `rootfs` in it.
`/var/lib/ws/forks` is root's and `0700`. The service mounts the fork's root dataset,
`ws/containers/NAME`, there only while an ancestor binds it. Incus sets a dataset's `mountpoint`
each time it mounts a volume, as at a start or an edit of a stopped instance. ZFS then takes
another mount of that dataset down. So no mount of the service's would last, and it takes its own
down once the bind is over. ZFS refuses a second mount of a dataset whose read-only flag differs
from Incus's own. So the dataset mounts read-write, and a bind remount makes the mount point
read-only, `nosuid` and `nodev`. The unit holds no mount namespace of its own, so its mounts are
the host's, which Incus binds. A removal takes a mount that stayed, then the directory, before
Incus deletes the dataset. The parts' reconcile makes a lost directory again and takes down a mount
that a crash left. It removes the mount and directory of a fork that is gone.

### A fork's disk in its ancestors

Each ancestor of a fork, and no other instance, holds a disk device `fork-N`, N the fork's id less
900000. Its source is the directory's `rootfs`, and its keys `path=/forks/NAME`, `readonly=true` and
`shift=true`. So `main` reads `/forks/main-3` and `/forks/main-3-1`, and its root owns their
files, as the fork's root does. A write there fails. The create adds the device to each ancestor,
running or stopped. Its copy takes the parent's devices, so it drops those of the parent's forks
first: a fork sees nothing of its parent's or a sibling's.

The view is live: a reader may meet a file half-written. Git's fetch from such a path is safe, as
git writes an object whole before it names it. Git also restricts the options and hooks that its
server side, upload-pack, runs. Any other git command in a fork's repository there, as `git status`
or `git diff`, runs that repository's config, as `core.fsmonitor`, as the ancestor's root, which
owns the files. So an ancestor fetches a fork's branch, and diffs it in a repository of its own. It
shows the root alone, not the fork's Docker volume, and a stopped fork as a running one. A running
instance binds a disk's source as it takes the device, and keeps that bind once the host's mount is
gone. An instance that starts binds the host's empty `rootfs`, as no mount is there. So as Incus
reports a start, any instance's, the service reads that instance's mounts, `/proc/PID/mountinfo`.
Where they hold no mount of a fork's dataset at `/forks/NAME`, it mounts the root and adds that
device again. The parts' reconcile does so too, as after a boot. It adds a missing device, and
removes each `fork-N` of a fork that is gone from ws's instances. It keeps a gone fork's directory
while a device of it stays, as a stopped ancestor's start fails on a missing source. A host run
edits a guest's devices whole, from its plan's read, so it may undo a device that the service
changed since. The run's `forks reload --check` then fails, and its reload mends the devices. A
removal takes the devices first, as a bind in an ancestor keeps the dataset busy. No reconcile
mounts a fork again or adds its device while its removal is in flight.

## The guard

A fork's work leaves it by its own push alone, so the guard asks what a fork holds that its birth
did not, before the fork goes. It reads, by git run in the fork, each repository that a directory of
`user.ws.dirs` sits in. A commit guards the fork where no remote-tracking ref holds it and no reflog
held it at the fork's birth, `user.ws.born`: on a branch, a tag, a stash or `HEAD`. So does a path
that `git status` names, an untracked one too, whose ctime is past the birth's second. The birth
holds whole seconds and the copy follows it, so a change in that second is the parent's. A path that
is gone reads by its nearest directory's. So a parent's dirty tree and the unpushed commits that its
reflogs held guard no fork. A tag keeps no reflog, and gc expires a reflog's entries after 90 days.
So a parent's commit that only a tag or such a branch holds guards each of its forks. The guard sees
no repository that no command started in, no file outside git, and no file ignored by git. A ctime
set back, as a clock moved back would, hides a path. A directory that is gone reads by the nearest
one above it. Where none above sits in a repository, as when a command renamed a repository's top,
the fork is unchecked, unless `user.ws.inrepo` found the directory outside git. An exec notes it
there before its command runs.

A running fork is checked when asked. Each stop of the service's keeps the answer in
`user.ws.guard`, and stamps `user.ws.stopped`; each start stamps `user.ws.started`. A stopped fork's
answer holds where it postdates the last start and the service stopped the fork since. A fork that
ran or stopped outside the service, or whose check failed, is unchecked, which is not clean.

## Exec

`exec` runs a command as root in a fork below the caller. It starts a stopped fork first, within
`WS_FORKS` running. The command starts in the request's directory, which goes to the fork's
`user.ws.dirs`, or in root's home, which goes to no record. The create's stays first, and past 64
the oldest after it goes. The command runs by `incus exec` in a scope of its own, `ws-run-TOKEN`,
whose `systemd-run` execs it, so its exit code is the reply's. The scope holds what the command
leaves running. A fork is busy while a client holds an exec open on it, or while one of its scopes
lives. A count of the scopes that fails counts the fork busy.

The client's `TERM` is the one value of its env that passes, and none passes where it has none. A
client whose stdin and stdout are terminals gets one pseudo-terminal, of the request's size and each
`Size` after. Any other gets three streams apart, byte for byte, as a redirect of its stdout wants.
A client that closes ends the command, as it ends a create, whose undo removes what it made. With
`remove`, the service removes the fork once the command ends, whether the client stays or not. A
fork whose start was refused or failed stays, and so does one that holds forks or runs another
exec's command, which a note names. Each stays where the service stops.

### Running in a fork

`fork`, on a guest's `PATH`, is `fork run`, as an agent's shell loads no alias. A session's pane
runs `fork --name N -- CMD`, and ws names no tool and no branch. `fork run` passes the directory
that ws runs in where `--dir` is empty, and root's login shell, `bash -l`, runs where CMD is
missing. `--rm` removes the fork once CMD ends, with no question. A fork that `--name` takes goes
too. ws prints `fork: made NAME` on stderr where it makes one. `fork exec` starts in root's home.
The exit code is CMD's, and 128 and the signal's number where a signal ends ws.
The [claude role's skill](../claude/README.md#the-fork-skill) teaches an agent these commands.

### Reaching a fork by ssh

The clean stream carries a port, and an exec has no time limit. So ssh, `ssh -L` and Zed reach a
fork's sshd by a ProxyCommand through its guest, which runs `nc` in the fork:

```sshconfig
Host main-3
    ProxyCommand ssh main ws ubuntu guest fork exec main-3 -- nc 127.0.0.1 22
```

## Remove

`remove` takes a fork below the caller with its volumes and the parts' hooks, the last part's first.
[The guard](#the-guard) refuses a fork that holds work, or that it could not check, with exit 3 and
the repositories it names. `--force` removes it all the same. A fork with forks of its own needs
`--tree`, which removes the subtree, the deepest first. One fork with work refuses the whole
subtree, and none goes. A stopped fork that is unchecked is started within `WS_FORKS` running, then
stopped, so that its stop checks it. While a removal runs, the forks' creates and an exec's start of
one wait, and the start fails once the fork is gone. The forks count against `WS_FORKS` total until
the guard lets them go. A create with the label of one then fails until the removal ends.
`fork run --rm` asks no guard, and holds the fork as `remove` does.

A daily timer runs `prune`, root's alone. It removes each fork that the service stopped longer than
`WS_FORKS` keep ago, whose stop found it clean and that holds no fork. A fork that the service
never stopped counts from its birth. It starts no fork: one with work, or that ran outside the
service, stays, and its output names it. A stop checks before the shutdown, and sees no later write.

[A fork's life](lifecycle.md) says what mark a fork carries, how it starts and stops, how an idle
one goes, and how the host's ws reaches it.

## The protocol

A call is one connection: a request frame, any notes, then one reply or one fail. A frame is a type
byte, a length of 4 bytes, big-endian, and the payload. A frame whose length passes its bound closes
the connection before a byte of its payload is read. The request is 256 KiB at most, and a reply 4
MiB. JSON payloads refuse a key that the type lacks. An exec's frames are `0x10` to `0x16`: `In`,
`InEnd` and `Size` from the client, then `Started`, `Out` and `Err` from the service, 32 KiB each at
most. `Ended` comes before a removal, so that the client gives its terminal back while the fork
goes. `0x20` to `0x2f` are the semaphores': `0x20`, `Granted`, says that the caller holds a slot. No
promise holds across versions: the host and its guests run one build.

## WS_FORKS

The host's values hold the bounds, as `WS_FORKS`:

```yaml
WS_FORKS: {running: 32, total: 256, depth: 3, idle: 60m, keep: 14d}
```

`running` is the most forks that run at once, `total` the most that exist, and `depth` the most
levels below a listed guest, 1 to 8. `idle` and `keep` are whole minutes, hours or days. A
`running` of 0 refuses each new fork, which is the way to turn them off. A key that the table
lacks, or a value past its bound, fails the load.

## Semaphores

With forks, many sessions may start their heaviest tasks at once. The host's values name counting
semaphores, which the service holds for every guest and fork of the host, as `WS_SEMAPHORES`:

```yaml
WS_SEMAPHORES: {itest: 2, build: 4}
```

A name is up to 32 lower-case letters, digits and dashes, a letter first, and a count is 1 to 1024.
The map is empty by default. `sem.run` asks for a slot of a name, and its caller waits in line,
first come first served. While it waits, notes name the holders and count the waiters ahead. **The
lease is the connection:** the slot is held while the connection is open, so a client's exit, crash
or kill frees it, as does a fork's stop. A semaphore is not reentrant: a holder of a name of count 1
that asks for it again waits on itself. A name that `WS_SEMAPHORES` lacks fails with `sem-unknown`,
exit 70, and holds nothing. Each lease takes one of the 64 connections of a guest's subtree.

`reload` reads the counts again, for the leases taken after it. A lowered count keeps its holders,
and grants no slot until they fall below it. A name that goes keeps its holders until they end, and
its waiters fail as for a name unknown. A restart of the service drops every lease. Semaphores are
opt-in: ws takes and enforces none. They hold no weight, as each caller would guess its own.

`ws ubuntu guest sem run` gives CMD ws's streams, stdin through a pipe. HUP, INT or TERM to ws sends
CMD's own process SIGTERM, not its children, then SIGKILL where it still runs 3 seconds later. The
slot goes once CMD ends. A guest has a host, so a missing handle or a service that does not answer
fails, and CMD does not run. A kill or a crash of ws, or a restart of the service under CMD, frees
the slot at once, and CMD runs on outside the count. ws warns of such a restart once on stderr.

## The commands

| Command | What it does |
| --- | --- |
| `ws ubuntu host forks serve` | The service, until SIGTERM. |
| `ws ubuntu host forks list` | Every fork of every guest, orphans too. |
| `ws ubuntu host forks prune` | Removes the forks stopped past `WS_FORKS` keep that hold no work. |
| `ws ubuntu host forks start NAME...`, `stop {NAME... \| --all} [--force]` | Starts forks of any guest, or stops them, by their names ([Start and stop](lifecycle.md#start-and-stop)). |
| `ws ubuntu host forks reload` | Reads `WS_FORKS`, `WS_SEMAPHORES`, the bridge's address and the guests' addresses and directories again. `--check` changes nothing and exits 1 where a guest has no listener, its socket is gone, a fork's device is out of line, or the bounds or addresses differ. |
| `ws ubuntu guest fork list` | The guest's own forks and theirs. |
| `ws ubuntu guest fork run [--name N] [--dir D] [--rm] [-- CMD...]` | Makes a fork of the guest for D, or takes its fork labelled N, and runs CMD there. |
| `ws ubuntu guest fork exec NAME [-- CMD...]` | Runs CMD in a fork below the guest, by its name or its label. |
| `ws ubuntu guest fork remove NAME [--force] [--tree]` | Removes a fork below the guest, by its name or its label, where it holds no work. |
| `ws ubuntu guest fork start NAME...`, `stop NAME... [--force]` | Starts forks below the guest, or stops them, by their names or their labels. |
| `ws ubuntu guest sem run NAME -- CMD...` | Waits for a slot of NAME, runs CMD in the guest while it holds it, and exits with CMD's code. |
| `ws ubuntu guest sem list` | Asks `sem.list` for each semaphore's count, and its holders and waiters of every guest and fork, by name. |

A line of `list` is the name, the parent, the label, the state and the first directory. A dash
stands for what is empty and a `?` for a control character, as a guest chose the label and the
directory. A guest whose socket `/var/lib/ws/handles/fork.sock` is missing has lost its device
`fork`, which a guest always has: the command says so, and the host's next setup restores it. The
host's own socket goes where the service stops, which the same message names.
`ws ubuntu host guests remove` asks once for the guest and its forks, naming those that hold work.
On yes the service removes each of the guest's forks with its subtree, by `--force`, before the
guest goes, stopped or broken too. It lists them anew after the yes, and once more after the guest,
as the guest runs on and may make one meanwhile. A fork that this last sweep fails to remove stops no
other, and a rerun for the guest that is gone asks for the forks it left and removes them. Where the
service does not answer and Incus holds a fork of the guest, the guest stays. Then the service reads
the directories again, so that its listener of the removed guest goes. The service's own checks are
[the fork cases](../../../.github/workflows/host-forks.md).
