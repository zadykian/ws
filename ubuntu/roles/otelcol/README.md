# otelcol

The `otelcol` role runs the [OpenTelemetry Collector](https://opentelemetry.io/docs/collector/) on
the machine, from `mise bootstrap`. Its `mise.host.toml` installs node_exporter, and its
`mise.guest.toml` makes the collector's account. Both name the units of its `units.toml.tmpl`: the
`.deb`, the service with its files, and the check that the collector answers. Two more serve Docker's
containers: a socket on the bridge address with its proxy, and a host's ufw rules for it. The
collector takes OTLP on loopback, and from those containers through that socket. It reads the
journal and the machine's metrics, and on a host its temperatures from node_exporter. It sends it
all to SigNoz. A host sends claude's metrics, its guests' among them, to another collector where
one is set.

## The collector

The OpenTelemetry Collector runs on the host as the service `otelcol-contrib`, from the `.deb` of
its release, which the unit `deb/otelcol` in `units.toml.tmpl` pins by version and, for each architecture,
SHA-256. The unit fetches the file into `/var/cache/ws/` where dpkg lists another version. It
checks the file against the SHA-256, then its name and version against the pin, before dpkg reads
it, and removes the file after. A plan on a new machine shows the install. Its config,
`ubuntu/roles/otelcol/files/config.yaml.tmpl`, starts from SigNoz's for a collector on a
VM. It:

- takes OTLP on `127.0.0.1:4317` (gRPC) and `127.0.0.1:4318` (HTTP), and answers its health check
  on `127.0.0.1:13133`;
- on a host, takes its guests' data on `127.0.0.1:4319` (gRPC), and sends it on under each
  guest's name ([below](#the-guests-data));
- reads the journal at priority info and above through `journalctl`, as a member of
  `systemd-journal`, which a drop-in gives the service. journald forwards nothing to rsyslog
  ([base](../base/README.md#the-journal)), so the files under `/var/log` hold no second copy;
- reads the host's metrics every 60 seconds: CPU, load, memory, paging, disks, filesystems,
  network, and the count of processes;
- on a host, scrapes temperatures and fans from node_exporter on `127.0.0.1:9100` every 60
  seconds, as the host's metrics have none;
- masks what has a token's shape in each trace and log, before it sends them
  ([below](#the-tokens-shapes));
- sends it all to SigNoz's intake by gRPC, with the machine's name added as `host.name`
  ([below](#the-exporters-endpoint));
- on a host, sends claude's metrics, its own and its guests', to a remote collector too, where the
  host's secret input `OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT` holds one:
  [below](#claudes-metrics-elsewhere).

A journal line's message is its body and its priority its severity; its other fields are
attributes, such as `journald._SYSTEMD_UNIT`, its unit. journalctl gives a message that holds a
non-printable or non-UTF-8 byte, such as a colour's escape, as an array of numbers. The receiver
turns it back into text, so that the mask finds a token's shape there too. Its process's ID,
executable and command line are dropped: as attributes of the resource, they would make each
process a resource of its own in SigNoz. The collector reads the journal from its end each time it
starts. So what the journal gets while the collector is down stays there alone.

node_exporter is Ubuntu's `prometheus-node-exporter`, without its recommends. Only the host runs
it: a container's sysfs shows the host's hwmon, so a guest would send the host's temperatures under
its own `host.name`. It runs with only its `hwmon` and `thermal_zone` collectors and without its
own Go and process metrics. Its arguments are in `/etc/default/prometheus-node-exporter`, which
mise writes before it installs the package (`phase = "pre-packages"`), as the package starts
node_exporter at once. A change restarts the service. dpkg keeps that file and puts the package's
beside it, as `.dpkg-dist`. Its metrics keep their Prometheus names, such as
`node_hwmon_temp_celsius`, with `service.name` `node` and the host's name. A guest has no such
receiver and no such service.

The collector refuses new data once it holds 384 MiB, as when SigNoz is down and what it would
send piles up. That way it doesn't grow until the kernel kills another process.

The service owns the collector's four files, so a change of any of them, or of two together,
restarts it once. The service checks a new config with `otelcol-contrib validate` before it
replaces the live file. A config that the check refuses leaves the live file alone. The restart
owed waits for the next good run. On a first install, the package starts the collector
with the package's own config, which listens on every address. A guest holds no filter, so it does
so until the service replaces it. A host's ufw denies what comes in meanwhile.
The `.deb`'s unit stops it at once, and the service enables it again once the config is in place.
The `.deb`'s unit waits on signoz's sync, so that SigNoz's retention is set before the collector
sends ([signoz](../signoz/README.md#retention)).

## The tokens' shapes

A token that a tool prints, or that a session types, would rest in SigNoz in the clear for its
retention. So the processor `redaction/tokens` runs right after the memory limiter in each pipeline
of traces and logs, the journal's included. It looks in each attribute, a resource's, a scope's, a
span's, a span event's or a log's, and in a log's body. There it puts `****` in place of each part
that has one of these shapes:

- GitHub's tokens: `ghp_`, `gho_`, `ghu_`, `ghs_` and `ghr_` with 36 or more letters and digits,
  and `github_pat_`;
- Anthropic's keys, `sk-ant-`, and age's identities, `AGE-SECRET-KEY-1`;
- a private key's PEM block, from its first line to its last, or to the value's end where the
  value cuts it short.

It keeps every key and the rest of each value. It reads a list or a map as its JSON, which turns
into a string where a part is masked. A run of base64 or hex alone stays, as a SHA-256
fits that alphabet and ws's units log many. A key's base64 line that comes alone, apart from its
first line, stays too: ws's units print no key. The metrics hold no text, so their pipelines
leave the processor out. What SigNoz stored before stays until its retention ends it.

The processor reads no span's name, status message or events' names, and no link's attributes:
a token there reaches SigNoz whole. Nor does it read a log's event name. A journal field other
than the message comes as numbers where it holds a non-printable byte, and no shape matches them.

A trial of the 0.162.0 collector masked each shape in a log's body, a string or a map. It masked
them in a log's, a scope's, a span's, a span event's and a resource's attributes too, a list or a
map among them. It kept a SHA-256, and found the text above unscanned. CI's `host` job sends a
span, logs and journal lines with made-up tokens, from its guest and from the host itself. It finds
each masked in SigNoz ([redaction-checks.sh](../../../.github/redaction-checks.sh)).

The collector's own errors may quote what it read, so a drop-in, `tokens.conf`, has journald drop
each of its lines that holds one of these shapes, by `LogFilterPatterns=`. A private key's pattern
there is its first line. The filter takes effect as the service restarts, which the drop-in's
change brings. ikeward's daemon has the same filter
([ikeward](../ikeward/README.md#the-journal)).

## The exporter's endpoint

The values of each side give one endpoint for the exporter to SigNoz, with `tls.insecure` in both
forms ([values.OTLPEndpoint](../../values/otlp.go)). The host's is its own SigNoz, `127.0.0.1:14317`.
A guest's is the Unix socket `/var/lib/ws/handles/otlp.sock`, which the guest's device makes
([incus](../incus/handles.md#the-link-to-signoz)). The collector's gRPC exporter takes the
`unix:///` form: a run of the 0.162.0 collector sent metrics through it to a second collector that
listened on the socket.

The guest's collector runs as `otelcol-contrib`, and the socket is that account's alone, at 0600. The
device names the account by number, which the `.deb`, with its own `useradd --system`, would not
fix. `mise.guest.toml` makes the group and the user with the IDs of `handles.OtelcolID`, before the
package, whose preinst keeps an account that it finds.

## The guests' data

A host's collector takes its guests' OTLP by gRPC on `127.0.0.1:4319`, the receiver `otlp/guests`.
Each guest's device `otlp` connects there from the guest's socket
([incus](../incus/handles.md#the-link-to-signoz)), so the guests' data passes the host's
collector on its way to SigNoz. Its pipelines for traces and logs mask the tokens' shapes as the
others do, and the metrics' holds no text to mask. They run no `resource_detection`, which would
put the host's name in place of the guest's. The port is TCP on the host's loopback, so no id gates
it. A guest picks every name that its data carries, another guest's or the host's too.

So the guests' three pipelines alone set the resource's attribute `ws.source` to `guest`, over any
value the guest sent. A resource without the mark came from the host: a journal line that names
the host's unit is the host's only where its resource lacks the mark. A record's attribute of that
name proves nothing, as the guest sets it. The mark says no more than "a guest", as every guest's
data comes from the one port. What a guest sends as claude's reaches the remote collector unmarked
([below](#claudes-metrics-elsewhere)). A guest's collector takes none.

A guest can fill SigNoz's share of the host's disk, as ws limits neither the rate nor the space of
what it sends. Any guest sends to the port as fast as it likes, and the memory limiter bounds the
collector's memory alone. ClickHouse keeps what comes in, in the Docker volume
`signoz-telemetrystore-0-0-data` on the host's disk, for the 90 days of [its
retention](../signoz/README.md#retention). Its size is capped. It lives on a volume of a fixed size
([the volume](../signoz/README.md#the-volume)). A trim every ten minutes drops the oldest days
while the telemetry passes the volume's mark ([the trim](../signoz/README.md#the-trim)). Inserts
stop at the volume's edge, and the root never fills.

## Docker's containers

Port 4317 is the machine's own collector, the one destination for every sender, and 14317 is
SigNoz's intake by gRPC, which that collector alone uses. A container sends to `4317` on the bridge
address, `WS_DOCKER_BRIDGE_IP`, never straight to SigNoz, so that a machine's telemetry
all passes its collector, under its `host.name`.

The receiver stays on loopback. A second one on the bridge address could not bind at boot, before
`docker0` has the address, and the collector would stop. So the socket unit `otelcol-docker.socket`
listens there, with `FreeBind=yes`, and `systemd-socket-proxyd`, in `otelcol-docker.service`,
passes each connection to `127.0.0.1:4317`. The service requires the socket, so that a new address
restarts both. A host's ufw denies what comes in, so `state/otelcol-docker-ufw` lets `docker0` and
`br-+` reach the port, as docker's `state/docker-dns` does for the resolver. A guest holds no
filter.

Only gRPC goes through. A container whose SDK keeps its defaults sends OTLP/HTTP to port 4318, where
nothing listens, so it sets `OTEL_EXPORTER_OTLP_PROTOCOL=grpc` and
`OTEL_EXPORTER_OTLP_ENDPOINT=http://172.17.0.1:4317`, with the bridge address in place of
`172.17.0.1` where `WS_DOCKER_BRIDGE_IP` moves it. CI's cases send an empty export from a container
and expect the collector's answer ([otlp-checks.sh](../../../.github/otlp-checks.sh)).

## claude's metrics elsewhere

`OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT` is a host's [secret input](../frame/README.md#secret-inputs),
which the role's `mise.secrets.toml` declares and for which mise writes no file. Where the input
holds a value, the host's collector sends claude's metrics there as well, over OTLP/gRPC: those of
its own receiver and those of [its guests](#the-guests-data). The service's part
`/etc/otelcol-contrib/claude.env`, root's at 0600, holds it under ws's header, and systemd passes it
to the collector alone. Under the secrets task the templates take the input from the run's
env, so the plan shows the change that the run makes. An empty input removes the file. A run without
the task, whose env may hold a stale value, reads `claude.env` itself. It keeps the file, plans
nothing, and reports the pipeline as the machine has it. The value is a URL, `http://HOST:PORT` for
gRPC without TLS or `https://HOST:PORT`. The role refuses any other. It refuses one that leads back
to either receiver, `4317` or `4319` on the machine's own addresses, or `4317` on the bridge
address, which would send the metrics around without end. Only the metrics whose resource has
`service.name` `claude-code` go, with no machine's name and no repository's. The processor
`resource/claude` deletes the `host.name` that a guest's collector adds, and `attributes/claude`
the `vcs.*` attributes of each point, the repository's URL, owner, name, branch and commit, which
[claude adds](../claude/README.md#telemetry). Two points that differ by those alone then reach the
remote collector alike. claude's traces and logs, with the prompts, the responses and what the
tools returned, stay in SigNoz.

A guest's collector sends claude's metrics to SigNoz alone, through its host, as no guest stands
outside a host. Its config has no second pipeline, and its run writes no `claude.env` and removes
one that it finds, which restarts the collector once.

The templates read that one variable from the last line of `claude.env` that sets it, with or
without `export` and quotes, without running the file. Only root reads the file, and a drop-in adds
it to the service's environment. The config names the
variable, never its value, and the output leaves the value out, also where the check refuses it.
Without the variable, the config has no second pipeline. `claude.env` is removed after the config,
so a run cut short never leaves a config that names a missing variable. A new value restarts the
collector.

The collector answers its health check a few seconds after it starts, at most 60. The unit
`state/otelcol-health` waits for that: a collector that cannot start, such as one whose OTLP port
another process holds, fails the run there.
