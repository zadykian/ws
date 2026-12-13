# The shells' config

`internal/shellcfg` holds what a guest's bash and the Mac's zsh share: ws's starship config,
`starship.toml`. Each side's role links it from its `files/` and writes it to
`/etc/ws/starship.toml`, which the shell's `STARSHIP_CONFIG` names
([shell](../../ubuntu/roles/shell/README.md#the-prompt), [zsh](../../macos/roles/zsh/README.md#the-prompt)).

## The prompt

One line, then the input's:

```text
ws in ~/repository/ws on main (REBASING 2/5) took 12s 1
❯
```

- The machine's name, on every shell. starship shows it only where `SSH_CONNECTION` is set by
  default, which neither a fork's shell, entered by `incus exec`, nor a Rex pane's has.
- The directory, with `ro` after it where the shell may not write there.
- git's branch, and a rebase, a merge or a bisect under way.
- A command's time, where it ran two seconds or more.
- A failed command's exit code, in red.

Its symbols are plain text, with no glyph of a Nerd Font: Termius on the iPad has none, and would
draw a box. A test fails on a glyph of Unicode's private use areas.

## Use

Edit `starship.toml`, and run each side's setup. Both sides run one starship version, which a test
in `cmd` holds, so that the file meets one set of keys. `starship print-config` warns of a key it
does not know and exits 0: CI's `host` and `client` jobs fail on its warning.
