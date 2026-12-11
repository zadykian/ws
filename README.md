# ws

Sets up my development server from code. mise's bootstrap runs on the machine itself, with ws's
units. It sets up packages, SSH by key, a cable to the Mac, and Tailscale. It sets up Docker, the
shell, git, Rex, lazygit, the Fresh editor and Zed's server. It sets up claude, and SigNoz with a
collector for the machine's telemetry. A host, the machine that runs the guests, has its own setup
and its own roles: `ws ubuntu host setup` ([A host](#a-host)). Running it again is safe, and its
plan shows how a machine differs from the repository.

Each role has a page of its own. A role is its mise files by env, and its spec of ws's units where
it has any:

- [`frame`](ubuntu/roles/frame): what each role of mise's config leans on, and
  `/usr/local/bin/ws`, the machine's one ws.
- [`base`](ubuntu/roles/base): packages, the locale, the timezone, security updates, swap on zram and
  a journal with no copy in rsyslog, as mise's packages and units. A host adds a reboot after
  them, no core dumps and its name on the LAN as `NAME.local`.
- [`security`](ubuntu/roles/security): SSH by key only and fail2ban, as mise's config and units. A
  host sets up ufw too, with SSH in and the rest of what comes in denied. A guest sets up no ufw and
  no table of its own.
- [`secrets`](ubuntu/roles/secrets): on a host, fnox, which decrypts ws's secrets, as mise's config,
  and the task `secrets`, which fetches them and runs the bootstrap under them. The secrets key
  opens them, and seals credentials for the host's services. A guest's run removes its clone of old.
- [`cable`](ubuntu/roles/cable): the host's end of a cable to the Mac, as units.
- [`tailscale`](ubuntu/roles/tailscale): Tailscale from its apt repository on a host, with UDP 41641
  in as mise's config, and its join by an OAuth client's secret, as a unit. The tailnet's policy,
  as a file.
- [`ikeward`](ubuntu/roles/ikeward): ikeward's IKEv2 VPN on a host, where a profile is given, as
  units. The VPN's resolver on the one guest that reaches it.
- [`nvidia`](ubuntu/roles/nvidia): NVIDIA's headless driver from Ubuntu's archive, on a machine with an
  NVIDIA GPU. A container takes the userspace alone, by its switch, and the host gives it the card.
- [`fans`](ubuntu/roles/fans): fan curves for the host's board's headers, and the driver that sets them.
- [`sshagent`](ubuntu/roles/sshagent): on a host, an ssh agent a guest, and one of its own deploy key. The
  host keeps each key in its TPM, or sealed by its key.
- [`aptcache`](ubuntu/roles/aptcache): on a host, apt-cacher-ng on its loopback, which serves Ubuntu's
  archive from the host's mirrors.
- [`gitproxy`](ubuntu/roles/gitproxy): on a host, a git proxy a guest, which adds the host's tokens to
  the guest's calls to GitHub and git's servers.
- [`fork`](ubuntu/roles/fork): on a host, the service that serves a guest's forks and keeps their
  limits, `WS_FORKS`, and the host-wide semaphores, `WS_FORKS_SEMAPHORES`, with a handle for each
  guest.
- [`registry`](ubuntu/roles/registry): on a host, a pull-through mirror of each image registry of
  `WS_REGISTRY`, which every guest's Docker reads, and a writable registry for their build cache.
- [`shell`](ubuntu/roles/shell): `/etc/ws/bashrc` and `/etc/ws/profile`, one line of each at the top of
  `~/.bashrc` and `~/.profile`, and a history that keeps no line with a token's shape.
- [`git`](ubuntu/roles/git): `/etc/ws/gitconfig` and its include in `~/.gitconfig`, and commits
  signed by the host's agent. A hook adds a co-author trailer to each, and one checks each push.
  It sets git's tokens for servers besides GitHub, and clones of repositories.
- [`rex`](ubuntu/roles/rex): Rex on a guest, from Superlogical's repository, which a pin holds it to,
  and root's server, which its socket starts at the first connection after boot. The server then
  stays, and keeps its sessions across a reboot. A fork runs none of its own. Rex's skill sets
  claude up. ws's Lua module for Rex gives it an action that starts claude in a fork.
- [`lazygit`](ubuntu/roles/lazygit): lazygit from Ubuntu's archive, in JetBrains Dark, with the
  repository and its branch in the terminal's title.
- [`devtools`](ubuntu/roles/devtools): Node, the .NET SDKs, gh, glow, Chromium's libraries, Go,
  gopls, Delve, roslyn-language-server, the SQL, Docker and npm language servers, and rustup.
- [`docker`](ubuntu/roles/docker): Docker Engine, its `daemon.json` and a slice for its containers.
- [`incus`](ubuntu/roles/incus): Incus from Zabbly's repository on the host, with its ID range, ZFS
  pool, bridge, egress ACLs and profile. A table of the guests' sources and ufw's rules, as units. The
  guests of the host's list, from an image with a pinned SHA-256, and `ws ubuntu host guests`.
- [`claude`](ubuntu/roles/claude): claude, its user settings and telemetry, 90 days of its
  transcripts and prompt history, plugin marketplaces from a list, and the toolkit's plugins. A
  guest's forks share its transcripts and login, a fork's sessions resume by one command, and a skill
  teaches an agent to fork.
- [`signoz`](ubuntu/roles/signoz): SigNoz in Docker on the host, which keeps the host's and the
  guests' telemetry for 90 days.
- [`otelcol`](ubuntu/roles/otelcol): the OpenTelemetry Collector on the host, which feeds SigNoz
  and masks the tokens' shapes on the way.
- [`fresh`](ubuntu/roles/fresh): the Fresh editor, from the .deb of a pinned release, with the plain keys,
  JetBrains Dark and the language servers.
- [`zed`](ubuntu/roles/zed): the settings of Zed's server for Go, C#, SQL, Docker, Ansible and HTML,
  and the open-file limit that it needs.
  [A project's settings](ubuntu/roles/zed/projects.md) cover SQL Server and Ansible.

`macos/` sets up the Mac whole, its apps, tools and settings: [The Mac](macos).
Its [`frame`](macos/roles/frame) is what the Mac's roles of mise's config lean on, and
`/usr/local/bin/ws`. Its [`firewall`](macos/roles/firewall) turns the Application Firewall on
and has it block all incoming. Its [`dotnet`](macos/roles/dotnet) installs .NET's SDKs, as `devtools` does on
the server. Its [`devtools`](macos/roles/devtools) installs Go and the command-line tools, and its
[`docker`](macos/roles/docker) the command line of Docker and colima. Its [`desktop`](macos/roles/desktop)
sets the Dock, Finder, windows, sounds, screenshots and the wallpaper. Its [`zsh`](macos/roles/zsh) sets up
oh-my-zsh and its plugins, with the settings that load them. Its [`power`](macos/roles/power) keeps the
display on while on power and stops the App Store's updates. Its [`apps`](macos/roles/apps) installs
the Mac's apps, as mise's casks, pins some in the Dock, opens seven at login and sets Stats's
settings. Its [`keyboard`](macos/roles/keyboard) makes the built-in keyboard's Caps Lock a Control key, sets the symbolic
hotkeys and installs the maintainer's keyboard layout. Its [`ikeward`](macos/roles/ikeward) installs
strongSwan and ikeward, the Mac's way to the VPN's networks, which the user starts by hand. Its
[`rex`](macos/roles/rex) installs Rex's app, the terminal of a guest's sessions, and the font, and
loads ws's Lua module in its config. Its [`claude`](macos/roles/claude) merges the guest's held keys
and choices into claude's settings, adds its `readonly` set, and installs the toolkit's plugins. Its
[`tailscale`](macos/roles/tailscale) installs Tailscale's app, as a cask.

A new Mac with Apple silicon follows [the Mac's runbook](macos/runbook.md). It runs
`install.sh` through `sudo`, which installs ws's binary, checked against its SHA-256, and writes the
values ([The Mac's values](macos/values/README.md)). Then `ws macos setup`
installs the command line tools and mise, checks a release's tree out into `/opt/ws`, links its
plugin where mise finds it, and runs mise's bootstrap ([The Mac](macos/README.md#setup)).
[The server's runbook](ubuntu/runbook.md) lists the server's own steps.

## A new machine

A release's `autoinstall.yaml` answers the installer of a new host, and the first boot runs the
host's setup. Fill its host name, root's hash and the values. Copy it as `user-data` to a volume
labelled `CIDATA`, beside an empty `meta-data`, and boot the installer with the volume:
[The server's runbook](ubuntu/runbook.md#a-new-server-from-the-installer) has the steps. A host
keeps its guests' secrets. A cloud VM is a host with no installer, and takes the steps by hand, as a
host whose installer ran without the file does.

Install Ubuntu Server 26.04 by hand from its installer. In it, turn OpenSSH on, import the GitHub
account's keys, and leave password login off. ws sets the server up for root. Root's keys come from
the GitHub account alone: the installer imports them into its own user's home, and ws copies no key
from another account's file. So log in as the installer's user, by key, and run `sudo -H
ssh-import-id gh:LOGIN` ([the runbook](ubuntu/runbook.md#the-steps-by-hand)). A host then keeps
the Mac's key alone, in root's file and the installer's user's, and
`WS_SECURITY_MAC_KEY_FINGERPRINT` holds its fingerprint
([SSH](ubuntu/roles/security/README.md#ssh)).

A cloud VM's default user holds the provider's keys, which must be the account's. cloud-init has
put the same keys in root's `authorized_keys` behind a forced command that refuses a login, and
ssh-import-id skips a key that is there. So delete those lines first, then import the keys into
root the same way. The VM then holds no user but root: its cloud-config gives `disable_root: false`
and `users: []`, or `userdel -r` takes the provider's user, whose sudo needs no password. Root logs
in, where `WS_TARGET=cloud`. Its pool takes an attached volume whole, and its provider's firewall
lets in SSH and UDP 41641 for Tailscale. An image with Docker holds Docker's apt source, which apt
refuses beside mise's: remove it first ([docker](ubuntu/roles/docker/README.md)).

Then write `/etc/ws/values.yml`, root's and mode 600, with `WS_SECURITY_MAC_KEY_FINGERPRINT` and
each value that differs from its default ([the values](#running-it-again)). Run `install.sh` as
root, by the three lines of [Install](.github/workflows/release.md#install), which fail where curl
does. It installs ws alone. Then run `ws ubuntu host setup` as root, which installs mise and runs
its bootstrap, which sets each role up and launches the guests
([The guests of a host](ubuntu/runbook.md#the-guests-of-a-host)).

Then do what stays by hand, below.

## A host

A host is the machine that runs the guests. `ws ubuntu host setup` sets it up as `ws ubuntu guest
setup` sets up a guest, on its own run directory, `ubuntu/host`. It runs the roles that hold a
`mise.host.toml`: `frame`, `base`, `security`, `secrets`, `docker`, `nvidia`, `signoz`, `otelcol`,
`aptcache`, `fans`, `cable`, `ikeward`, `incus`, `sshagent`, `gitproxy`, `registry`, `fork` and
`tailscale`.
Its values are `/etc/ws/values.yml` too, with its own type: `ws ubuntu host values check` and
`set`. The installer's first boot runs `ws update`, then `ws ubuntu host setup`
([the runbook](ubuntu/runbook.md)).

## Running it again

Each release holds the roles it sets up, so run `ws update` as root. It brings ws to the latest
release, then runs that ws's setup of the machine's side: `ws ubuntu guest setup` on a guest,
`ws ubuntu host setup` on a host. The setup checks the release's tree out and runs the bootstrap.
`--version X.Y.Z` picks a release, and `X.Y.Z-rc.N` a pre-release
([Update](.github/workflows/release.md#update)).

A host's units read their secrets from mise's secret inputs, which its task `secrets` fetches and
decrypts ([The repository](ubuntu/roles/secrets/README.md#the-repository)). A guest's read none:
its host serves them by sockets. The
values of a machine go in `/etc/ws/values.yml`, which only root reads, and every run reads them.
The first run writes it where none is, each key at its default, and no run changes it after
([The values file](ubuntu/roles/frame/README.md#the-values-file)). The server's user is
root, in `/root`: no value names either. `ws ubuntu guest
values set KEY VALUE` writes one key, and an empty VALUE gives its default back. `ws ubuntu guest
values check` and each plan refuse a bad value before any write
([The check of the values](ubuntu/roles/frame/README.md#the-check-of-the-values)). A second
run changes nothing, so `ws ubuntu guest setup --plan` exits 0.

## Dry runs

Setup's plan shows what a run would change, and nothing changes. A run by hand takes the form
that [the server's runbook](ubuntu/runbook.md) gives:

```sh
ws ubuntu guest setup --plan
```

`ws ubuntu host setup --secrets --plan` plans through the task `secrets`, which fetches the secrets
first ([The task](ubuntu/roles/secrets/README.md#the-task)).

A plan adds no apt source and writes no file. So a unit that waits on another with changes reads
`after` and that unit, and plans nothing more.

A plan checks no file it would write. A unit runs a file's check, such as `nft -c`, `sshd -G` or
`dockerd --validate`, only as it writes the file.

ws's units show more, as root on the server and as the user on the Mac
([ws unit](engine/core/kind/README.md#ws-unit)). `ws unit list` names them in the order they run,
`ws unit read UNIT` prints a unit's state, and `ws unit write --dry-run UNIT` its changes, a file's
diff included, but a secret's. A run by hand of `ws unit write UNIT` sets up that unit alone.

## By hand

Secrets are never in this repository. The claude login and ws's signing key on GitHub stay
manual. ws's gh acts as the bot `zadykian[bot]` of the GitHub App `zadykian`, by its installation
tokens. The host keeps the App's private key as the secret input `WS_GITHUB_APP_PRIVATE_KEY`, and
its git proxy mints a token from it for a guest's calls ([gh](ubuntu/roles/devtools/README.md#gh)).
The signing key goes to `@zadykian`'s settings, so that GitHub verifies a guest's commits under the
maintainer, with the App's bot as their author. These stay manual:

- the GitHub App `zadykian`: install it on `@zadykian`'s account alone, on the repositories that a
  guest may reach and never on the secrets repository, so that no token reaches that. Make its
  private key in the App's settings, and set its PEM whole as `WS_GITHUB_APP_PRIVATE_KEY`, shared by
  every host, as in [the Mac's runbook](macos/runbook.md#the-secrets). A leaked key is made again
  there and set again;
- ws's signing key in `@zadykian`'s settings, so that GitHub verifies a guest's commits under the
  maintainer's `me@zadykian.dev` ([The signing key](ubuntu/roles/devtools/README.md#the-signing-key));
- another device's SSH key in a guest, as a host takes the Mac's alone: `ssh-import-id gh:LOGIN`,
  run as root there ([SSH](ubuntu/roles/security/README.md#ssh));
- a new Mac key at a host: its line in `/root/.ssh/authorized_keys` and
  `WS_SECURITY_MAC_KEY_FINGERPRINT`, together;
- the tailnet's policy, the OAuth client and its secret in the host's fnox profile, as in
  [The tailnet](ubuntu/runbook.md#the-tailnet);
- ikeward's VPN profile, in the host's fnox profile, `fnox.HOSTNAME.toml`, and the `ikeward`
  role's variables in the host's values, as in [The profile](ubuntu/roles/ikeward/README.md#the-profile);
- with Secure Boot on, DKMS's key, enrolled at the console: [Secure Boot](ubuntu/roles/fans/README.md#secure-boot);
- Rex's hosts, its font and its notifications, in the Mac's app
  ([Rex](macos/runbook.md#rex));
- Fresh's trust, once per repository: press T, then Enter
  ([Trust each project](ubuntu/roles/fresh/README.md#trust-each-project));
- the ruleset on every branch of ws and ikeward. It requires signed commits, so that GitHub
  refuses an unsigned push from ws
  ([The push check](ubuntu/roles/git/README.md#the-push-check));
- the local list of words: set the secret `FORBIDDEN_WORDS` on GitHub, and place
  `~/.config/ws/forbidden-words`, mode 600, on each machine that commits
  ([The hooks](.github/workflows/README.md#the-hooks)).

## Checks

CI runs `make lint`, which lints the code, the docs and the workflows, and scans the commits for
secrets. It runs `ws ubuntu host setup` twice on a booted runner, which sets up its guest too, and
setup's plan must exit 0 after each run, on the host and in the guest. It tries `install.sh` on
Linux and on macOS, forges SigNoz's compose files again, and sets up a Mac on GitHub's macOS runner
by the bootstrap. A pushed tag `vX.Y.Z` publishes the release whose ws `install.sh` installs, and
`vX.Y.Z-rc.N` a pre-release of a `feat/` branch: [Releases](.github/workflows/release.md). The rules
workflow warns where a pull request breaks the rules of zadykian/toolkit's skills, and the issues
workflow where an issue strays from its issue form. The hooks in `.githooks` check each commit
before git makes it. [Checks](.github/workflows) and [The gates](.tools) have the details. What only
a real host and its guests show is [checked by hand](ubuntu/checks/README.md), with scripts, as is
what a clean macOS 27 shows of [the Mac](macos/checks/README.md).

## Pull requests

Pull requests land on `main` by GitHub's merge commits, as the
[land](https://github.com/zadykian/toolkit/blob/main/skills/land/SKILL.md) skill says. Their signed
commits land as they are, under a merge commit that GitHub signs. The ruleset on `main` allows the
merge method alone, and requires signed commits and branches up to date.

## License

[MIT](LICENSE), but for the Host dashboard in
`ubuntu/roles/signoz/internal/dashboards/dashboards`, which is SigNoz's,
under the [Apache License 2.0](ubuntu/roles/signoz/internal/dashboards/dashboards/LICENSE).
