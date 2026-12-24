# doctor

The `doctor` role holds the host's checks of itself as a whole, the timer that runs them hourly,
and this page, the form that each role's checks take. `ws ubuntu host doctor` runs every check of
the host's roles by mise's doctor, and says whether the running host works. Its services run, its
tailnet is up, and its guests run and hold nothing of the host's. `ws ubuntu host setup --plan`
stays the other question, whether the host differs from the tree.

## Use

Run `ws ubuntu host doctor` as root on the host. It prints a line for each check, `PASS`, `FAIL`
with its hint, or `SKIP`, and exits 0 where none fails, else 1. It changes nothing.

`ws ubuntu host doctor --json` prints mise's report: `errors`, and `checks`, sorted by name, each
with its `name`, `description`, `source`, `status`, `message` and `hint`. A status is `pass`,
`fail`, `error` for a timeout, `skipped` for an `os` that leaves the machine out, or `blocked`
where a check that it `depends` on did not pass.

### The checks

| Check | Role | Fails where |
| --- | --- | --- |
| `services` | doctor | a service of mise's `[bootstrap.services]` differs from its config |
| `units` | doctor | a systemd unit that a service of ws's keeps `running` is not active, a timer included |
| `failed` | doctor | systemd lists a failed unit |
| `reboot` | base | `/run/reboot-required` stands, and logind holds no reboot, as the 04:00 one is |
| `tailnet` | tailscale | the node is not `Running`, or the tailnet serves not each of the host's routes and its exit node |
| `guests` | incus | a guest is down, lists a failed unit, or holds a key, a token, the VPN or the host's files |
| `ikeward` | ikeward | the host runs a VPN, and `ikeward status` fails |
| `gpu` | nvidia | the host takes NVIDIA's driver, and none is loaded, a new one waits for its reboot, or `nvidia-smi` fails or hangs |
| `fans` | fans | on the board that the role drives, `nct6687` is not loaded, or a header or a hwmon sensor of `/etc/ws/fans.json` cannot be read |
| `disks-smart` | disks | SMART reports a drive failing |
| `disks-pool` | disks | the pool `ws` lost a device, or holds a data error |
| `disks-space` | disks | root, or the pool's space outside the reservations, keeps less free than its floor |
| `disks-snapshots` | disks | a guest of the list holds no snapshot under two days old, and is older |
| `caddy` | caddy | a token is sealed, and Caddy serves no certificate of `HOST.DOMAIN`, or one that ends within 10 days, or the public record gives another address than `tailscale0`'s |

### Reading a fail

mise discards a check's output, so a fail shows its hint alone. The hint names the read that
says what fails, which you run by hand:

- `ws unit active`, in `/opt/ws/ubuntu/host`, names each unit that is not active.
- `ws ubuntu host tailscale check`, `ws ubuntu host guests check`, `ws ubuntu host caddy check`,
  `ws ubuntu host nvidia check`, `ws ubuntu host fans check`, `ws ubuntu host ikeward status` and
  `ws ubuntu host disks smart`, `space` and `snapshots` print a line for each problem.
- `zpool status -v ws` shows the pool's devices and the files that hold an error.
- `systemctl list-units --state=failed` lists the failed units. `systemctl reset-failed UNIT`
  clears one that you mended.

### The timer

`ws-doctor.timer` runs `ws-doctor.service` at half past each hour, which runs
`ws ubuntu host notify doctor`. It prints the doctor's JSON report into the journal, with a line of
the verdict. It sends a change of the verdict to the host's bot
([The doctor's verdict](../notify/README.md#the-doctors-verdict)).
`journalctl -u ws-doctor.service` shows each report. Half past keeps clear of the secrets' fetch on
the hour and of base's 04:00 reboot. A boot runs no missed hour, as a host that is starting fails
checks that it passes once up.

The unit succeeds on any verdict: a failed unit would fail the check `failed` at each run after.
It fails only where the doctor gave no report, as where ws or mise errs, whose error the journal
holds. The check `units` covers the timer. A driver that hangs can hold the `nvidia-smi` of the
check `gpu` past any signal, so the unit ends with its main process and waits for no other.

### A role's check

A check is `[doctor.checks.NAME]` in the `mise.host.toml` of the role whose part it reads, which
the host's conf.d link loads. It sets each of these keys:

- `description`, what holds where it passes;
- `run`, which `sh -c` runs in the role's directory, and which passes by exit 0;
- `hint`, fixed text that names the read to run;
- `timeout`, such as `"30s"`, which no check leaves to mise.

`depends` names a check whose fail blocks it. `run`, `description` and `hint` are mise's
templates, so none holds `{{`. A path in `run` is whole, `/usr/local/bin/ws`, as a timer's PATH
may lack `/usr/local/bin`. A check that loops, or reads the values, calls a read of ws's. That is
a subcommand `check` of the role's group, or `status` where `check` is taken. A role of several
parts takes one for each, as `disks smart`. It prints a line for each problem, names no secret,
and exits 1 where any stands.

## Limits

- A check reads the running host alone, and no value of the secrets.
- A host that no run joined to the tailnet with a key passes `tailnet` with a note, so the check
  holds where a run of `ws ubuntu host tailscale up` held the key.
- mise runs the checks side by side. Each read of a guest stops after 10 s, so a guest that
  hangs fails `guests` and leaves the others their time.
- A check of the same name in a later file replaces the whole entry. CI's `host` job writes
  `/opt/ws/ubuntu/host/mise.local.toml`, root's and 0644. The doctor's cases write it where the
  runner asks for a reboot, whose `reboot` adds `os = ["macos"]`, so the check skips there
  ([doctor_test.go](../../../e2e/host/doctor_test.go)). The notifier's cases write their own on each
  run, which skips `units` and adds the check `ci-notify`
  ([notify_test.go](../../../e2e/host/notify_test.go)).

## See also

- [The frame](../frame/README.md), for how a role's mise files load.
- [The host job](../../../.github/workflows/README.md#the-host-job), which runs the doctor after
  setup.
