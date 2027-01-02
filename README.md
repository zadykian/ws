# ws

ws sets up the maintainer's development servers, and the Mac that works on them, from code. A host,
bare metal or a cloud VM, runs guests: Incus's system containers, each a machine to develop on.
Each part is a role, made of mise's config and ws's own units, so one run of mise's bootstrap sets
up the machine it runs on. A second run changes nothing, and a plan shows how a machine differs
from the repository.

## What it sets up

**A host** ([ubuntu/roles](ubuntu/roles)) holds the base system, SSH by key, its firewall, the
tailnet, the shell, the Fresh editor and the guests. Caddy serves a guest's port to the tailnet as
`https://GUEST.HOST.DOMAIN:PORT`, and SigNoz's UI, by public DNS and Let's Encrypt. The host keeps
the secrets, and serves its guests what needs them, by handles. These are an ssh agent, a git proxy
with the GitHub App's tokens, the image mirrors, an apt cache, the forks and SigNoz, which keeps the
telemetry. A Telegram bot of its own hears its failed units and a change of its doctor's verdict.
smartd watches its drives, and the doctor its pool's health and free space, its guests' snapshots,
its fans and NVIDIA's driver. Its hardware's roles, the fans, NVIDIA's driver and the Wi-Fi's power
save, stay off on a machine that lacks the hardware.

**A guest** ([ubuntu/roles](ubuntu/roles)) holds the shell, git, Docker, the language tools,
claude, Rex's server, lazygit, the Fresh editor and Zed's server. A fork of a guest gives one agent
session a copy of its own.

**The Mac** ([macos/roles](macos/roles)) holds its apps, tools and settings, the ssh and git that
reach the servers, lazygit, the Fresh editor, Rex's app, Tailscale and the secrets' tools
([The Mac](macos/README.md)).

Each role's page says what it sets up and the values that change it. [GLOSSARY.md](GLOSSARY.md)
gives the words of both sides.

## Use

### Before the first server

Each of these is done once, and its page holds its steps. A first server needs the two values marked
**needed**, without which its enroll fails. Any other value may wait, and enroll names each part of
the host that stays off without it:

