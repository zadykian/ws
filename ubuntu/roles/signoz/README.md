# signoz

The `signoz` role runs [SigNoz](https://signoz.io) in Docker on a host, to keep its telemetry and
its guests' for 90 days. It has a dashboard of the host and one of claude's usage. A guest runs no
SigNoz: its programs send to the host's collector
([the link](../incus/README.md#the-link-to-signoz)).

## Use

Open `https://signoz.HOST.DOMAIN` from a device of the tailnet, HOST being the host's name and
DOMAIN `WS_DOMAIN`. The [caddy](../caddy/README.md#the-record) role keeps the name in public DNS and
serves it. It passes the name to the UI on `127.0.0.1:3301`, by a route that this role writes. Both
wait for [the DNS token](../caddy/README.md#the-token).

No one logs in: SigNoz serves every request as its root user, and its UI says so. So the tailnet
is its guard: a member's device reaches the UI, and no host or guest does. A page of another name
in that device's browser, as a guest's dev server, could still send SigNoz a request. So the route
refuses one whose `Sec-Fetch-Site` header names another site, and passes a link's page load.

An SSH tunnel reaches the UI too, at `http://localhost:3301`, until Ctrl-C ends it:

```sh
ssh -N -o ControlPath=none -L 3301:127.0.0.1:3301 root@SERVER
```

Without `ControlPath=none`, the Mac's ssh would leave the tunnel open on
[a shared connection](../../../macos/roles/ssh/README.md#one-login-to-a-machine). On a device other
than the Mac, a `LocalForward 3301 127.0.0.1:3301` in `~/.ssh/config` serves too.

The host's values set the role, by its keys `WS_SIGNOZ_*`. ws reaches SigNoz's API at
`WS_SIGNOZ_URL`, `http://127.0.0.1:3301` by default.

### Retention

SigNoz keeps traces, metrics and logs for `WS_SIGNOZ_RETENTION_DAYS`, 90 days. Settings › General in
the UI shows it, and keeps rules set there for some logs. The trim may cut the days short where the
data passes the volume's mark.

### The dashboards

The role keeps each dashboard that `WS_SIGNOZ_DASHBOARDS` names, as their
[page](internal/dashboards/dashboards/README.md) says. It names both by default: Host, of the
machine's metrics and temperatures, and Claude, of what claude on the server cost and did
([claude](../claude/README.md#telemetry)). A run replaces a dashboard that differs from its file,
so an edit in the UI lasts until the next run. Edit a copy of it to keep your change.

### The compose files

SigNoz's [Foundry](https://github.com/SigNoz/foundry) forges the compose files from
`casting.yaml`, which pins every image. To change them, change the casting, then forge again with
[foundryctl 0.3.0](https://github.com/SigNoz/foundry/releases/tag/v0.3.0) and commit what it
writes:

```sh
cd ubuntu/roles/signoz
rm -rf deployment casting.yaml.lock
foundryctl forge --no-ledger --no-updater -f casting.yaml -p .
```

foundryctl never removes a file, hence the `rm`. Without the two flags, it reports each command to
SigNoz and asks GitHub for a newer release. A file or directory that a forge adds or drops takes its
entry in `mise.host.toml` too. No check compares the files with the casting.

After a change of SigNoz's image, refresh the dashboards' files as their page says, and commit them
with the casting.

## Limits

- A change of retention applies to the data that comes in after it. The days stored keep the
  retention they were written with.
- A token that the collector's mask missed rests in SigNoz until the retention ends it
  ([otelcol](../otelcol/README.md#the-tokens-shapes)). ws scrubs nothing that SigNoz stored.
- ClickHouse may use 4 GB of memory.
- A stop kills SigNoz's collector with no flush: a shutdown, a `docker stop` or an
  [upgrade of Docker](../docker/README.md#an-upgrade-of-docker). What it holds unsent is lost: 5 s
  of telemetry, a minute of the metrics made from spans, the hour's meter, and more while
  ClickHouse does not answer.
- A shutdown stops ClickHouse with the collector, so a wait there would save nothing. At the other
  stops the loss is the price of a container that ends at SIGTERM.
- A dashboard taken off the list stays in SigNoz. A run leaves a dashboard locked in the UI, and
  says so where it differs.

### The volume

ClickHouse's data lives on an ext4 image of a fixed size, mounted from boot, so that a full one
stops ClickHouse's inserts and never fills the root.

- Its size is the smaller of `WS_SIGNOZ_STORAGE_CAP_GIB`, 256 by default, and a share. A set
  `WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT` takes that percent of the root's size. Unset, the share is
  an eighth of the drive that holds root, up to 256 GiB: the half of root that the incus role keeps
  for the image ([The pool](../incus/README.md#the-pool)). Where `WS_INCUS_POOL_SOURCE` is set, the
  incus role grows no root, and the share is 25% of the root. The image takes its blocks from the
  root at once, and the run refuses a size that leaves the root under 10% free.
- A larger size grows it online: raise the smaller of the two. With the percent unset, the share
  is no more than the GiB value's default, so a growth past it takes a set percent. A smaller size
  is refused, as a shrink may lose data: follow
  [the steps of a shrink by hand](../../runbook.md#signozs-volume).
- A host in a container cannot make a loop device, and is refused.
- Unmounted, the volume leaves ClickHouse's container unable to start, rather than write to the
  root. A failed mount fails no boot.
- An ext4 error stops the volume's writes, and the root goes on. Nothing checks the volume at boot:
  run `e2fsck -f` by hand, with the mount stopped.
- A full volume stops the inserts. The telemetry sent meanwhile is lost; the root, Docker and the
  guests go on.
- The image, its mount and its trim are ws's units, in Go. mise has no mount, image or
  filesystem resource, so they would be shell under a hook, with no plan and no tests.

### The trim

ClickHouse and SigNoz keep no table under a size. So a timer runs `ws ubuntu host signoz trim` every
ten minutes, which drops the oldest day of traces, logs and metrics together while the data passes
the volume's mark. The mark leaves 10% to 20% of the volume free for merges and for what comes in
between runs.

- It never drops today. Where today's data and the tables kept whole pass the mark, the unit shows
  as failed until midnight UTC, and the inserts stop at the volume's edge.
- A run does nothing while ClickHouse is down or still starts, as at a boot. One that Docker reports
  unhealthy fails the unit.
- `ws ubuntu host signoz trim --check` plans the drops and applies none, and `--mark-bytes N` takes
  a mark of your own, for a trial.

## See also

- [otelcol](../otelcol/README.md), which sends SigNoz the data.
- [The dashboards' page](internal/dashboards/dashboards/README.md), and how to refresh them.
