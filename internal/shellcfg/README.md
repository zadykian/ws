# The shells' config

`internal/shellcfg` holds what a guest's bash and the Mac's zsh share: ws's starship config,
`starship.toml`, ws's atuin config, `atuin.toml`, and both tools' pins, `tools.toml`. Each side's
role links the pins as its `mise.toml`, and the configs from its `files/`
and writes them to `/etc/ws/starship.toml` and `/etc/ws/atuin/config.toml`, which the shell's
`STARSHIP_CONFIG` and `ATUIN_CONFIG_DIR` name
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

Its symbols are plain text, with no glyph of a Nerd Font: Rex's iPad app has the regular
JetBrains Mono, not its Nerd Font, and would draw a box. A test fails on a glyph of Unicode's
private use areas.

## The history

atuin keeps the shell's history in a database, and Ctrl+R searches it. `atuin.toml` keeps it on
the machine: no sync, no account, and no check for a new version. So no key of a sync reaches a
guest, which takes no secret.

- Up stays the shell's walk of its own history: `bind_up_arrow` is off.
- `history_filter` drops a command that holds one of the guest's `HISTIGNORE` shapes, written as
  regexes, which match anywhere in it, a heredoc's body too. `secrets_filter` drops the shapes
  that atuin knows.
- A command that the database held before a change of the filters stays there until you remove it
  by `atuin search --delete`.

## Use

Edit `starship.toml` or `atuin.toml`, and run each side's setup. Both sides run the versions of
`tools.toml`, so that each file meets one set of keys. `make pins` bumps that file and each
side's lock, or by hand, each side's `mise lock`, as
[A new version](../../ubuntu/roles/lazygit/README.md#a-new-version) of lazygit runs it. `starship
print-config` warns of a key it does not know and exits 0: CI's `host` and `client` jobs fail on
its warning.