- the Mac, set up by `install.sh` and `ws macos setup`, with Tailscale logged in
  ([The Mac's runbook](macos/runbook.md#the-bootstrap));
- gh's login on the Mac, by which setup adds the cards' signing keys to GitHub
  ([GitHub](macos/runbook.md#github));
- the two keys that a server's setup lets in, Rex's iPad app's and the YubiKey's
  ([The iPad](macos/runbook.md#the-ipad), [The YubiKey](macos/runbook.md#the-yubikey),
  [SSH](ubuntu/roles/security/README.md#ssh));
- the secrets' repository, set up by `ws macos secrets init`
  ([The secrets](macos/runbook.md#the-secrets));
- the tailnet's policy, and its OAuth client's secret as `WS_TAILSCALE_AUTHKEY`, **needed**
  ([The tailnet](ubuntu/runbook.md#the-tailnet));
- the hosts' domain at Cloudflare, and the token that writes its records as `WS_DNS_TOKEN`, **needed**
  ([The DNS token](ubuntu/runbook.md#the-dns-token));
- the GitHub App `ws-author`, installed on the repositories a guest may reach and never on the
  secrets' repository, its key as `WS_GITHUB_APP_PRIVATE_KEY`
  ([The author](ubuntu/runbook.md#the-author));
- the reviewer App `ws-review`, its key and claude's token for its rounds
  ([The reviewer](ubuntu/runbook.md#the-reviewer));
- the Telegram bot that hears a host's failures, its token and chat as `WS_TELEGRAM_TOKEN` and
  `WS_TELEGRAM_CHAT` ([The bot](ubuntu/runbook.md#the-bot)).

A cloud VM comes first, and the home server once two of these have passed on the VM, as they are what
is left when nobody is at home:

- `ws ubuntu host notify test`, as root there, sends its message to the bot's chat;
- the iPad logs in to the VM by the tailnet, and by its public address with Tailscale off
  ([The iPad](macos/runbook.md#the-ipad)).

### A new server

Take each step once the one before it shows its result. NAME is the server's name, which becomes
its host's hostname, and may be no top-level domain such as `dev`
([Limits](macos/roles/ssh/README.md#limits)). A step that stops says why, and what to run, in its
own error.

1. On the Mac, write the server's answers. It asks root's console password twice, names step 4's
   command, then runs the Mac's bootstrap, so that ssh reaches the host as `host.NAME`
   ([The installer's answers](.github/workflows/release.md#the-installers-answers)).
   - A bare-metal server: first ready its firmware, the installer's stick and the note of its drive
     ([Before the install](ubuntu/bare-metal.md#before-the-install)). The answers go on that stick,
     beside the installer's files:
     `ws macos servers add NAME --target metal --volume /Volumes/CIDATA --address PUBLIC --port PORT`.
     PUBLIC is the home router's public IPv4 address, and PORT a TCP port of it that no other
     server takes, as 22022.
   - A cloud VM: reserve its address and make its pool's volume at the provider first. Run
     `ws macos servers add NAME --target cloud --address ADDRESS --port 22 --pool-source DEV`, DEV
     the volume's `/dev/disk/by-id/ID`, with another `--port` where the provider forwards one.
2. Start the machine. Its first boot ends with ufw on and ws installed, and nothing else set up.
   - A bare-metal server: eject the stick on the Mac, plug it into the server, and boot the installer
     from it by its default entry. It shows two screens and asks nothing else. At the network screen,
     a host on Wi-Fi joins by its name and password, and a wired one takes the default. At the storage
     screen, pick ws's drive in "Use an entire disk", by its model and serial
     ([The drive](ubuntu/bare-metal.md#the-drive)). Leave "Set up this disk as an LVM group" on and
     "Encrypt the LVM group with LUKS" off, as by default. An encrypted host would wait for a
     password at each boot. Confirm the erasure of that drive. At the end choose Reboot Now, and
     pull the stick where the console asks for it. The console must then show a login prompt. Where
     the installer shows an error, Ctrl-Z opens a shell, and `/var/log/installer` holds its logs.
     Mend the network, or wait for GitHub, and boot the stick again. The drive was erased already,
     so nothing more is lost.
   - A cloud VM: paste the cloud-config that step 1 printed into the provider's form. Let in TCP
     22, or the `--port`, and UDP 41641 at the provider's firewall
     ([The host's firewall](ubuntu/roles/security/README.md#the-hosts-firewall)). On the Mac,
     `nc -z -G 1 ADDRESS PORT` must then exit 0, PORT the `--port`.
3. A bare-metal server: at the home router, pin the host's lease and forward PORT at PUBLIC to the
   host's 22 with NAT loopback ([The router](ubuntu/bare-metal.md#the-router)). Enroll reaches the
   host there, before it joins the tailnet. On the Mac, `nc -z -G 1 PUBLIC PORT` must exit 0 at
   home, and from another network, as a phone's hotspot. A cloud VM's port was let in at step 2.
4. On the Mac, at a terminal with the Nano, run `ws macos servers enroll NAME`, which
   must exit 0. It asks you to compare the host key's fingerprint with the host's console, and for
   the Nano's touch. Then it waits for the first boot, and shows each of two runs of the host's setup:
   - The first takes 8 to 14 minutes. It makes the pool on root's drive, or on the whole volume of
     `--pool-source`, and the guests `main` and `review`
     ([The pool](ubuntu/roles/incus/README.md#the-pool)).
   - The one under the secrets takes 20 to 40 minutes, once the host has the fleet key and GitHub the
     host's deploy key.

   Then the Mac's sudo asks for you. Where nobody answered it, the last line says so: run
   `ws macos setup`. Where enroll fails, mend what it names and run it again
   ([ws macos servers enroll](macos/roles/secrets/README.md#ws-macos-servers-enroll)).

   One client serves the fleet, so one host alone runs the VPN
   ([The fleet's VPN](ubuntu/roles/ikeward/README.md#the-fleets-vpn)). On that one, add
   `WS_VPN_ENABLED: true` to `/etc/ws/values.yml` by `ssh host.NAME`, and run `ws ubuntu host setup`.
   Then `ws ubuntu host ikeward status` must print `ikeward: the VPN is up`. Last, take the
   [two steps in Tailscale's console](ubuntu/roles/ikeward/README.md#the-relay).
5. Watch the host's first reboot ([The first reboot](ubuntu/bare-metal.md#the-first-reboot)). A
   cloud VM takes it too, by `reboot` as root. After it, `ws ubuntu host setup --plan` and
   `ws ubuntu host doctor` there must each exit 0, and `nvidia-smi` must print the GPU where the
   host has one.
6. On the Mac, run `ssh NAME`, which must give a shell in the guest `main`, where `hostname`
   prints `main`. `ssh host.NAME` reaches the host ([Login](macos/runbook.md#login)).
7. On the Mac, log claude in on `main` by `ssh -t NAME claude auth login`, and on another guest
   by `ssh -t GUEST.NAME claude auth login` ([claude](macos/runbook.md#claude)). Add `ssh://NAME`
   to Rex, whose tab on it must show a shell ([Rex](macos/runbook.md#rex)).
8. Drill the ways in. On the Mac, `ws macos servers check` must exit 0. Then join a phone's hotspot
   and turn Tailscale off: `ssh -o ControlPath=none host.NAME` must log in by the public address. The
   option makes a login of its own, as a live connection would answer. Turn Tailscale on again.

A reinstall of a bare-metal server erases its drive, and so the pool with each guest and its work. In
each guest, push the branches first, and in each of its forks, which
`ws ubuntu guest fork list` names. A cloud VM's pool is the volume of its `--pool-source`, which its
new setup wipes as it makes the pool anew: push there too.

A reinstall, or a lost stick, takes the same steps, with `ws macos servers add NAME --rewrite` in
step 1, and the same `--target`, `--address` and `--port`, and `--volume` or `--pool-source`. It
keeps the server's slot. It refuses where the Mac's file of the server does not read, or its
`WS_SLOT` is bad or set twice.

On another machine, as a new cloud VM in an old one's place, pass its own `--target`, `--address`,
`--port` and volume, and at home point [the router's rules](ubuntu/bare-metal.md#the-router) at its
lease. Before step 4, push the branches of the old machine's guests and forks, turn it off, and delete
its node on the Machines page of Tailscale's console. ssh tries the tailnet first, so enroll would
pass on the old machine and ask nothing. By Tailscale's docs, the slot's route also goes to the
machine that joined first, while that one is online.

After step 4, treat the old machine by
[After remove](macos/roles/secrets/README.md#after-remove), as it holds the fleet key. Where others
may get at it, first give the fleet
[a new key](macos/roles/secrets/README.md#a-new-fleet-key-by-hand). Last, delete an old VM and its
volume at the provider, and free its address. At home, delete the old machine's static lease.

At step 4, enroll says that the host's key changed, and asks you to compare the new one with the
host's console. On `yes` it drops the old keys of the host and its guests from `~/.ssh/known_hosts`
([ws macos servers enroll](macos/roles/secrets/README.md#ws-macos-servers-enroll)). After the first
setup, it asks before it replaces the host's old deploy key at GitHub. At its end, it asks before it
deletes the old guests' signing keys at GitHub. After it, delete the older node of that name on the
Machines page of Tailscale's console. The reinstalled host joined as a new node, and a node under a
tag never expires.

A host that is not up yet stops enroll at the scan of its host key or at the first boot's wait: run
it again once the host answers. Where ssh still fails, or the boot left no ws, go to the console
([A host with no ssh or no ws](ubuntu/runbook.md#a-host-with-no-ssh-or-no-ws)).

### A new Mac

A new Mac with Apple silicon follows [the Mac's runbook](macos/runbook.md): `install.sh` through
`sudo`, then `ws macos setup` as the user, twice, with Tailscale's login between
([The bootstrap](macos/runbook.md#the-bootstrap)). A Mac that worked on the servers is first emptied of
what it alone holds ([Before the erase](macos/runbook.md#before-the-erase)).

### Running it again

Run `ws update`, as root on a server and as the user on the Mac. It brings ws to the latest
release, or to `--version X.Y.Z`'s, and runs that release's setup
([Update](.github/workflows/release.md#update)). A server refuses it
[while work runs](ubuntu/work/README.md#a-new-ws).

### A value of a server

A server's values are files on the host alone
([The values file](ubuntu/roles/frame/README.md#the-values-file)).

1. Edit `/etc/ws/values.yml` on the host, or `/etc/ws/guests/GUEST/values.yml` there for a guest.
   GUEST is a name that `WS_INCUS_GUESTS` lists, and ws reads no other directory. Both files are
   root's, mode 600. A key taken out takes its default.
2. Run `ws ubuntu host values check`, which names a bad key in any of these files.
3. Run `ws ubuntu host setup`.

### Dry runs

1. Run `ws ubuntu guest setup --plan`, `ws ubuntu host setup --plan` or `ws macos setup --plan`. It
   changes nothing, and exits 0 where a run would change nothing and 2 where it would.
2. On a host, `ws ubuntu host setup --secrets --plan` plans through the task `secrets`, which
   fetches the secrets first ([The task](ubuntu/roles/secrets/README.md#the-task)).
3. To see one unit, run `ws unit list` for the order the units run in, and
   `ws unit write --dry-run UNIT` for its changes, a file's diff included
   ([ws's kinds](engine/core/kind/README.md)).

### By hand

Secrets are never in this repository. Beside the steps above, these stay by hand:

- the end of the sessions of a key that left `WS_KEYS`, as they outlive it
  ([SSH](ubuntu/roles/security/README.md#ssh));
- what follows a lost YubiKey ([A lost YubiKey](macos/lost-yubikey.md));
- a server's removal, and the cloud VM's once the home server stands
  ([A server's removal](macos/values/README.md#a-servers-removal));
- Rex's font, its Option key and its notifications, in the Mac's app
  ([Rex](macos/runbook.md#rex));
- Rex's iPad app and its servers ([The iPad](macos/runbook.md#the-ipad));
- ikeward's VPN profile ([The profile](ubuntu/roles/ikeward/README.md#the-profile));
- with Secure Boot on, DKMS's key, enrolled at the console
  ([Secure Boot](ubuntu/roles/fans/README.md#secure-boot));
- Fresh's trust, once per repository
  ([Trust each project](ubuntu/roles/fresh/README.md#trust-each-project));
- the ruleset on every branch of ws and ikeward, which requires signed commits
  ([The push check](ubuntu/roles/git/README.md#the-push-check));
- the setting "Allow GitHub Actions to create and approve pull requests" on GitHub, by which
  `pins.yml` opens the weekly pull request of the stale pins
  ([The pins](.github/workflows/README.md#the-pins));
- CI's own DNS token, the secret `WS_CI_DNS_TOKEN` of the environment `dns` on GitHub, which
  `main`, the tags `v*`, the branches `e2e/*` and an integration branch may take
  ([The DNS token of CI](.github/workflows/host.md#the-dns-token-of-ci));
- the local list of words: the secret `FORBIDDEN_WORDS` on GitHub, and
  `~/.config/ws/forbidden-words`, mode 600, on each machine that commits
  ([The hooks](.github/workflows/README.md#the-hooks)).

### A change

1. Run `make lint` and `make test`, which CI runs too ([The gates](.tools/README.md)).
2. Open a pull request. `main` requires its checks `lint`, `test`, `rules` and `words`. It lands by
   GitHub's merge commit, as the
   [land](https://github.com/zadykian/toolkit/blob/main/skills/land/SKILL.md) skill says, with its
   commits signed.
3. Its merge starts a run that sets a host, a guest and a Mac up on CI's runners. A red one opens an
   issue labelled `e2e` ([Checks](.github/workflows/README.md#use)), and merges go on. A failed
   case is reproduced by a run of its job alone on an `e2e/*` branch, which an agent may start. A
   run by hand on any other branch is the maintainer's call.

## Limits

- ws sets a server up for root alone, in `/root`.
- A plan adds no apt source and writes no file. So a unit that waits on another with changes reads
  `after` and that unit, and plans nothing more.
- A plan runs no file's check, such as `sshd -G` or `nft -c`: a unit runs it only as it writes the
  file.
- No CI runner is a host of the real kind: it has no GPU, Wi-Fi, VPN or LAN. The job `metal`
  boots the installer in QEMU, with a TPM of software's and a reboot, in each run that names no
  other jobs ([Limits](.github/workflows/README.md#limits)).

## See also

- [The server's runbook](ubuntu/runbook.md) and [the Mac's](macos/runbook.md)
- [Checks](.github/workflows/README.md), CI's jobs, and [Releases](.github/workflows/release.md)

## License

[MIT](LICENSE), but for the Host dashboard in
`ubuntu/roles/signoz/internal/dashboards/dashboards`, which is SigNoz's,
under the [Apache License 2.0](ubuntu/roles/signoz/internal/dashboards/dashboards/LICENSE).
