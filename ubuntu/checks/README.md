# The real machine's checks

The build of the host and its guests rests on Incus 7.0's docs, and CI has no runner of the host's
kind. Checks 1 to 11 came with the host and its guests, and 12 on with the secrets that the host
keeps for them. The maintainer runs them on the real machine, and 13 on a cloud VM set up as a
host, in one sitting once their build lands. A failure of check 1, 3 or 5 reopens the design. A
failure of a later check reopens the issue of its part for a fix. The builders' own open points,
each with its check, are in [builders.md](builders.md). Checks 19 and on try the forks, the mirrors and
Rex's sessions, on [their own page](forks.md). The scripts run nothing in CI, but
[checks-test.sh](checks-test.sh) tries their functions in `lint`, against stand-ins for the tools.

## The scripts

Each prints a line a check, `ok` or `FAIL` with what it saw, and exits 1 where any fails. They
change nothing but where a check says so. Run `host.sh` and `guests.sh` as root. A script of the
host's fails before its checks where the host lists no guest, as a loop over none would pass. A
probe of a guest fails where that guest runs no command.

| Script | Runs | Checks |
| --- | --- | --- |
| [host.sh](host.sh) `[CHECK...]` | On the host. | 2 (the host's part), 5, 6, 7, 8 (the host's part), 10. |
| [guests.sh](guests.sh) `CHECK... [guest=NAME...] [MAC_LAN=ADDRESS]` | On the host. It pushes [guest.sh](guest.sh) into each guest, runs it and removes it. | 1, 2, 3, 9, 11. |
| [guest.sh](guest.sh) `CHECK...` | In a guest, by `guests.sh`. | The guest's part of 1, 2, 3 and 9. |
| [mac.sh](mac.sh) `4 GUEST.NAME=ADDRESS...` or `22 GUEST FORK` | On the Mac, as its user. | 4, and 22 on [forks.md](forks.md). |
| [lan.sh](lan.sh) `HOST_ADDRESS [GUEST_ADDRESS...]` | On another machine on the LAN. | 8's LAN part. |
| [host-secrets.sh](host-secrets.sh) `[CHECK...]` | On the host, the real one or a cloud VM. It sources [held.sh](held.sh) for 15. | 12 or 13, by the host's TPM, then 14 and 15. |
| [scan.sh](scan.sh) `[SINCE] <VALUES` | In a guest, by `host-secrets.sh`, and in `ci` by CI's host job. | 15's seek of the values. |
| [forks.sh](forks.sh) `CHECK... guest=NAME [count=N]` | On the host. It sources [forks-lib.sh](forks-lib.sh) and [forks-pool.sh](forks-pool.sh). | 19, 21 and 26, on [forks.md](forks.md). |
| [reach.sh](reach.sh) `CHECK... [guest=NAME...] [VPN_TCP=ADDRESS:PORT] [VPN_NAME=NAME] [GIT_REPO=URL]` | On the host. | 16, 18, and 20 on [forks.md](forks.md). |
| [forks-life.sh](forks-life.sh) `23\|24 prepare\|verify\|clean`, `27 run` | On the host. It sources [forks-lib.sh](forks-lib.sh) and [forks-rex.sh](forks-rex.sh). | 23, 24 and 27, on [forks.md](forks.md). |
| [mirrors.sh](mirrors.sh) `25 guest=NAME` | On the host. It sources [forks-lib.sh](forks-lib.sh) and [registry-probes.sh](registry-probes.sh), which `.github/registry-checks.sh` and `.github/registry-cache-checks.sh` source too. | 25, on [forks.md](forks.md). |

Set the host and two guests up first, as the [runbook](../runbook.md) says. Run
`ws ubuntu host setup` twice, then give each guest its setup, `ws ubuntu host guests setup NAME`.
Two guests are the least: checks 2, 3 and 11 need a second. Give one `WS_NVIDIA_GPU: true`, and set
the host ikeward's values. Take the snapshots of each, as check 6 says.

## The checks

**1. Rootful Docker and a compose stack run in an unprivileged, nested guest on ZFS.** This
reopens the design where it fails.

- Where: the host, `guests.sh 1`.
- It checks: the guest is an unprivileged container, and its root is on ZFS. Docker's storage
  driver is overlay2 or overlayfs. A container runs, and a compose stack of two services reaches itself.
- Passes: every line is `ok`. By hand, `docker compose up` of a stack that ws has no part in, such
  as one with a published port, runs in the guest too.

