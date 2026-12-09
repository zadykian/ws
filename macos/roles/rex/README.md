# Rex on the Mac

`mise bootstrap` installs [Rex](https://www.superlogical.com/rex)'s app, the Mac's terminal, which
shows a guest's sessions, and the font that Zed's settings name, by
[`mise.macos.toml`](mise.macos.toml). The role has two units of ws's, its Lua module and the line
that loads it ([The keys](#the-keys)). The app keeps its hosts and its other settings to itself:
[the runbook](../../runbook.md#rex) sets them by hand.

## The casks

mise installs the app from the cask `rex-app` by its `brew-cask` backend, which needs no Homebrew.
The app needs macOS 15 or newer, and lands in `/Applications/Rex.app`. The cask links its command
line, `rex`, into `/opt/homebrew/bin`, which ws runs nowhere on the Mac. A cask takes the latest
version alone, outside the SHA-256 rule of the downloads
([CLAUDE.md](../../../.claude/CLAUDE.md)). mise checks the download against the SHA-256 that
Homebrew's API gives at run time, and the app then updates itself.

The same file installs JetBrainsMono Nerd Font Mono, from the cask
`font-jetbrains-mono-nerd-font`, into `~/Library/Fonts`. [Zed](../zed/README.md)'s settings name
it, and the runbook picks it in Rex's settings.

## The keys

`file/rex-module` writes ws's Lua module, `/etc/ws/rex.lua`, root's and readable by all, from
[`files/ws.lua`](files/ws.lua), a link to [`internal/rexmod/ws.lua`](../../../internal/rexmod/ws.lua),
which the guest's spec names too. A spec reads its own role's directory alone
([The guest's module](../../../ubuntu/roles/rex/README.md#forked-sessions)). `file/rex-init` puts
one line, `dofile("/etc/ws/rex.lua")`, at the top of `~/.config/rex/init.lua`, the user's own file,
so a bind of theirs below it wins. Its has, `ws macos rex loaded`, refuses a file where the line
sits below a line of theirs or comes twice, and leaves it. The app reads its config at its start.
ws runs no `rex` here, so it checks and reloads nothing: quit and open the app after a run that
changed the module.

- **`ctrl+cmd+n`, "New forked Claude session":** it makes a session on the guest of the pane that
  pressed it, whose shell runs claude in a fork. A pane that is a Mac session is refused, as its
  shell is not root's: a guest's Rex is root's alone. So is a run that no pane makes, as its session
  would land on the Mac's own server.
- **No `ctrl+cmd+r`:** the re-entry walks a guest's server by `/usr/bin/rex`, which the Mac lacks,
  so the Mac defines neither it nor its key. In a guest's pane, `rex do ws_reenter_forks` does it.

A press here reads no guest's panes, for the same reason: it checks the label of its own latest press
alone. A session that another client made on the guest in that second goes unseen, and the two would
share one fork, which the first to end removes.

Unproved until [the Mac's trials](../../checks/rex.md): that the app runs this config's action on a
guest's session, and shows the session made.

## The hosts

The app reaches a guest by `ssh://NAME`, through the Mac's own ssh, its config and its keys. So a
guest's Host block in `/etc/ws/ssh_config` and seward's key take it there
([ssh on the Mac](../ssh/README.md)), as they take `ssh NAME`. A host of ws's runs no Rex server,
and the app must install none there, so it takes none. A host is added in the app:
`rex hosts`, the command line's list, is one that the app does not read, so ws adds none there.

- **Not Rex's Tailscale listener:** ssh is the one way in.
- **Terminal.app is the fallback:** `ssh NAME` there needs no Rex, and reaches the same server,
  outside Rex's sessions.
- **The iPad's app** is outside ws.

[The trials of Rex](../../checks/rex.md) are what a real Mac settles: the app's way to a guest, a
session after the Mac sleeps, and a blocked claude's notification. Another takes Fresh's keys,
lazygit's title and a copy through Rex's pane.
