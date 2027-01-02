# doctor

The `doctor` role holds the host's checks of itself as a whole, the timer that runs them hourly,
and this page, the form that each role's checks take. `ws ubuntu host doctor` runs every check of
the host's roles by mise's doctor, and says whether the running host works. Its services run, its
tailnet is up, and its guests run and hold nothing of the host's. `ws ubuntu host setup --plan`
stays the other question, whether the host differs from the tree.

## Use

Run `ws ubuntu host doctor` as root on the host. It prints a line for each check, `PASS`, `FAIL`
with its hint, or `SKIP`, and exits 0 where none fails, else 1. It changes nothing but the files that
its checks write in `/run/ws/doctor`.

`ws ubuntu host doctor --json` prints mise's report: `errors`, and `checks`, sorted by name, each
with its `name`, `description`, `source`, `status`, `message` and `hint`. A status is `pass`,
`fail`, `error` for a timeout, `skipped` for an `os` that leaves the machine out, or `blocked`
where a check that it `depends` on did not pass.

### The checks

| Check | Role | Fails where |
| --- | --- | --- |
| `services` | doctor | a service of mise's `[bootstrap.services]` differs from its config |
| `units` | doctor | a systemd unit that a service of ws's keeps `running` is not active, a timer included. Or a container of SigNoz's that `compose.yaml` keeps running is stopped or unhealthy, or Docker restarted it within 5 minutes |
| `failed` | doctor | systemd lists a failed unit |
| `reboot` | base | an upgrade or a reboot has waited three nights, on the host or in a guest, or the probe for work has failed for three. Or [Docker's upgrade](../docker/README.md#an-upgrade-of-docker) left a container down |
| `tailnet` | tailscale | the node is not `Running`, or the tailnet serves not each of the host's routes and its exit node |
| `guests` | incus | a guest is down, lists a failed unit, or holds a key, a token, the VPN or the host's files |
| `ikeward` | ikeward | the host runs a VPN, and `ikeward status` fails |
| `git-proxy` | gitproxy | GitHub refuses a guest's call through its git proxy, as where an App's key is dead or its installation is suspended, or gives no answer |
| `gpu` | nvidia | the host takes NVIDIA's driver, and none is loaded, a new one waits for its reboot, or `nvidia-smi` fails or hangs |
| `fans` | fans | on the board that the role drives, `nct6687` is not loaded, or a header or a hwmon sensor of `/etc/ws/fans.json` cannot be read |
| `disks-smart` | disks | SMART reports a drive failing |
| `disks-pool` | disks | the pool `ws` lost a device, or holds a data error |
| `disks-space` | disks | root, or the pool's space outside the reservations, keeps less free than its floor |
| `disks-snapshots` | disks | a guest of the list holds no snapshot under two days old, and is older |
| `caddy-certificate` | caddy | a token is sealed, and Caddy serves no certificate of `HOST.DOMAIN`, or one that ends within 10 days |
| `caddy-record` | caddy | a token is sealed, the host is on the tailnet, and its resolver finds no public record of `*.HOST.DOMAIN`, or one that gives another address than `tailscale0`'s |

### Reading a fail

mise discards a check's output, so a fail shows its hint alone. A check over several parts also
writes a subject for each that failed to `/run/ws/doctor/NAME`, which the bot's message holds, as
`main: docker.service failed`. The file is of the last run that failed: a run by hand that passes
leaves it, and the timer's next run empties the directory. The hint names the read that says what
fails, which you run by hand:

- `ws unit active`, in `/opt/ws/ubuntu/host`, names each unit that is not active and each container
  at fault, by its service in `/opt/signoz/compose.yaml`. `docker compose -p signoz logs SERVICE`
  shows its log. `docker inspect --format '{{json .State.Health}}' CONTAINER`, by its name in
  `docker ps`, shows what the check of an unhealthy one printed. `ws ubuntu host setup` starts a
  stopped one.
- `ws ubuntu host tailscale check`, `ws ubuntu host guests check`, `ws ubuntu host nvidia check`,
  `ws ubuntu host fans check`, `ws ubuntu host upgrades check`, `ws ubuntu host ikeward status`,
  `ws ubuntu host caddy certificate` and `record`, and `ws ubuntu host disks smart`, `space` and
  `snapshots` print a line for each problem.
- `journalctl -u 'ws-git-proxy*'` shows each call's guest and status, and why GitHub gave no token.
- `zpool status -v ws` shows the pool's devices and the files that hold an error.
- `systemctl list-units --state=failed` lists the failed units. `systemctl reset-failed UNIT`
  clears one that you mended.

### The timer

`ws-doctor.timer` runs `ws-doctor.service` at half past each hour, which runs
`ws ubuntu host notify doctor`. It prints the doctor's JSON report into the journal, with a line of
the verdict. It sends a change of the verdict to the host's bot
([The doctor's verdict](../notify/README.md#the-doctors-verdict)).
`journalctl -u ws-doctor.service` shows each report. Half past keeps clear of the secrets' fetch on
the hour. A host that is starting fails checks that it passes once up, so a boot runs no missed
hour. The unit also skips its run in a boot's first 10 minutes, as base's night upgrade may reboot
the host just before the half hour.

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
may lack `/usr/local/bin`. A loop over sockets with one tool may stand in the TOML, as
`git-proxy`'s does. A check that reads the values calls a read of ws's. That is a subcommand
`check` of the role's group, or `status` where `check` is taken. A role of several parts takes one
for each, as `disks smart`. It prints a line for each problem, names no secret, and exits 1 where
any stands.

A check over several parts gives a subject for each that fails, or a second fault under a red
check sends nothing. Its command hands `report` the check's own name and a `fault.Fault` for each
([fault.go](../../fault/fault.go)). A subject goes to Telegram, and a change of it sends a message. So
it holds ws's own words and names alone, as `lab: down`: no error's text, count, time or address. The
name of a guest's failed unit is the guest's own word, so one that systemd allows no unit shows as
`misnamed unit`. A failed read of one part is a fault of that part, as an error would lose the
subjects of the others.

## Limits

- A check reads the running host, and no value of the secrets. `git-proxy` also asks GitHub, and
  `caddy-record` the host's resolver. So a fault of GitHub's, of DNS or of the link can fail them on
  a host that works, `git-proxy` after a minute of retries. The next good hour's message takes it
  back.
- A host that no run joined to the tailnet with a key passes `tailnet` with a note, so the check
  holds where a run of `ws ubuntu host tailscale up` held the key.
- `units` may fail in the minutes of SigNoz's first start, and for 5 minutes after Docker restarts a
  container once. The next hour's message takes it back. It misses a container that is healthy and
  dies after each run of over 5 minutes.
- mise runs the checks side by side. Each read of a guest stops after 10 s, so a guest that
  hangs fails `guests` and leaves the others their time.
- A check of the same name in a later file replaces the whole entry. The notifier's cases of
  CI's `secrets` job write `/opt/ws/ubuntu/host/mise.local.toml`, root's and 0644. It skips `units`
  and `git-proxy`, and adds the check `ci-notify` ([notify_test.go](../../../e2e/host/notify_test.go)).

## See also

- [The frame](../frame/README.md), for how a role's mise files load.
- [The host job](../../../.github/workflows/README.md#the-host-job), which runs the doctor after
  setup.
