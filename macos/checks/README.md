# The Mac's checks on a clean macOS 27

These trials settle what only a real Mac can, as GitHub's macOS runner has no display, never logs
out, and drops the `apps` role and the wallpaper's unit. Run them on a Mac reset to a clean
macOS 27, in one sitting. A failure changes the role that its trial names, never the trial, and
becomes an issue of its own.

## Use

### The scripts

Each script prints a line a check: `ok`, `FAIL` with what it saw, `info` with a value to read, or
`wait` for a check that needs a value or a step by hand first. It exits 1 where any fails. A script
only reads: each run of setup and each step by hand are yours.

| Script | Runs | Trials |
| --- | --- | --- |
| [setup.sh](setup.sh) `[CHECK...]` | As the user. `sudo` reads the login items. | 1, 5, 10 |
| [prefs.sh](prefs.sh) `[CHECK...]` | As the user. | 2, 3, 4, 6, 7 |
| [tools.sh](tools.sh) `8 [FILE]`, `9 [SHA256]` | As the user. | 8, 9 |
| [keys.sh](keys.sh) `[REPO SHA]` | As the user, in a terminal of the login session, in the clone. | 11 |
| [vpn.sh](vpn.sh) `TRIAL [ARG...]` | As the user. | 12 to 14 |
| [sudo.sh](sudo.sh) | As the user. | 19 |

`WS_TREE` names ws's tree, `/opt/ws` by default. The scripts read the Dock's apps, the login items,
the formulae and the hotkeys from its roles' files, so a change of a role reaches them.

### Before the trials

1. Reset the Mac to a clean macOS 27. Sign in with an Apple account, and let macOS finish its first
   boot. Change none of the settings that the trials read.
2. Take [the runbook](../runbook.md)'s steps up to the bootstrap, with the values of the Mac's
   servers. Give sudo the user's password where it asks.
3. Have a second display and a YubiKey at hand for trials 1 and 7.
4. Note the time, the Mac's model and `sw_vers`, to put beside a failure.

### The trials

Run them in order: trials 1 and 2 put every later trial's state in place. Trials 15 to 18 need a
guest.

**1. The first run installs everything, and the Mac then converges.**

- Where: run `ws macos setup` as the user, on a terminal. After its end, open no app. Reboot as
  logi-options+ asks, log in, log out and in once more, and run `setup.sh 1`. Then open an app
  outside the Dock, switch the input source with Command+Space, log out and in, and run `setup.sh 1`
  again. Then run `sudo -k` and `ws macos setup` a second time.
- Passes: every line is `ok` both times, and the second run asks for no password and ends with the
  plan at 0. `ykman list` shows the YubiKey.
- Open: macOS 27's bottles. mise's tags end at macOS 26, so the bottles of `ykman`'s Python and of
  `wallpaper` must pour from another tag.
- A failure changes: the role that the status names, or the formula's pin. If `-E ws,apps` does not
  expand the set `ws`, setup's two runs. The plan may read 0 after the log out and differ after the
  app or the switch. Then the Dock or the input system wrote its own copy back, and desktop or
  keyboard restarts it after a run that changes it.

**2. Each preference has the type that its role writes, and a second status finds them in sync.**

- Where: after the log out of trial 1, run `prefs.sh 2`.
- Passes: every line is `ok`. Read the four `info` lines of the values in doubt.
- By hand: a screenshot goes to the clipboard and a recording to a file. Finder opens at the home
  folder in columns, Appearance stays Dark by day, and the beep and the interface are silent.
- A failure changes: [desktop](../roles/desktop/README.md)'s value type or domain. A key that the
  Dock or Finder rewrites on exit leaves the role, with a reason on its page.

**3. The layout types at the login window and after it.**

- Where: after the log out of trial 1, and again after a reboot that FileVault's screen unlocks, run
  `prefs.sh 3`. Type at the login window, then after the log in. Switch the input source with
  Command+Space, and run `prefs.sh 3` again.
- Passes: every line is `ok`, and setup's plan still exits 0.
- Open: whether macOS keeps both arrays as mise wrote them, or brings back the login window's ABC or
  dictation's input method into the user's sources. Then the plan exits 2 after each log in.
