# The Mac's checks on a clean macOS 27

GitHub's runner is macOS 26.7.2. It drops the `apps` role and the wallpaper's unit, has no display,
and never logs out. So what no doc settles is tried on the Mac itself, reset to a clean macOS 27, in
one sitting, once every sub-issue of #1533 is on `main`. These are the seventeen trials: the ten of
#1578, the eleventh of #1712, and six of ikeward's switch, issue 1753, which only a Mac with a
server's profile runs. None has run: the build had no Mac, and trial 11 waits for the releases of ws
and seward. A failure changes the role that its trial names, never the trial. A trial that fails
becomes an issue of its own.
The scripts run nothing in CI, but [checks-test.sh](checks-test.sh) tries their functions in `lint`,
against stand-ins for the tools and on the real roles' files. It sources prefs.sh's cases from
[prefs-test.sh](prefs-test.sh) and ikeward.sh's from [ikeward-test.sh](ikeward-test.sh).

## The scripts

Each prints a line a check: `ok`, `FAIL` with what it saw, `info` with a value to read, or `wait`
for a check that needs a value or a step by hand first. It exits 1 where any fails. A script only
reads. The first run, the second and each step by hand are the person's, as the page says.

| Script | Runs | Trials |
| --- | --- | --- |
| [setup.sh](setup.sh) `[CHECK...]` | As the user. `sudo` reads the login items. | 1, 5, 10. |
| [prefs.sh](prefs.sh) `[CHECK...]` | As the user. | 2, 3, 4, 6, 7. |
| [tools.sh](tools.sh) `8 [FILE]`, `9 [SHA256]` | As the user. | 8, 9. |
| [keys.sh](keys.sh) `[REPO SHA]` | As the user, in a terminal of the login session, in the clone. | 11. |
| [ikeward.sh](ikeward.sh) `TRIAL [ARG...]` | As the user. `sudo` reads ikeward's state. | 11 to 16. |
| [lib.sh](lib.sh) | Sourced by the four. | Setup's plan and status, the roles' apps and hotkeys. |
| [ikeward-routes.sh](ikeward-routes.sh) | Sourced by ikeward.sh. | The routes and the yield it reads. |

`WS_TREE` names ws's tree, `/opt/ws` by default. The scripts read the Dock's apps, the login items,
the formulae and the hotkeys from its roles' files, so a change of a role reaches them.

## Before the trials

1. Reset the Mac to a clean macOS 27. Sign in with an Apple account and let macOS finish its first
   boot. Make no change of the settings that the trials read.
2. Run the runbook's steps up to the bootstrap, as [the runbook](../runbook.md) says, with the
   values of the Mac's servers. Give sudo the user's password where it asks.
3. Take a Mac with a display, a second display and a YubiKey for trials 1 and 7.
4. Note the time, the Mac's model and `sw_vers`, to put beside a failure.

## What the runner proved

The runner is macOS 26.7.2 on arm64. Trial runs of the client job on scratch branches ran the
first run twice, with `--plan` at 0 after the first and no sudo in the second (cases 28 and 96).
The client job reads back the hotkeys (81), desktop's preferences (82), devtools (83), docker's
config (84), the zsh clones and the hook (87) and power's units (88). The runner holds no login
item and no display, so the wallpaper and the apps are proved on the Mac alone. A trial below
names what the runner leaves open. For trial 11 the client job reads `ssh -G ws`, seward's socket
and `git verify-commit` on software keys, as a VM has no Secure Enclave. It logs in nowhere, so the
enclave's keys, a login and GitHub's reading of a commit are proved on the Mac alone.

## The trials

Run them in this order. Trials 1 and 2 first, as a first run puts every later trial's state in place.
Trials 11 to 16 come after the ten, and trial 15 before the rest of them: its install is theirs.

**1. The first run installs everything, and the Mac then converges.**

- Where: the Mac. Run `ws macos setup` as the user, on a terminal, and answer no prompt: it passes
  `--yes`. After the first run's end, open no app. Reboot as logi-options+ asks, log in, log out and
  in once more, as the runbook says, and run `setup.sh 1`. Then open an app outside the Dock, switch
  the input source with Command+Space, log out and in, and run `setup.sh 1` again. Then `sudo -k`
  and run `ws macos setup` a second time.
- It checks: setup's plan exits 0 in both envs. mise's status finds nothing missing. Each formula
  stands in `/opt/homebrew/opt`, each app of the Dock and the login items is installed, and the
  Dock holds its nine apps in order. A login shell's `go` is mise's Go 1.27.3, asked from the home
  directory. `ykman` runs, and docker's command line and plugins answer.
