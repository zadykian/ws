# rex

The `rex` role installs Rex, by Superlogical, on a guest, and runs root's own Rex server from boot.
The Mac's app and the iPad's reach a guest's sessions over ssh. It gives Rex an action that starts
claude in a fork of the guest, and sets claude up to know its pane. A host runs no Rex.

## Use

Connect to the guest from the Mac's app ([The hosts](../../../macos/roles/rex/README.md#the-hosts)),
or the iPad's ([The iPad's app](../../../macos/roles/rex/README.md#the-ipads-app)).
The guest's root is the one account: a guest runs neither Rex's shared server nor its login server.

### Forked sessions

ws's Lua module gives a guest's Rex two actions:

- `ws_forked_claude`, "New forked Claude session", on the Mac's `ctrl+cmd+n`, or by
  `rex do ws_forked_claude`, as from the iPad. It opens a session whose pane runs claude in a new
  fork of the guest, and removes the fork as claude ends. claude starts in the directory of the
  pane that pressed the key or that `-b BLOCK` names, else in root's home. The fork's name is the
  session's, `s` and UTC's time, and the pane's label is `fork:` and that name.
- `ws_reenter_forks`, "Re-enter the forked sessions", by `rex do ws_reenter_forks` in a guest's
  pane. In each pane labelled `fork:LABEL` that shows its shell, it takes the fork again, or makes
  one, and resumes its conversation ([Sessions in a fork](../claude/README.md#sessions-in-a-fork)).
  It prints the labels that it entered.

Your own bindings go in root's `~/.config/rex/init.lua`, below ws's line, so that they win over
ws's.

### The config

Rex reads its config at its start and at `rex config reload` alone. A run reloads it where ws's
module or `init.lua` changed. After an edit of yours, run `rex config reload`, or the guest's setup.

### The skill

claude takes Rex's skill and its hook, so that a session in a Rex pane knows its pane and names
itself after its task, unasked. Outside a pane, as in a fork, the hook prints nothing, and claude
runs no hook until its folder is trusted. A skill named `rex` that Rex did not write fails the run:
remove it, and the next run writes Rex's.

## Limits

### The pin

Ubuntu's `universe` holds another `rex`, a Perl tool of a higher version. ws pins Superlogical's
origin, so a run installs Superlogical's `rex` or fails. A later release waits for
`mise bootstrap packages upgrade`; unattended upgrades take none. An upgrade restarts no running
server: it runs the old binary until its next start.

### A reboot

Root's sessions come back after a reboot at the first connection, each tab and pane with its label
and its directory. Each pane comes back as a shell, whatever ran in it. Run
`rex do ws_reenter_forks` to take the forked sessions up again, and `claude --continue` in a
listed guest's pane for its conversation. Nothing starts at boot.

### A fork

A fork runs no Rex server of its own, as its parent's serves its panes. A bare `rex` in a fork's
shell starts one that stops about 10 seconds after its last client.

- A fork that holds work stays when claude ends, stopped by the idle sweep
  ([The guard](../fork/README.md#the-guard)).
  Its pane keeps its label, and the re-entry takes it again.
- A fork where claude left a process running, as a build server, stays and runs on, and its pane
  keeps its label. The idle sweep takes the fork once that process has ended.
- A pane closed before claude ends never removes its fork. The idle sweep stops it, or removes a
  clean one ([Idle forks](../fork/README.md#idle-forks)).
- Where the fork fails to start, as at a cap, the pane says why and stays a shell.
- The re-entry leaves a pane that runs a program, so a second press starts no second claude.
- The Mac's app presses its own config's keys: `ctrl+cmd+n` makes a session on a guest there, but
  the re-entry has no key ([The keys](../../../macos/roles/rex/README.md#the-keys)). ws binds no
  key in the iPad's app.
- A pane whose shell ran `exec ssh HOST` holds no shell, so the re-entry leaves it.

### The package's own

The package's `/etc/ssh/ssh_config.d/50-rex.conf` acts on every account's ssh client on the guest:
where `TERM` is `xterm-rex`, ssh sends `TERM=xterm-256color`. ws leaves it as the package made it.

## See also

- [The Mac's Rex](../../../macos/roles/rex/README.md): the app, its keys and its hosts.
- [fork](../fork/README.md) and [claude](../claude/README.md).
