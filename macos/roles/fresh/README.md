# Fresh on the Mac

The `fresh` role puts the Fresh editor on the Mac with a guest's config, keys and theme. A file
opened in the Mac's own terminal so takes the keys of a guest's Fresh. It installs the guest's
version of Fresh by mise, copies it to `/usr/local/bin/fresh-editor`, and puts ws's wrapper at
`/usr/local/bin/fresh`. It writes the config and the theme of
[`internal/fresh`](../../../internal/fresh/README.md) to `~/.config/fresh/`.

## Use

- Run `fresh FILE` in a terminal. A project's trust works as on a guest
  ([Trust each project](../../../ubuntu/roles/fresh/README.md#trust-each-project)).
- To bump Fresh, follow [A new version](../../../ubuntu/roles/fresh/README.md#a-new-version): the
  version in [`mise.macos.toml`](mise.macos.toml) goes with the guest's, and the lock for
  `macos-arm64` follows.

## Limits

### The copy

mise installs Fresh under the user's home, which no shell's `PATH` holds. Root runs Fresh under
sudo ([The Mac's frame](../frame/README.md#roots-paths)). So the unit copies mise's program to a
file of root's, 0755, and the program that sudo runs is root's copy. The check reads as the user,
and the copy alone asks for sudo. Without a Fresh of mise's, this unit alone fails.

### The default editor

ws's zsh settings ([zsh](../zsh/README.md#the-editor)) name `fresh`, the wrapper, as `EDITOR` and
`VISUAL`, as on the host and the guests
([The default editor](../../../ubuntu/roles/fresh/README.md#the-default-editor)). git, `crontab -e`,
`sudoedit` and gh edit by Fresh in a terminal's zsh, and Zed stays the editor of the desktop. git's
`core.editor` stays unset, as it leads `EDITOR`. claude runs its commands under `GIT_EDITOR=true`,
which leads both.

### Root runs the user's config

Apple's sudoers keeps `EDITOR`, `VISUAL` and `HOME`, so `sudo crontab -e` runs Fresh as root with
the user's home. The program is root's copy, but the wrapper loads the user's config, and Fresh
runs the user's `~/.config/fresh/init.ts`. Root may start the servers that the config names, which
sit below the home. A file that Fresh writes there becomes root's: in `~/.config/fresh`, its log in
`~/.local/state/fresh`, and its locks and recovery files in `~/Library/Application Support/fresh`.

This breaks the rule that root runs no file of the user's, beside
[ikeward's](../ikeward/README.md#root-runs-the-users-files): a person's sudo alone runs them. No
sudoers file of ws's drops the two variables, as ws would own a sudoers file, and Apple's `vi`
reads the user's files under sudo already.

Where `sudo crontab -e` is Fresh's first run, root makes the log's and the locks' directories.
The user's Fresh then writes no log, takes no lock and keeps no recovery file. Trial 10 runs Fresh
as the user first and checks the two after sudo. `sudo chown -R "$USER"` of them gives them back.

### The config

- The config is a guest's, with the Mac's servers, as [devtools](../devtools/paths.go) names
  them. gopls and the github servers are mise's installs, and the npm servers and roslyn sit below
  the home. A server that mise lacks takes an empty command,
  which fails to start.
- Fresh on macOS reads `~/.config/fresh/` before `~/Library/Application Support/fresh/`, and its
  themes from `~/.config/fresh/themes/`, as on Linux.
- A run replaces a change made by hand, and keeps the old file beside the new one, as on a guest.

### The keys

The keys are a guest's ([The keys](../../../ubuntu/roles/fresh/README.md#the-keys)). On the Mac:

- F1 to F4 work with Fn, as macOS gives the built-in keyboard's top row to its own controls, as
  for Zed ([zed](../zed/README.md)).
- An Alt key reaches Fresh where the terminal sends Option as Alt, as the runbook sets for Rex
  ([Rex](../../runbook.md#rex)). Terminal.app takes it by its profile's "Use Option as Meta key".
- ctrl+space, Fresh's way out of its terminal, reaches it, as the
  [keyboard](../keyboard/README.md) role turns off macOS's key for the previous input source.

Fresh's keys on a real Mac are part of the trial in Rex's pane
([The trial in Rex's pane](../../checks/README.md#the-trial-in-rexs-pane)). Trial 10 tries the
default editor in Rex's pane, Zed's terminal and under sudo.