- A failure changes: [keyboard](../roles/keyboard/README.md)'s input sources. Its entries drop an
  array that macOS rewrites, or write the login window's sources too.

**4. Each hotkey holds.**

- Where: after a log in, run `prefs.sh 4`.
- Passes: every line is `ok`. By hand: Command+Space switches the input source, Option+Space opens
  Spotlight, Caps Lock acts as Control, and a hotkey that the role turns off answers nothing.
- Record: what Command+L opens, and whether Zed and Safari lose their own Command+L.
- A failure changes: keyboard's entries. A hotkey that macOS keeps on leaves the off list.

**5. The login items open once, the agents run, and no app adds an item of its own.**

- Where: start each app of `apps` once, and quit it. Log out and in, then run `setup.sh 5`.
- Passes: every line is `ok`. System Settings › General › Login Items shows the seven items, and
  Stats opens no setup window.
- Record: each app that added an item at its first start, and by which way. Where an `undeclared`
  row comes back after `ws macos setup` and the app's next start, the app adds it at each start.
- A failure changes: [apps](../roles/apps/README.md)'s `login_items`. An app that adds its item back
  has its own open-at-login turned off, or the role drops `exclusive`.

**6. macOS installs its security fixes alone, the App Store none, and the display stays on.**

- Where: run `prefs.sh 6`. Then find the key of Background Security Improvements. Save
  `defaults read` of each file of `/Library/Preferences`, and flip Automatically Install under
  System Settings › Privacy & Security › Background Security Improvements. Save it again, diff the
  two, and flip the switch back.
- Passes: every line is `ok`. System Settings › General › Software Update › Automatic Updates shows
  each switch as [updates](../roles/updates/README.md) sets it, "Install application updates" off.
  Before the flip, Background Security Improvements show Automatically Install on.
- Record: the key that the switch flips, or that none does, and whether the schedule's read, as
  the user, asked for a password.
- A failure changes: updates' units, its page and CI's case 63, where another key rules on
  macOS 27, or [power](../roles/power/README.md)'s for the display. A key that works for
  Background Security Improvements joins updates' units, which must set it on where the switch
  starts off.

**7. The wallpaper is Stone on a second Space and on a second screen.**

- Where: in a terminal of the login session, run `prefs.sh 7` on the first Space, on a second
  Space, and with a second screen. Run `ws macos setup --plan` over ssh once, and note its exit.
- Passes: every line is `ok` on each Space and with both screens.
- A failure changes: the wallpaper's unit of [desktop](../roles/desktop/README.md), or its page.

**8. Containers run under the firewall, and a torrent downloads.**

- Where: run `colima start`, `docker run --rm hello-world`, `docker compose version` and
  `docker buildx version`. Download a torrent in Transmission, then run `tools.sh 8 FILE`.
- Passes: every line is `ok`, and Transmission asks for no firewall exception.
- A failure changes: [docker](../roles/docker/README.md)'s config and formulae, or
  [firewall](../roles/firewall/README.md)'s page where block-all stops a reply.

**9. claude and gpg.**

- Where: run `tools.sh 9`, which prints claude's binary and its sum. Run `claude update`, then
  `tools.sh 9 SUM`. With a key of gpg's, run `echo x | gpg --clearsign`.
- Passes: every line is `ok`, and gpg asks for its passphrase in a window of `pinentry-mac`.
- A failure changes: the `claude-code` cask of [apps](../roles/apps/README.md), or devtools'
  `gpg-agent.conf`. Where claude's updater replaces the binary, the role says how to turn it off.

**10. A new shell loads the plugins, starship's prompt, fzf's and atuin's keys, and asks no
update.**

- Where: in a terminal opened after the first run, run `setup.sh 10`.
- Passes: every line is `ok`. In Terminal.app, a dropped ssh leaves the tab's modes reset. The
  prompt is starship's, with no box for a glyph: it names the Mac, and `false` shows `1`. In a Mac
  session's pane of Rex, `ctrl+t` pastes a file's path from fzf's list, and `alt+c` enters a
  directory from it. `vim **` then `tab` completes a path from fzf's list. `z` and a part of a
  directory's name, entered before, enters it. After `echo kept-10` and `echo ghp_10`, `ctrl+r`
  and `10` list `echo kept-10` alone, typing `echo g` suggests no `echo ghp_10`, and `up` walks
  zsh's history. `echo $EDITOR` prints `fresh` there and in Zed's terminal. `git commit` waits
  until Fresh quits, and `sudo crontab -e` opens Fresh with ws's theme. After it,
  `find ~/.local/state/fresh ~/Library/Application\ Support/fresh -type d -user root` prints
  nothing.