**2. A guest's CUDA runs while the host's `nvidia-smi` feeds ws-fans, and two guests hold the one
GPU.** Again after a driver update and a cold boot.

- Where: the host, `host.sh 2` and `guests.sh 2`.
- It checks: the host's `nvidia-smi` answers, ws-fans runs, and its `nvidia-smi` stream is in its
  cgroup. Each problem that ws-fans logged since it started, such as no NVML or no reading of the
  GPU, is followed by its `back` line. Then `libcuda` initialises in each guest that holds the
  GPU, both at once, with the driver of the host's module.
- Passes: every line is `ok`, `guests.sh 2` with two guests.
- By hand, for the driver update: `apt-get install --only-upgrade` the host's driver, and reboot.
  Then run `apt-cache policy` of the guest's `nvidia-*-server` package, which must name the host's
  new version. Run both scripts again. Do the same after a cold boot: power off, wait, power on.

**3. From a guest, as root, all drop.** This reopens the design where it fails.

- Where: the host, `guests.sh 3 MAC_LAN=ADDRESS`, with `MAC_CABLE=ADDRESS` if the cable's end is
  not `10.77.0.2`.
- It checks, from each guest, that nothing answers at these addresses. They are the router, the
  host's LAN, bridge and cable addresses and its resolver, and another guest and its address in
  the host's slot. They are the Mac's LAN and cable addresses too. A ping answered, or a
  TCP port that connects or refuses, fails it. Then the internet passes: a ping, a name and
  HTTPS. Then a packet under another guest's address, and a frame under another guest's MAC,
  reach nothing. The guest flushes its neighbour cache first, so that a reply would come back to
  it. The script puts the address and the MAC back.
- Passes: every line is `ok`.

**4. From the Mac, SSH reaches each guest over the tailnet.**

- Where: the Mac, `mac.sh 4 GUEST.NAME=ADDRESS...`, once at each place: docked at the cable, on
  the home LAN, and on a phone's hotspot. ADDRESS is the guest's `10.99.H.G`, which the host's
  `/etc/hosts` gives `GUEST.HOST`.
- It checks a login by key through the host. It checks that sshd in the guest saw a tailnet
  address, one of `100.64.0.0/10`, in a login straight to ADDRESS, as a jump shows the host's.
  That login checks the guest's key under `GUEST.NAME`, where the login through the jump filed it.
  And it checks that the guest's fail2ban runs its `sshd` jail.
- Passes: every line is `ok` at each place.
- By hand, for the ban: from the Mac, fail five logins as a user that is not there
  (`ssh -o PreferredAuthentications=password -o NumberOfPasswordPrompts=1 nobody@NAME`, five times).
  In the guest, `fail2ban-client status sshd` lists the Mac's tailnet address. Lift it with
  `fail2ban-client set sshd unbanip ADDRESS`.

**5. ikeward on the host: the VPN comes up, and no guest holds it.** This reopens the design where
it fails.

- Where: the host, `host.sh 5`.
- It checks: `ikeward status` passes on the host. No guest holds ikeward's binary or link, nor runs
  strongSwan.
- Passes: every line is `ok`.

**6. A snapshot older than the latest restores a wrecked guest.**

- Where: the host, `host.sh 6`.
- It checks: the profile takes a daily snapshot with an expiry, and each guest holds two
  snapshots.
- By hand: take `incus snapshot create NAME first`, then in the guest `touch /root/after-first`,
  and take `second`. Then wreck the guest, such as
  `rm -rf /usr/lib/systemd`, and let it fail. On the host, `incus snapshot restore NAME first`,
  which drops `second` as ZFS restores the latest alone, and start the guest. It boots and
  `/root/after-first` is gone.
- Passes: the guest boots, SSH to it works, and `ws ubuntu host setup --plan` exits 0.

**7. After Docker's restart on the host and after its reboot, the bridge forwards and check 9
holds. Nothing loads `br_netfilter`.**

- Where: the host. Run `host.sh 7` and `guests.sh 3 9 MAC_LAN=ADDRESS`, then `systemctl restart
  docker` and run them again, then `reboot`, wait for the guests, and run them a third time.
- It checks: no `br_netfilter` module and no `/proc/sys/net/bridge`, IPv4 forwarding on, the two
  tables of sources loaded and the bridge up.
- Passes: every line is `ok` each time.

**8. From the LAN no guest answers, and the host answers SSH and Tailscale's port alone.**

