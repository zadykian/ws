# claude

The `claude` role sets claude up from `mise bootstrap`. Its `mise.guest.toml` installs curl, which
fetches claude's installer, and names the five units of its `units.toml.tmpl`. They run one after
another, in this order, after rustup:

- `state/claude-install`: claude, from its native installer, in `~/.local/bin`, as root
  ([The install](#the-install)).
- `state/claude-settings`, `-telemetry` and `-marketplaces`: the commands
  `ws ubuntu guest claude settings`, `telemetry` and `marketplaces`, as root, each with `--check`
  as its check, which fails where the command would change something. `telemetry` sets how long
  claude keeps a session too ([What claude keeps](#what-claude-keeps)).
- `service/claude-history`: the timer `ws-claude-history.timer` and its service, which run
  `ws ubuntu guest claude history` daily ([What claude keeps](#what-claude-keeps)).

claude runs in a pane of the rex role's server. After a reboot that pane comes back as a shell,
and `claude --continue`, typed there by hand, takes the session up again: ws restores no program
([A reboot](../rex/README.md#a-reboot)).

## The install

claude updates itself in the background, so its unit installs it only where `~/.local/bin/claude`
is missing. The installer runs as root, with `HOME` set. It fetches the whole script before it runs
it, so a failed fetch runs none of it. No pin holds it. It refuses root where `SUDO_USER` is set,
as under `sudo -i`, so the unit tells it that root is meant.

## User settings

Next, `ws ubuntu guest claude settings` adds to `~/.claude/settings.json` what it lacks of the
permission set `developer`, and of the role's choices. A guest is a developer's machine, so no value
changes its set. Each set is a file of the role's, in `files/settings/permissions`, with the keys it
adds:

- `read-only`, which no guest takes: `Read`, and Bash rules for commands that only read, such as
  `ls`, `grep` and `git status`. A Bash rule admits every option, so none of its commands takes one
  that runs a command or writes a file.
- `developer`: `Edit`, `Write`, the web, git, go, make, Docker's build and run, gh's reads,
  `gh pr create` and more. It denies the usual forms of a push to `main`. A rule matches the
  command as written, so these stop the usual forms, not every one.
- `none`: no rule.

The choices, in `files/settings/choices.json`, go in with each set, `none` too:

- `model` `opus`, at the `effortLevel` `xhigh`.
- `theme` `dark` and `editorMode` `normal`.
- `autoCompactEnabled` on, and `autoCompactWindow` 300000 tokens.
- `autoUpdatesChannel` `latest`.
- `bashOutputMaxChars` 12000, how many characters of a command's output claude receives inline.
- `outputStyle` `Concise`.
- `awaySummaryEnabled` off, and `skipWorkflowUsageWarning` on.
- `agentPushNotifEnabled` on.
- `worktree.baseRef` `fresh`.
- `permissions.defaultMode` `auto`.
- `env.CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS` and `env.CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS`,
  each `8`.

In `auto` mode claude's own check passes or refuses an action that no rule names, with no prompt. So
a set's `allow` rules name what runs with no check, not the limit of what claude does. A `deny` rule
still refuses.

The command adds each rule that `permissions.allow` or `permissions.deny` lacks, and each key the
file lacks, in `env`, `permissions` and `worktree` too. It keeps every value already there and
every other key, such as the telemetry's in `env` and another program's hook. It writes the file
only where it adds something. `--check` names each key it would add by its path, as `env.NAME`,
never a value, as the file may hold tokens, and writes nothing.

It sets no attribution there, so claude's own stays on ([Attribution](#attribution)). Nor does
it set the channel claude notifies on: Rex tells of a session that waits by its program's status.

Bypass mode, which skips every permission prompt, stays off as root: claude refuses it there, and
ws sets nothing that lifts the refusal.

## Attribution

ws keeps claude's attribution at its defaults. claude adds to each commit a `Co-Authored-By`
trailer that names its model, and a `Claude-Session` trailer with the session's link where the
session is a cloud or Remote Control one. It adds a line to each pull request's body, and the link
there too. On ws, git's hook then adds the maintainer's trailer below claude's, so a commit names
both ([The co-author trailer](../git/README.md#the-co-author-trailer)).

## Telemetry

claude sends its metrics, logs and traces to the host's collector on `127.0.0.1:4317`
([otelcol](../otelcol/README.md)), with what it leaves out by default. The role sets the keys for that in the
`env` of `~/.claude/settings.json` and removes each signal's own endpoint and protocol. It removes
`OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE`, so that claude sends its counters as deltas,
its default, which the Claude dashboard counts ([signoz](../signoz/README.md#the-dashboards)). It leaves every
other key untouched but `cleanupPeriodDays`, and writes the file only where `env` or that key
changes. The role edits the file as an ordered walk of its JSON, so that every other key keeps
its place. It writes the file as claude does: two spaces, a member a line, a new key at the end.
`--check` lists the keys it would set or remove, not the file's diff, as the file may hold
tokens.

The role turns on each key that adds what claude leaves out by default, so that SigNoz on the
host holds a session whole. Six add content to the logs and traces:

- `OTEL_LOG_USER_PROMPTS`: each prompt's text, on its `user_prompt` event and its spans.
- `OTEL_LOG_TOOL_DETAILS`: Bash commands, file paths and each tool's input, and the real names of
  skills, agents, plugins and MCP servers.
- `OTEL_LOG_ASSISTANT_RESPONSES`: each response's text, on its `assistant_response` event.
- `OTEL_LOG_TOOL_CONTENT`: what a tool returned, on its span. That is a command's output, the text
  Read returned, or an MCP tool's or a web fetch's result. With tool details, an Edit's diff and the
  text a Write wrote go too.
- `OTEL_LOG_RAW_API_BODIES`: each request to the API and its response, as JSON, on the
  `api_request_body` and `api_response_body` events. A request holds the conversation up to it.
- `OTEL_LOG_MANAGED_SETTINGS`: the managed settings, redacted, and their digest, on the
  `managed_settings_resolved` event.

claude cuts a response, a tool's output and a body at 60 KB each, which
`CLAUDE_CODE_OTEL_CONTENT_MAX_LENGTH` raises. Three more keys add attributes to the metrics and
events: `OTEL_METRICS_INCLUDE_VERSION` claude's version, `OTEL_METRICS_INCLUDE_ENTRYPOINT` how the
session started, and `OTEL_METRICS_INCLUDE_REPOSITORY` the repository's URL, owner, name, branch
and commit. The session's ID and the account's are on by default.

One key stays off, `ENABLE_BETA_TRACING_DETAILED`, which adds the hooks' spans and puts content
in the spans' attributes. claude calls it a debugging mode, outside its spans' schema, and in an
interactive session takes it only for an organization that Anthropic allows.

So SigNoz holds what each session was asked, what it ran and what came back, for 90 days
([Retention](../signoz/README.md#retention)). That includes a secret that a prompt, a command
line, a file claude read or a tool's output held. The collector masks a token's shape on the way
([otelcol](../otelcol/README.md#the-tokens-shapes)). The logs and traces stay on the host: the
collector sends only claude's metrics elsewhere, without the repository's attributes. SigNoz's UI
listens on loopback alone. A copy of `WS_CLAUDE_TELEMETRY_ENV` without these keys stops the role
setting them, and leaves them in `env` until removed by hand.

The role replaces an endpoint already in `env`. To keep sending claude's metrics to a remote
collector, set its endpoint first as the host's secret input `OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT`,
which the `otelcol` role reads. A guest's metrics go there through its host's collector:
[claude's metrics elsewhere](../otelcol/README.md#claudes-metrics-elsewhere).
claude reads the keys as it starts, so a session started before keeps sending where it did. A key
the role removes still applies where the shell exports it.

## What claude keeps

A prompt typed or pasted into a session may hold a token, and claude keeps it on disk: in the
session's transcript under `~/.claude/projects`, and in `~/.claude/history.jsonl`, the prompts'
recall. `ws ubuntu guest claude telemetry` sets `cleanupPeriodDays` at 90 too, a top-level key
of `~/.claude/settings.json`, and its `--check` names it. claude's sweep then deletes a transcript
past 90 days of age, and `claude --continue` resumes a session of that time. So a token typed or
pasted into a prompt stays on disk up to 90 days, in its transcript and in the recall.

claude's sweep trims `history.jsonl` under its HIPAA configuration alone, and keeps it otherwise
until deleted. So `ws-claude-history.timer` runs `ws ubuntu guest claude history` daily, and at the
next boot after a day the machine was off. The command drops each line whose `timestamp` is older
than 90 days, milliseconds since the epoch or an RFC 3339 string. It keeps a line whose time it
cannot read, and the last one where claude is still writing it. It writes the file only where it
drops a line, as root's at 0600, through the home's guard and by a rename. Its output shows no
prompt. claude appends to the file, so a prompt typed between the read and the rename leaves the
recall, and stays in its transcript.

`CLAUDE_CODE_SKIP_PROMPT_HISTORY` would keep both out, but it stops the transcripts too, which
`claude --continue` resumes.

## Plugin marketplaces

`WS_CLAUDE_MARKETPLACES`, empty by default, lists the plugin marketplaces the role adds for root,
each a `name` and a `source`. The source is what `claude plugin marketplace add` takes: a GitHub
`owner/repo`, a git URL or an absolute path. The first two take a branch or tag as `#REF`. A git URL
off GitHub ends in `.git`, as claude reads one without it as a hosted `marketplace.json`. The name
is the one the marketplace's own `marketplace.json` gives, as `add` takes none:

```yaml
WS_CLAUDE_MARKETPLACES:
  - name: acme-plugins
    source: https://git.example.internal/team/plugins.git
```

A source that names a private server stays out of this repository: its list goes in the machine's
`values.yml`. A private source behind the host's VPN, of the `ikeward` role, is in one guest's
reach alone, the one whose file holds `WS_PRIVATE_NETWORK`
([The guests](../ikeward/README.md#the-guests)). Where its server takes a token, the host's
git proxy adds it ([Git's other servers](../gitproxy/README.md#gits-other-servers)). From any
other guest, the add fails its unit. claude's units run after git's routes.

`ws ubuntu guest claude marketplaces` adds each name that `claude plugin marketplace list`
lacks, so the next run finds it and changes nothing. `add` clones a git source and declares the
marketplace in `~/.claude/settings.json`; it needs no claude login. A name claude lists from
another source fails the run: give that source, or remove the marketplace first, with
`claude plugin marketplace remove`.
claude drops a trailing slash, and adds `.git` to a GitHub URL, so those still match. A source it
lists otherwise after `add`, such as a relative path made absolute, fails that run. So does a
marketplace that names itself otherwise, which `add` keeps under its own name. `--check` names the
marketplaces a run would add, and clones none, so it sees neither. An empty list asks claude
nothing. The role removes no marketplace, and installs no plugin.
