# Checks

In a stack, CI runs `server`, `host`, `client` and `client-cld`, its longest jobs, on
the top pull request alone, as it holds every change below it, and only where the stack rests on
`main`. `install` and `signoz` run on each pull request of such a stack, and `lint` on every pull
request. So a pull request onto another branch, such as an integration branch, takes `lint` alone
of the seven: that branch's pull request to `main` runs the rest.
A stack opens as drafts, as a pull request opens before its link, and only a later event
names the stack. So the longest four skip a draft's `opened` run and start on `ready_for_review`,
which `lint` skips. `install` and `signoz` start there too above a stack's bottom, and skip it
where they ran as the pull request opened. A newer push to a pull request cancels the runs of
the push before it.
The checks of `server`, `client-cld` and a Mac's servers have pages: [server](server.md),
[client-cld](client-cld.md) and [client-servers](client-servers.md). So have [the gates](../../.tools/README.md).

## The warnings check

[warnings-check.sh](../warnings-check.sh) fails where a bootstrap or a plan of `server`
prints a warning, the secrets task's runs and plans too. It reads a
run's log, or runs the command and shows its output as it runs. A warning is a line that says
warn, hint, notice, deprecated, error, cannot, unable, could not or ignoring, as a word alone, or
starts as apt's `W:` and `E:` do. mise's colors don't hide one. The check names each line it
finds and exits 1. A plan's exit 2, its answer, turns to 1 as well, but a command that fails
keeps its own exit code.

It allows no line. Its test, [warnings-check-test.sh](../warnings-check-test.sh), runs in
`lint`, as the `checks` gate of `make lint`, on a log with warnings and on one without.

