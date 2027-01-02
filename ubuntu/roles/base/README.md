# base

The `base` role sets up the ground every machine stands on: the packages every machine gets, its
locale and time zone, unattended upgrades, and one swap on zram. On a host it also keeps core
dumps off, keeps the journal out of rsyslog, and announces the host's name on the LAN. It raises
the host's TCP timers too, for a Mac that sleeps.

## Use

1. On the host, set `WS_LOCALE`, `WS_SWAP_SIZE_MIB` or `WS_SWAPPINESS` in the machine's
   [values file](../frame/README.md#the-values-file). They are `en_US.UTF-8`, the RAM rounded up
   to a whole GiB, and 10 by default. A swap size of 0 turns the swap off.
   `WS_NIGHTLY_UPGRADES_ENABLED`, true by default, is a host's: it writes its own into each
   guest's values. The time zone is UTC on every machine, and no value names another.
2. Run `ws ubuntu host setup`, which sets the guests up too. A locale that glibc lacks fails the
   plan.

The packages are mise's lines: another list is a change to `mise.guest.toml` and `mise.host.toml`.

`fd`, `jq`, `rg`, `tokei` and `tree` run by the same names on a guest as on the Mac. Ubuntu names
fd's program `fdfind`, so on the host and each guest `/usr/local/bin/fd` links to it.

## Limits

### Git

git comes from Launchpad's git-core PPA, not from Ubuntu: the hooks that git's config holds need
git 2.54, newer than Ubuntu 26.04's. A run replaces Ubuntu's git with the PPA's, and
unattended-upgrades installs each of its releases.

- A machine that added the PPA by `add-apt-repository` must drop that source first: two keys for
  one repository fail apt.
- The PPA builds no package for apt's amd64v3 variant. A machine that sets
  `APT::Architecture-Variants` fails at git, or mixes its versions, until the setting goes.

### Unattended upgrades

`ws-upgrade.timer` runs at a quarter past each hour from 00:15 to 04:15 UTC, on a host and in each
guest and fork. A run changes nothing where [the probe](../../work/README.md) finds work. On an
idle machine it starts Ubuntu's own `apt-daily.service` and `apt-daily-upgrade.service`, once a
day. Ubuntu's timers for them are masked.

- A host probes again after its upgrade, and reboots at once where `/run/reboot-required` stands, as
  after a kernel's fix. A guest or a fork that changes its packages holds the reboot too, and so does
  the secrets' fetch, which may run the host's setup. A guest shares its host's kernel, and never
  reboots for one.
- No run forces an upgrade or a reboot, so one forgotten pane or idle claude holds back every
  security fix. `/var/lib/ws/upgrades.json` holds the nights that each has waited, and why. The
  doctor's check [`reboot`](../doctor/README.md#the-checks) fails after three nights in a row, and
  `ws ubuntu host upgrades check` names them. A night that the machine is off through does not count.
- A person's setup or `apt` upgrades at any hour. `ws ubuntu host upgrades run`, or
  `ws ubuntu guest upgrades run` in a guest, is a night's run by hand, whose reboot comes at once.
- `WS_NIGHTLY_UPGRADES_ENABLED: false` in the host's values turns the timer off on the host
  and in each guest, as for a job of CI. Nothing then upgrades or reboots a machine of its own
  accord. `ws ubuntu host upgrades check` notes it, and counts a wait of the nights before as a
  note too. The doctor then shows nothing, as mise discards a passing check's output: a host left
  so takes no security fix, and no check reports it. A run by hand still upgrades. A fork runs no
  setup, so its timer stays as its parent's was at the fork.
- A machine that is off through the night upgrades none that day. One that is off each night never
  upgrades, and no check reports it: run a night's run by hand there.
- A night in which no package list comes in, as with no network, is a wait. Where some lists fail, the
  upgrade takes what the others offer.
- Work that starts between the second probe and the reboot is cut. Work that starts during an
  upgrade goes on, but may lose a service that the upgrade restarts: one of Docker
  [stops its containers](../docker/README.md#an-upgrade-of-docker), and one of Incus cuts a
  `fork exec`.
- A failed upgrade leaves the reboot to a later run, as dpkg may be amid a package.
- An upgrade of unattended-upgrades that ships other settings asks which file to keep, as ucf takes
  ws's header for a change by hand. With no answer it keeps ws's; where you take the package's,
  the next run writes ws's back.

### The journal

rsyslog gets no copy of the journal, so no token that a tool printed outlives the journal's
rotation in `/var/log`. The kernel's messages still reach `kern.log`. Lines that rsyslog wrote
before stay until logrotate ends them.

### The swap

- No swapped page reaches a disk: the one swap is zram, in memory, and none outlives a reboot. A
  run swaps off every other area, and removes its file and its line in `/etc/fstab`.
- A run stops before it changes the swap where swapping off would bring back more than half the
  memory available.
- udev opens `/dev/zram0` as its swap goes off, and the kernel resets no open device. So a run
  writes the setup unit a drop-in, `ws-stop.conf`: a refused reset does not fail the unit's stop.
  ws resets the device itself, and tries again for 5 seconds.
- An Azure image that turns its agent's swap on gets that swap file back at each boot, until the
  next setup.
- A guest shares its host's kernel, and so its swap and its swappiness. Its own values for either
  change nothing.
- A change to the swappiness applies every file of `/etc/sysctl.d`, so a key changed there by hand
  takes effect too.

### Cores

A host keeps no core dump, as one writes a process's memory to disk, secrets included. The rule
holds for its guests too, as the kernel's settings for cores are the host's. apport is masked,
since it would set its own pipe again at each boot.

### A sleeping Mac's sessions

A Mac that sleeps with an ssh session open answers no packet. The host waits 24 h 11 min for it where
the session is idle, and about 8 h 15 min where output is unacknowledged. The kernel's defaults are
2 h 11 min and about 15 min. A guest's session goes through the host's connection, so guests and
containers keep the defaults.

- Each TCP socket of the host waits as long for a dead peer, as for a Mac that crashed, or changed
  networks on the public path. A stale Zed proxy then holds its
  [daemon](../zed/README.md#when-the-connection-drops) for 8 to 24 hours, or until a manual
  Reconnect. A keepalive of a socket's own shortens the idle wait alone.
- After a wake, output that waited may take 2 minutes to come, as by then the kernel sends it again
  only every 120 s. The terminal shows nothing new until it comes.
- A longer sleep with output waiting still ends the session, and so does the host's reboot.
- By the public path, a router's NAT timeout may end it sooner.
- Output that fills the connection's buffers stops its program until the wake. This is untried.
- A session that sleeps with a job in it keeps the host busy, so its upgrades wait.

### The host's name

A host announces its name as `NAME.local` by mDNS. Where the tailnet and the router's forward both
fail, the Mac logs in over the LAN by hand: `ssh -o HostName=NAME.local -p 22 host.NAME`, as
`host.NAME`'s port is the router's. ssh's config names no `NAME.local`
([ssh's hosts](../../../macos/roles/ssh/README.md#sshs-hosts)). It announces its addresses alone,
and no service.

- No guest learns the name: avahi ignores Incus's bridge. Docker's containers on the host hear it.
- ufw's stock rules pass mDNS, and ws adds no rule
  ([The host's firewall](../security/README.md#the-hosts-firewall)).

## See also

- [devtools](../devtools/README.md), [docker](../docker/README.md#an-upgrade-of-docker),
  [incus](../incus/README.md#an-upgrade-of-incus) and [tailscale](../tailscale/README.md): the other
  origins that unattended-upgrades installs.
- [The host job](../../../.github/workflows/README.md#the-host-job): CI's checks of the move to the PPA's git.
- [The frame](../frame/README.md): how a role's mise files and units run.