- Passes: every line is `ok` both times, and the second run asks for no password and ends with the
  plan at 0.
- By hand: a shell that was open before the first run finds no `go` or `rg` until its user logs in
  again. `ykman list` shows the YubiKey. logi-options+ asks for sudo and a reboot, which is a
  prompt of its installer. The apps are `Telegram Desktop.app` and `Yandex Telemost.app`, as the
  casks name them. `/Applications/Safari.app` exists.
- Open on the runner: macOS 27's bottles. mise's tags end at macOS 26, so a formula takes Tahoe's
  bottle, and Homebrew's API lists `arm64_golden_gate` too. The bottles of `ykman`'s `python@3.15` and
  of `wallpaper` must pour.
- A failure changes: the role named by status, or the formula's pin in its `mise.macos.toml`. If
  `-E ws,apps` does not expand the set `ws` as the server's `-E ws,secrets` does, setup's two runs
  ([setup.go](../cli/setup.go)). If `/usr/local/go` fails as the user, devtools. Where the plan
  reads 0 after the log out and differs after the app or the switch, the running Dock or the input
  system wrote its own copy back. Then desktop or keyboard restarts it after a run that changes it.

**2. Each preference has the type that its role writes, and a second status finds them in sync.**

- Where: the Mac, after the log out of trial 1. `prefs.sh 2`.
- It checks: `defaults read-type` and the value of 30 preferences of desktop and keyboard, the
  screen saver's delay of the current host, and mise's status.
- Passes: every line is `ok`. The four in doubt print an `info` line each: the beep's
  `com.apple.sound.uiaudio.enabled` in `NSGlobalDomain`, `target-screenshot`, `target-screenrecording`
  and `NSGlassTintAmount`.
- By hand: a screenshot goes to the clipboard and a recording to a file. The glass tint shows after
  a log in. `NewWindowTarget` `PfHm` opens Finder at the home folder with no `NewWindowTargetPath`.
  Appearance stays Dark by day, with its Auto key false. The Dock's size is 74 and Finder lists in
  columns. The beep is silent and the interface sounds are off.
- A failure changes: [desktop](../roles/desktop/README.md)'s `mise.macos.toml`: a key's value
  type, or its domain, where macOS reads another. A key that the Dock or Finder rewrites on exit goes
  out of the role with a reason on its page.

**3. The layout types at the login window and after it.**

- Where: the Mac, after the log out of trial 1, and again after a reboot that FileVault's screen
  unlocks. `prefs.sh 3` each time.
- It checks: the files of `/Library/Keyboard Layouts/ws.bundle` are root's at 644
  and equal the role's, and the bundle holds no other. `com.apple.inputsources` lists `ENG`,
  -20611, and `RUS`, -21268, as integers and strings. `com.apple.HIToolbox` lists four sources, the
  layout's two by their IDs first.
  The input source in use is one of the layout's two. Setup's plan exits 0.
- Passes: every line is `ok`. By hand, type at the login window, then after the log in. Switch
  the input source with Command+Space, and run `prefs.sh 3` again. The plan must still exit 0.
- Open: whether macOS keeps both arrays as mise wrote them after a log in and a switch, or adds
  a source back to `com.apple.HIToolbox`. The login window and FileVault's screen type with the
  system's source: ABC from Setup Assistant, in root's
  `/Library/Preferences/com.apple.HIToolbox.plist`. Neither ws nor mise writes that file. Where
  ABC, or dictation's input method, comes back into the user's array after a log out or the
  unlock, the plan exits 2 after each log in. The role takes `InputSourceKind` of
  `com.apple.PressAndHold` to be `Non Keyboard Input Method`: read what macOS writes. `prefs.sh 3`
  prints the input source in use, and the user's sources and the login window's.
- A failure changes: [keyboard](../roles/keyboard/README.md)'s input sources. If macOS rewrites an
  array of `com.apple.HIToolbox` or `com.apple.inputsources`, the role drops that key from its
  entries, and the runbook names the sources by hand. Where the source that comes back is the login
  window's, the role writes that file's sources too, or keeps ABC in its array.

**4. Each hotkey holds.**

- Where: the Mac, after a log in. `prefs.sh 4`.
- It checks: each hotkey that keyboard's file turns on, 61, 64 and 160, is on at the file's keys,
  with `enabled` a boolean. Caps Lock maps to Control, and each of the file's 63 off IDs reads
  `enabled` false.
  It prints the off IDs that macOS lacked, which mise made.
