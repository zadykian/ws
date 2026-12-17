# The Mac's checks on a clean macOS 27

These trials read a Mac after setup's first run: what each script checks, CI's `client` job does
not. Run them on a Mac reset to a clean macOS 27, in one sitting. A failure changes the role that
its trial names, never the trial, and becomes an issue of its own.

## Use

### The scripts

Each script prints a line a check: `ok`, `FAIL` with what it saw, or `info` with a value to read.
It exits 1 where any fails. A script only reads: each run of setup is yours.

| Script | Runs | Trials |
| --- | --- | --- |
| [setup.sh](setup.sh) `[CHECK...]` | As the user. | 1, 10 |
| [prefs.sh](prefs.sh) `[CHECK...]` | As the user. | 2, 3, 4 |
| [tools.sh](tools.sh) `9` | As the user. | 9 |
| [sudo.sh](sudo.sh) | As the user. | 16 |

`WS_TREE` names ws's tree, `/opt/ws` by default. The scripts read the layout and the hotkeys from
its roles' files, so a change of a role reaches them.

### Before the trials

1. Reset the Mac to a clean macOS 27. Sign in with an Apple account, and let macOS finish its first
   boot. Change none of the settings that the trials read.
2. Take [the runbook](../runbook.md)'s steps up to the bootstrap, with the values of the Mac's
   servers. Give sudo the user's password where it asks.
3. Note the time, the Mac's model and `sw_vers`, to put beside a failure.

### The trials

Run them in order: trial 1 puts every later trial's state in place.

**1. The first run installs the tools, and they run.**

- Where: run `ws macos setup` as the user, on a terminal, then `setup.sh 1`.
- Passes: every line is `ok`.
- Open: macOS 27's bottles. mise's tags end at macOS 26, so the bottles of `ykman`'s Python and of
  `wallpaper` must pour from another tag.
- A failure changes: the role of the tool that fails, or its formula's pin.

**2. Each preference has the type that its role writes.**

- Where: run `prefs.sh 2`.
- Passes: every line is `ok`. Read the four `info` lines of the values in doubt.
- A failure changes: [desktop](../roles/desktop/README.md)'s value type or domain. A key that the
  Dock or Finder rewrites on exit leaves the role, with a reason on its page.

**3. The layout's bundle holds the role's files alone.**

- Where: run `prefs.sh 3`.
- Passes: every line is `ok`.
- A failure changes: [keyboard](../roles/keyboard/README.md)'s layout files.

**4. Each hotkey holds.**

- Where: run `prefs.sh 4`.
- Passes: every line is `ok`.
- A failure changes: keyboard's entries. A hotkey that macOS keeps on leaves the off list.

**9. gpg's agent answers.**

- Where: run `tools.sh 9`.
- Passes: every line is `ok`.
- A failure changes: devtools' `gpg-agent.conf`.

**10. A new shell asks no update.**

- Where: in a terminal opened after the first run, run `setup.sh 10`.
- Passes: every line is `ok`.
- A failure changes: [zsh](../roles/zsh/README.md)'s `zshrc` or its clones' pins.

**16. sudo's file includes sudo_local first.**

- Where: run `sudo.sh`.
- Passes: every line is `ok`.
- A failure changes: [sudo](../roles/sudo/README.md).

## Limits

- The scripts run nothing in CI. [checks-test.sh](checks-test.sh) tries their functions in `test`,
  against stand-ins for the tools and on the real roles' files.

## See also

- [The server's checks](../../ubuntu/checks/README.md).
