# disks

The `disks` role watches a host's drives, so that a failing drive warns its owner before it breaks
the host. smartd reads each drive's SMART data and sends a problem to the host's bot. A guest runs
none of it, as its host holds the drives.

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

### The floors

These values set the shares of free space that the check of the space holds to, each from 1 to 99:

| Key | Default | The share of |
| --- | --- | --- |
| `WS_DISKS_ROOT_FREE_PERCENT` | 15 | root's filesystem that stays free, as df counts it |
| `WS_DISKS_POOL_FREE_PERCENT` | 15 | the pool's space outside its volumes' reservations that stays free |

## Limits

- smartd runs on bare metal alone: the package's `smartmontools.service` holds
  `ConditionVirtualization=no`, so a cloud VM and CI's runner skip it. No mise service holds
  smartd, as one held running would read as a change at each run there.
- A change of `smartd.conf` reaches smartd at its next start, a reboot or
  `systemctl restart smartmontools.service`, as no service of mise's restarts it.
- smartd's warning names the drive's model and serial number, and passes Telegram on its way.

## See also

- [notify](../notify/README.md), the bot that hears smartd.
