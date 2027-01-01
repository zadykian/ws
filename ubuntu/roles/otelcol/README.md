# otelcol

The `otelcol` role runs the [OpenTelemetry Collector](https://opentelemetry.io/docs/collector/) on
the host, as the one destination for telemetry. It takes OTLP from the programs and the Docker
containers of the host, of its guests and of their forks. It reads the host's journal, its metrics
and its temperatures, by node_exporter. It masks each token's shape and sends it all to SigNoz. A
guest runs no collector: its port leads to the host's.

## Use

- A program sends OTLP by gRPC to `127.0.0.1:4317`, on the host, in a guest or in a fork. In a
  guest or a fork that port is [the handle](../incus/README.md#the-link-to-signoz) of the host's
  collector.
- On the host alone, a program may send by HTTP to `127.0.0.1:4318` too.
- SigNoz's own intake is the collector's alone.

### Docker's containers

A container sends to the bridge address, by gRPC alone, from which a socket leads to the collector.
Set the SDK's variables in the container:

```sh
OTEL_EXPORTER_OTLP_PROTOCOL=grpc
OTEL_EXPORTER_OTLP_ENDPOINT=http://172.17.0.1:4317
OTEL_RESOURCE_ATTRIBUTES=host.name=NAME
```

- Put `WS_DOCKER_BRIDGE_IP` in place of `172.17.0.1` where that value moves the bridge.
- Without the last variable, the data of a container in a guest or a fork holds no machine's name.
  On the host the collector sets the host's over any other.
- An SDK that keeps its defaults sends OTLP/HTTP to port 4318 there, where nothing listens.

### claude's metrics elsewhere

A host may send claude's metrics, its own and its guests', to another collector too. Set the
host's [secret input](../frame/README.md#secret-inputs) `OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT` to its
URL, `http://HOST:PORT` for gRPC without TLS or `https://HOST:PORT`, and run the secrets task. An
empty input stops the second pipeline.

- Only the metrics of `service.name` `claude-code` go, with no machine's name and no repository's:
  the collector drops `host.name`, `host.id` and claude's `vcs.*` attributes from them.
- claude's traces and logs, with the prompts, the responses and what the tools returned, stay in
  SigNoz.
- The role refuses a URL that leads back to the collector's own receivers, which would send the
  metrics around without end.
- A run without the secrets task keeps the endpoint that the last task's run set.

## Limits

- While SigNoz is down, the collector queues each signal, up to 200 MB, and sends it until SigNoz is
  back. It refuses new data past 384 MiB in all. What comes once a queue or the memory is full is
  lost, and the collector's journal names it. Full memory stops claude's metrics to the remote
  collector too.
- The queues are in memory. What they hold is lost where the collector stops, as at a reboot or in a
  run that changes its config.
- It sends batches of at most 3 MB, as SigNoz refuses a request over 4 MiB. A log record over 3 MB is
  dropped alone. A span or a metric's point that large takes all that follows it in its request with
  it. The journal names both.
- It takes a request of up to 64 MiB by gRPC. Where a burst of them takes it past 2 GiB, the kernel
  ends it, what its queues hold is lost, and systemd starts it again.
- The remote collector of claude's metrics gets a batch again for five minutes alone.
- A guest's or a fork's journal, CPU, memory, disk and network do not reach SigNoz: the Host
  dashboard shows the host alone.
- A guest holds no queue, so what its programs send while the host's collector restarts is lost
  where they do not send it again.
- The collector holds an OOM score of -500, as a guest's processes hold 0
  ([incus](../incus/README.md#the-host-before-the-guests)).
- It reads the journal from its end at each start, so what the journal gets while the collector
  stops stays in the journal alone.
- A config that `otelcol-contrib validate` refuses leaves the live one in place, and the restart
  waits for the next good run.
- The `.deb`'s first start runs the package's own config, which listens on every address, until
  the run replaces it. The host's ufw denies what comes in meanwhile.
- A pin, `/etc/apt/preferences.d/ws-node-exporter`, keeps `prometheus-node-exporter-collectors` off
  a host, so apt refuses it by hand too. That package brings `openipmi`, whose unit fails at each
  boot of a machine with no BMC, and the [doctor](../doctor/README.md) fails on a failed unit.
- A collector that answers no health check within 60 seconds of its start fails the run.

### The tokens' shapes

A token that a tool prints, or that a session types, would rest in SigNoz in the clear. So the
collector puts `****` in place of each part of a trace's or a log's attributes and body that has one
of these shapes:

- GitHub's tokens: `ghp_`, `gho_`, `ghu_`, `ghs_`, `ghr_` and `github_pat_`;
- Anthropic's keys, `sk-ant-`, and age's identities, `AGE-SECRET-KEY-1`;
- a private key's PEM block.

It reads no span's name, status message or events' names, no link's attributes and no log's
event name: a token there reaches SigNoz whole. A run of base64 or hex alone stays, as a SHA-256
fits that alphabet. What SigNoz stored before stays until its retention ends it. journald drops
each of the collector's own lines that holds a shape, as its errors may quote what it read.

### The guests' data

The receiver of the guests is TCP on the host's loopback, which no id gates. So a guest picks every
name that its data carries, another guest's or the host's too. claude names the machine that it
runs on ([Telemetry](../claude/README.md#telemetry)). The guests' pipelines set the
resource's `ws.source` to `guest`, over any value a guest sent. A resource without the mark came
from the host. The mark says no more than "a guest", and what a guest sends as claude's reaches the
remote collector unmarked.

A guest can fill SigNoz's share of the host's disk, as ws limits neither the rate nor the space of
what it sends. The [trim](../signoz/README.md#the-trim) drops the oldest days first, and the
[volume](../signoz/README.md#the-volume) keeps the root from filling.

## See also

- [signoz](../signoz/README.md), where the data lands, and its
  [retention](../signoz/README.md#retention).
- The collector's config, `files/config.yaml.tmpl`, whose comments give each part's reason.
