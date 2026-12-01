# signoz

The `signoz` role, mise's config and ws's units in `ubuntu/roles/signoz`, runs
[SigNoz](https://signoz.io) in Docker, which keeps the machine's telemetry for 90 days. Its UI and
its OTLP/gRPC intake listen on loopback, with no login. It has a dashboard of the host and one of
claude's usage.

## The host's alone

The role is a host's: its lines are in `mise.host.toml` alone, and its keys, `WS_SIGNOZ_*`, in
the host's values. A guest has no SigNoz: its collector sends to the host's by a socket
([the link](../incus/sockets.md#the-link-to-signoz)).

## The stack

SigNoz runs on the system's Docker daemon from the compose files in
`ubuntu/roles/signoz/deployment`, which mise copies to `/opt/signoz` (`mise.host.toml`). Only two
ports are published, on loopback: the UI on `127.0.0.1:3301` and the OTLP/gRPC intake on
`127.0.0.1:14317`, which the host's collector alone uses, for its guests' data too. 3301 was
SigNoz's UI port before 8080, which dev servers often take.

ClickHouse, SigNoz's database, may use 4 GB of memory. Without a limit of its own, it would size
itself to the host's RAM, as it cannot see the limit of `docker.slice`.

No one logs in: SigNoz serves every request as its root user, and its UI shows a banner that says
so. The role draws the root user's password on the machine, once, in `/opt/signoz/root.env`,
which only root reads; nothing else needs it. Reach the UI through an SSH tunnel, then open
`http://localhost:3301`:

```sh
ssh -N -L 3301:127.0.0.1:3301 root@SERVER
```

A `LocalForward 3301 127.0.0.1:3301` in the client's `~/.ssh/config` does the same.

mise copies the files first. Then ws's units (`units.toml.tmpl`) run in this order, after
Docker's. They call `ws ubuntu host signoz`. otelcol's units hang below the sync:

- `state/signoz-password` runs `ws ubuntu host signoz password` where its `--check` fails: where
  `root.env` is missing, or has another owner or mode.
- `state/signoz-volume` runs `ws ubuntu host signoz volume` where its `--check` fails: where the
  image is missing, smaller than wanted, or not the size of its device and filesystem, or `data`
  is not 101:101 at 0750 ([The volume](#the-volume)).
- `service/signoz-volume` is the mount unit `var-lib-ws-signoz-clickhouse.mount`, enabled and
  running. The project starts after it.
- `compose/signoz`, of the kind `compose`, ups the project. It keeps the SHA-256 of the files in
  `/opt/signoz`, `root.env` included, in `/var/lib/ws/compose/signoz`. Where they differ from the
  last good up, as after a new password or a forge, it recreates every container. A container
  would not see a bind-mounted file's change otherwise. Otherwise it ups only where a service that
  keeps running is down, as an up runs the schema migrator again.
- `state/signoz-sync` runs `ws ubuntu host signoz sync` where its `--check` fails: it waits for
  the API, then sets the retention and the dashboards.
- `service/signoz-trim`: the timer `ws-signoz-trim.timer` and its service, which run
  `ws ubuntu host signoz trim` every ten minutes ([The trim](#the-trim)). Setup writes and starts
  the timer and never runs the trim.

otelcol's units wait on the sync.

## Retention

SigNoz keeps traces, metrics and logs for 90 days, `WS_SIGNOZ_RETENTION_DAYS`; its own default is 15
days, and 30 for metrics. The role sets it through SigNoz's API before anything is sent, as a change
applies only to data that comes in after it. It sets it after SigNoz's schema migrator has finished
too, as the migrator sets its own. Settings › General in the UI shows it; rules set there to keep
some logs for another time stay. `ws ubuntu host signoz sync --check` reads it and reports
what it would change, and skips it where SigNoz isn't running.

The trim may cut the 90 days short, where the data passes the volume's mark
([The trim](#the-trim)).

The days already stored keep the retention they were written with. Each log row holds its own
days. A trace or metric part takes the new TTL only when it next merges, which a closed day rarely
does. ws does not rewrite the stored data.

Ninety days bound how long a secret that a session printed rests in SigNoz, where the collector's
mask missed it ([otelcol](../otelcol/README.md#the-tokens-shapes)). ws scrubs nothing that SigNoz
stored: the retention ends it.

## The volume

ClickHouse's data lives on a volume of a fixed size, so that a full one stops ClickHouse's
inserts and never fills the root. The volume is an ext4 image, `/var/lib/ws/signoz/clickhouse.img`,
mounted from boot on `/var/lib/ws/signoz/clickhouse` by a loop device. Its directory is
root's at 0700.

- **The size** is the smaller of `WS_SIGNOZ_STORAGE_CAP_GIB`, 256, and
  `WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT`, 25, of the root's size, in whole block groups of 128 MiB.
  ext4 leaves out a last group too small for its tables, and would then stay short of the file.
  What the ext4 holds is about 2% smaller.
- **The blocks** are taken from the root at once, by `fallocate`: a sparse image would take them as
  ClickHouse writes, and the root would fill before ext4 did. Three guards keep the file whole,
  as the loop device answers a zero-out by punching a hole. `mkfs.ext4` runs with
  `-E nodiscard,lazy_itable_init=0`: its discard punches the file hollow, and ext4 would zero
  its inode tables, 1.6% of the image, in the background after the first mount. A second
  `fallocate` follows mkfs, as mkfs punches a file with no zero range. Setup refuses to make or
  grow the image where it leaves the root under 10% free, and names the most that fits.
- **The filesystem** holds no share for root (`-m 0`), as ClickHouse runs as 101:101, and is
  labelled `ws-clickhouse`. mkfs copies a seed that holds `data` at 0750 for 101:101, so that
  the directory is there, with its owner, from the first mount.
- **The mount** has the options `loop,noatime,nodev,nosuid,noinit_itable,errors=remount-ro`:
  `noinit_itable` stops ext4's zeroing of the tables, which would punch the file, and the mount
  has no `discard`. On an error ext4
  stops the writes, and the root goes on. `fstab` does not list it, so `fstrim.timer` leaves it
  alone, and nothing checks it at boot: ext4's journal replays at the mount. A full check is by
  hand, `e2fsck -f` with the mount stopped. A failed mount fails no boot.
- **A larger value** grows the image: `fallocate` to the new size, `losetup -c` and `resize2fs` on
  the mounted device, online, then `fallocate` again, as the new groups' tables leave holes.
  Where the image is unmounted, `e2fsck` runs first.
- **A smaller value** is refused, as a shrink may lose data. The message points to
  [the steps of a shrink by hand](../../runbook.md#signozs-volume).
- **A host in a container** cannot make a loop device, and is refused.

ClickHouse's data is a bind of `/var/lib/ws/signoz/clickhouse/data`, in the long form with
`create_host_path: false`, a patch of the casting. Unmounted, that directory is missing, and the
container fails to start rather than write to the root. The `user_scripts` volume stays nested
under the bind.

A full volume stops the inserts. A patch on ClickHouse's config sets `keep_free_space_bytes` of its
disk to 256 MiB, so that inserts and merges fail that far before ext4 is full. A drop of a
partition and the server's own files still find blocks. The ingester's exporters queue nothing, so
an insert's error goes back to the host's collector, which retries, then drops the batch. The
telemetry that comes in meanwhile is lost, and none reaches the root. The root, Docker and the
guests go on.

## The trim

Neither ClickHouse nor SigNoz keeps a table under a size: a TTL takes a time, and the retention
API a duration. So `ws ubuntu host signoz trim`, which `ws-signoz-trim.timer` runs every ten
minutes, keeps the telemetry under a mark of ClickHouse's volume ([The volume](#the-volume)). It
drops days of the 90 of the retention when the data does not fit.

It reads the volume's ext4 by `stat -f`, once `findmnt` says `ext4` at the mount point, and fails
otherwise: no volume under ClickHouse is a fault. Used is the volume's blocks less its
free blocks. ClickHouse removes the parts of a drop or a merge 8 minutes after, so the trim
subtracts the bytes of the inactive parts, which `system.parts` lists, from used. A run, and the
plan right after it, then count a dropped day as freed. A merge writes its new part beside the
parts it merges, which stay until it ends. So the trim also subtracts what the merges in flight
have written: each one's progress of its parts' size, from `system.merges`. A large merge then
starts no drop. It reads these bytes first and the volume second. A removal between the two makes
it drop less, and a merge that ends between them counts once.

The mark is the size S of the ext4 less a headroom h, as
S - max(S/10, min(S/5, 8 GiB)), at 80% to 90% of S. The headroom is room for a merge, which
ClickHouse starts only where the free space is twice its parts, and for what comes in from one run
to the next.

| Volume S | h | Mark |
| --- | --- | --- |
| 25 GiB | 5 GiB | 20 GiB, 80% |
| 44 GiB | 8 GiB | 36 GiB, 82% |
| 251 GiB | 25.1 GiB | 226 GiB, 90% |

It runs ClickHouse's client through `docker exec`, as ClickHouse publishes no port. Once used
passes the mark, it drops the oldest day from every table of traces, logs and metrics that is
partitioned by day, and never today. It goes on until used is a hundredth of S under the mark.
That margin keeps the inserts between a drop and the plan after it from a second drop. It takes
a day from all three signals together, so that the views and the UI's joins stay aligned, and
the volume holds the same days of each. SigNoz's metadata, analytics and meter, and every table
with no day in its key, count toward used and stay.

The command fails where today's data and these tables alone pass the mark, after its drops. The
unit shows as failed until midnight UTC, when today's day can go. Inserts go on to 256 MiB under
the volume's size, then fail. The host's root never fills.

`ws ubuntu host signoz trim --check` plans the drops and applies none, and `--mark-bytes N` takes
the mark in place of the volume's, for a trial.

## The dashboards

The Host dashboard shows the CPU, memory, disks, file systems and network from the collector's host
metrics, and the temperatures and fans from node_exporter. This is SigNoz's own host metrics
dashboard, changed a little: `ubuntu/roles/signoz/internal/dashboards/dashboards`
says how, and holds its license.

The Claude dashboard shows what claude on the server cost and what it did, from the metrics and
events claude sends to the collector ([claude](../claude/README.md#telemetry)). It shows cost and tokens by
model and by day, and the share of tokens read from the prompt cache. It shows sessions, active
time, lines of code, commits, pull requests, edit decisions, prompts, tool calls and API errors. Its
totals cover the range of the UI's time picker. Its bars are days in UTC, the server's timezone, and
a metric's first bar can count time before the picker's start. Cost is claude's estimate at API
prices: under a subscription, that is not what was billed. No panel shows a prompt's or a response's
text, a tool's input or output, or a command. claude sends them all, and they sit in SigNoz's logs
and traces ([claude](../claude/README.md#telemetry)). The dashboard was written for this repository, and
`ubuntu/roles/signoz/internal/dashboards/dashboards` says what it reads.

The role creates each dashboard of `WS_SIGNOZ_DASHBOARDS` through SigNoz's API, from
`ubuntu/roles/signoz/internal/dashboards/dashboards/NAME.json`.
That file must hold NAME as its `name`, or a run fails, and a test with it. The role replaces a
dashboard where it differs from its file. So a change made to it in the UI lasts until the next
run, while one made to a copy of it stays. A name
taken off the list leaves its dashboard in SigNoz. SigNoz refuses to change a dashboard locked in
the UI, so a run leaves one that differs and says so. `--check` reports whether it would create or
replace each dashboard.

## The compose files

The compose files are generated. SigNoz's [Foundry](https://github.com/SigNoz/foundry) forges them
from `ubuntu/roles/signoz/casting.yaml`, which pins every image, and the checksum of a ClickHouse
function the stack downloads from GitHub. To change them, change the casting, then forge again with
foundryctl 0.3.0 and commit what it writes. A file or directory that a forge adds or drops takes
its entry in each mise file too, which `TestEachForgedFileIsMises` checks:

```sh
cd ubuntu/roles/signoz
rm -rf deployment casting.yaml.lock
foundryctl forge --no-ledger --no-updater -f casting.yaml -p .
```

Without `--no-ledger` and `--no-updater`, foundryctl reports each command to SigNoz and asks GitHub
for a newer release. It never removes a file, hence the `rm`.

A new SigNoz may return the dashboards with fields added or dropped, and the role would then replace
them on every run. So after changing SigNoz's image, unlock any dashboard locked in the UI, reported
or not, as the refresh stops at one. Then run `ws ubuntu host signoz sync`, refresh
`host.json` and `claude.json` from SigNoz as
`ubuntu/roles/signoz/internal/dashboards/dashboards/README.md` says,
review their diff, and commit them with the casting. A second run must then leave both dashboards as
they are.
