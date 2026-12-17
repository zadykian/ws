# The real machine's checks

These checks settle on a real host what CI's `host` job does not. Run them once a change to the
host or its guests lands. A failure reopens the issue of its part. Checks 19 to 27, of the forks,
the registry mirrors and Rex's sessions, are on [their own page](forks.md), and check 36, of the
host's alerts, on [another](alerts.md).

## Use

1. Set the host and its guests `main` and `review` up, as
   [A new server](../../README.md#a-new-server) says.
1. Take the snapshots of each guest, as check 6 says.
1. Run each check's script where the check says, as root on the host unless it says otherwise.
   A check passes where every line its script prints is `ok`, each time it runs.
1. Take the steps by hand that a check lists, and note in the issue what a `Record:` asks.

## The checks

**4. Each guest's fail2ban runs its sshd jail.**

- Run `mac.sh 4 GUEST.NAME...` on the Mac.

**6. A snapshot older than the latest restores a wrecked guest.**

- Run `host.sh 6`.
- Take `incus snapshot create NAME first`, then in the guest `touch /root/after-first`, and take
  `second`. Wreck the guest, such as by `rm -rf /usr/lib/systemd`.
- Run `incus snapshot restore NAME first`, which drops `second`, and start the guest.
- Passes: the guest boots without `/root/after-first`, SSH to it works, and
  `ws ubuntu host setup --plan` exits 0.

**7. After Docker's restart on the host, the bridge forwards and check 9 holds. Nothing loads
`br_netfilter`.**

- Run `host.sh 7` and `guests.sh 9`. Run them again after `systemctl restart docker`.

**8. The host's ufw holds the roles' rules alone, and nothing listens beyond SSH, Tailscale,
Caddy and avahi.**

- Run `host.sh 8`.

**9. A Docker container in a guest sends OTLP to the bridge, and the host's SigNoz shows it under
the guest's `host.name`.**

- Run `guests.sh 9`.

**11. Each guest is named by its name, resolves a name, and has its own host key.**

- Run `guests.sh 11`, with two or more guests.

**12. The TPM seals the host's secrets.**

- Run `host-secrets.sh 12`, after the Mac's `ws macos servers enroll --server NAME`.

**13. A cloud VM is a host with its TPM off, whose host's key seals its secrets.**

- Set the VM up by its cloud-config, as [A new server](../../README.md#a-new-server) says.
- Run `host-secrets.sh 13`, then `guests.sh 9` and `mac.sh 4`.

**14. The host's deploy key is P-256.**

- On the Mac, run `ws macos servers enroll --server NAME`. Then run `host-secrets.sh 14` on the
  host.

**15. No guest holds a secret.**

- Run `host-secrets.sh 15`. In a guest that holds images, its scan reads for minutes. The doctor's
  check `guests` runs its reads that take no value, and leaves the scan to the script.

**34. The pool's vdev takes an ashift of 12 or more.**

- On a host from the installer's LVM layout, run `storage.sh`.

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

- The scripts change nothing but where a check says so.
- The App's token lets a guest push a `v*` tag, which is a release that `ws update` installs. No
  check stops it.
- A guest that took the host's tree, from a build that names no release, fails a release's setup
  until `/opt/ws` goes: run `incus exec NAME -- rm -rf /opt/ws`, then
  `ws ubuntu host guests setup NAME`.
