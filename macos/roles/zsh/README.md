# zsh on the Mac

The `zsh` role sets up the Mac's shell: oh-my-zsh with zsh-autosuggestions and
zsh-syntax-highlighting, starship's prompt, fzf, zoxide, atuin's history, and ws's settings. A hook
among them resets the terminal after a dropped ssh. A line at the end of `~/.zshrc` sources ws's
settings, so that they come after yours.

## Use

- Keep your own settings in `~/.zshrc`. A line you add below ws's comes after ws's settings.
- To move a clone's pin, take a newer head by `git ls-remote URL HEAD`, set it in
  [`mise.macos.toml`](mise.macos.toml) as a full commit, and run `mise bootstrap` again. A clone is
  checked by its commit, not by a SHA-256 of a download.
- Run `genpass` for a password of 24 characters.

### The hook

A dropped ssh leaves the terminal in the modes that a program on the server turned on, such as
Fresh, as its resets never reach the Mac. Each mouse move then types `^[[<35;42;17M` at the
prompt, and some Ctrl keys arrive as escape codes. Before each prompt, the hook turns those modes
off. It leaves the alternate screen only after `ssh` exits 255, as a drop makes it.

### The prompt

starship draws the prompt from `/etc/ws/starship.toml`, a guest's config too: what it shows is
[the shells' config](../../../internal/shellcfg/README.md#the-prompt). oh-my-zsh's theme is empty,
and starship starts after oh-my-zsh, whose plugins stay. mise installs starship's release for the
tree alone, by the role's `mise.toml`, which links a guest's pins. A unit copies it into
`/usr/local/bin`, root's and 0755, as the secrets' role does fnox. Homebrew's formula is its
latest, which the one config would meet beside a guest's.

A shell open before a run shows the new prompt at its next start.

### The keys

The keys are a guest's too ([shell](../../../ubuntu/roles/shell/README.md#the-keys)):

- **Ctrl+R** searches the history in atuin. Up stays zsh's walk of its own history.
- **Ctrl+T** pastes the path of a file that you pick in fzf.
- **Alt+C** enters a directory that you pick in fzf. It needs the Option key to send Alt, as Rex's
  does once [the runbook](../../runbook.md#rex) sets it.
- **`**` then Tab** completes a path that you pick in fzf, as in `vim **`, from fzf's own walk of
  the tree, which skips `.git` and `node_modules` but not what git ignores.
- **`z NAME`** enters the directory, among those you entered before, that zoxide ranks first for
  NAME, a part of its own name. Words before it match its parents, as in `z repo ws`.

Ctrl+T and Alt+C list by fd, which skips what git ignores, and shows hidden files but `.git`. Both
are Homebrew's formulae, at their latest. fzf's lines leave Ctrl+R alone, which is atuin's: the
zshrc sets `FZF_CTRL_R_COMMAND` empty before them. A shell open before a run takes the keys at its
next start.

### The editor

ws's settings name `fresh`, the [fresh](../fresh/README.md#the-default-editor) role's wrapper, as
`EDITOR` and `VISUAL`, so git, `crontab -e` and sudo edit by Fresh in a terminal's zsh. A shell
open before a run takes it at its next start. Under sudo, root runs Fresh with your config
([the departure](../fresh/README.md#root-runs-the-users-config)).

### The history

atuin keeps the Mac's history in a database of its own, at atuin's own path in
`~/.local/share/atuin`, from the config that a guest reads too
([the shells' config](../../../internal/shellcfg/README.md#the-history)). Nothing of it reaches a
guest, where an agent could read it. Its search is zsh-autosuggestions' one strategy, as zsh's own
history keeps what atuin's filter drops. mise installs atuin's release by the same file, and a
unit copies it into `/usr/local/bin`, as starship's.

`~/.zsh_history` stays, for Up. `atuin import zsh` brings it in by hand, and skips the filters: a
line it held stays until `atuin search --delete TEXT` removes it.

## Limits

- oh-my-zsh's own update is off, as it would move the checkout off its pin.
- mise matches ws's line in `~/.zshrc` exactly: the same line with a space more or less is another,
  and mise adds its own below it.
- mise refuses to edit a `~/.zshrc` that is a link, and the run fails there.
- A run that fails between the line's edit and ws's units leaves a zsh that reports the missing
  file as it starts, until a run gets through.
- `bootstrap status --missing` shows a missing line, and `bootstrap plan` does not.
- Deleting the line's entry from `mise.macos.toml` leaves the line. `mise dot unapply --force` takes
  it out, as a plain line has no marker to prove that mise added it.

## See also

- [The Mac's checks](../../checks/README.md): trial 10 tries a new shell on a real Mac.
