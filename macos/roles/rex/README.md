# Rex on the Mac

`mise bootstrap` installs [Rex](https://www.superlogical.com/rex)'s app, the Mac's terminal, which
shows a guest's sessions, and the font that Zed's settings name, by
[`mise.macos.toml`](mise.macos.toml). The role has no unit of ws's, as the app keeps its hosts and
its settings to itself. ws writes no file of the app's: [the runbook](../../runbook.md#rex) sets
them by hand.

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
