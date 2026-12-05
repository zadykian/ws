# A fork's life

What the [fork service](README.md) does with a fork between its create and its removal: its start,
its stop and its ws.

## Start and stop

`start` and `stop` take forks below the caller, by their names or their labels. The host's root
reaches every fork. `start` brings a stopped fork up within `WS_FORKS` running, as an exec's start
does, and returns once its boot and cloud-init are over. `stop` stops a fork that runs, and its
stop keeps [the guard's](README.md#the-guard) answer. Each acts under the fork's lock, so no exec
starts the fork meanwhile. A fork that runs already, or is stopped already, is left alone.

A command of `fork exec` or `fork run` that still runs in the fork refuses its stop, a detached one
too: its scope lives, or a client holds its exec open. The refusal names the count, with exit 4. On
a terminal `ws` asks first, and on yes stops the fork by `--force`. Off one it goes on to the
next fork, as an agent has no terminal to answer, and fails with exit 4 at the end. It names each
fork that runs on, and `--force`, which ends the commands with the fork.

`ws ubuntu host forks stop --all` stops every fork that runs, the deepest first, as before a
host's maintenance.

## ws in a fork

A fork copies its guest's `ws` at its create, and a host run that brings a new one restarts
`ws-forks.service` at once, as the fans' run restarts theirs. The restart ends each open stream of
`fork exec` and `fork run`, and drops every lease of the semaphores. The forks stay as they were.

The service then pushes the host's `/usr/local/bin/ws` into each fork that runs, where its SHA-256
differs, and into a stopped one as it starts. A reload, `ws ubuntu host forks reload`, pushes again.
The push goes beside the file and moves over it, so a command finds one `ws` whole. It carries the
binary alone, no values file and no setup. A push that fails leaves the fork its old `ws`, and the
journal says why.