`lint` tries the scripts of [the Mac's checks](../../macos/checks/README.md) too, by
[checks-test.sh](../../macos/checks/checks-test.sh), against stand-ins for the Mac's tools. The
scripts themselves run on a clean macOS 27 alone, which no runner is.

## The host job

`host` is `server` for the host: it runs `ws ubuntu host setup` on the tree twice, on a booted
`ubuntu-26.04` runner, and then the cases of [host-checks.sh](../host-checks.sh). The plan must exit
2 before the first run and 0 after each, and no run or plan may print a warning. The runner's board
is no fans' board, so no `ws-fans` service, config or driver may be there. apport must be masked,
and a crash must leave no core, on the host and in the guest below. zram must be the one swap. ufw
must be on, with
incoming denied, outgoing allowed, SSH in and Docker's rules for its resolver and the collector.
apt must reboot the host after an upgrade that asks for it.
sshd must take keys alone, and a second key of root's must fail the plan at the lockout guard, as
`WS_SECURITY_MAC_KEY` names the first. A container must resolve a name through the bridge and send
OTLP to the collector ([otlp-checks.sh](../otlp-checks.sh)). Incus's pool is a sparse file on a loop device,
which `WS_INCUS_POOL_SOURCE` names. After the two runs the job checks the pool, the bridge, its
ACLs, the profile, the image and the table of sources. Then it declares one guest, `ci`, and runs
setup a third time. The guest's own setup runs the build of the tree, which names no release. So the
run must fail there. By then the guest runs, with its NIC's port, its address in the table of
sources and its quota reserved in the pool. It has no `/dev/incus`, and its cloud-init is done. It
holds the first id, 900001, as which its proxy to SigNoz runs, and an empty OTLP export from it
reaches the host's SigNoz through its socket. Its
directory of sockets on the host is `0710`, with that id as its group. The guests unit sets a
changed mode back, and a socket in it admits that id and refuses another. The image made the guest's
three directories of sockets under `/var/lib/ws`. So the plan with a guest stays due on a runner:
[the real machine's checks](../../ubuntu/checks/README.md) run it with a release. It sets the runner
up as `server` does, in [server](server.md), and runs it as [bootstrap.sh](../bootstrap.sh) does
with `WS_SIDE=host`.

The job fails a pull request, and `release.yml`'s call too: the build, each run of the setup, each
plan and each `must` case count. A mirror's 503 fails the job as well, and the run is rerun. A
`try` case of [case-checks.sh](../case-checks.sh) prints a warning where it fails, and the job goes
on. A case stays a try only where it waits on a service outside the runner. No step of the job is
a try, as its cases share the script's state.

### The try cases

None yet. A part that adds a try case lists it here, with the service that it waits on.

## The install script

CI runs `install.sh` with a stub of ws for each target, served on loopback. It checks that
`install.sh` installs each stub, refuses a wrong sum and a missing file, and makes and checks
`/usr/local/bin`. It runs `ws update` too, with a real build of the tree as the ws that runs. The
update must move a build to a release and run its setup, and the autoinstall file must fill and
pass cloud-init's schema ([The install job](release.md#the-install-job)). The `client` job runs it on macOS with
the tree's build ([16-install.sh](../client/16-install.sh)).

## The release

`release.yml` runs `ci.yml` and `client.yml` on a tag before it publishes
([Cutting a release](release.md#cutting-a-release)).

## SigNoz's compose files

CI forges SigNoz's compose files again from their casting, with foundryctl pinned by its checksum,
and fails where they differ from the repository's, in `ubuntu/roles/signoz`.

## The Mac

Cases 46 to 88 read what the first `mise bootstrap` wrote. Case 46 checks
[Ghostty's files](../../macos/roles/ghostty/README.md#ghosttys-settings): `/etc/ws/ghostty`
must be `ws.ghostty` whole, and Ghostty's config must end with the line that reads it. Case 47
checks [Zed's files](../../macos/roles/zed/README.md): `global_settings.json` must be
`macos/roles/zed/files/`'s whole, a `settings.json` there must stay byte for byte through
another bootstrap, and a login shell must find the cask's `zed`. Case 48 checks `keymap.json`:
`macos/roles/zed/files/`'s whole, a foreign one left with the warning of its unit's read, and
ws's back once it goes. Case 49 checks setup's status, which covers what mise's plan leaves out.
With one of desktop's preferences written another value, `ws macos setup --plan` must exit 2 and
name it as differs in mise's status. With the role's value back by its type, it must exit 0. Case
57 checks [seward](../../macos/roles/ssh/README.md#seward): `/usr/local/bin/seward` must be mise's,
root's and 0755. `seward --version` must print `seward 0.1.0`. Its agent must run that copy, by the
inode `lsof` lists for its pid, and `ssh-add -L` on `~/.ssh/seward.sock` must exit 0 or 1, not 2.
After `plutil` changes the plist's `WS_SEWARD_VERSION`, a run must start the agent again under a
new pid.
On the runner, a virtual machine, `seward list` must name `ws-auth` and `ws-sign` with the store
`file`, both made by the user's units. Their files must be 0600 and 0644, and `ssh-add -L` through
the socket must list both. The plan must then exit 0. Case 58 checks
[the secrets' tools](../../macos/roles/secrets/README.md):
`/usr/local/bin/fnox` and `age-plugin-yubikey` must be mise's, root's and 0755, at their pins. A
stand-in in place of each must give way to mise's at the next bootstrap, whose plan then changes
nothing. fnox must encrypt a value to the Nano's recipient with no YubiKey, and read it back by an
SSH key that is a recipient too. Case 59 checks
[the keys' commands](../../macos/roles/ssh/README.md#the-keys-commands): a scratch key made by
`ws macos ssh keygen --store file` must show in `list` with that store. `remove` with no terminal
and no `--yes` must exit 2 and delete nothing, `remove --yes` must delete both files, and a bad
name must exit 2. Case 61 checks [ikeward's role](../../macos/roles/ikeward/README.md):
`/usr/local/sbin/ikeward` must be mise's, and it and its directory root's and 0755. Homebrew's
strongSwan must stand. A
stand-in in its place must give way at the next bootstrap, whose plan then changes nothing. Case 83
checks [devtools](../../macos/roles/devtools/README.md): `/usr/local/go` must link to
mise's Go 1.27.3. A login shell must find it, and each formula's command in `/opt/homebrew/bin`.
`~/.gnupg` must be 0700, and `gpg-agent.conf` must name pinentry-mac. Case 84 checks
[docker](../../macos/roles/docker/README.md): a login shell must find `docker`, `colima` and the
Keychain's program in `/opt/homebrew/bin`, and `docker compose` and `docker buildx` must run.
`~/.docker/config.json` must name the plugins and osxkeychain, at 0600. Case 82 checks
[desktop](../../macos/roles/desktop/README.md): some of its preferences must read back with the type
that mise wrote, the current host's screen saver delay among them. Case 81 checks
[the keyboard](../../macos/roles/keyboard/README.md): the hotkeys that stay on and some that go off
must read back with their types, and so must the indicator's string. Caps Lock's mapping to Control
must read back by value, as `defaults` prints its integers with no type. The layout's
files must be root's at 644 and equal the role's, and the two arrays of input sources must read back
with their types. Case 86 checks
[.NET's SDKs](../../macos/roles/dotnet/README.md):
`dotnet` in `/usr/local/share/dotnet` must be root's and list 10.0.404 and 11.0.100 alone, and
`/etc/paths.d/dotnet` must name that directory. Case 87 checks [the zsh hook](../../macos/roles/ghostty/README.md#the-zsh-hook): `zsh -i` must
reset at each prompt, and the alternate screen after a 255 from `ssh` or from `cld --host` alone.
It checks [oh-my-zsh and its plugins](../../macos/roles/zsh/README.md) too: each clone at its pinned
commit, and a shell that loads the plugins and puts `~/.local/bin` first. Case 88 checks
[the power settings](../../macos/roles/power/README.md): `pmset -g custom` must show `displaysleep 0`
under `AC Power`, and the App Store's `AutoUpdate` must read 0.

CI also sets up a Mac, by [its cases](../client), in the order of [The
Mac](../../macos/README.md). A stand-in cld, which cld's unit leaves alone, spares the
job's runs its download. Then `ws macos setup --in-place` with
[the Mac's frame](../../macos/roles/frame/README.md) runs as the runbook runs it, on the
tree in `/opt/ws`, with ws's build in `/usr/local/bin` ([client-mise.sh](../client-mise.sh)). Its plan
before the first run must exit 2. Setup installs mise and links the tree's plugin as the runbook
does. The case makes `/opt` and `/usr/local/share` root's and 755 first, as on
a Mac, where the runner's image may differ. It sets up
ssh, git and cld too, but not [the apps](../../macos/roles/apps/README.md): the case drops that
role from the tree, as no run of CI needs its 15 casks. It drops
[the wallpaper](../../macos/roles/desktop/README.md#the-wallpaper) of desktop too, as a runner has no
screen for `wallpaper get` to read. Before the first run, case 25 takes from the image what setup
makes on a clean Mac. It removes Homebrew's gnupg, its dependencies kept, and sets the display's
timer on power to 10. So cases 83 and 88 read mise's pour of gnupg and power's unit. The plan must
exit 0 after the first run,
a second run must call no sudo, and `/usr/local/bin/ws` must be root:wheel at 755. A spec whose
unit no line names must fail the plan, and so must a plan from `/opt/ws` with every unit in sync.
After the first run the firewall must be on and block all incoming ([the Mac's firewall](../../macos/roles/firewall/README.md)).
The cases after it, whose stand-ins listen on loopback, pass unchanged under it.
The job's server file is made in case 20. Without ws's WireGuard key, the
bootstrap must make the Mac's key, with `/etc/ws/tunnel.pub` its public half, and load no daemon,
and `ssh -G ws` gives the tunnel's end.
With a stand-in's key it must load and run the daemon, which runs `/usr/local/bin/ws`. A second
run must call no sudo, and its plan exit 0. The stand-in for ws is a second wireguard-go on the
runner, with the Mac's key as its peer. It answers on loopback both as the LAN and as
`WS_REMOTE`, and `ws macos tunnel status` must show a handshake on each in turn. The daemon
must take the SIGHUPs for a new `tunnel.conf` and its `routes.d` in place, with the same pid. Then
a network that `ws macos tunnel routes --server ws` adds must be routed into the daemon's
utun, and a domain `ws macos resolver` adds must show in `scutil --dns`. `ws macos
tunnel loaded`, `ws macos tunnel routes` and `ws macos resolver` must do the same,
with `--check` showing the diff and writing nothing ([client-ws-checks.sh](../client-ws-checks.sh)).
Next, the server's `WS_TUNNEL_NETWORKS` and `WS_RESOLVERS` must give a route and a resolver
through the bootstrap, each named by `ws macos networks --check` first. The plan after it
must exit 0, and a fourth nameserver must be refused. Emptied or removed, the keys must take both
back, and spare a script's own ([client-conf-checks.sh](../client-conf-checks.sh)). With
`WS_CABLE_SERVICE` empty, `ws macos cable` must print nothing. Set, it must run one
`networksetup -setmanual`, a stand-in's, through sudo, and then none. It must warn of a disabled
service. It must stop on one networksetup lacks, or one with a router outside the cable's `/30`.
It must stop too on a `-setmanual` that fails or changes nothing, and name what differs
([client-setup-checks.sh](../client-setup-checks.sh)).
The cases of the keys run mise's bootstrap and read the files it writes
([56-keys.sh](../client/56-keys.sh)). A refusal must fail the bootstrap and its plan with its
reason, and change no file. With the server's `WS_LAN_ADDRESS` dropped, the plan
must fail and name it and its file, as the frame's check of the values does
([89-values-check.sh](../client/89-values-check.sh)). `ssh -G` must give `ws` seward's login key
`~/.ssh/ws-auth.pub` and its socket `~/.ssh/seward.sock` alone, by three lines in `/etc/ws/ssh_config`
with no file key's, as the runner runs no sshd
([client-identity-checks.sh](../client-identity-checks.sh)). `/usr/local/bin/gh` must be mise's gh, root's
and 0755, in place of one there, and a bootstrap that changes nothing must call no sudo. Git must
name seward's `ws-sign` as its signing key and `/etc/ws/ssh-keygen`, root's and 0755, as its
program, and the allowed signers must trust the key's `.pub`. It must sign a commit and `git
verify-commit` it, whatever `SSH_AUTH_SOCK` names, with gh as GitHub's credential command. A
`~/.gitconfig` must get the include of `/etc/ws/gitconfig` at its top, once, and keep its own lines,
its mode and a copy. An include below them, a second one or a link must stop the bootstrap
([client-git-checks.sh](../client-git-checks.sh)). After a second server's cases, case 95 runs
[ikeward's commands](../../macos/roles/ikeward/README.md#the-switch) against a stand-in of
`/usr/local/sbin/ikeward`, which logs its calls and exits as told. CI has no VPN, profile or Nano, so
no install runs. ws's daemon must leave a network out at `ws macos tunnel yield`, with a reject
there, and take it back. A yield wider than a network keeps its reject until the take-back, which
removes it. `on` must refuse while ws has a handshake, and pass by `--force`. It must
yield before ikeward's `on`, and run `off`'s steps where that fails. `status` must warn while on,
and `uninstall` run `off`'s steps before ikeward's own. mise's binary goes back after
([95-ikeward-switch.sh](../client/95-ikeward-switch.sh)). Last, one more bootstrap
must call no sudo, and its plan and `mise dot status --missing` must exit 0
([96-converged.sh](../client/96-converged.sh)). Where wireguard-go makes no utun, the job fails, as the
daemon's device makes a utun too.

## The rules

`.github/workflows/rules.yml` runs the checks of
[zadykian/toolkit](https://github.com/zadykian/toolkit/tree/main/actions) on each pull request.
They check its commits, size and title, its description, and the terms it adds, against the rules
of the toolkit's skills. Each warns and never blocks, so no ruleset requires it. A newer event of a
pull request cancels its older run, as the two would race to create each check's comment.

`.github/workflows/issues.yml` runs the toolkit's issue check as an issue opens or changes. It
warns where the title is no Conventional Commits header, or the body strays from the issue form's
fields. It takes a workflow of its own, as a pull request's event names no issue, and runs as
`main` has it. A newer event cancels its older run, as with a pull request.

The workflows pin the toolkit's actions, and `.claude/settings.json` its marketplace, to one
release. `.github/` holds that release's templates: the pull request template, and the issue form,
whose `config.yml` turns blank issues off. The toolkit's `tools/pin` moves both pins and writes the
templates, as its [Pin a release](https://github.com/zadykian/toolkit#pin-a-release) says, so a
change to them goes in the toolkit.

## The hooks

The hooks in `.githooks` check each commit before git makes it. Enable them in a clone, and so in
its worktrees, with `git config core.hooksPath "$PWD/.githooks"` in its checkout. The path is
absolute, so that each worktree runs the checkout's hooks, never those of the branch it holds, such
as an outside pull request's. Where
`~/.config/ws/forbidden-words` exists, a word or phrase a line, they refuse a commit whose added
lines, file names or message hold one. Case aside, a word matches where no letter or digit touches
it: `_` separates words, as `-` does. Where gitleaks is installed, they refuse a staged secret too.
The list is a file placed by hand, mode 600, with the lines of the secret `FORBIDDEN_WORDS`.

## The `words` job

`.github/workflows/words.yml` checks the list's words, from the secret `FORBIDDEN_WORDS`, in a
pull request's commits (added lines, file names, messages), its branch's name, title and body.
On an issue it checks the title and body. It fails on an empty secret. `main` requires it.

It runs on a pull request from a branch of this repository and on an issue the owner opened. Other
text skips, as the run's public result would show whether a guessed word is listed. A skipped job
passes a required check. The trigger is never `pull_request_target`. The log names where a word is,
such as `message line N` or `body line N`, never a word, a path or a ref's name. No step puts the
text in `env:` or checks out, as both print it. `words-check-test.sh` tries the script.

## Claude's hooks

The lint plugin of the `zadykian` marketplace, which `.claude/settings.json` enables, has Claude
Code run two targets of the `Makefile`, as [its docs][lint] say. After each edit,
`make lint-file FILES=PATH` runs the gates of the file's kind on that file alone
([The gates of one file](../../.tools/README.md#the-gates-of-one-file)).

As Claude ends its turn, `make lint-tree` runs `make lint`, but its gitleaks scans only the
branch's own commits, from `origin/main`.

Each target runs the work tree's own code, as root on the server. That is its `Makefile` and
`.tools/` and the tools its pins name. So the plugin runs them only on a tree the maintainer
vouches for, as [the vouch rule][vouch] says.
The gate code includes what [.claude/lint-gates](../../.claude/lint-gates) lists.

[lint]: https://github.com/zadykian/toolkit/blob/main/docs/lint.md#the-hooks
[vouch]: https://github.com/zadykian/toolkit/blob/main/docs/lint.md#the-vouch-rule
