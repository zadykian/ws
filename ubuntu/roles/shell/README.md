# shell

The `shell` role makes zsh root's login shell on the host and each guest, from
[the zshrc](../../../internal/shellcfg/README.md#the-zshrc) of every side. That zshrc loads
zsh-autosuggestions and zsh-syntax-highlighting, compinit's menu, starship's prompt, fzf, zoxide and
atuin's history. Its side, `/etc/ws/zshrc.side`, holds the side's own lines: a guest's names where
atuin keeps the history, and the host's holds none. bash stays Ubuntu's stock, and a guest keeps
bash-completion.

ws's lines sit in root's own files, which stay yours:

- `~/.zshrc` sources `/etc/ws/zshrc` at its end, so that it comes after yours.
- `~/.zprofile` reads `/etc/profile` and `/etc/ws/profile` as sh, at its top: `EDITOR` and ws's
  `PATH`, which a login zsh reads nowhere else.
- `~/.zshenv` sets `skip_global_compinit=1` at its top, so that Ubuntu's `/etc/zsh/zshrc` runs no
  compinit before the zshrc's own.
- `~/.profile` sources `/etc/ws/profile` at its top, for sh and bash, on the host and a guest.

## Use

Put your own settings in those files, below ws's line, or above it in `~/.zshrc`. A run adds the
line to a file that lacks it, and keeps the old file beside the new one. It leaves a file that
holds the line untouched. To move a plugin's pin, set it in the Mac's
[`mise.macos.toml`](../../../macos/roles/zsh/mise.macos.toml), in
[`mise.guest.toml`](mise.guest.toml) and in [`mise.host.toml`](mise.host.toml), which a test keeps
equal.

A shell open before a run keeps bash. ssh, and on a guest Rex's panes, `incus exec ... -- zsh -l`
and `fork`, start zsh once the run sets it.

### The prompt

starship draws the prompt from `/etc/ws/starship.toml`, the Mac's config too: what it shows is
[the shells' config](../../../internal/shellcfg/README.md#the-prompt). mise installs starship's
release, and a link puts it at `/usr/local/bin/starship`. The role's `mise.toml` links the shells'
[`tools.toml`](../../../internal/shellcfg/tools.toml), which the Mac's zsh links too. Ubuntu's
archive holds an older starship, which the one config would meet beside the Mac's.

A fork keeps its guest's files as of its cut, so one cut before a change keeps the old shell until
you remove it and cut it again.

### The keys

The keys are the Mac's too ([The Mac's zsh](../../../macos/roles/zsh/README.md#the-keys)), and so
are [the zshrc's own](../../../internal/shellcfg/README.md#the-zshrc), Tab's menu among them:

- **Ctrl+R** searches the history in atuin. Up stays zsh's walk of its own history.
- **Ctrl+T** pastes the path of a file that you pick in fzf.
- **Alt+C** enters a directory that you pick in fzf.
- **`**` then Tab** completes a path that you pick in fzf, as in `vim **`, from fzf's own walk of
  the tree, which skips `.git` and `node_modules` but not what git ignores.
- **`z NAME`** enters the directory, among those you entered before, that zoxide ranks first for
  NAME, a part of its own name. Words before it match its parents, as in `z repo ws`.

Ctrl+T and Alt+C list by fd, which skips what git ignores, and shows hidden files but `.git`. fzf
and zoxide come from Ubuntu's archive, and fd's name from [base](../base/README.md#use). fzf's
lines leave Ctrl+R to atuin.

### The history

atuin keeps the history of a guest and of each fork of its tree in one database,
`/var/lib/ws/history/history.db`, on the volume that they share
([shared volumes](../incus/README.md#the-shared-volumes)). So a command typed in a fork stays
once the fork goes. atuin's key and its other files stay in each instance's own folder, and it
syncs nothing ([the config](../../../internal/shellcfg/README.md#the-history)). The host keeps its
own history in that folder, which no guest reads, as the Mac keeps its own. atuin 18.28 makes the
folder `~/.atuin/data` in a new home, and keeps to `~/.local/share/atuin` where that exists. zsh's
own history is the session's, with no file, on every side.

A line that holds a token's shape stays out of atuin's database, the host's too. The shapes are
the collector's ([otelcol](../otelcol/README.md#the-tokens-shapes)): atuin's `history_filter` holds
them as regexes, which a test keeps in step, and its `secrets_filter` drops the secrets that atuin
knows.
A line that the database held before stays there until `atuin search --delete TEXT` removes it.

### bash's stock

On a guest, a run takes out what ws set up for bash: the line of `~/.bashrc` with `/etc/ws/bashrc`,
then ble.sh by a purge, with `/etc/ws/blesh-cache.bash` and `~/.cache/blesh`. `~/.bash_history`
stays, and no shell of ws's writes it.

## Limits

- A link at one of your files, or at a directory on the way to it, fails its unit alone
  ([Links under the home](../security/README.md#links-under-the-home)).
- A fork cut before atuin came runs none until you remove it and cut it again, and a cut from it
  fails with that fix.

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
