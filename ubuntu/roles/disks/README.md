# disks

The `disks` role watches a host's drives, its pool and its guests' snapshots, so that a failing
drive or a full pool warns its owner before it breaks the host. smartd reads each drive's SMART data
and sends a problem to the host's bot, and the role's checks of the doctor read the rest. A guest
runs none of it, as its host holds the drives.

## Use

### smartd

The role installs Ubuntu's `smartmontools` with ws's `/etc/smartd.conf`, which goes in before the
package, so that the package starts smartd on it. smartd scans each drive, runs a short self-test
each Sunday at 02:00, and leaves a drive in standby asleep. It sends each problem once, by
`/usr/local/sbin/ws-smartd-notify`, which pipes smartd's warning to `ws ubuntu host notify send`
([Sending](../notify/README.md#sending)). A host with no bot logs the failed send in smartd's
journal.

### The checks

The role adds these to `ws ubuntu host doctor`, whose verdict the bot hears
([The checks](../doctor/README.md#the-checks)). A check that fails shows its hint, which names the
read to run by hand, as root:

- `disks-smart` runs `ws ubuntu host disks smart`, which reads each drive's health by smartctl and
  prints each drive that fails. A drive with no status, as one in standby, is a note, as is a host
  where smartd's unit skipped itself, which passes.
- `disks-pool` passes where `zpool status -x ws` reads the pool healthy: no device lost and no
  data error. zfsutils-linux scrubs each pool on a month's second Sunday, so it sees what a scrub
  finds within a month, and ws adds no scrub of its own. `zpool status -v ws` shows the errors.
- `disks-space` runs `ws ubuntu host disks space`, which prints the share that root and the pool
  keep free, each beside its floor ([The floors](#the-floors)).
- `disks-snapshots` runs `ws ubuntu host disks snapshots`, which names each guest of
  `WS_INCUS_GUESTS` whose newest snapshot is over 48 hours old. Incus takes one each day, so one
  missed fits within that. A guest with none passes while its instance is younger, so a new host
  passes before its first snapshot. A fork takes no snapshot, and no list names it.

### The floors

These values set the shares of free space that `disks-space` holds to, each from 1 to 99:

| Key | Default | The share of |
| --- | --- | --- |
| `WS_DISKS_ROOT_FREE_PERCENT` | 15 | root's filesystem that stays free, as df counts it |
| `WS_DISKS_POOL_FREE_PERCENT` | 15 | the pool's space outside its volumes' reservations that stays free |

The pool's share is its root dataset's `available` over the pool's size less its volumes'
reservations. That is the space where the guests' snapshots, the claude volumes and the forks
write, and where a full pool fails them ([The pool](../incus/README.md#the-pool)). zpool's `FREE`
counts the reserved space free, and a share of the whole pool would fail at once where the guests'
shares pass about 82%.

## Limits

- smartd runs on bare metal alone: the package's `smartmontools.service` holds
  `ConditionVirtualization=no`, so a cloud VM and CI's runner skip it. No mise service holds
  smartd, as one held running would read as a change at each run there.
- A change of `smartd.conf` reaches smartd at its next start, a reboot or
  `systemctl restart smartmontools.service`, as no service of mise's restarts it.
- smartd's warning names the drive's model and serial number, and passes Telegram on its way.

## See also

- [notify](../notify/README.md), the bot that hears smartd and the doctor.
- [Check 37](../../checks/alerts.md#the-checks), which proves on bare metal what CI's runner cannot:
  that smartd's warning reaches the bot.
