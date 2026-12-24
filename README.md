# ws

ws sets up the maintainer's development server, and the Mac that works on it, from code. A host,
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
- the two keys that a server's setup lets in, Rex's iPad app's and the YubiKey's backup key
  ([The iPad](macos/runbook.md#the-ipad), [The backup key](macos/runbook.md#the-backup-key),
  [SSH](ubuntu/roles/security/README.md#ssh));
- the secrets' repository, set up by `ws macos secrets init`
  ([The secrets](macos/runbook.md#the-secrets));
- the tailnet's policy, and its OAuth client's secret as `WS_TAILSCALE_AUTHKEY`, **needed**
  ([The tailnet](ubuntu/runbook.md#the-tailnet));
- the hosts' domain at Cloudflare, and the token that writes its records as `WS_DNS_TOKEN`, **needed**
  ([The DNS token](ubuntu/runbook.md#the-dns-token));
- the GitHub App `ws-author`, installed on the repositories a guest may reach and never on the
  secrets' repository, its key as `WS_GITHUB_APP_PRIVATE_KEY`
  ([The App's token](ubuntu/roles/gitproxy/README.md#the-apps-token));
- the reviewer App `ws-review`, its key and claude's token for its rounds
  ([The reviewer](ubuntu/runbook.md#the-reviewer)).

### A new server

Take each step once the one before it shows its result. NAME is the server's name, which becomes
its host's hostname, and may be no top-level domain such as `dev`
([Limits](macos/roles/ssh/README.md#limits)). A step that stops says why, and what to run, in its
own error.

1. On the Mac, write the server's answers. It asks root's console password twice, names step 4's
   command, then runs the Mac's bootstrap, so that ssh reaches the host as `host.NAME`
   ([The installer's answers](.github/workflows/release.md#the-installers-answers)).
   - A bare-metal server: erase a USB stick as MS-DOS (FAT) named `CIDATA`, and run
     `ws macos servers add NAME --target metal --volume /Volumes/CIDATA --address PUBLIC --port PORT`.
     PUBLIC is the home router's public IPv4 address, and PORT a TCP port of it that no other
     server takes, as 22022.
   - A cloud VM: reserve its address and make its pool's volume at the provider first. Run
     `ws macos servers add NAME --target cloud --address ADDRESS --port 22 --pool-source DEV`, DEV
     the volume's `/dev/disk/by-id/ID`, with another `--port` where the provider forwards one.
2. Start the machine. Its first boot runs `ws ubuntu host setup` to the end: the pool, and the
   guests `main` and `review` ([The pool](ubuntu/roles/incus/README.md#the-pool)). It has ended
   where `cloud-init status --wait`, as root at the console, prints `status: done`. Step 4 waits
   for that end too.
   - A bare-metal server: plug the stick in beside the installer's, and boot the installer with
     `autoinstall` on the kernel's line. At the network screen, a host on Wi-Fi joins by its name
     and password, and a wired one takes the default. At the storage screen, pick the ws drive in
     "Use an entire disk", with "Set up this disk as an LVM group" on, as by default. The first
     boot sizes root and the pool to the drive.
   - A cloud VM: paste the cloud-config that step 1 printed into the provider's form. Let in TCP
     22, or the `--port`, and UDP 41641 at the provider's firewall
     ([The host's firewall](ubuntu/roles/security/README.md#the-hosts-firewall)). The pool takes
     the `--pool-source` volume whole.
3. A bare-metal server: at the home router, pin the host's lease and forward PORT at PUBLIC to the
   host's 22 with NAT loopback ([The router](ubuntu/runbook.md#the-router)). Enroll reaches the
   host there, before it joins the tailnet. On the Mac, `nc -z -G 1 PUBLIC PORT` must exit 0 at
   home, and from another network, as a phone's hotspot. A cloud VM's port was let in at step 2.
4. On the Mac, at a terminal with the Nano, run `ws macos servers enroll --server NAME`, which
   must exit 0. It waits for the first boot, gives the host the fleet key and GitHub its keys, and
   runs its setup under the secrets
   ([ws macos servers enroll](macos/roles/secrets/README.md#ws-macos-servers-enroll)).
   - A host with a profile, `fnox.NAME.toml`: run `ws macos secrets add NAME` before enroll, once
     the first boot ends by the line `secrets key: …` in `/var/log/cloud-init-output.log`
     ([ws macos secrets add](macos/roles/secrets/README.md#ws-macos-secrets-add)).
   - The one host that runs the VPN: add `WS_VPN: true` to its `/etc/ws/values.yml` by
     `ssh host.NAME` before enroll, as one client serves the fleet
     ([The fleet's VPN](ubuntu/roles/ikeward/README.md#the-fleets-vpn)). ssh refuses the host until
     you trust its key by hand ([A host's key](macos/runbook.md#a-hosts-key)).
5. On the Mac, run `ssh NAME`, which must give a shell in the guest `main`, where `hostname`
   prints `main`. `ssh host.NAME` reaches the host ([Login](macos/runbook.md#login)).
6. On the Mac, log claude in on `main` by `ssh -t NAME claude auth login`, and on another guest
   by `ssh -t GUEST.NAME claude auth login` ([claude](macos/runbook.md#claude)). Add `ssh://NAME`
   to Rex, whose tab on it must show a shell ([Rex](macos/runbook.md#rex)).

A reinstall, or a lost stick, takes the same steps, with `ws macos servers add NAME --rewrite` in
step 1, and the same `--target`, `--address` and `--port`, and `--volume` or `--pool-source`. It
keeps the server's slot. It refuses where the Mac's file of the server does not read, or its
`WS_SLOT` is bad or set twice. Before step 4, drop the old host keys by `ssh-keygen -R host.NAME`,
and `ssh-keygen -R GUEST.NAME` for each guest. After it, delete each old `GUEST@NAME` at
<https://github.com/settings/keys>. Where `ws macos servers remove NAME` comes before the add, it
drops both, or names a key to delete by hand. It leaves a hashed line of a guest
other than `main` and `review`: drop it by `ssh-keygen -R GUEST.NAME`.

Where the first boot fails, enroll names its log. A host that is not up yet stops enroll at the scan
of its host key or at the first boot's wait: run it again once the host answers. Where ssh still
fails, read the log and root's keys at the host's console
([A first boot that failed](ubuntu/runbook.md#a-first-boot-that-failed)).

### A new Mac

A new Mac with Apple silicon follows [the Mac's runbook](macos/runbook.md): `install.sh` through
`sudo`, then `ws macos setup` as the user.

### Running it again

1. Run `ws update`, as root on a server and as the user on the Mac. It brings ws to the latest
   release, or to `--version X.Y.Z`'s, and runs that release's setup
   ([Update](.github/workflows/release.md#update)). A server refuses it
   [while work runs](ubuntu/work/README.md#a-new-ws).
2. To change a value, run `ws ubuntu guest values set KEY VALUE`, or
   `ws ubuntu host values set KEY VALUE` on a host. An empty VALUE gives the key's default back. A
   machine's values are `/etc/ws/values.yml`, which root alone reads
   ([The values file](ubuntu/roles/frame/README.md#the-values-file)).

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
- the GitHub App `ws-upkeep`, which opens the weekly pull request of the stale pins, and its key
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
- No CI runner is a host of the real kind: it has no GPU, Wi-Fi, VPN or LAN. One job, run by hand,
  boots the installer in QEMU, with a TPM of software's and a reboot
  ([Limits](.github/workflows/README.md#limits)).

## See also

- [The server's runbook](ubuntu/runbook.md) and [the Mac's](macos/runbook.md)
- [Checks](.github/workflows/README.md), CI's jobs, and [Releases](.github/workflows/release.md)

## License

[MIT](LICENSE), but for the Host dashboard in
`ubuntu/roles/signoz/internal/dashboards/dashboards`, which is SigNoz's,
under the [Apache License 2.0](ubuntu/roles/signoz/internal/dashboards/dashboards/LICENSE).
