# fork

The `fork` role runs the host's fork service, `ws-forks.service`, and puts `fork` on each guest's
`PATH`. A fork is a copy-on-write clone of a guest, in which one agent session works. There it can break
its machine, take its own ports and run its own Docker, and the guest stays whole. The service
also holds the host's semaphores, which keep many sessions from running their heaviest tasks at
once.

## Use

### Running in a fork

1. In a guest, run `fork --label N -- CMD`. It makes a fork of the guest for the directory, or
   takes the fork labelled N, and runs CMD there as root. With no CMD, it runs a login shell.
2. Run `fork --rm -- CMD` for a command that may break the machine: the fork goes once CMD ends,
   with no question. It takes no `--label`, as a fork with a label stays.
3. Run `ws ubuntu guest fork list` to see the guest's forks, and `ws ubuntu guest fork exec NAME`
   to run a command in one, by its name or its label.
4. Run `ws ubuntu guest fork remove NAME` once the fork's work is pushed. It refuses a fork that
   [runs a command](#a-command-in-a-fork), and the [guard](#the-guard) refuses one that holds work.

The [claude role's skill](../claude/README.md#the-fork-skill) teaches an agent these commands.

### Reaching a fork by ssh

ssh, `ssh -L` and Zed reach a fork's sshd through its guest, by a ProxyCommand that runs `nc` in
the fork:

```sshconfig
Host main-3
    ProxyCommand ssh main ws ubuntu guest fork exec main-3 -- nc 127.0.0.1 22
```

### Bounds

1. Set `WS_FORKS` in the host's `values.yml`, whose default is
   `WS_FORKS: {running: 32, total: 1024, depth: 3, idle: 60m, keep: 14d}`. A `running` of 0 turns
   new forks off. A span, `idle` or `keep`, takes a whole number and `s`, `m`, `h` or `d`, as
   `40s`.
2. Run `ws ubuntu host setup`, or `ws ubuntu host forks reload` to apply the bounds alone.

At its total, a create removes the oldest clean fork that holds no fork. Where it finds none, it
fails and names the stopped forks below the caller.

The pool may fill before the total does: the forks share
[the space that no guest reserves](../incus/README.md#the-pool). A full pool fails the forks'
writes, and a create makes no room on one. Nobody has timed 1024 forks. Where the doctor's
[`disks-space`](../disks/README.md#the-floors) finds the pool under its floor, or a create or a
guest's start is slow, remove forks and set a lower `total`.

A fork keeps the address of its first start until its removal. The host's subnet holds 2,045 for
its guests and forks: with none free, a fork's first start fails and says to remove a fork.

### Semaphores

1. Name the semaphores and their counts in the host's `values.yml`, as
   `WS_FORKS_SEMAPHORES: {itest: 2, build: 4}`. A host holds none by default.
2. Run `ws ubuntu host setup`, or `ws ubuntu host forks reload`.
3. Run a heavy command by `ws ubuntu guest sem run NAME -- CMD`, in a guest or a fork. It waits in
   line for a slot, and holds it while CMD runs.

Semaphores are opt-in: ws takes and enforces none. A count holds no weight, as each caller would
guess its own.

### Review rounds

A guest that takes `WS_REVIEW` in its own `values.yml`, as the guest `review` does by default, is
the reviewer guest, and the service runs the rounds of [R] in its forks
([review](../review/README.md)). Any other guest or fork asks for
one by the operation `review` with `OWNER/REPO#N`, as `ws ubuntu guest review round` does:

1. The service refuses a pull request that does not read (64), and a host with no reviewer or
   no claude token (69). It refuses the host's root, the reviewer and its forks (77).
2. A round waits in line for one of `WS_REVIEW`'s `parallel` places.
3. It runs `ws ubuntu guest review run OWNER/REPO#N` in the pull request's fork of the reviewer,
   labelled `r-REPO-N-HASH`, made where missing.
4. The reply holds the command's exit code and its output, cut at 512 KiB, with `?` for each
   control character but the tab and the newline. Its standard error comes as notes.

A pull request runs one round at a time. The calls that come while one runs join one round that
waits for it, which answers at once where the first posted a review at the same head.
A round's fork goes as any other does, its pull request open or closed ([Idle forks](#idle-forks)).

### The host's maintenance

Run `ws ubuntu host forks stop --all` before the host's maintenance. It stops every fork that
runs, the deepest first.

## Limits

### The guard

A fork's work leaves it by its own push alone, so the guard asks what a fork holds that its birth
did not. One search of the fork's root disk finds each `.git`, wherever a command made it. A commit
that no remote-tracking ref holds guards the fork, where its object was written since the birth. So
does a path that `git status` names, changed since the birth.

- The guard sees no file outside git, no file that git ignores, no bare repository but one in a
  `.git`, and no other mount, such as Docker's volume. A repository deleted in the fork is clean. A
  ctime set back, as by a clock moved back, hides work.
- Some forks that hold nothing to keep stay until `--force`:
  - one with build output in a clone that git does not ignore;
  - one with a commit that no remote-tracking ref of its clone holds, as after
    `git clone --depth 1 --branch TAG`, or after a push from a shallow clone;
  - one whose parent has unpushed commits, where `git gc` or a local `git clone PATH` in the fork
    wrote their objects again.
- A repository that git cannot read, whole or in part, is none, until something in its worktree or
  its git directory changes. Then the fork is unchecked.
- A stop or a removal of a running fork waits for the search, and so does a create at the total, for
  one idle fork after another. Past 5 minutes, or 4 MiB of changed paths, the fork is unchecked.
- A fork that ran or stopped outside the service, or whose check failed, is unchecked, which is
  not clean. A stopped one is started to be checked.
- `fork run --rm` asks no guard.

### A command in a fork

`fork remove` refuses a fork that runs a command of `fork exec` or `fork run`. `fork stop` asks
first on a terminal, and refuses it off one. An open ssh or Zed connection counts, as does a server
that an agent left running. `--force` passes this check, and for `fork remove` the guard's too. To
keep the guard's, run `ws ubuntu guest fork stop --force NAME`, then
`ws ubuntu guest fork remove NAME`.

### The mark

Each fork holds `/etc/ws/fork`, its own name, so a guest's roles tell a fork from a listed guest,
as [Rex's](../rex/README.md#a-fork) do. A listed guest holds none.

Beside it the create leaves `/root/.claude/rules/ws-fork.md`, from `daemon/ws-fork.md`, which
claude loads into each session of the fork beside the guest's rules
([The rules](../claude/README.md#the-rules)). It says that the machine is a fork, that its work
leaves by a push alone, and what [the guard](#the-guard) does not see. A fork made before a
change of the text keeps what it has.

### A fork's stop

Each stop, by `fork stop`, the idle sweep or a removal, gives a fork's processes 30 seconds to
end, then forces the fork, and the journal names each forced stop. A process that ignores SIGTERM,
as a container's first process with no init may, ends at the force with what it has not written.

### Idle forks

- A fork with no command running past `WS_FORKS` idle is stopped. A clean one that holds no fork is
  removed instead. A restart of the service gives each fork a full idle again.
- A fork past its idle waits for the end of its night's
  [upgrade](../base/README.md#unattended-upgrades), or of any dpkg in it, as a stop could cut a
  package half installed. The upgrade starts no idle again, so the next sweep takes the fork. A
  person's `fork stop` or `fork remove` does not wait, nor does a create that removes a clean fork
  at `WS_FORKS` total.
- A clean fork stopped past `WS_FORKS` keep, and that holds no fork, is removed within about an
  hour. One with work, or one that ran outside the service, stays. `journalctl -u ws-forks.service`
  names it once a day, and is the one place that tells of a removal that failed.
- A fork holds no autostart, so the host's reboot brings it back to its last state. Start a stopped
  one by `ws ubuntu guest fork start NAME`, or by its next `fork exec`
  ([Forked sessions](../rex/README.md#forked-sessions)).

### A fork's devices

- A fork's sockets are its root guest's, as only that guest's id passes the directory that holds
  the sockets of secrets. Its `fork` device alone leads to its own directory.
- A fork shares its root guest's claude and history volumes
  ([shared volumes](../incus/README.md#the-shared-volumes)). A create fails where that guest
  lacks one. A cut from a fork made before the claude or the history volume fails too: cut from
  the guest, or remove that fork and cut it again.
- A fork's Docker volume starts empty.

### A fork's disk in its ancestors

Each ancestor of a fork reads the fork's root at `/forks/NAME`, read-only, and no other instance
does. So `main` reads `/forks/main-3` and `/forks/main-3-1`.

- The view is live, so a reader may meet a file half-written.
- Read a fork's repository by `git fetch` alone, and diff it in a repository of your own. Any
  other git command there runs the fork's repository config as the ancestor's root.
- The view shows the fork's root, not its Docker volume.
- A host run may undo the service's devices. Its `forks reload --check` then fails, and its reload
  mends them.

### ws in a fork

- A host run that brings a new `ws` restarts the service at once. That ends each open stream of
  `fork exec` and `fork run`, and drops every lease of the semaphores; the forks stay. So such a run
  [refuses while work runs](../../work/README.md#a-new-ws).
- The service then pushes the new `ws` into each running fork, and into a stopped one as it
  starts. A push that fails leaves the fork its old `ws`, and the journal names the step.
- The host and its guests run one build: the service's protocol holds no promise across versions.

### The claude token

The rounds run claude by the token of `claude setup-token`, the host's input
`WS_REVIEW_CLAUDE_TOKEN`, which the secrets role seals. The service decrypts it at each round, so
a new token needs no restart, which would cut every guest's streams. It reaches the fork command
on its standard input alone, and no file of a guest holds it.

Such a token makes model requests alone: no Remote Control and no claude.ai connectors. The rounds
need neither, and a guest that runs Remote Control keeps a direct login.

### The service

- A restart of the service cuts each connection, and a client dials once.
- A `fork exec` or `fork run` whose stdout loses its reader, as at its ssh's end, ends its call and
  CMD with it, so a ProxyCommand's `nc` frees the fork. A process that CMD detached keeps its
  scope.
- The host's root asks the service what it runs now, by `ws ubuntu host work`
  ([What counts](../../work/README.md#what-counts)): the open commands, the leases with their line,
  and the review rounds.
- A lease is the connection: a client's exit, crash or kill frees its slot, as a fork's stop does.
  A restart of the service frees it too, and CMD then runs on outside the count.
- A semaphore is not reentrant: a holder of a name of count 1 that asks for it again waits on
  itself.
- Where a guest's `fork` device is gone, `fork` says so, and the host's next setup restores it.
- A review round runs past its client: one that leaves ends its call alone. A restart of the
  service ends the round, and the next call runs it again.

### Lighter ways

A fork copies the guest whole, its root filesystem and its uncommitted trees included. Each
lighter way gave up part of that, or failed:

- A systemd unit per session inside the guest, with its own netns, PID, `/tmp` and dockerd, copies
  neither. A second dockerd in an unprivileged Incus guest is unproved.
- A fork nested in a guest cannot snapshot the guest's own root by `zfs.delegate`.
- VMs and microVMs would share the host's one GPU.
- A hosted sandbox holds no live state, and costs USD 700 to 2,700 a month.

A second dockerd always takes `--containerd-namespace`, or it works in the first daemon's `moby`
namespace.

## See also

- `ws ubuntu guest fork --help`, `ws ubuntu guest sem --help` and `ws ubuntu host forks --help`:
  the commands, their flags and their exit codes.
- [The fork cases](../../../.github/workflows/host.md#the-fork-cases): CI's checks of the service.
- [incus](../incus/README.md): the guests that forks clone.
