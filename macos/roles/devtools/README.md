# devtools on the Mac

The `devtools` role puts Go, Node, gpg, the YubiKey's command line and the command-line tools on
the Mac, by [`mise.macos.toml`](mise.macos.toml) and its `mise.toml`, as the server's
[devtools](../../../ubuntu/roles/devtools/README.md) does on Linux. It installs gpg's pinentry and a
guest's language servers too.

## Use

- Go, Node, gopls and the github servers are a guest's too, pinned once in
  [`tools.toml`](../../../internal/devtools/tools.toml), this role's `mise.toml`. `make pins`
  bumps it and writes the locks ([The pins](../../../.tools/README.md#the-pins)). By hand, lock
  each side that loads it ([The tools](../../../ubuntu/roles/devtools/README.md#the-tools)). The
  links of Go and Node read the version by `tool`.
- To upgrade the formulae, run `ws macos upgrade`
  ([the runbook](../../runbook.md#what-stays-by-hand)), as mise never upgrades one by itself.
- Make gpg's keys and the YubiKey's by hand.

### The formulae

mise installs the formulae by its `brew` manager, which needs no Homebrew. It pours Homebrew's
bottles, and checks each against the SHA-256 that Homebrew's API gives at run time. A formula takes
the latest alone, as Homebrew keeps the current bottle only. So the formulae are outside the
SHA-256 rule of the pinned downloads.

`fd`, `ripgrep` and `tokei` stay formulae. A tool of mise's is on no `PATH` on the Mac, and each
would take a link of ws's. `tokei` has no build to lock either: mise's registry builds it by cargo.

### The language servers

The Mac runs a guest's language servers, pinned once for both sides, so that Fresh's one config
meets the same servers on both sides. gopls, `postgres-language-server` and
`docker-language-server` are tools of mise's, locked, and on no `PATH`. An editor names each by its
path, which `mise -C /opt/ws/macos which NAME` prints. Zed's extensions still fetch their own.

The npm servers come from a guest's lock, in [langservers](../../../internal/langservers/README.md),
under the Node that `tools.toml` pins: `vscode-html-language-server`, `docker-langserver`, the
ansible server and `sql-formatter`, in `~/.local/lib/language-servers`. The unit runs `npm ci` as
the user, by `mise exec`, where the stamp of the two files' sums fails its check. Each server
starts by `env node`, so `/usr/local/bin/node` links to mise's Node: `/etc/paths` names
`/usr/local/bin` for a login shell.

### The PATH

A login shell finds the formulae, the casks' commands, such as Zed's, and Go by a file in
`/etc/paths.d`, where Homebrew is not set up.

jq is Apple's `/usr/bin/jq`, which macOS ships from version 15, and no formula. A login shell reads
`/etc/paths` before `/etc/paths.d`, so `/usr/bin` comes before `/opt/homebrew/bin`, and a shell
would never run the formula's.

### gpg's agent

gpg's agent serves the YubiKey's OpenPGP keys to ssh, on `~/.gnupg/S.gpg-agent.ssh`
([ssh](../ssh/README.md)). A LaunchAgent starts it at your login by `gpgconf --launch gpg-agent`.
To start a dead one by hand, run that command.

Each setup writes `gpg-agent.conf` and `scdaemon.conf` in `~/.gnupg`, and keeps a file of your own
there as `NAME.PID.TIME~`. A change to one of them, or a new gnupg, starts the agent again at the
next setup: the card then asks for its PIN once more. `ws macos upgrade` pours a new gnupg, so run
`ws macos setup` after it.

gpg-agent runs its scdaemon, which talks to the card, by `/etc/ws/scdaemon`. The script keeps the
prompts for the PIN in English, as pinward matches them.

### The PIN's prompt

gpg's agent asks for the card's PIN through [pinward](https://github.com/zadykian/pinward), which
shows each prompt in a dialog of its own. It can keep the PIN, so that Touch ID gives it at the next
prompt. mise installs pinward by its `github` backend, checked against the lock. A unit copies it to
`/usr/local/bin/pinward`, root's, as mise's directory names the version and is the user's to write.
The agent starts that path at each prompt, so a new pinward needs no new agent.

- The dialog's checkbox, "Keep this PIN on this Mac", is off at first. With it on, pinward seals the
  PIN that you type to a key of this Mac's Secure Enclave.
- The system's sheet then stands in the dialog's place: Touch ID, an Apple Watch or the Mac's login
  password releases the PIN. One cancel ends the request, and the login or the commit fails.
- A dialog or a sheet that nobody answers closes after 60 s, and the login or the commit fails. The
  first typed character stops a dialog's clock. One left half typed holds up each later login and
  commit.
- `pinward forget` deletes each stored PIN. Run it before you change the card's PIN, by gpg on this
  Mac too, or where the dialog says that the stored PIN does not open.
- A stored PIN that the card refuses costs one of its three tries, and that login or commit fails.
  The next prompt deletes it and asks you to type.
- No dialog tells of the touch that follows: the YubiKey's own light says that it waits.
- The secrets' age plugin asks for its PIV PIN itself, and not through gpg's agent. So that PIN is
  typed each time ([The secrets on the Mac](../secrets/README.md)).

## Limits

- A shell open before the first run finds none of the tools until it logs in again.
- Any program of yours can ask gpg's agent for the stored PIN, and gets it after one Touch ID. The
  sheet names the card's serial number and the process that asked, which guards nothing, as a program
  can name another. Give your finger only where you started a login or a commit.
- pinward needs macOS 26 or later, and setup does not check it.
- ws sets no other pinentry, and each setup writes `gpg-agent.conf` anew. Where pinward fails, the
  YubiKey neither logs in nor signs until its next release. The iPad's key and a host's console are
  the ways in until then.
- A login by a stored PIN is untried, as CI's Mac has no Secure Enclave and no card. Three trials on
  the Mac prove it: by Touch ID, by the password with the lid closed, and after a wrong stored PIN.
- Run setup at the Mac's screen. An agent that an ssh session into the Mac started shows no dialog,
  so each prompt fails, one at the screen too. `gpgconf --kill gpg-agent` ends it, and the next
  `ssh host.NAME` at the screen starts another.
- Leave `enable-ssh-support` out of `gpg-agent.conf`, and the card's key out of `sshcontrol`. The
  agent opens ssh's socket without the first, and asks for an absent card with the second.
- Leave `pcsc-shared` out of `scdaemon.conf`, as scdaemon then forgets the PIN after each use.
- A first run pours about 30 bottles, as `gnupg` brings its dependencies.