- Passes: every line is `ok`. By hand, Command+Space switches the input source, Option+Space opens
  Spotlight, and Caps Lock acts as Control.
- By hand, note: what Command+L opens, and whether Zed and Safari lose their own Command+L.
  Press the keys of one hotkey that the role turns off, and see that nothing answers.
- Open: that a log in applies the hotkeys and Caps Lock with no `activateSettings`, and that 34 and
  98 stay as macOS has them. A dictionary with a key more than `enabled` and `value` in 61, 64 or
  160 would leave the status different for good: `prefs.sh 2` shows it.
- A failure changes: keyboard's entries. A hotkey that macOS keeps on goes out of the off list.

**5. The login items open once, the agents run, and no app adds an item of its own.**

- Where: the Mac. Start each app that a cask of `apps` installs once, and quit it. Log out and in,
  then run `setup.sh 5`.
- It checks: `sudo sfltool dumpbtm` holds one login item for each of the seven apps, whose URL is
  the app's path whole. mise's status finds each of the seven `set`, and no item `undeclared`.
  seward's agent, Logi's, Rectangle Pro and Stats run. It prints the dump's login items that the
  role does not name.
- Passes: every line is `ok`. By hand, System Settings, General, Login Items shows the seven items.
  An app's own item of the shared list, `LSSharedFileList`, is gone: `exclusive` removed it. An item
  that an app registered by `SMAppService` stays, as [apps](../roles/apps/README.md) says: note it
  from the `info` line. Stats opens no setup window, and shows in one item of the menu bar the CPU
  and the memory as bar charts and the network's speed.
- Record: each cask whose app added an item at its first start, and by which of the two. An
  `undeclared` row names an item of the shared list. Run `ws macos setup`, start that app again,
  and run `setup.sh 5`. Where the row comes back, the app adds it at each start, and setup's plan
  never reads 0.
- mise reads `LSSharedFileList` alone. The records' format is macOS's, so where every count is 0,
  read the dump first: the match is the script's.
- A failure changes: [apps](../roles/apps/README.md)'s `login_items`. An app that adds its item
  back at each start has its own open-at-login turned off, or the role drops `exclusive`.

**6. Updates are off, and the display stays on.**

- Where: the Mac. `prefs.sh 6`.
- It checks: `pmset -g custom` shows `displaysleep 0` under AC Power, and the App Store's
  `AutoUpdate` is 0. It prints the keys of `com.apple.SoftwareUpdate` and `com.apple.commerce`.
- Passes: both lines are `ok`. By hand, System Settings, General, Software Update, Automatic
  Updates shows "Install application updates" off.
- A failure changes: [power](../roles/power/README.md). Apple marks `AutomaticallyInstallAppUpdates`
  removed on macOS 27. Where another key rules, change power's check and command, the page's "macOS
  27" part and case 88 of CI. `pmset -c displaysleep 0` and the check's awk read macOS 27's text.

**7. The wallpaper is Stone on a second Space and on a second screen.**

- Where: the Mac, in a terminal of the user's login session, which the wallpaper's unit needs.
  `prefs.sh 7`, on the first Space, on a second Space, and with a second screen.
- It checks: `wallpaper get` prints a line a screen, each Stone.
- Passes: every line is `ok` on each Space and with both screens. `wallpaper set` shows Stone by
  eye, after the first run.
- Open: the unit sets Stone on the current Space alone. A second Space and a screen that joins
  later may keep macOS's picture. Then the unit sets it again for each, or the page says so.
  Outside the login session, as over ssh, `wallpaper get` prints no screen and the unit's check
  fails, so the plan exits 2 there. Run `ws macos setup --plan` over ssh once, and note its exit.
- A failure changes: the `state/wallpaper` unit of [desktop](../roles/desktop/README.md).

**8. Containers run under the firewall, and a torrent downloads.**

- Where: the Mac. Run `colima start`, then `docker run --rm hello-world`, then
  `docker compose version` and `docker buildx version`. Download a torrent in Transmission.
  `tools.sh 8 PATH_OF_THE_FILE` reads the state.
- It checks: the firewall blocks all incoming, colima runs, docker reaches its engine, the image
  that the run pulled is there, and the torrent's file holds data.
- Passes: every line is `ok`. The run pulls through the Keychain, by `osxkeychain`, and the
  plugins are found by `config.json`. Transmission asks for no firewall exception: replies pass block-all.
