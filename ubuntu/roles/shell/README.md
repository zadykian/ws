# shell

The `shell` role sets up bash with bash-completion, ble.sh, starship's prompt, fzf, zoxide and
atuin's history.
ws's lines for bash sit in `/etc/ws/bashrc` and `/etc/ws/profile`, which a line at the top of
`~/.bashrc` and `~/.profile` sources. Those two files stay yours, as `~/.zshrc` does on the Mac.

## Use

Put your own settings in `~/.bashrc` and `~/.profile`, below ws's line. A run adds the line to a
file that lacks it, and keeps the old file beside the new one. It leaves a file that holds the line
untouched.

A `~/.profile` that the run makes holds the line alone, so it does not run `~/.bashrc`, as stock's
file does. On an account made without `/etc/skel`, a login shell then reads no ble.sh. To have it,
add stock's lines to that `~/.profile`:

```sh
if [ -n "$BASH_VERSION" ] && [ -f "$HOME/.bashrc" ]; then
  . "$HOME/.bashrc"
fi
```

### The prompt

starship draws the prompt from `/etc/ws/starship.toml`, the Mac's config too: what it shows is
[the shells' config](../../../internal/shellcfg/README.md#the-prompt). mise installs starship's
release, and a link puts it at `/usr/local/bin/starship`. The role's `mise.toml` links the shells'
[`tools.toml`](../../../internal/shellcfg/tools.toml), which the Mac's zsh links too. Ubuntu's
archive holds an older starship, which the one config would meet beside the Mac's.

A shell open before a run shows the new prompt at its next start. A fork keeps its guest's files
as of its cut, so one cut before starship came keeps the stock prompt until you remove it and cut it
again.

### The keys

The keys are the Mac's too ([The Mac's zsh](../../../macos/roles/zsh/README.md#the-keys)):

- **Ctrl+R** searches the history in atuin. Up stays ble.sh's walk of bash's own history.
- **Ctrl+T** pastes the path of a file that you pick in fzf.
- **Alt+C** enters a directory that you pick in fzf.
- **`**` then Tab** completes a path that you pick in fzf, as in `vim **`, from fzf's own walk of
  the tree, which skips `.git` and `node_modules` but not what git ignores.
- **`z NAME`** enters the directory, among those you entered before, that zoxide ranks first for
  NAME, a part of its own name. Words before it match its parents, as in `z repo ws`.

Ctrl+T and Alt+C list by fd, which skips what git ignores, and shows hidden files but `.git`. Both
come from Ubuntu's archive. ble.sh binds fzf's keys and completion through its own imports, as
fzf's stock bindings are readline's. Its keys' import binds Ctrl+R to fzf too, so atuin's init
follows it and takes the key.

A shell open before a run takes the keys at its next start. A fork cut before them keeps its
guest's files as of the cut, and takes neither tool until you remove it and cut it again.

## Limits

- A link at one of your files, or at a directory on the way to it, fails its unit alone
  ([Links under the home](../security/README.md#links-under-the-home)).
- The host installs starship and atuin too, as every env loads the role's `mise.toml`. It runs
  none of the role's units, so its shells keep their own prompt and history.

### ble.sh's cache

ble.sh builds its cache at a shell's first start, in place, and two shells that build it at once
break each other's. One then drops a line typed before it attached, as a forked pane's line that
Rex types. So a run builds the cache in `~/.cache/blesh`, for Rex's `TERM` and ssh's, and again
after an upgrade of the package. Its stamp `~/.cache/blesh/ws-built` names the version and the
`TERM`s.

- A shell of another `TERM` builds that part at its first start.
- An upgrade by hand, outside a run, leaves the cache to the next shells until the next run.
- To clear the cache, remove `~/.cache/blesh` whole, the stamp with it, so that the next run builds
  it again.

### The history

atuin keeps the history of a guest and of each fork of its tree in one database,
`/var/lib/ws/history/history.db`, on the volume that they share
([shared volumes](../incus/README.md#the-shared-volumes)). So a command typed in a fork stays
once the fork goes. atuin's key and its other files stay in each instance's
`~/.local/share/atuin`, and it syncs nothing
([the config](../../../internal/shellcfg/README.md#the-history)).
ble.sh suggests from atuin's search first, then from bash's own history.

A line that holds a token's shape stays out of both. The shapes are the collector's
([otelcol](../otelcol/README.md#the-tokens-shapes)):

- bash's `HISTIGNORE` keeps them out of `~/.bash_history`, and a hook at each prompt drops what a
  heredoc's body added.
- atuin's `history_filter` holds the same shapes as regexes, which a test keeps in step, and its
  `secrets_filter` drops the secrets that atuin knows.

A line that either history held before stays there until you remove it by hand:
`atuin search --delete TEXT` in atuin. A fork cut before atuin came runs none until you remove it
and cut it again, and a cut from it fails with that fix. `atuin import bash` brings bash's file in
by hand, with no filter.

### No secrets

The shell exports no secret, so no process of a session inherits one. A role's secret input
reaches its own service alone
([claude's metrics elsewhere](../otelcol/README.md#claudes-metrics-elsewhere)).
Zed sends the login shell's environment in ssh's arguments, so keep secrets out of it
([Secrets in ssh's arguments](../zed/README.md#secrets-in-sshs-arguments)).

A run removes `/etc/ws/env`. It stops at such a file that ws did not write, and keeps it: move its
value into the secrets, then remove the file.

## See also

- [The Mac's zsh](../../../macos/roles/zsh/README.md), ws's shell on the Mac.
