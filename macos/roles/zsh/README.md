# zsh on the Mac

The `zsh` role sets up the Mac's shell from
[the zshrc](../../../internal/shellcfg/README.md#the-zshrc) of every side. That zshrc loads
zsh-autosuggestions and zsh-syntax-highlighting, compinit's menu, starship's prompt, fzf, zoxide and
atuin's history. Its side, `/etc/ws/zshrc.side`, holds the Mac's own lines: the PATH, the editor,
`genpass` and a hook that resets the terminal after a dropped ssh. A line at the end of `~/.zshrc`
sources ws's zshrc, so that it comes after yours.

## Use

- Keep your own settings in `~/.zshrc`. A line you add below ws's comes after ws's settings.
- To move a plugin's pin, take a newer head by `git ls-remote URL HEAD`, and set it in
  [`mise.macos.toml`](mise.macos.toml) as a full commit. Set it in the host's
  [`mise.host.toml`](../../../ubuntu/roles/shell/mise.host.toml) and a guest's
  [`mise.guest.toml`](../../../ubuntu/roles/shell/mise.guest.toml) too, which a test keeps equal. An
  edited pin reaches `/opt/ws` by a release, whose `ws macos setup` takes it. A clone is checked by
  its commit, not by a SHA-256 of a download. mise clones the plugins into `~/.local/share/ws/zsh`,
  where the zshrc sources them.
- Run `genpass` for a password of 24 characters.

### The hook

A dropped ssh leaves the terminal in the modes that a program on the server turned on, such as
Fresh, as its resets never reach the Mac. Each mouse move then types `^[[<35;42;17M` at the
prompt, and some Ctrl keys arrive as escape codes. Before each prompt, the hook turns those modes
off. It leaves the alternate screen only after `ssh` exits 255, as a drop makes it.

### The prompt

starship draws the prompt from `/etc/ws/starship.toml`, the host's and a guest's config too: what
it shows is [the shells' config](../../../internal/shellcfg/README.md#the-prompt). mise installs
starship's release for the tree alone, by the role's `mise.toml`, which links the host's and a
guest's pins. A unit copies it into `/usr/local/bin`
([A copied tool](../frame/README.md#a-copied-tool)). Homebrew's formula is its latest, which the one
config would meet beside the host's and a guest's.

A shell open before a run shows the new prompt at its next start.

### The keys

The keys are the host's and a guest's too
([shell](../../../ubuntu/roles/shell/README.md#the-keys)), and so are [the zshrc's own](../../../internal/shellcfg/README.md#the-zshrc), Tab's menu among them:

- **Ctrl+R** searches the history in atuin. Up stays zsh's walk of its own history.
- **Ctrl+T** pastes the path of a file that you pick in fzf.
- **Alt+C** enters a directory that you pick in fzf. It needs the Option key to send Alt, as Rex's
  does once [the runbook](../../runbook.md#rex) sets it.
- **`**` then Tab** completes a path that you pick in fzf, as in `vim **`, from fzf's own walk of
  the tree, which skips `.git` and `node_modules` but not what git ignores.
- **`z NAME`** enters the directory, among those you entered before, that zoxide ranks first for
  NAME, a part of its own name. Words before it match its parents, as in `z repo ws`.

Ctrl+T and Alt+C list by fd, which skips what git ignores, and shows hidden files but `.git`. fzf's
lines leave Ctrl+R alone, which is atuin's: the zshrc sets `FZF_CTRL_R_COMMAND` empty before them. A
shell open before a run takes the keys at its next start.

fzf, zoxide and fd are Homebrew's formulae, at their latest, outside the SHA-256 rule
([The formulae](../devtools/README.md#the-formulae)).

### The editor

ws's settings name `fresh`, the [fresh](../fresh/README.md#the-default-editor) role's wrapper, as
`EDITOR` and `VISUAL`, so git, `crontab -e` and sudo edit by Fresh in a terminal's zsh. A shell
open before a run takes it at its next start. Under sudo, root runs Fresh with your config
([the departure](../fresh/README.md#root-runs-the-users-config)).

### The history

atuin keeps the Mac's history in a database of its own, in atuin's own folder: `~/.atuin/data`
in a new home, or `~/.local/share/atuin` where that exists. It reads a guest's config too
([the shells' config](../../../internal/shellcfg/README.md#the-history)). Nothing of it reaches a
guest, where an agent could read it. Its search is zsh-autosuggestions' one strategy, as zsh's own
history keeps what atuin's filter drops. mise installs atuin's release by the same file, and a
unit copies it into `/usr/local/bin`, as starship's.

zsh's own history is the session's, as the zshrc sets no `HISTFILE`: Up walks the shell's own
commands. `~/.zsh_history` stays, and no shell reads it.

### Without oh-my-zsh

`~/.oh-my-zsh` stays, and no shell loads it. Its `git` plugin's aliases, such as `gst`, went with
it. So did the rest of its lib: Up's search by the line's start, Shift+Tab and Ctrl+X Ctrl+E,
`interactivecomments`, `hist_ignore_space`, `auto_cd`, the directory stack, and `ls`'s aliases and
colours.

## Limits

- mise matches ws's line in `~/.zshrc` exactly: the same line with a space more or less is another,
  and mise adds its own below it.
- mise refuses to edit a `~/.zshrc` that is a link, and the run fails there.
- A run that fails between the line's edit and ws's units leaves a zsh that reports the missing
  file as it starts, until a run gets through.
- `bootstrap status --missing` shows a missing line, and `bootstrap plan` does not.
- Deleting the line's entry from `mise.macos.toml` leaves the line. `mise dot unapply --force` takes
  it out, as a plain line has no marker to prove that mise added it.
