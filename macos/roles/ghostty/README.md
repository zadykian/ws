# Ghostty on the Mac

`mise bootstrap` sets up Ghostty, the Mac's terminal: Ghostty, as mise's cask, and the settings,
`ws.ghostty`.

## Ghostty

[`mise.macos.toml`](mise.macos.toml) installs Ghostty from the cask `ghostty` by mise's `brew-cask`
backend, which needs no Homebrew. Where `/opt/homebrew` is missing, mise makes it by sudo once. A
cask takes the latest version alone, outside the SHA-256 rule of the downloads. Ghostty then
updates itself, as `ws.ghostty` says: it downloads each stable release and offers to install it.

The font that `ws.ghostty` names, JetBrainsMono Nerd Font Mono, comes from
[Rex's role](../rex/README.md#the-casks). `ghostty +list-fonts` lists monospace families alone, so
it leaves out the cask's other variants.
`font-family` takes a family, as `+list-fonts` heads it. A face's name, such as `JetBrainsMono NFM
Regular`, finds no font, and Ghostty falls back to its own JetBrains Mono, which looks the same.

## Ghostty's settings

The settings are in [`macos/roles/ghostty/files/ws.ghostty`](files/ws.ghostty), which the
unit `file.ghostty-conf` writes whole to `/etc/ws/ghostty`, as root, at each run. The file starts
with ws's mark, and a `/etc/ws/ghostty` without it stops the unit, as a file by hand.

The config file that Ghostty's menu opens is `config.ghostty` or `config` in
`~/Library/Application Support/com.mitchellh.ghostty`, then in `~/.config/ghostty`. That is the
first that holds anything, else the first that exists, else the first of the four. The facts
read it as `.Ghostty.Config` ([The facts](../../facts/README.md)). The unit `file.ghostty-line` adds
`config-file = ?/etc/ws/ghostty` at the end of that file, once, and keeps the old file as
`PATH.TIME~`. A line in the file that equals it, spaces aside, counts: a path quoted, relative
or with `~` does not. Ghostty reads an included file after the file that names it, so each
setting of `/etc/ws/ghostty` wins over the config's own. A later `font-family` adds a fallback
rather than replace the list, so `/etc/ws/ghostty` empties it first. Change the settings in
`macos/roles/ghostty/files/ws.ghostty`, and run `mise bootstrap` again.

Where the config is a link, as a dotfiles manager makes it, the unit reads through it. Where that
file lacks the line, the unit stops: add the line to it, or make the config a plain file. A link
on the way, such as a linked `~/.config`, stops the unit too: ws writes no file of the user's
through one.

Some settings change more than the look:

- `window-save-state = always` has Ghostty bring its windows back after every quit.
- `shell-integration-features` replaces the config's whole list, as a later line of it does. Its
  `ssh-terminfo` installs Ghostty's terminfo on ws at the first ssh from Ghostty, so ws installs
  none itself.
- `clipboard-read` and `title-report` stay at Ghostty's defaults, `ask` and off. With the first at
  `allow`, a program in a pane, one on ws included, reads the Mac's clipboard without asking, such
  as through `tmux refresh-client -l` and `tmux save-buffer -`. With the second on, Ghostty writes
  the window's title to the pane's input. Text that a pane prints can then sit at the prompt, for
  one Enter to run.
- `macos-option-as-alt = left` makes left Option act as Alt, for the Alt keys in
  Fresh. Right Option keeps composing characters.

The rest of Ghostty's settings stay the user's.
