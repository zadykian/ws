# A fork's life

What the [fork service](README.md) does with a fork between its create and its removal: its start
and its stop.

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
fork that runs on, and `--force`, which ends the commands with the fork. It goes on past any other
failure too, then exits with the first one's code. A fork that `forks stop --all` lists, and that a
sweep or a removal takes meanwhile, counts as stopped.

`ws ubuntu host forks stop --all` stops every fork that runs, the deepest first, as before a
host's maintenance.
