# base

The `base` role sets up the ground every machine stands on. It installs the packages every machine
gets, and sets the locale `en_US.UTF-8` and the time zone UTC. It turns on unattended upgrades,
and keeps the one swap on zram, `/dev/zram0`, the size of the RAM rounded up to a whole GiB. On a
host it turns core dumps off ([Cores](#cores)), journald forwards nothing to rsyslog
([The journal](#the-journal)), and avahi announces its name ([The host's name](#the-hosts-name)).
The role holds
mise config and a spec of ws's units ([The frame](../frame/README.md)):

| File | What it holds |
| --- | --- |
| [`mise.guest.toml`](mise.guest.toml) | The git-core PPA, the packages, and the units of every guest. |
| [`mise.host.toml`](mise.host.toml) | The same lines, for a host, and the units that turn cores off and waagent's swap, and avahi's package, file and service. |
| [`units.toml.tmpl`](units.toml.tmpl) | The units: the locale, the time zone, unattended upgrades, a host's reboot and apt's timers, journald, the swap, the swappiness and the cores. |
| [`files/`](files) | The files that the units write, the allowance of the PPA's origin and avahi's config. |

The values are `WS_BASE_LOCALE`, `WS_BASE_TIMEZONE`, `WS_BASE_SWAP_SIZE_MIB` and
`WS_BASE_SWAPPINESS` of the values file ([the README](../../../README.md#running-it-again)). The
packages are mise's lines, so another list is a change to `mise.guest.toml` and `mise.host.toml`.

## Git

Ubuntu 26.04 ships git 2.53. The hooks that git's config holds came in 2.54. So git comes from
Launchpad's git-core PPA, which held 2.56 for 26.04 on 2026-11-22.

mise writes the PPA as `/etc/apt/sources.list.d/mise-git-core.sources`, with its key. It keeps the
key only where its primary fingerprint is `F911 AB18 4317 630C 5997 0973 E363 C90F 8F1B 6217`,
Launchpad's for the PPA. A key with another fingerprint fails the run. apt takes the PPA's git over
Ubuntu's, as its version is higher. An installed git of Ubuntu's moves to the PPA's once. A machine
that holds the PPA's source from `add-apt-repository` must drop it first, as two keys for one
repository fail apt: the same holds for [Docker's source](../docker/README.md).
The PPA's index for apt's amd64v3 variant holds no `git`. A machine that set
`APT::Architecture-Variants` fails or mixes versions at git until the setting goes.
[files/52unattended-upgrades-git-core](files/52unattended-upgrades-git-core) goes to
`/etc/apt/apt.conf.d/` and allows the PPA's origin, so unattended-upgrades installs each release of
its git within a day.
[The `host` job](../../../.github/workflows/host.md) proves the move to the PPA's git in its guest
`ci`. It starts from Ubuntu's, which the guest's image holds. It fails where the setup leaves a
git below 2.54.

Setting a global `core.hooksPath` would not serve: a repository that sets its own, as ws does with
`.githooks`, skips it. Hooks in git's config run beside the repository's own.

## Locale and time zone

`locale -a` and `/etc/locale.gen` decide whether `locale-gen` runs, and `/etc/locale.conf` holds
`LANG`, where Ubuntu 26.04 keeps the system's locale. The time zone is the link `/etc/localtime`,
made without `timedatectl`, which needs a running systemd. `/etc/timezone`, which tzdata no longer
uses, is kept in step where the machine has it, for readers such as older JVMs and Python's
tzlocal. A locale that glibc lacks, or a zone with no file, fails the plan
([The state kind](../../../engine/core/kind/state.md)).

## Unattended upgrades

The stock `50unattended-upgrades`, left unchanged, installs Ubuntu's security updates daily, and
[devtools](../devtools/README.md#gh) allows gh's releases, [the PPA's origin](#git) git's, and
[tailscale](../tailscale/README.md#the-package) Tailscale's. `/etc/apt/apt.conf.d/20auto-upgrades`
holds the settings the package writes when its question is answered yes, under the role's header.
ucf, which keeps the file for the package, takes the header for a change made by hand. So an
upgrade of unattended-upgrades that ships other settings asks which file to keep, and keeps the
role's where no one answers. Where the package's is taken, the next run writes the role's back.
apt's daily timers and unattended-upgrades' check at shutdown are enabled and kept running.

A host reboots at 04:00 after an upgrade that asks for a reboot, as a kernel's fix does. Its unit
`file/base-reboot` writes [files/51unattended-upgrades-reboot](files/51unattended-upgrades-reboot),
which sorts after the stock file and sets `Automatic-Reboot` and its time. No value sets either. A
guest shares its host's kernel and has no unit: Rex brings its sessions back after the host's
reboot ([A reboot](../rex/README.md#a-reboot)). Its line is in `mise.host.toml` alone.

## The journal

Ubuntu's `/usr/lib/systemd/journald.conf.d/syslog.conf` sets `ForwardToSyslog=yes`, so rsyslog's
files under `/var/log` keep a second copy of each line, a token that a tool printed included. They
keep it past the journal's rotation, and outside its access. `/etc/systemd/journald.conf.d/syslog.conf`
sets `no`. It takes the same name, as a file of `/etc` replaces one of `/usr/lib` by its name.
Another name would sort before Ubuntu's, which would win. Where the file changes, the run restarts
`systemd-journald.service`, which reads its config as it starts. The kernel's messages still reach
`kern.log`, as rsyslog reads them apart. Lines that rsyslog wrote before stay until logrotate ends
them.

## The swap

A swapped page holds a process's memory, secrets included, so no page reaches a disk. The one swap
is zram, which keeps its pages compressed in memory, and none past a reboot. It needs no key, as an
encrypted swap file would. `WS_BASE_SWAP_SIZE_MIB` sets another size in MiB, and 0 none. zram takes
memory only as pages fill it, so its size may match the RAM's. The values refuse a negative size.

Ubuntu's `systemd-zram-generator` makes the device. Its file, `/etc/systemd/zram-generator.conf`,
stands over the package's, which would make one of half the RAM, and at 0 it names no device.

A device of another size is made again, and so is one with a size and no swap on it. A run stops
`systemd-zram-setup@zram0.service`, resets the device by the generator's `--reset-device`, and
starts the unit and `dev-zram0.swap`. It restarts no unit. The unit's own stop resets the device
as the swap goes off, and the kernel refuses that while a process still holds the device open.
The unit then fails and the device keeps its size, so that no start passes. A run tries the reset
50 times, 0.1 s apart. `zramctl --reset` would remove the device, which the unit's start waits
for.

Once zram is on, a run swaps off each other area of `/proc/swaps`. It drops each swap line of
`/etc/fstab`, and removes the areas' files and the installer's `/swap.img`.
It stops before it changes the swap where swapping the areas off, zram's included, would bring
back more than half the memory available in all. On a host, Azure's waagent makes `/mnt/swapfile`
again at each boot where `/etc/waagent.conf` sets `ResourceDisk.EnableSwap=y`, as GitHub's runner
image does. Where the file exists, a run sets the key to `n`.

A container shares its host's kernel, and so its swap and `vm.swappiness`. Every guest is one, so
the swap's unit and the restart of `systemd-sysctl` are a host's alone: `side = "host"` drops them
from a guest, whose mise file names neither. A host in a container skips both, and says so. The
swappiness's file is written everywhere.

## The swappiness

The kernel's swappiness is 10, not its default 60, so that under memory pressure it frees the page
cache in preference to swapping memory out. `WS_BASE_SWAPPINESS` sets another, from 0 to 200, in
`/etc/sysctl.d/99-swappiness.conf`, and the values refuse one outside that range. Where the
kernel's value differs from the file's, the run restarts `systemd-sysctl.service`. It applies every
file of `/etc/sysctl.d` as boot does, so a key changed by hand there takes effect too.

## Cores

A core dump writes a process's memory to disk in the clear, secrets included. So a host keeps
none, and a guest neither: `core_pattern` and `suid_dumpable` are no namespace's, and the program
of a pipe runs in the host's. The units sit in `mise.host.toml` alone.

- `/etc/sysctl.d/99-cores.conf` sets `fs.suid_dumpable = 0` and `kernel.core_pattern =
  |/bin/false`, a pipe that keeps no core. Its name sorts after Ubuntu's `10-coredump-debian.conf`.
  Where `/proc/sys` holds other values, the run restarts `systemd-sysctl.service`.
- `/etc/systemd/system.conf.d/99-cores.conf` sets `DefaultLimitCORE=0:0` for every unit, which
  the run puts in force by `systemctl daemon-reexec`. Root raises its own hard limit, and a pipe
  ignores the limit, so no `limits.d` file would serve. Debian's soft limit of 0 stays.
- apport writes its pipe and `2` back at each boot, so the run masks `apport.service`, and stops
  it, before the restart that writes ws's values. A purge would not serve: `ubuntu-server` depends
  on apport, and its removal pulls `systemd-coredump`. A mask of a missing unit reads `masked` too.

## The host's name

A host runs avahi, so the Mac finds it at `NAME.local` by mDNS over the LAN or the cable, with no
lease to hold static on the router. `avahi-daemon` is a package of `mise.host.toml`, with its
service running and enabled. The cloud VM runs it too, as a host does, and its provider's NIC lets
in nothing off its link.

[files/avahi-daemon.conf](files/avahi-daemon.conf) is ws's file. mise writes it and its directory
before the package, so that the postinst starts avahi on it, and dpkg keeps it. A change restarts
the service, as a reload re-reads service files alone. avahi takes the hostname unchanged. It
announces the host's addresses and no service, HINFO, workstation record or domain. It reflects
nothing and looks up no wide-area name. `deny-interfaces` names Incus's bridge, `incusbr0`, so no
guest learns the name, and `TestAvahiDeniesTheGuestsBridge` fails where the bridge's name moves.
Docker's bridges and its containers' veths stay on, so a container there hears the name.
systemd-resolved holds no port 5353: Ubuntu's `00-disable-mdns.conf` sets `MulticastDNS=no`. apt
takes avahi's Recommends too, so `libnss-mdns` puts `mdns4_minimal` into nsswitch's `hosts` line,
and the host's own `.local` lookups go by mDNS. No role of ws resolves one.

ufw's stock `before.rules` and `before6.rules` pass UDP 5353 to `224.0.0.251` and `ff02::fb`,
so ws adds no rule ([The host's firewall](../security/README.md#the-hosts-firewall)).
`TestNoRoleTouchesUfwsMDNSRules` holds that no role names either file. `host.sh 8` lets avahi's
UDP 5353 listen on every address.