- A failure changes: [docker](../roles/docker/README.md)'s `config.json` and formulae, or
  [firewall](../roles/firewall/README.md)'s page where block-all stops a reply.

**9. claude and gpg.**

- Where: the Mac. `tools.sh 9`, which prints claude's binary and its sum. Run `claude update`, then
  `tools.sh 9 SUM`, SUM being the sum from before. For gpg, with a key, `echo x | gpg --clearsign`.
- It checks: `claude` runs, resolves into a Caskroom, and keeps its sum. `gpg-agent.conf` names
  `pinentry-mac`, which is executable, and gpg's agent answers.
- Passes: every line is `ok`. By hand, gpg asks for its passphrase in a window of `pinentry-mac`,
  and `claude` links into `/opt/homebrew/bin`.
- A failure changes: [apps](../roles/apps/README.md)'s `claude-code` cask, or devtools'
  `gpg-agent.conf`. If claude's updater replaces the binary, the role says how to turn it off.

**10. A new shell loads the three plugins, and oh-my-zsh asks no update.**

- Where: the Mac. `setup.sh 10`, in a terminal that opened after the first run.
- It checks: `plugins` is git, zsh-autosuggestions and zsh-syntax-highlighting, both plugins' own
  functions exist, and oh-my-zsh's update is `disabled`. The shell prints neither compfix's warning
  of insecure directories nor the update's prompt, as oh-my-zsh's pinned commit words them.
- Passes: every line is `ok`. By hand, in Ghostty, drop an ssh and see that the tab resets the
  terminal's modes. The hook runs first of `precmd`.
- A failure changes: [zsh](../roles/zsh/README.md)'s `zshrc` or its clones' pins.

**11. seward's keys log in, sign and list, in a terminal of the login session.**

