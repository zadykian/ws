# otelcol

The `otelcol` role runs the [OpenTelemetry Collector](https://opentelemetry.io/docs/collector/) on
each machine, as its one destination for telemetry. It takes OTLP from the machine's programs and
its Docker containers, and reads the journal and the machine's metrics. It sends it all to SigNoz
under the machine's name. A host sends its guests' data on, and its temperatures from
node_exporter. It masks each token's shape before the data leaves.

## Use

- A program on the machine sends OTLP to `127.0.0.1:4317` by gRPC or `127.0.0.1:4318` by HTTP.
  SigNoz's own intake is the collector's alone.
- A guest sends to its host's collector through [its handle](../incus/README.md#the-link-to-signoz).

### Docker's containers

A container sends to the collector on the bridge address, by gRPC alone, so that its data passes
the machine's collector under its `host.name`. Set the SDK's variables in the container:

```sh
OTEL_EXPORTER_OTLP_PROTOCOL=grpc
OTEL_EXPORTER_OTLP_ENDPOINT=http://172.17.0.1:4317
```

Put `WS_DOCKER_BRIDGE_IP` in place of `172.17.0.1` where that value moves the bridge. An SDK that
keeps its defaults sends OTLP/HTTP to port 4318 there, where nothing listens.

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

- The collector refuses new data once it holds 384 MiB, as when SigNoz is down, so that it never
  grows until the kernel kills another process.
- The collector holds an OOM score of -500, as a guest's processes hold 0
  ([incus](../incus/README.md#the-host-before-the-guests)). A guest's own collector takes none,
  as a container may not lower its score.
- It reads the journal from its end at each start, so what the journal gets while the collector
  stops stays in the journal alone.
- A config that `otelcol-contrib validate` refuses leaves the live one in place, and the restart
  waits for the next good run.
- The `.deb`'s first start runs the package's own config, which listens on every address, until
  the run replaces it. A host's ufw denies what comes in meanwhile.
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

A host's receiver of the guests is TCP on its loopback, which no id gates. So a guest picks every
name that its data carries, another guest's or the host's too. The guests' pipelines set the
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
