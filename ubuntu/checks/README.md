# The real machine's checks

These checks settle on a real host what CI's `host` job cannot: its runner has no GPU, TPM,
Wi-Fi, VPN, LAN or Mac, and never reboots. Run them once a change to the host or its guests
lands. A failure of check 1, 3 or 5 reopens the design of the host and its guests, and any other
the issue of its part. Checks 19 to 27, of the forks, the registry mirrors and Rex's sessions, are
on [their own page](forks.md). Checks 36 and 37, of the host's alerts, are on [another](alerts.md),
and check 38, of the host's sites on the Mac and the iPad, on [a third](sites.md).

## Use

1. Set the host and its guests `main` and `review` up, as
   [A new server](../../README.md#a-new-server) says. Give one guest `WS_NVIDIA_GPU: true`,
   and the host [the VPN's switch and values](../roles/ikeward/README.md#the-profile).
1. Run `ws ubuntu host setup` twice, then `ws ubuntu host guests setup NAME` for each guest.
1. Take the snapshots of each guest, as check 6 says.
1. Run each check's script where the check says, as root on the host unless it says otherwise.
   A check passes where every line its script prints is `ok`, each time it runs.
1. Take the steps by hand that a check lists, and note in the issue what a `Record:` asks.

## The checks

**1. Rootful Docker and a compose stack run in an unprivileged, nested guest on ZFS.**

- Run `guests.sh 1`.
- By hand, `docker compose up` a stack of your own with a published port in a guest.
- On the host, `modprobe -n -v` of each name in `incus profile get ws linux.kernel_modules` exits
  0, as a module the host's kernel lacks fails a guest's start.

**2. A guest's CUDA runs while the host's `nvidia-smi` feeds ws-fans, and two guests hold the one
GPU.** Again after a driver update and a cold boot.

- Run `host.sh 2` and `guests.sh 2`, with two guests that hold the GPU.
- `incus config device show NAME | grep -A2 gpu` shows the `gpu` device in each.
- `ls /dev/nvidia*` lists `nvidia0` and `nvidia-uvm` on a cold boot, on the host and in a guest.
- `systemctl show incus.service -p Wants,After` names `ws-nvidia-devices.service`.
- For the driver update, `apt-get install --only-upgrade` the host's driver and reboot. In a guest,
  `apt-cache policy` of its `nvidia-*-server` package names the host's new version, and
  `apt-get -s upgrade` lists no nvidia package. Run both scripts again.

**3. From a guest, as root, all drop.**

- Run `guests.sh 3 MAC_LAN=ADDRESS`, with `MAC_CABLE=ADDRESS` where the Mac's end of the cable is
  not `10.77.0.2`.
- From a guest, `ip link add link eth0 name v0 type vlan id 0` and `ping -I v0` reach nothing.
- In a guest, `docker network create -o com.docker.network.bridge.enable_icc=false n` fails, or a
  container on it reaches no other: ws supports no Docker network with ICC off.

**4. From the Mac, SSH reaches each guest over the tailnet.**

- Run `mac.sh 4 GUEST.NAME=ADDRESS...` on the Mac, docked at the cable, on the home LAN, and on a
  phone's hotspot. ADDRESS is the guest's `10.99.H.G`.
- From the Mac, a port of a guest that `ws-ingress` leaves out, such as 8080 with a listener, does
  not connect.
- For the ban, fail five logins from the Mac:
  `ssh -o PreferredAuthentications=password -o NumberOfPasswordPrompts=1 nobody@NAME`. In the guest,
  `fail2ban-client status sshd` lists the Mac's tailnet address. Lift it with
  `fail2ban-client set sshd unbanip ADDRESS`.

**5. ikeward on the host: the VPN comes up, and no guest holds it.**

- Run `host.sh 5`. The doctor's checks `ikeward` and `guests` run its reads too.

**6. A snapshot older than the latest restores a wrecked guest.**

- Run `host.sh 6`.
- Take `incus snapshot create NAME first`, then in the guest `touch /root/after-first`, and take
  `second`. Wreck the guest, such as by `rm -rf /usr/lib/systemd`.
- Run `incus snapshot restore NAME first`, which drops `second`, and start the guest.
- Passes: the guest boots without `/root/after-first`, SSH to it works, and
  `ws ubuntu host setup --plan` exits 0.

**7. After Docker's restart on the host and after its reboot, the bridge forwards and check 9
holds. Nothing loads `br_netfilter`.**

- Run `host.sh 7` and `guests.sh 3 9 MAC_LAN=ADDRESS`. Run them again after
  `systemctl restart docker`, and again after a reboot, once the guests are up.
- `systemctl show incus.service -p Requires` names `incus-guest-out.service`, and `docker ps` shows
  SigNoz's containers healthy.

**8. From the LAN no guest answers, and the host answers SSH and Tailscale's port alone.**

- Run `lan.sh HOST_ADDRESS GUEST_ADDRESS...` from another machine on the LAN, then `host.sh 8`.
- `docker ps --format '{{.Ports}}'` on the host lists no port beyond loopback, as Docker's rules
  open a published port on every network ahead of ufw.

**9. A Docker container in a guest sends OTLP to the bridge, and the host's SigNoz shows it under
the guest's `host.name`.**

- Run `guests.sh 9`.
- On the host, run `docker run --rm -i IMAGE ...` as `.github/otlp-checks.sh` does, with the
  image of `.github/alpine.sh`, once on the default bridge and once with `--network n` after
  `docker network create n`. SigNoz shows both under the host's `host.name`.
- `ufw show added | grep 4317` holds the rule, and
  `pgrep -u "$(incus config get NAME user.ws.uid)" -f forkproxy` finds the guest's proxy.
- Change `WS_DOCKER_BRIDGE_IP` and run `ws ubuntu host setup`: `ss -ltn | grep 4317` shows the new
  address.
- `incus config device unset NAME otlp mode`, then `ws ubuntu host setup`, sets the mode back.
- By hand, SigNoz's UI shows each guest's logs and metrics under its name, and the host's.

**10. `ws ubuntu host setup` and a guest's setup each plan nothing on a second run.**

- Run `ws ubuntu host setup` twice, then `host.sh 10`.
- Each Incus object takes ws's YAML back unchanged: `incus profile show ws | incus profile edit ws`
  exits 0, and so does the same for the bridge, an ACL and the pool. The plan then exits 0.
- An edit by hand, such as `incus network set incusbr0 ipv4.nat false`, shows in the plan, and the
  next run mends it. So does `nft flush table ip ws_guest_out`. After `nft flush ruleset` no plan
  shows that Incus's own rules are gone: each guest's return at its next start.
- `nft -c -f /usr/local/lib/ws/incus/guest-out.nft` exits 0.
- A guest's changed `address` fails the run, not the plan: `state/incus-ingress` names the old one.

**11. A new guest takes a lease, resolves a name and holds no secret. Several run at once, each
with its own host key and name.**

- Run `guests.sh 11`, with two or more guests, after `ws ubuntu host setup` and
  `ws ubuntu host guests setup NAME` make one. The doctor's check `guests` runs its `incus exec`.
- `incus config device show NAME | grep -E 'isolation|filtering'` shows four keys, each `"true"`.
- In a guest, `resolvectl dns` names the values' resolvers, never the bridge.
- `cat /proc/self/uid_map` in each guest shows a range apart from the others'.
- `incus exec NAME -- false; echo $?` prints 1, and `incus exec NAME -- test ! -e /dev/incus`
  passes.
- `zfs get refquota,refreservation ws/containers/NAME` prints the disk's size twice, and
  `incus config get NAME snapshots.expiry` is set.

**12. The TPM seals the host's secrets and holds the guests' keys, with nobody at the keyboard.**
Again after a reboot, and after an update of the board's firmware.

- Run `host-secrets.sh 12`, after the Mac's `ws macos servers enroll --server NAME`.
- `ws ubuntu host setup` prints no line of `guard/sshagent-lockout`, and `host.sh 10` passes.
- A new guest's setup makes its key by `ssh-tpm-keygen` and asks nobody.
- Remove a guest's `sign.pub`, and `ws ubuntu host setup` puts back the same key as its agent's
  `ssh-add -L`.
- `tpm2_getcap properties-variable` prints `lockoutAuthSet: 1` after the runbook's lockout step.

**13. A cloud VM is a host with its TPM off.** Again after a reboot.

- Set the VM up by its cloud-config, as [A new server](../../README.md#a-new-server) says.
  `ws ubuntu host setup` runs twice, and its plan exits 0 after each. Setup prints an off unit's
  line only where it sits between units that it writes, as the TPM's do. So in
  `/opt/ws/ubuntu/host`, `ws unit read service/fans guard/cable state/wifi-power-save
  service/nvidia-devices` says that each is off.
- Run `host-secrets.sh 13`, then `guests.sh 9`, `host.sh 10` and `mac.sh 4`.
- `incus network acl show ws-egress` holds the host's public address as a `/32`, and
  `168.63.129.16/32`. From a guest,
  `ping -c 1 -W 2 ADDRESS` of that address fails, and no address of the host's IPv6 answers.
- `modinfo zfs` names the module. `incus storage show ws` holds the volume's
  `/dev/disk/by-id/ID`, and `zpool list ws` lists the pool after a reboot.
- On the host, `ufw allow 8080/tcp` and `python3 -m http.server 8080`. From outside,
  `nc -z -w 5 ADDRESS 8080` fails, as the provider's firewall lets in TCP 22 and UDP 41641 alone.
  Stop the server, and `ufw delete allow 8080/tcp`.
- On the Mac, with this host its one server, `ws macos setup --plan` exits 0.
- Where the uplink's MTU is under 1500, a guest's download of 100 MB and an `scp` over the
  tailnet both end.
- On a VM with a vTPM, the fact `tpm` holds, and check 12 passes after a stop and a start.
  Where it fails, the provider keeps no vTPM state: turn the vTPM off.

**14. The host's deploy key and each guest's key serve GitHub, and no agent lists another's key.**

- On the Mac, run `ws macos servers enroll --server NAME`. Then run `host-secrets.sh 14` on the
  host.
- In a guest, push a commit by `git commit -S` to a sandbox repository:
  `gh api repos/OWNER/REPO/commits/SHA --jq .commit.verification.verified` prints `true`.
- The account's SSH signing keys on GitHub hold each guest's `sign.pub`.
- In a guest with a TPM, run `ssh-add -D` and `ssh-add -L`, then on the host
  `systemctl restart ws-ssh-agent@NAME.service`. Check 14 passes. Record: what `ssh-add -D` did.
- After a setup that changes `ws-ssh-agent@.service`, restart it for each guest, as a running
  agent takes the change at its next start alone.

**15. No guest holds a secret.**

- Run `host-secrets.sh 15`. In a guest that holds images, its scan reads for minutes. The doctor's
  check `guests` runs its reads that take no value, and leaves the scan to the script.
- From a guest, a push to the secrets' repository fails.
- `systemctl is-enabled apport.service` prints `masked`. After a reboot,
  `sysctl -n kernel.core_pattern fs.suid_dumpable` prints `|/bin/false` and `0`.
- In a guest's ssh session, `echo` a made-up `ghp_` and 36 letters: `history | grep -c ghp_` prints
  `0`.
- In a guest, `tail -n 1 /root/.claude/history.jsonl | jq .timestamp` prints 13 digits, and
  `systemctl status ws-claude-history.service` shows its last run passed.
  `find /root/.claude/projects/ -name '*.jsonl' -mtime +91` prints nothing.
- `systemctl show -p LogFilterPatterns strongswan.service` lists the five patterns.
- Change `WS_BASE_SWAP_SIZE_MIB` and run the setup: `zramctl` shows the new size, and
  `/dev/zram0` is the one swap. At `0`, after a reboot, there is no `/dev/zram0`.

**16. Each guest and the host's containers reach the VPN, and each guest resolves its names.** Again
after each of `systemctl restart incus`, `systemctl restart ufw` and `systemctl restart docker`.

- Run `host.sh 5`, then `reach.sh 16 VPN_TCP=ADDRESS:PORT VPN_NAME=NAME`. ADDRESS:PORT is a TCP
  service of the VPN's networks, and NAME a name in one of its domains.
- A host's container opens ADDRESS:PORT. `mac.sh 4 GUEST.NAME=ADDRESS` reaches a guest.
- `ufw status` holds one route rule out `ikeward0`, the tailnet's. In a guest, `resolvectl domain`
  shows `~.` on eth0, and `networkctl status eth0` names `10-netplan-eth0.network`.
- Once [the relay's](../roles/ikeward/README.md#the-relay) console steps are taken, the Mac reaches
  ADDRESS:PORT by `nc -z`, and `dscacheutil -q host -a name NAME` answers with an address.

**17. A guest's claude metrics reach the remote collector, with no machine's name.**

- In a guest, run a session of claude. Within a few minutes, the backend of
  `OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT` shows its `claude_code.` metrics, with no `host.name`.

**18. gh and git in a guest reach GitHub by the host's git proxy, with the owner's token.**

- Run `reach.sh 18 GIT_REPO=URL`, URL a repository on a server of
  `/etc/ws/git-proxy/git-servers.toml`, which each guest lists by its route.
- In a guest, in a sandbox repository of the owner's, push a branch, and clone a gist and push to
  it. Open two stacked pull requests and land them as `/flow:land` does. Each passes, and
  `journalctl -u ws-git-proxy@GUEST.service` holds its lines with no 401.
- In a guest, `mise settings get github.gh_cli_tokens` prints `false`.
- A run that seals a token anew restarts each `ws-git-proxy@NAME.service` once, its
  `ActiveEnterTimestamp` after the credential's time, and a second run restarts none.
- On the host, `systemctl cat ws-git-proxy@NAME.service` shows each guest's git proxy load
  `ws-git-tokens` and allow the VPN's floors by `IPAddressAllow`, the reviewer's too.

**28. The installer's first boot reaches the host's setup.**

- Install a host from the answers that `ws macos servers add` writes. `cloud-init status --long`
  ends `done`, and `ws ubuntu host values check` exits 0.
- From another machine on the LAN, during the first boot, `nmap -Pn -p- ADDRESS` finds TCP 22
  alone open.
- `ssh-keygen -lf /root/.ssh/authorized_keys` prints one line, of
  `WS_SECURITY_MAC_KEY_FINGERPRINT`, and `apt-config dump | grep Automatic-Reboot` prints `"true"`.
- With no `WS_INCUS_POOL_SOURCE`, the first boot's setup makes the pool on `ws-pool`, beside root.
- On a host on Wi-Fi, `iw dev LINK get power_save` prints `Power save: off` after the first boot
  and after a reboot, and `ws ubuntu host setup --plan` exits 0.
- `incus info | grep -A3 idmap` shows the range `1000000`, of size `1000000000`.
- Remove `/var/lib/ws/handles` from a stopped guest's disk: `incus start` fails on the device.

**29. A running guest takes the host's new devices at its setup.**

- After `ws ubuntu host setup`, `incus config device show NAME` lists `fork` and
  `registry-mirror-1` in each guest.
- `systemctl is-active ws-forks.service ws-registry@ghcr.io.service` prints `active` twice, and
  `zfs get -H -o value refreservation ws/registry/mirrors` prints the mirrors' size.
- `ws ubuntu host forks list` and `ws ubuntu guest fork list`, in a guest, print nothing and exit 0.

**30. The host answers at its name on the LAN.**

- From the Mac, `ssh -o HostName=NAME.local host.NAME` logs in, over the LAN and over the cable with
  the router off.
- `ip maddr show dev incusbr0` lists no `224.0.0.251`, `ss -lunp` names avahi on UDP 5353, and
  `avahi-daemon` runs after a second setup.
- With another machine on the LAN by the host's name, the host answers at `NAME-2.local`, as
  avahi renames on a clash.

**31. The Mac reaches the host directly through a home router.**

- Open the router's port by either way the runbook gives. From the Mac on another network, such as
  a phone's, run `ssh host.NAME true`. `ws macos servers list` then shows the host's link as
  `direct`.
- With NAT-PMP, `tailscale netcheck` on the host names `NAT-PMP` in its `PortMapping` line.

**32. The Mac's commands handle a host that is new or down.**

- `ws macos secrets add HOST` against a host before its first setup names `ws ubuntu host setup`,
  and against a host that is down gives ssh's failure. `ws macos servers enroll --server NAME`
  against a host whose first boot failed names `/var/log/cloud-init-output.log`.
- `ws macos servers remove HOST` with the host down prints a `By hand:` line of its hostname and changes
  no secret. With the host up, it drops the host's secrets key and deploy key on the secrets'
  repository. Either way, the fleet key changes, and each server left still opens the shared values.

**33. The host's lock holds each platform's pins.**

- In a clone, not `/opt/ws`, run
  `MISE_ENV=host mise -C ubuntu/host lock --platform linux-x64,linux-arm64`.
  `git diff --exit-code ubuntu/host/mise/` exits 0.

**34. The installer's LVM layout holds root, ws-pool and the pool at their sizes.**

- On a host from check 28, with the default `WS_SIGNOZ_STORAGE_CAP_GIB`, run `storage.sh`. B is
  an eighth of the drive, up to 256 GiB. Root's volume sits on one drive, and is 2B or more.
  `ws-pool` sits in its group. Incus's pool sits on `ws-pool`, its vdev's ashift and the module's
  floor are 12 or more, and SigNoz's image is B.
- Record: the line it ends with, the drive's size, B, root's, `ws-pool`'s and the image's.

**35. The host's services keep up while a guest takes the whole machine.**

- Give a guest NAME the host's cores and RAM as its `cpu` and `memory`, so that its load can take
  the whole machine.
- Run `pressure.sh NAME`. It reads the weight and `memory.low` of `system.slice` and of
  `docker.slice`, then times SigNoz and `ws ubuntu host guests list` idle and with `yes` on each
  of the guest's CPUs. With the guest still loaded, it loads each CPU from a unit of
  `system.slice` too, and wants that unit's CPU time three times the guest's or more.
- Then it wants the OOM score -500 for each daemon of the host's and each of SigNoz's containers.
  It fills the guest's memory with `tail /dev/zero` till the kernel ends it, and finds each daemon
  at its MainPID still, and each container at its PID. It stops its own load alone, by
  its command line and its unit.
- Record: the times, idle and under load, the two loads' CPU time, and the PIDs.

## Limits

- The scripts change nothing but where a check says so. A script of the host's fails where the
  host lists no guest, as a loop over none would pass.
- The App's token lets a guest push a `v*` tag, which is a release that `ws update` installs. No
  check stops it.
- Check 11 fails with one guest, and checks 2 and 3 need a second.
- `lan.sh` fails a guest where it can neither add a route to it by sudo nor find one, as a probe
  without the route proves nothing.
- A guest that took the host's tree, from a build that names no release, fails a release's setup
  until `/opt/ws` goes: run `incus exec NAME -- rm -rf /opt/ws`, then
  `ws ubuntu host guests setup NAME`.
