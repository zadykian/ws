# zsh on the Mac

The `zsh` role sets up the Mac's shell: oh-my-zsh with zsh-autosuggestions and
zsh-syntax-highlighting, starship's prompt, and ws's settings. A hook among them resets the
terminal after a dropped ssh. A line at the end of `~/.zshrc` sources ws's settings, so that they
come after yours.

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
and starship starts after oh-my-zsh, whose plugins stay. mise installs starship's release, a
guest's version, for the tree alone, and a unit copies it into `/usr/local/bin`, root's and 0755,
as the secrets' role does fnox. Homebrew's formula is its latest, which the one config would meet
beside a guest's.

A shell open before a run shows the new prompt at its next start.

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