- Where: the Mac, once ws and seward are released and the first run is done. The login and GitHub
  checks also need the keys on GitHub ([the runbook](../runbook.md#github)), root on ws to have
  imported them ([the server's runbook](../../ubuntu/runbook.md#the-steps-by-hand)), and the tunnel
  up ([The tunnel](../runbook.md#the-tunnel)). Make a commit by hand that `ws-sign` signs, and push
  it to a scratch branch. Run `keys.sh REPO SHA` as the user in a terminal of the login session,
  where alone a key signs. Run it inside the clone that holds the commit, as git refuses root's
  `/opt/ws`. `keys.sh` alone reads all but the commit.
- It checks: `seward list` exits 0, so every key file loads, and its fourth column is `enclave` for
  `ws-auth` and `ws-sign`. `ssh-add -L` through `~/.ssh/seward.sock` lists the key of each `.pub`,
  and `ssh -o BatchMode=yes ws true` logs in with no prompt. With `REPO SHA`, `git verify-commit`
  passes and `gh api repos/REPO/commits/SHA` reads the commit as verified. Without them, a `wait`
  line.
- Passes: every line is `ok`. By hand, log in to ws from Zed, sign a commit with the screen locked,
  and see that the agent answers after a reboot and a login.
- A failure goes to seward as an issue, or changes [ssh](../roles/ssh/README.md)'s units, as the
  keys' units are there.

## ikeward's switch

Trials 11 to 16 need the release of ikeward that setup's pin names. They need a server whose
secrets hold [the VPN's keys](../values/README.md#the-vpns-keys), the Nano, an up tunnel and the
network that it reaches. NETWORK below is one of that server's `WS_IKEWARD_FLOORS` and of its
`WS_TUNNEL_NETWORKS`, as `10.0.0.0/16`.
[ikeward's own trials](https://github.com/zadykian/ikeward/issues/51) are apart. A trial of the six
that fails ends in
[the role's page](../roles/ikeward/README.md) or [the tunnel's](../roles/tunnel/README.md).

**11. The switch moves the networks, and none goes in clear.**

- Where: the Mac, and `ping NETWORK's host` in a loop in a second terminal. Run `ikeward.sh 11
  daemon NETWORK...`. Start `sudo tcpdump -i IFACE -w /tmp/uplink.pcap`, IFACE the uplink that
  `route -n get default` names. Run `ws macos ikeward on --force`, as the guard refuses an up
  tunnel (trial 12), and, after a minute, `ikeward.sh 11 on NETWORK...`. Then run `ws macos
  ikeward off`, stop the capture, and run `ikeward.sh 11 daemon NETWORK...` and `ikeward.sh 11 clear
  /tmp/uplink.pcap NETWORK...`. Remove the capture.
- It checks: before `on`, ikeward is off, no yield stands and a daemon's utun carries each network.
  While on, status exits 1, and its one warning is the guard's: the tunnel stays up, so the server
  answers by a path. The yield names each network, and its own route is a reject, its floor. A utun
  that no daemon owns carries it over the floor, by the grant or its halves. After `off`, a daemon
  carries them again. What carries a network is what carries its first host, as `10.0.0.1`. The
  capture holds packets, and none goes to a network: an encrypted packet goes to the server.
- Passes: every line is `ok`. By hand, the pings never stop for more than a few seconds.
- Record: the packets in clear, where the count is not 0, and the step that sent them. [The
  tunnel's yield](../roles/tunnel/README.md#a-yield) leaves one step in clear, between a network's
  delete and its reject. The script fails on any packet: one a network is that gap, more says that
  the reject did not hold.
- A failure changes: [tunnel](../roles/tunnel/README.md)'s yield or [ikeward](../roles/ikeward/README.md)'s order.

**12. One certificate behind the server's router.**

- Where: the Mac and the real server, the tunnel up, and the server behind its router with the VPN
  profile's certificate. `ikeward.sh 12`, then `ws macos ikeward on`, then `on --force`.
- It checks: a daemon has a tier other than `none`, and `ws macos ikeward status` prints a guard
  that refuses. It prints the daemons' tiers and the status.
- Passes: every line is `ok`, `on` refuses and names the certificate, and `on --force` passes.
- By hand, note: what the server's `ikeward status`, `wg` and `journalctl -u strongswan.service`
  show, and what the Mac's pings do, after `--force`. The two take turns on one address. Then `ws
  macos ikeward off`.
- A failure changes: the guard of [ikeward](../roles/ikeward/README.md#the-guard).

**13. The server comes back while on.**

- Where: the Mac, on, started while the server's tunnel was down. Bring the server back, wait for
  a path, and run `ikeward.sh 13`. Take it down again, and run `ikeward.sh 13 down`.
- It checks: `status` exits 1 with a `warning:` that names `off`. Then, once the daemon's tier reads
  `none`, it exits 0 with none. The script waits up to 120 s for that tier, which outlives the
  server by about 45 s.
- Passes: every line is `ok`. Record what the Mac's pings to NETWORK do between: the page says
  that its VPN goes silent, and that `status` is the one way to learn it.
- A failure changes: the status of [ikeward](../roles/ikeward/README.md#the-status).

**14. A reboot while on.**

- Where: the Mac, on. Reboot, log in without a run of setup, and run `ikeward.sh 14 booted
  NETWORK...`. Run `ws macos ikeward off` and `ikeward.sh 14 off`.
- It checks: ikeward is not on, the yield file is gone and a daemon carries each network. Status
  exits 1 where the names' files of ikeward stand, which a reboot leaves, and it prints them. After
  `off`, status exits 5 and none stands.
- Passes: every line is `ok`. By hand, `scutil --dns` lists no resolver for ikeward's domains.
- A failure changes: ikeward's `off` or the tunnel's yield file, which `/var/run` should clear.

**15. `install` from the real secrets.**

- Where: the Mac, with a YubiKey for the Nano. Run `ws macos ikeward install`, and count the
  touches and the PIN's asks. Then `ikeward.sh 15`.
- It checks: `/var/run` holds no `ws-ikeward`, `.p12` or `.sswan`. `/etc/ikeward` is root's, and
  ikeward is installed and off. It prints what the directory holds.
- Passes: every line is `ok`. By hand, three PINs and three touches, one of each a read, no prompt
  of sudo beside the keys, and `sudo /usr/local/sbin/ikeward status` exits 5.
- A failure changes: [the install](../roles/ikeward/README.md#the-install).

**16. Setup's run while on changes nothing.**

- Where: the Mac, on by `ws macos ikeward on --force` with the tunnel up, as in trial 11. Run
  `sudo -k` and `ws macos setup`, in one terminal, then `ikeward.sh 16`.
- It checks: ikeward is on, and status exits 1 with the guard's warning alone, as in trial 11. The
  yield stands. Setup's plan exits 0, mise finds nothing missing, and sudo asks for a password: the
  run called none.
- Passes: every line is `ok`, and the run asked no password.
- A failure changes: [the unit](../roles/ikeward/README.md#the-unit) of the copy.
