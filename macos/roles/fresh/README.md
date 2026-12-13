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
sudo, and runs no file of the user's ([The Mac's frame](../frame/README.md#roots-paths)). So the
unit copies mise's program to a file of root's, 0755. The check reads as the user, and the copy
alone asks for sudo. Without a Fresh of mise's, this unit alone fails.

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
([The trial in Rex's pane](../../checks/README.md#the-trial-in-rexs-pane)).
