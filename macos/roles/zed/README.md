# Zed on the Mac

The `zed` role installs [Zed](https://zed.dev), the editor that opens projects on ws, and writes its
settings and keys in `~/.config/zed`. `global_settings.json` and `keymap.json` are ws's, whole.
`settings.json` is Zed's own, which the role seeds once with a connection for each server.

## Use

- Log in by `ssh NAME` first, as Zed gives a card's PIN and touch
  [17 s](../../../ubuntu/roles/zed/README.md#use).
- Run `zed ssh://NAME/PATH` to open a project on the guest `main` of the server NAME, or
  `zed ssh://GUEST.NAME/PATH` on another guest.
- Set your own settings in Zed's Settings Editor, which writes `settings.json`: a key there wins
  over ws's.
- To change ws's settings or keys, edit the files in [`files/`](files), which a test checks as JSON
  under their comment lines. Check the ruler, the whitespace and auto-save once on a remote
  project, as CI runs no Zed.
- To keep a file of your own in place of ws's, delete its first line, ws's mark. ws then leaves it,
  and its read warns, which `ws unit read file/zed-keymap` in `/opt/ws` shows.

### A settings.json that exists already

Where Zed wrote `settings.json` before the first run, the seed never lands, and no run says so:

1. Delete its `theme` block, or the theme stays Zed's.
2. Add each server in Remote Projects, or as `{ "host": "NAME" }` at the end of `ssh_connections`.

A server added later is missing from `settings.json` too: add it at the end of the list, as Zed
records an opened project by its index there.

### The keymap

These traps hold where you edit [`keymap.json`](files/keymap.json):

- Zed matches Shift with a sign or a digit as the shifted character, such as `alt-{`, and never
  `shift-alt-[`. Shift with a letter stays.
- Zed does not tell numpad keys apart
  ([zed#11948](https://github.com/zed-industries/zed/issues/11948)).
- The deeper context wins, then the later binding. A binding with no context counts as the
  deepest, so the global section beats every default. `unbind` works only where its context
  matches.
- In the terminal, an Alt key with a letter or a sign, without Shift, reaches the shell (zed#26018),
  but for the global keys.
- The file binds no Cmd or Ctrl key but Cmd+T, and no plain key, so Zed's macOS defaults hold.
- F-keys need Fn, or System Settings' "Use F1, F2 keys as standard function keys".

## Limits

- Zed's keymap editor writes `keymap.json` too (zed#8829). A change made there is lost at the next
  run, while the file's first line stands.
- Zed's reader of `~/.ssh/config` has no `Include`, so it lists no server. It connects by the
  system's `ssh`, so a server's name resolves through ws's hosts all the same.
- A linked `~/.config` or `~/.config/zed`, as GNU stow's folding makes, stops the units. Make that
  directory a plain one.
- The cask `zed` takes its latest version, outside the SHA-256 rule. So do the extensions, which
  update from Zed's registry.
- `terminal.shell` stays unset, as Zed would run it on ws too (zed#65548).
- Zed's AI stays at its default, on: the settings carry no `disable_ai`, by the maintainer's
  choice.
- A resize of a terminal docked at a side duplicates its lines (zed#65316). Nerd glyphs may look
  misaligned (zed#4746).

## See also

- [Zed on ws](../../../ubuntu/roles/zed/README.md#when-the-connection-drops): what to do when the
  connection drops.
- [Rex on the Mac](../rex/README.md): the font that the settings name.