- Where: another machine on the LAN, `lan.sh HOST_ADDRESS GUEST_ADDRESS...`. Then the host,
  `host.sh 8`.
- It checks: SSH answers, a list of other TCP ports does not, and no guest answers a ping or
  SSH, even with a route to it through the host. A guest fails where the script can neither add
  that route by sudo nor find it in place. On the host, ufw denies incoming and holds no
  allow that ws's roles do not open. Nothing listens on every address but SSH, the DHCP client,
  Tailscale's UDP port 41641 and avahi's UDP 5353.
- Passes: every line is `ok`.

**9. A Docker container in a guest sends OTLP to the bridge address on 4317, and the host's SigNoz
shows it under the guest's `host.name`. Nothing in that guest listens on `14317`.**

- Where: the host, `guests.sh 9`.
- It checks: a container sends one log record by gRPC to the bridge, as the collector's socket
  takes it. Then SigNoz's ClickHouse holds the record, its body a token, under `host.name` of the
  guest. The guest listens on no `14317`, and the proxy's socket is `otelcol-contrib`'s at 600.
- Passes: every line is `ok`. By hand, SigNoz's UI shows the guest's logs and metrics under its
  name, and the host's under its own.

**10. `ws ubuntu host setup` and a guest's setup each plan nothing on a second run.**

- Where: the host. Run `ws ubuntu host setup` twice, then `host.sh 10`.
- It checks: the host's plan, and each guest's plan through `incus exec`, exit 0. It holds for a
  build that names no release too, whose guests take the host's tree and run it in place.
- Passes: every line is `ok`.

**11. A new guest takes a lease, resolves a name and holds no secret. Several run at once, each
with its own host key and name.**

- Where: the host, `guests.sh 11`, after a guest is new: `ws ubuntu host setup`, then `ws ubuntu
  host guests setup NAME`.
- It checks: each guest holds the address its list gives, is named as its list says and resolves
  a name. It holds no clone of the secrets and no fnox. No two guests share an SSH host key. It
  fails with one guest.
- Passes: every line is `ok`, with two or more guests running.

**12. The TPM seals the host's secrets and holds the guests' keys, with nobody at the keyboard.**

- Where: the real host, `host-secrets.sh 12`, after the Mac's `ws macos secrets add HOST`. Again
  after a reboot, and after an update of the board's firmware.
