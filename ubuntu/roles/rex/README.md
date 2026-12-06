# rex

The `rex` role installs Rex, by Superlogical, on a guest, from Superlogical's apt repository. Its
lines sit in [`mise.guest.toml`](mise.guest.toml) alone, as a host runs no Rex
([The frame](../frame/README.md)). The package starts no server as it installs. By the role's
units, root's `rex.socket` listens from boot, and its first connection starts root's own server,
which then stays ([The server](#the-server)). Two drop-ins keep both units out of a fork
([A fork](#a-fork)). A third unit sets claude up for Rex ([The skill](#the-skill)), and ws's Lua
module gives Rex an action that starts claude in a fork ([Forked sessions](#forked-sessions)). A
last unit has the server read its config again ([The config](#the-config)).

## The source

mise writes the source as `/etc/apt/sources.list.d/mise-rex.sources`, with the key inline:
`https://pkgs.superlogical.com/rex/apt`, suite `stable`, component `main`, as Rex's installer
writes it. mise takes the key, the binary keyring that the installer fetches, only where its primary
fingerprint is `E286 36AC 7190 5C6D DE40 C1ED FAA6 B80F 6413 07A7`, "Superlogical Package Signing":
a changed key fails the run. Its signing subkey expires on 2028-09-17. An HTTPS source never
passes through the host's apt cache ([aptcache](../aptcache/README.md#what-it-serves)).

ws runs no installer of Superlogical's, a script piped to root's shell, nor a `.deb` pinned by its
SHA-256, which would hold each release back until ws changes. apt checks the repository's signature
at every update.

## The pin

Ubuntu's `universe` holds another `rex`, a Perl tool of a higher version, which apt would take.
[`files/preferences`](files/preferences), as `/etc/apt/preferences.d/rex`, holds the installer's two
records: `rex` at 1001 from the origin `pkgs.superlogical.com`, and at -1 from any other. mise
writes it in the files' `pre-packages` phase, before it adds the source and installs the packages.
So a run installs Superlogical's `rex` or fails. The package's own scripts rewrite the file only
where it holds the first record alone, so they leave ws's.

A later release of Rex waits for `mise bootstrap packages upgrade`, as for any `latest` package of
mise's. unattended-upgrades takes none: its origins are Ubuntu's, and the second record keeps
Ubuntu's `rex` out.

## The package's own

The package adds the system account `rex`, with its home `/var/lib/rex`, mode 0700, and leaves
its four system units disabled. Its conffile `/etc/ssh/ssh_config.d/50-rex.conf` acts on every
account's ssh client on the guest: where `TERM` is `xterm-rex` and no `~/.config/rex/ssh_config`
exists, ssh sends `TERM=xterm-256color`. ws leaves each as the package made it.

## Lingering

`state/rex-linger` turns lingering on for root, so that root's systemd starts at boot rather than
at the first login, and the unit starts it now. Without it, root's systemd would end Rex's server
and its sessions at the last logout.

## The server

`state/rex-server` runs `rex server install` as root, after lingering. It enables root's personal
server, the package's user unit `rex.socket`, which listens on `/run/user/0/rex/server.sock` from
boot. The first connection starts `rex.service`, which keeps running when no session is left. The
unit's check is that root's systemd says `rex.socket` is enabled. A guest runs neither the shared
server, whose programs run as the account `rex`, nor the login server, which serves several
people: a guest is root's alone.

A guest gives the Mac's app root's login by ssh, and the package's `rex` on its `PATH`, in
`/usr/bin`. [The hosts](../../../macos/roles/rex/README.md#the-hosts) says how the app reaches it.
An upgrade of the package restarts no personal server: root's runs
the old binary until it restarts, as at the next boot.

## A reboot

The server keeps a snapshot of root's sessions in `~/.local/state/rex`. After a reboot, the first
connection starts the server, which brings back each session, tab and pane, with its label and
its directory. Each pane comes back as a shell, whatever ran in it, as ws restores no program in a
pane. A forked session's pane keeps its `fork:` label, so `rex do ws_reenter_forks` types its
line again ([Forked sessions](#forked-sessions)). Nothing starts at boot.
On a listed guest, `claude --continue` takes a conversation up again.

## A fork

A fork clones root's Rex units, so each would start a server of its own that no app shows.
`file/rex-fork-socket` and `file/rex-fork-service` write `ws-fork.conf` into the `.d` directories
of root's two units, after the server's install. It holds `ConditionPathExists=!/etc/ws/fork`,
[the fork's mark](../fork/lifecycle.md#the-mark), so root's systemd skips both units in a fork
alone. A skipped unit is inactive, with no failed state, and `rex.socket`, the one unit that
install enables, still says `enabled`. A guest holds no mark, so it reads the drop-ins at its next
start and runs its server as before.

The parent's server serves the fork's panes. A bare `rex` in a fork's shell starts a server that
stops about 10 seconds after its last client, as Rex's `--exit-empty` does. `rex server install` and
`rex server uninstall` leave the drop-ins.

## The config

Rex's server reads `~/.config/rex/init.lua` at its start and at `rex config reload`, and at no other
time: an edit waits. `state/rex-config` runs `ws ubuntu guest rex config`, after the load line. It
keeps `/var/lib/ws/rex-config.sha256`, the SHA-256 of `/etc/ws/rex.lua` and of `init.lua`, a missing
file counting as an empty one, as the last run saw them. Where they differ, `rex server status`
decides:

- exit 0, a server answers: `rex config reload` runs as root. A reload that fails fails the unit and
  leaves the stamp, so the next run tries again. Rex keeps its last good actions meanwhile.
- exit 1, none runs: the server reads both files at its start, so only the stamp is written.
- any other exit fails the unit.

A fork plans nothing, as it runs no server of its own ([A fork](#a-fork)).

## Forked sessions

`file/rex-module` writes ws's Lua module, `/etc/ws/rex.lua`, from
[`files/ws.lua`](files/ws.lua), a link to
[`internal/rexmod/ws.lua`](../../../internal/rexmod/ws.lua), which the Mac's spec names too. Rex's
own check loads each new text first, and a bad one leaves the live file. `file/rex-init` puts one
line, `dofile("/etc/ws/rex.lua")`, at the top of root's
`~/.config/rex/init.lua`, whose other lines are the user's, so a binding of theirs below it wins.
ws takes the line as held wherever it stands, so it must stay the first. Lower down, the module's
`ctrl+cmd+n` replaces a binding of theirs above it, and inside a comment the module never loads.
The module keeps the label of its latest press and has two actions:

- `ws_forked_claude`, "New forked Claude session", on `ctrl+cmd+n`, and by `rex do ws_forked_claude`.
  It makes a session named `s` and UTC's date as `YYMMDDhhmmss`, such as `s261206143015`, whose
  pane, labelled `fork:` and that name, starts in the directory of the pane that ran it, or `/root`.
  Rex types into the pane's shell `fork --name LABEL -- ws ubuntu guest claude session`, then
  `ws ubuntu guest fork remove LABEL`. A press in the second of a live session's label does nothing,
  and shows no error: one session owns one fork.
- claude runs in the fork LABEL, and the fork goes as claude ends. The guard keeps a fork that
  holds work ([The guard](../fork/README.md#the-guard)): `fork remove` exits 3, and the fork stays,
  stopped by the idle sweep. It reads the repository of the start directory alone. A pane closed
  before claude ends hangs up its shell, which never runs the removal. The idle sweep stops the
  fork, or removes a clean one that holds no fork ([Idle forks](../fork/lifecycle.md#idle-forks)).
- Where `fork` fails, as at a cap or with no fork service, it prints why in the pane, and claude
  never ran. The pane stays a shell. A plain session stays in the guest.
- `ws_reenter_forks`, "Re-enter the forked sessions", by `rex do ws_reenter_forks` in a guest's
  pane. The module binds `ctrl+cmd+r` to it, but the Mac's app presses its own config's keys, which
  lack it. In each pane labelled `fork:LABEL` that shows its shell, it types the same line
  again. `fork --name LABEL` takes the fork, starts a stopped one, or makes one where none holds
  that label, and `claude session` resumes the fork's conversation of the directory
  ([Sessions in a fork](../claude/README.md#sessions-in-a-fork)). A fork that is gone starts claude
  anew, and its transcript stays in the shared tree for `claude --resume` by hand. A label is left
  where any of its panes runs a program or fails its read, so a second press changes nothing and no
  second claude shares a live fork. It prints the labels it entered, `""` for none.
- The line ends with `rex block rename shell`, which runs once the fork's removal succeeds, so the
  pane of an ended session is a plain shell again. A fork that the guard keeps, or that never
  started, keeps its label, and the key takes it again.

The action reads the panes by `/usr/bin/rex`, session by session, as `rex block ls --json` takes
one session. A pane shows its shell where bash, root's shell, is its first process and the one in
front. A shell that ran `exec ssh HOST` keeps its pid but not its name, so its pane is left. One
label takes the first pane that shows its shell.

`state/rex-config` reloads Rex where the module or `init.lua` changes ([The config](#the-config)).

The Mac's app loads a copy of the text, for its keys
([The keys](../../../macos/roles/rex/README.md#the-keys)). `ctrl+cmd+n` there makes a session on a
guest, and the re-entry is a guest's alone.

## The skill

`state/rex-skill` runs `ws ubuntu guest rex skill`, which runs
`rex skill setup --agent claude --session-naming` as root where Rex's dry run of it names a change.
It sets claude up alone, where Rex would set up each agent it finds. The setup writes the skill
`~/.claude/skills/rex`, and a hook for a session's start in `~/.claude/settings.json`, whose other
keys it keeps.

- The skill has claude run `rex __internal skill`, which prints the guide of the installed Rex, so
  an upgrade needs no new setup.
- The hook tells claude, as a session starts in a Rex pane, which pane it runs in. With naming on,
  claude names its session after its task, by `rex session rename`, unasked. Outside a pane, with
  no `REX_BLOCK`, the hook prints nothing and starts no server. So in a fork of a guest, which runs
  no Rex server, it stays quiet. claude runs no hook until its folder is trusted.

The unit runs after `state/claude-plugins`, the last of claude's units that writes the file.
Each of them keeps the keys that are not its own, the hook among them. A release of Rex that
changes the skill or the hook makes the dry run name it, and the next run sets claude up again.
`rex skill status` is not the check: it judges no naming choice.

A skill named `rex` that Rex did not write fails the unit, by its path, before Rex writes
anything. ws passes no `--force`. Remove that skill, and the next run writes Rex's.
