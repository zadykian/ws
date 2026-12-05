# fork

The `fork` role runs the host's one service of forks, `ws-forks.service`. A fork is a copy-on-write
clone of a guest, in which one agent session works. This part of the service lists forks and holds
their bounds. It makes none yet: the operations that create, run and remove a fork come with the
parts of [the plan](https://github.com/zadykian/ws/issues/1935). The role is the units of
[its spec](units.toml.tmpl), whose lines sit in `mise.host.toml`
([The frame](../frame/README.md)). Its Go is in `wire`, `daemon` and `client`, and its commands are
`ws ubuntu host forks` and `ws ubuntu guest fork`.

| Unit | What it does |
| --- | --- |
| `service/fork` | Writes `ws-forks.service`, enables and starts it, after `state/incus-guests`. |
| `state/fork-sync` | Reads `WS_FORKS` again, and listens for each guest that has a directory. |

## The service

`ws ubuntu host forks serve` listens by itself, with `net.Listen`, as a socket unit cannot add a
listener to a service that runs, and a fork's directory exists only as the service makes it. The
service listens at `fork.sock` in each guest's directory of sockets. The socket is `0666`, in a
`0710` directory that the guest's id alone passes
([A guest's directory](../incus/handles.md#a-guests-directory)). It listens at
`/run/ws/forks-root.sock` too, root's and `0600`, for the host's own commands. A restart of the
service cuts each connection, and a client dials once. The unit is `Type=notify`: the service says it
is ready after its first reconcile, so a restart returns once the sockets are there.

The caller is the listener that took the connection, never a field of the request. The service
reads the instances of `incus list --format json`, which it keeps for 2 seconds, and the keys
`user.ws.*` of each. A guest reaches the forks below it. A name that is foreign, a sibling's, a
parent's, the caller's own where the operation takes none, or missing fails alike with `not-found`:
no name leaks. A fork whose parent is gone is an orphan, which the host's root alone sees.

Each operation names the scope it reaches, and one check, `Handle`, runs before its code.

## The protocol

A call is one connection: a request frame, any notes, then one reply or one fail. A frame is a
type byte, a length of 4 bytes, big-endian, and the payload. The length is checked against the
frame's bound before a byte of the payload is read, so a frame past it closes the connection. The
request is 256 KiB at most, and a reply 4 MiB. JSON payloads refuse a key that the type lacks. The
types `0x10` to `0x1f` are the exec's and `0x20` to `0x2f` the semaphores', which later parts add.
No promise holds across versions: the host and its guests run one build.

## WS_FORKS

The host's values hold the bounds, as `WS_FORKS`:

```yaml
WS_FORKS: {running: 32, total: 256, depth: 3, idle: 60m, keep: 14d}
```

`running` is the most forks that run at once, `total` the most that exist, and `depth` the most
levels below a listed guest, 1 to 8. `idle` and `keep` are whole minutes, hours or days. A
`running` of 0 refuses each new fork, which is the way to turn them off. A key that the table
lacks, or a value past its bound, fails the load.

## The commands

| Command | What it does |
| --- | --- |
| `ws ubuntu host forks serve` | The service, until SIGTERM. |
| `ws ubuntu host forks list` | Every fork of every guest, orphans too. |
| `ws ubuntu host forks reload` | Reads `WS_FORKS`, the bridge's address and the guests' addresses and directories again. `--check` changes nothing and exits 1 where a guest has no listener, its socket is gone, or the bounds or addresses differ. |
| `ws ubuntu guest fork list` | The guest's own forks and theirs. |

A line of `list` is the name, the parent, the label, the state and the first directory. A dash
stands for what is empty and a `?` for a control character, as a guest chose the label and the
directory. A guest whose socket `/var/lib/ws/handles/fork.sock` is missing has lost its device
`fork`, which a guest always has: the command says so, and the host's next setup restores it. The
host's own socket goes where the service stops, which the same message names.
`ws ubuntu host guests remove` asks the service to read the directories again, so that its
listener of the removed guest goes. The service's own checks are [the fork cases](../../../.github/workflows/host-forks.md).