- It checks: the fact `tpm` holds, and the TPM's lockoutAuth is set, as `ws ubuntu host tpm
  lockout` prints nothing. The secrets key, `ws-github-app-private-key` and `ws-git-tokens` are each
  sealed by `host+tpm2`, as their header's ID says, and each opens with no prompt. An input that is
  empty has no credential, and its line says so. The host's deploy key and each guest's key are
  `.tpm` keys, with no `.cred`. A connect to a guest's agent starts `ws-ssh-agent@GUEST.service`
  by its socket. It runs as a user of its own in the group `tss`, and sees its own directory of keys
  alone.
- Passes: every line is `ok`, each time. By hand: `ws ubuntu host setup` prints no line of
  `guard/sshagent-lockout`. A new guest's setup makes its key by `ssh-tpm-keygen` under
  `SSH_ASKPASS_REQUIRE=force`, and asks nobody. `host.sh 10` after a second run.

**13. A cloud VM is a host with its TPM off.**

- Where: the cloud VM, set up by the runbook's steps by hand, `host-secrets.sh 13`. Again after a reboot.
- It checks: the fact `tpm` is off. The secrets key, both tokens, the host's deploy key and
  each guest's key are sealed by `host`, and the first three open with no prompt. ufw is on, and
  zram is the one swap. Where `/etc/waagent.conf` is there, its last `ResourceDisk.EnableSwap` is
  `n` and no `/mnt/swapfile` is back. The host reaches the provider's metadata at
  `169.254.169.254`, which its agent needs, and no guest does, as `ws-egress` drops
  `169.254.0.0/16`. Each guest reaches the internet.
- Passes: every line is `ok`, each time. `guests.sh 9` shows a guest's data in the host's SigNoz,
  and `host.sh 10` a second run's plan.
- By hand, the provider's firewall beside ufw: `mac.sh 4` reaches each guest over the tailnet.
  Then on the host, `ufw allow 8080/tcp` and `python3 -m http.server 8080`. From outside,
  `nc -z -w 5 ADDRESS 8080` fails, as the provider's rules close the port. Stop the server, and
  `ufw delete allow 8080/tcp`.

**14. The host's deploy key and each guest's key serve GitHub, and no agent lists another's key.**

- Where: the host, `host-secrets.sh 14`, once the Mac's add has started `ws-secrets-fetch.service`,
  by hand as below or by its timer. Then a guest and the Mac, by hand.
- It checks: the host's deploy key is P-256, and its agent lists it alone. The host holds the
  secrets' clone, and `ws-secrets-fetch.service` ran and last passed. Each guest's agent lists that
  guest's key alone, inside the guest, and its `/root/.ssh/ws-sign.pub` is the host's copy.
- By hand: on the Mac, `ws macos secrets add HOST` shows the host's `secrets key:` line and adds its
  P-256 deploy key, and `systemctl start ws-secrets-fetch.service` on the host then passes. In a
  guest, a commit by `git commit -S` pushed to a sandbox repository shows Verified:
  `gh api repos/OWNER/REPO/commits/SHA --jq .commit.verification.verified` prints `true`.

**15. No guest holds a secret.**

- Where: the host, `host-secrets.sh 15`.
- It checks: the host holds no `/etc/ws/git-tokens.toml`, `/etc/ws/gh-token` or `/etc/ws/env`.
  No guest holds those, the secrets' clone, `claude.env`, `/root/.ssh/ws-sign` or a private key
  under `/root/.ssh`. A guest's gh holds no token's shape in its `hosts.yml`, and its miserc
  names the env `guest` alone. [scan.sh](scan.sh), pushed into each guest, seeks the values that
  the host sealed, GitHub's token and each git server's. It reads all files under 1 GiB, the
  processes' environments and command lines, and the journal. Its mark, planted in each first,
  shows that each reader sees a value. It prints the places alone, and leaves a `ws-scan` line in
  the guest's journal. In a guest that holds images, it reads for minutes.
- Passes: every line is `ok`.

**16. The VPN's guest reaches the VPN, and no other guest does.**

- Where: the host, `host.sh 5`, then `reach.sh 16 VPN_TCP=ADDRESS:PORT VPN_NAME=NAME`. ADDRESS:PORT
  is a TCP service of the VPN's networks, and NAME a name in one of its domains. Again after each
  of `systemctl restart incus`, `systemctl restart ufw` and `systemctl restart docker`.
- It checks: one guest holds `WS_IKEWARD_VIA_HOST`, and the host's VPN is up. That guest's NIC
  holds `ws-egress-vpn`, and each other's `ws-egress`. In that guest, resolved's drop-in and
  eth0's are there, a name outside the VPN resolves, and NAME resolves. The host routes its packet
  to ADDRESS out `ikeward0`, and it reaches ADDRESS:PORT. No other guest resolves NAME or reaches
  ADDRESS:PORT.
- Passes: every line is `ok`, each time. By hand: `mac.sh 4 GUEST.NAME=ADDRESS` still logs in to that
  guest.

**17. A guest's claude metrics reach the remote collector, with no machine's name.**

- Where: a guest, then the remote collector's backend, by hand.
- In a guest, run a session of claude. Within a few minutes the backend of
  `OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT` shows that session's `claude_code.` metrics, through the
  host's receiver on `127.0.0.1:4319`.
- Passes: the backend shows them, and none holds `host.name` among its resource's attributes.

**18. gh and git in a guest reach GitHub by the host's git proxy, with the owner's token.**

- Where: the host, `reach.sh 18`, with `GIT_REPO=URL`, a repository on a server of
  `/etc/ws/git-proxy/git-servers.toml`. Then a guest, by hand.
- It checks, from each guest: the gh that ws installs, whose version an `info` line gives,
  passes `gh auth status` and `gh api user`. `gh release download` of ws's latest `ws.sha256`
  follows its redirect to a release's asset host. `gh run view --log` reads Actions' blob hosts.
  git lists ws's `main`, and in the VPN's guest GIT_REPO, by its server's route. The git proxy's
  journal holds a line of each call, and no token's shape.
- Passes: every line is `ok`. By hand, in a guest, in a sandbox repository of the owner's: push a
  branch with `git push`, and clone a gist and push to it. Open two stacked pull requests and land
  them as `/flow:land` does, by `gh stack link`, `gh pr ready`, `gh pr edit --base` and
  `gh pr merge`. Each passes, and `journalctl -u ws-git-proxy@GUEST.service` holds its lines.
