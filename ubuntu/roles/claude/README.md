# claude

The `claude` role sets claude and cld up from `mise bootstrap`. Its `mise.guest.toml` installs
curl, which fetches the installers, and names the twelve units of its `units.toml.tmpl`. They run one
after another, in this order, after rustup ([Sessions after a reboot](#sessions-after-a-reboot)):

- `state/claude-install` and `state/claude-cld-install`: claude, from its native installer, and
  cld, from its latest release's `install.sh`, both in `~/.local/bin`, as root
  ([Installs and updates](#installs-and-updates)).
- `state/claude-update`, `-completion`, `-settings`, `-telemetry`, `-share` and `-marketplaces`: the
  commands `ws ubuntu guest claude update`, `completion`, `settings`, `telemetry`, `share` and
  `marketplaces`, as root, each with `--check` as its check, which fails where the command would
  change something. `telemetry` sets how long claude keeps a session too
  ([What claude keeps](#what-claude-keeps)), and `share` links the transcripts and the login into
  the tree's volume ([Shared with the forks](#shared-with-the-forks)). `-marketplaces` runs after
  `file/claude-skill-fork`, the skill that teaches an agent to fork ([The fork skill](#the-fork-skill)).
- `state/claude-linger` and `state/claude-restore`: lingering for root, then
  `ws ubuntu guest claude restore` ([Sessions after a reboot](#sessions-after-a-reboot)).
- `service/claude-history`: the timer `ws-claude-history.timer` and its service, which run
  `ws ubuntu guest claude history` daily ([What claude keeps](#what-claude-keeps)).

## Installs and updates

claude updates itself in the background, so its unit installs it only where `~/.local/bin/claude`
is missing. So does cld's, and `ws ubuntu guest claude update` updates cld with `cld update` where
a newer release is out, which it reads over HTTP. Each installer runs as root, with `HOME`
set. It fetches the whole script before it runs it, so a failed fetch runs none of it. Neither is
pinned. claude's installer refuses root where `SUDO_USER` is set, as under `sudo -i`, so its unit
tells it that root is meant. cld's would take the caller's `CLD_INSTALL_DIR` over `~/.local/bin`,
so its unit sets it. `ws ubuntu guest claude completion` writes cld's completion in bash where it
differs from what `cld completion bash` prints.

## User settings

Next, `cld setup config user` adds to `~/.claude/settings.json` what it lacks. It adds the
permission set `WS_CLAUDE_PERMISSIONS` names, `read-only` by default. It adds cld's choices of model,
effort, theme, editor mode, auto-compact and update channel. With `WS_CLAUDE_NOTIFICATIONS`, it adds
the channel claude notifies on. It keeps every value already there. `--check` runs cld on a copy of
the file and lists the keys it would add. A cld that predates the command gets it from the update
first.

It sets no attribution there, so claude's own stays on ([Attribution](#attribution)).

Bypass mode, which skips every permission prompt, stays off as root: claude refuses it there, and
ws sets nothing that lifts the refusal.

## Attribution

ws keeps claude's attribution at its defaults. claude adds to each commit a `Co-Authored-By`
trailer that names its model, and a `Claude-Session` trailer with the session's link where the
session is a cloud or Remote Control one. It adds a line to each pull request's body, and the link
there too. On ws, git's hook then adds the maintainer's trailer below claude's, so a commit names
both ([The co-author trailer](../git/README.md#the-co-author-trailer)).

## Sessions after a reboot

Then `cld setup restore`, which has the user's systemd bring cld's sessions back after a reboot.
`state/claude-linger` turns lingering on, so that the user's systemd starts at boot rather than at
the first login, and `restore` starts it now. The unit keeps the `PATH` of the user's login shell,
where `cld restore sessions` finds tmux. The next run updates it, after a change to that `PATH` or
to the command cld runs there.

A first run changes that `PATH` too, by the shell's profile line and by rustup, whose env file the
profile sources. So the role's units wait on rustup, and the profile line comes before by its
name. A restore ahead of either would leave the unit due after the run
([order_test.go](../../cli/order_test.go)).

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

A prompt typed or pasted into a session may hold a token. claude keeps it on disk in the session's
transcript, under `~/.claude/projects`, a link to the tree's volume. It keeps it in
`~/.claude/history.jsonl` too, the prompts' recall. `ws ubuntu guest claude telemetry` sets
`cleanupPeriodDays` at 14 too, a top-level key of `~/.claude/settings.json`, and its `--check` names
it. claude's sweep then deletes a transcript past 14 days of age. cld's restore resumes the
sessions of that time. The transcripts sit on the volume, and the sweep runs in each copy of the
guest.

claude's sweep trims `history.jsonl` under its HIPAA configuration alone, and keeps it otherwise
until deleted. So `ws-claude-history.timer` runs `ws ubuntu guest claude history` daily, and at the
next boot after a day the machine was off. The command drops each line whose `timestamp` is older
than 14 days, milliseconds since the epoch or an RFC 3339 string. It keeps a line whose time it
cannot read, and the last one where claude is still writing it. It writes the file only where it
drops a line, as root's at 0600, through the home's guard and by a rename. Its output shows no
prompt. claude appends to the file, so a prompt typed between the read and the rename leaves the
recall, and stays in its transcript.

`CLAUDE_CODE_SKIP_PROMPT_HISTORY` would keep both out, but it stops the transcripts too, which
cld's restore resumes.

## Shared with the forks

A fork clones its parent's home, so what claude writes there would stay in the fork and go with it.
That is a session's transcript, the memory it adds, and a login that one copy refreshes. The guest
and each fork of it mount one volume instead, `NAME-claude`, at `/var/lib/ws/claude`
([the volume](../incus/storage.md#the-claude-volume)), and `ws ubuntu guest claude share` links two
paths into it:

- `~/.claude/projects` to `/var/lib/ws/claude/projects`. Memory and transcripts are the tree's, so
  `claude --resume ID` opens a fork's session from its parent. An empty directory there gives way to
  the link, and a directory that holds files fails the unit naming its path: move them, or remove
  them, and run again.
- `~/.claude/.credentials.json` to `/var/lib/ws/claude/.credentials.json`. A login file that stands
  there, from before the link or from a refresh that replaced it, moves onto the volume where it
  holds none. Where both hold one, the unit fails naming both.

Settings and plugins stay each copy's own, so one session's change reaches no other. ws sets no
`CLAUDE_CONFIG_DIR`, which would move them too, and no `CLAUDE_CODE_OAUTH_TOKEN`, a secret in the
env that a guest takes none of. A fork inherits both links by its clone. The unit
fails where the volume is not mounted: the host's run of the guests adds it.

## The fork skill

`file/claude-skill-fork` writes `~/.claude/skills/fork/SKILL.md` from the role's `skill-fork.md`.
claude offers a personal skill to the model by its description, and a fork inherits the file by
its clone. The skill says when to fork and how:

- A command that may break the machine runs by `fork --rm -- CMD`. The fork goes as CMD ends, and
  its output and exit code come back.
- A builder that needs its own ports or Docker takes a brief from a file, by
  `fork --name N -- bash -lc 'claude -p --permission-mode auto' < BRIEF`. The child pushes its branch
  and prints a report, and its transcript joins the tree's store. The call runs in the background,
  as a call that waits is bounded and a client that closes ends the command. A fork's disk is read
  by `git fetch` alone, as any other git command there runs the repository's config as root. The
  login shell puts `claude` on the `PATH`, which an exec's own lacks. The skill names `fork`'s other
  commands and `ws ubuntu guest sem run` for a heavy suite
  ([fork](../fork/README.md#running-in-a-fork)).
- Work that edits files alone is no case for a fork, as the session's own fork walls it.
- It names `depth`, and the exit codes that `fork` gives at a cap.

The agent decides: no hook starts a fork, as claude has none on a workflow's start and a subagent
runs in its parent's process. A workflow runs whole in its session's fork. `--permission-mode auto`
is the one mode that runs unattended, as `claude -p` denies what would ask, and claude refuses
bypass mode as root. The skill is the role's file, no plugin of a marketplace, as it speaks of ws's
command, which a guest alone holds. The file starts with its frontmatter, which claude reads from
line 1 alone, so ws's mark is a line of the YAML.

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
