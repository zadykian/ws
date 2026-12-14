# fresh

The `fresh` role sets up the Fresh editor for root on the host and every guest. It installs
mise's pinned release, its config with the language servers and Zed's keys, and Zed's theme. Fresh
runs in a terminal, so it serves where Zed cannot reach, as from an iPad. The host's config names a
guest's servers, which the host lacks, so Fresh starts none there.

## Use

### Trust each project

Fresh opens a folder with a project marker as Restricted, with every server off.

1. Open the repository in Fresh.
2. Press T, then Enter. Fresh keeps the answer for the repository.

No key sets the trust, so ws cannot. A folder with no marker is trusted at once.

### A new version

1. Change the version in [`mise.guest.toml`](mise.guest.toml), [`mise.host.toml`](mise.host.toml),
   the wrapper's path, [`files/fresh`](files/fresh), and the Mac's
   [`mise.macos.toml`](../../../macos/roles/fresh/mise.macos.toml). In a copy of the tree, lock
   each side:
   `MISE_ENV=guest MISE_LOCKED=0 mise -C ubuntu/guest lock --platform linux-x64,linux-arm64`,
   `MISE_ENV=host MISE_LOCKED=0 mise -C ubuntu/host lock --platform linux-x64,linux-arm64` and
   `MISE_ENV=macos MISE_LOCKED=0 mise -C macos lock --platform macos-arm64`.
2. From the tag's source, take every name of `define_action_str_mapping!` in
   `crates/fresh-editor/src/input/keybindings.rs`, and the handler names of `registerCommand` at
   the top level of `plugins/`, leaving out `plugins/examples`.
3. Write them to [`internal/fresh/actions.txt`](../../../internal/fresh/actions.txt), under its
   first line. Leave out `unbind`, a config word, and the plugin commands made at run time.
4. Run `go test ./ubuntu/roles/fresh/ ./internal/fresh/`, which fails until both sides pin the
   version, and names any binding whose action is gone.

A name with no action loads with no error, so the list is the only check of a binding. Where
`make pins` moves Fresh, its pull request's body names steps 2 to 4.

## Limits

### The default editor

`/etc/profile.d/ws-editor.sh` names `fresh`, ws's wrapper, as `EDITOR` and `VISUAL` on the host
and each guest. A login shell reads it, so git, `crontab -e`, `systemctl edit`, `sudoedit` and gh
edit by Fresh there.

- A command that reads no profile keeps Ubuntu's fallback editor, as it lacks ws's `PATH`:
  `incus exec`, `ssh HOST CMD` and `fork -- CMD`.
- claude runs its commands under `GIT_EDITOR=true`, which leads both, in a bash that reads no
  profile.
- git's `core.editor` stays unset: it leads `EDITOR`, so a session could pick no other editor by
  its environment.
- Where Fresh fails one of these edits, the fix goes in its config, its wrapper or upstream: no
  other editor takes them.

### The wrapper

`fresh` on the `PATH` is ws's wrapper, `/usr/local/bin/fresh`, which has Fresh load the user's
config alone. Without it, a project's own config would merge over the user's, and a cloned
repository could name a language server's command. So a project's own config never applies. The
wrapper runs mise's Fresh by its path, which no shell's `PATH` holds, and that program run directly
skips this guard.

### The config

- A run replaces a change made by hand to the config, and keeps the old file beside the new one.
- A config that does not parse makes Fresh load its defaults, with updates and telemetry on. The
  role's tests hold the file to its rules.
- The run fails where `~/.config`, Fresh's directory or its config is a link, as the user owns
  them.
- Ansible has no server: no pattern tells a playbook from YAML, so `.yml` playbooks stay YAML.
- Roslyn starts, but its project load and navigation in Fresh are unproven.
- Fresh lacks a debugger, a git panel and a task runner.

### The keys

The config's map holds the Alt and F keys that Zed has too. Every Ctrl key is Fresh's default,
and no binding is a Cmd key's, as Termius keeps Cmd for itself. A comment beside a
binding gives the reason for its quirk, and the block at the file's end the reason for each key
left out.

- With focus in the explorer or a panel, Fresh passes on only its UI actions, so the map's other
  keys do nothing there.
- An Alt or F key with no action of Fresh's keeps Fresh's default, such as alt+f in the editor.
- The shell keys are `noop` in Fresh's terminal, so the shell gets them. Leave the terminal by
  ctrl+space, ctrl+], F9 or alt+o.
- Fresh asks the terminal for kitty's keys, so that a Shift+Ctrl key keeps its Shift.
  [The trial in Rex's pane](../../../macos/checks/README.md#the-trial-in-rexs-pane) checks that they
  reach it.

### The theme

The theme is JetBrains Dark, as Zed's `theme.dark`. Its values are Zed's, from
`artemevsevev/zed-theme-jetbrains` at `4385ff2c112e693716badf22e8fb348bede26f93`, Apache-2.0, by
Artem Evsevev. Fresh renders it with fewer colours than Zed's:

- Eleven syntax colours serve fourteen categories. Property, attribute, doc comment, tag,
  `type.builtin` and the active line number have no colour of their own.
- `rainbow_brackets` is off, as the theme has no colours for it.

A change to the theme file keeps to Fresh's format, which fails with no error:

- The file is strict JSON, with no header: a comment makes Fresh fall back to its default theme.
- A colour is `[r, g, b]` alone, with no alpha: a hex string renders white.

### Unproven

The maintainer's trial from the Mac has yet to prove these:

- the keys through Rex's app and server, and Termius's Alt keys;
- the terminal's keys, and the theme's italics;
- the arm64 binary, and gopls with Fresh;
- a worktree's trust;
- `git commit` and `git rebase -i` waiting until Fresh quits, and a commit's message asking no
  trust of the repository;
- Fresh opening a file on the host, which holds no server;
- `echo $EDITOR` printing `fresh` in Rex's pane, Zed's terminal and a fork's shell.

## See also

- [Fresh on the Mac](../../../macos/roles/fresh/README.md): the same config and version on the Mac.
- [zed](../zed/README.md): the editor whose keys, ruler and theme Fresh shares.
- [devtools](../devtools/README.md): the language servers that the config names.
- [Fresh's config](../../../internal/fresh/README.md): the config and the theme, which `files/`
  links.
- [The trial in Rex's pane](../../../macos/checks/README.md#the-trial-in-rexs-pane): the keys' trial.
