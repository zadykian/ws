# A fork's life

What the [fork service](README.md) does with a fork between its create and its removal: its mark, its
start, its stop, its idle and its ws.

## The mark

`create` leaves `/etc/ws/fork` in each fork, the fork's own name and a newline, root's at 0444. It
writes the file into the stopped clone after the new machine-id and before the birth, so a fork
that has a birth has the mark. A clone of a fork holds its parent's mark, which the create
replaces by its own. A listed guest holds none, so a guest's roles tell a fork by the file, as
[Rex's](../rex/README.md#a-fork) do. The removal deletes the instance, and the mark with it.

## Start and stop

`start` and `stop` take forks below the caller, by their names or their labels. The host's root
reaches every fork. `start` brings a stopped fork up within `WS_FORKS` running, as an exec's start
does, and returns once its boot and cloud-init are over. `stop` stops a fork that runs, and its
stop keeps [the guard's](README.md#the-guard) answer. Each acts under the fork's lock, so no exec
starts the fork meanwhile. A fork that runs already, or is stopped already, is left alone. `start`
goes on past a fork that fails, and fails at the end, naming each.

A command of `fork exec` or `fork run` that still runs in the fork refuses its stop, a detached one
too: its scope lives, or a client holds its exec open. The refusal names the count, with exit 4. On
a terminal `ws` asks first, and on yes stops the fork by `--force`. Off one it goes on to the
next fork, as an agent has no terminal to answer, and fails with exit 4 at the end. It names each
fork that runs on, and `--force`, which ends the commands with the fork. It goes on past any other
failure too, then exits with the first one's code. A fork that `forks stop --all` lists, and that a
sweep or a removal takes meanwhile, counts as stopped.

`ws ubuntu host forks stop --all` stops every fork that runs, the deepest first, as before a
host's maintenance.

## Idle forks

The service sweeps the forks that run, four times a `WS_FORKS` idle and from 5 seconds to a minute
apart. A fork's idle starts again as it starts, as an exec on it ends, and at each sweep that finds
a command of it running, a detached one included. A fork past its idle is stopped, and its stop
keeps the guard's answer. A clean one that holds no fork is removed instead. A failed count of its
commands counts as one, so the fork stays up. A fork that fails leaves the sweep to go on, and the
journal says why. A restart of the service waits for a stop or a removal under way, and gives each
fork a full idle again. The daily timer's
[prune](README.md#remove) then removes a stopped fork past `WS_FORKS` keep.

## A reboot

A fork holds no `boot.autostart`, so Incus brings it back to its last state: one that ran starts
again with the host, and one stopped stays so. A session that worked in a stopped one starts it by
name, `ws ubuntu guest fork start NAME`, or by its next `fork exec`. A forked session's pane then
starts it by its label: [the re-entry](../rex/README.md#forked-sessions).
[Check 23](../../checks/forks.md) tries a reboot on a real host.

## ws in a fork

A fork copies its guest's `ws` at its create, and a host run that brings a new one restarts
`ws-forks.service` at once, as the fans' run restarts theirs. The restart ends each open stream of
`fork exec` and `fork run`, and drops every lease of the semaphores. The forks stay as they were.

The service then pushes the host's `/usr/local/bin/ws` into each fork that runs, where its SHA-256
differs, and into a stopped one as it starts. A removal that starts one to check it pushes too. A
reload, `ws ubuntu host forks reload`, pushes again once it has replied, so that a fork whose
commands hang holds up no reload.
The push is a guest's ([A guest's setup](../incus/README.md#a-guests-setup)): it goes beside the
file and moves over it, so a command finds one `ws` whole. It carries the binary alone, no values
file and no setup. A push that fails leaves the fork its old `ws`, and the journal names the step
that failed. A move that fails gives its exit alone, as a guest's does. The sum of the fork's copy
stops after two minutes, and the push and its move share two more.