- A failure changes: [zsh](../roles/zsh/README.md)'s `zshrc` or its clones' pins,
  [the shells' config](../../internal/shellcfg/README.md), or
  [fresh](../roles/fresh/README.md)'s wrapper or config.

**11. seward's keys log in, sign and list, in a terminal of the login session.**

- Where: once setup has put the keys on GitHub ([the runbook](../runbook.md#github)) and root on
  each server holds them ([A new server](../../README.md#a-new-server)). Make a commit that
  `ws-sign` signs, and push it to a scratch branch. In the clone that holds it, run
  `keys.sh REPO SHA` as the user, in a terminal of the login session, where alone a key signs.
- Passes: every line is `ok`, with a login to each `host.NAME` of `/etc/ws/ssh_config`. By hand:
  log in to a server from Zed, sign a commit with the screen locked, and see that the agent answers
  after a reboot and a login.
- A failure goes to seward as an issue, or changes [ssh](../roles/ssh/README.md)'s units.
- `ws macos doctor`'s checks `agent` and `servers` are the list and the logins of this trial, with
  no signature.

### The trials of the VPN's client

They need the VPN's values in the shared secrets ([vpn](../roles/vpn/README.md#the-install)), the
Nano, and Tailscale logged in. A failure changes [vpn](../roles/vpn/README.md).

**12. `install` from the real secrets.**

- Where: run `ws macos vpn install`, approve the profile in System Settings, and count the touches,
  the PIN's asks and the approval's prompts. Then run `vpn.sh 12`.
- Passes: every line is `ok`. Five PINs and five touches, then your password and the one-time
  password at the approval, and no prompt of sudo. The two `info` lines name `ws.vpn` and
  `"ws VPN"`.
- A failure changes: the install, or `vpn.Present` where an `info` line is empty.
- Then, with `WS_VPN: false` in `/etc/ws/values.yml`: run `ws macos vpn uninstall` and
  `ws macos vpn install`, which must refuse before the Nano's first touch, then `vpn.sh 12 off`.
  Every line is `ok`. Drop the line again.

**13. The switch beside Tailscale.**

- Where: run `ws macos vpn on`, then `vpn.sh 13 on DOMAIN`, DOMAIN one of `WS_VPN_DOMAINS`.
  Ping `WS_VPN_DNS`, and run `ssh ws true`. Run `ws macos vpn off` and
  `vpn.sh 13 off DOMAIN`.
- Passes: every line is `ok`, the ping answers, and ssh reaches the server over the tailnet while
  the VPN is on.
- A failure changes: the switch, or the profile's DNS and routes.

**14. Setup's run while on changes nothing.**

- Where: with the VPN on, run `sudo -k` and `ws macos setup` in one terminal, then `vpn.sh 14`.
- Passes: every line is `ok`, and the run asked no password.
- A failure changes: setup's units.

### The trials of Rex

No script reads them: each is by hand, in the app and on a guest, NAME below: `SERVER` for `main`,
`GUEST.SERVER` for another. They need
[the runbook's steps for Rex](../runbook.md#rex), a guest whose Rex server runs as root, and
`ssh NAME` that logs in through its host. A failure changes [rex](../roles/rex/README.md)'s page,
the runbook or [ssh](../roles/ssh/README.md)'s Host block.

**15. The app reaches a guest by ws's Host block and seward's key.**

- Where: run `ssh -G NAME`, and read its `proxyjump`, `identityagent` and `identityfile` lines. In
  Rex, open a tab on `ssh://NAME`, and run `hostname` and `rex ls` there.
- Checks: `proxyjump` names the guest's host, `host.SERVER`, and the others `~/.ssh/seward.sock`
  and `~/.ssh/ws-auth.pub`.
- Passes: the tab opens with no password asked, `hostname` prints the guest's, and `rex ls` lists
  its session.
- Record: Rex's message, and the last lines of `ssh -v NAME true`, where the tab fails.

**16. A session is there again after the Mac sleeps.**

- Where: in a tab on NAME, run `while :; do date; sleep 5; done`, and note the session's ID by
  `rex ls` in a second tab. Put the Mac to sleep for ten minutes, then wake it and log in.
- Passes: the tab shows the same session again with no step by hand, `rex ls` lists the same ID,
  and each date is at most 6 s past the one above.
- Record: how long the tab took to come back, and any click it needed.

**17. A blocked claude notifies.**

- Where: after the runbook's claude login, start `claude` on NAME in a scratch directory, and ask
  for a step that waits on a permission prompt. Switch to another app before the prompt shows.
- Passes: Rex marks the tab as blocked, and its notification comes within a few seconds. A click on
  it opens the tab.
- Record: whether the mark showed without a notification, and System Settings › Notifications ›
  Rex.

### The trial in Rex's pane

Fresh and lazygit write to Rex's pane with nothing of ws's between. It needs a clone on NAME with
two branches, and a clone on the Mac with two branches and a remote on GitHub.

**18. Fresh's keys, lazygit's title and a copy reach the Mac through Rex's pane, and the Mac's own
lazygit works alike.**

- Where: in a tab on NAME, in the clone, run `fresh FILE`, type a word, then press ctrl+z and
  ctrl+shift+z. Press a Cmd key that no menu of the app lists, as cmd+j. Quit Fresh and run
  `lazygit`. Check the other branch out, copy a commit's hash from the commits panel, and quit.
  Run `pbpaste` in Terminal.app. Then run `lazygit` in a tab of the Mac itself, in the Mac's
  clone. Check the other branch out, press `e` on a file and quit Fresh, copy a hash, and press `o`
  on a branch to open its pull request.
- Checks: ctrl+shift+z redoes what ctrl+z undid, and the Cmd key leaves Fresh unchanged. The pane's
  title reads `REPOSITORY: BRANCH` while lazygit runs, follows the checkout within a second, and is
  the shell's again after lazygit quits. `pbpaste` prints the hash. On the Mac, the title follows
  as on NAME, `e` opens the file in Fresh, `pbpaste` prints the hash, and the browser opens the
  pull request's page.
- Passes: each of the eight holds with no setting changed by hand.
- Record: the app's version, `rex version` on NAME, and what `od -c` in the pane prints for a key
  that fails.
- A failure changes: [Fresh's keys](../../ubuntu/roles/fresh/README.md#the-keys), where Rex passes
  no kitty's keys or passes a Cmd key. [lazygit](../../ubuntu/roles/lazygit/README.md)'s wrapper,
  where the pane shows no OSC 2, or its config, where the app drops OSC 52. On the Mac,
  [lazygit on the Mac](../roles/lazygit/README.md), where `lsof` names no directory or a link
  stays unopened.

### The trial of sudo

It needs the Mac's Touch ID, with the lid open. A failure changes [sudo](../roles/sudo/README.md).

**19. A fingerprint answers sudo in Terminal.app.**

- Where: at the Mac, run `sudo.sh`. Then in Terminal.app, run `sudo -k`, then `sudo true`. Do the
  same in a Mac pane of Rex.
- Passes: both checks are `ok`, and Touch ID asks for a finger in Terminal.app, which answers sudo.
  In Rex, either a finger or the password answers: both pass.
- Record: which of the two answered in Rex. sudo's page says that Rex may ask for the password:
  where a finger answered, the page says so in its place.

## Limits

- The scripts run nothing in CI. [checks-test.sh](checks-test.sh) tries their functions in `test`,
  against stand-ins for the tools and on the real roles' files.
- mise reads the login items by `LSSharedFileList` alone. The records' format is macOS's, so where
  every count of trial 5 is 0, read `sudo sfltool dumpbtm` first: the match is the script's.
- The wallpaper's check fails outside the login session, as over ssh, so the plan exits 2 there.

## See also

- [The server's checks](../../ubuntu/checks/README.md).
