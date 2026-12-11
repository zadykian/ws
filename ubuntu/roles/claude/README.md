# claude

The `claude` role sets claude up from `mise bootstrap`. Its `mise.guest.toml` installs curl, which
fetches claude's installer, and names the seven units of its `units.toml.tmpl`. They run one after
another, in this order, after rustup:

- `state/claude-install`: claude, from its native installer, in `~/.local/bin`, as root
  ([The install](#the-install)).
- `state/claude-settings`, `-telemetry`, `-share` and `-plugins`: the commands
  `ws ubuntu guest claude settings`, `telemetry`, `share` and `plugins`, as root, each with
  `--check` as its check, which fails where the command would change something. `share` links the
  transcripts and the login into the tree's volume ([Shared with the forks](#shared-with-the-forks)).
  `-settings` adds the hook that records a fork's conversations too ([Sessions in a
  fork](#sessions-in-a-fork)). `-plugins` runs after `file/claude-skill-fork`, the skill that
  teaches an agent to fork ([The fork skill](#the-fork-skill)).
- `service/claude-history`: the timer `ws-claude-history.timer` and its service, which run
  `ws ubuntu guest claude history` daily ([What claude keeps](#what-claude-keeps)).

claude runs in a pane of the rex role's server. After a reboot that pane comes back as a shell,
and ws restores no program ([A reboot](../rex/README.md#a-reboot)). In a fork, `ws ubuntu guest
claude session` takes the fork's own session up again ([Sessions in a fork](#sessions-in-a-fork)),
and `rex do ws_reenter_forks` does it in each forked session's pane ([Forked
sessions](../rex/README.md#forked-sessions)). On a listed guest, `claude --continue` does, and it
may take the conversation that a fork wrote last in the directory, as the tree shares its
transcripts.

## The install

claude updates itself in the background, so its unit installs it only where `~/.local/bin/claude`
is missing. The installer runs as root, with `HOME` set. It fetches the whole script before it runs
it, so a failed fetch runs none of it. No pin holds it. It refuses root where `SUDO_USER` is set,
as under `sudo -i`, so the unit tells it that root is meant.

## User settings

Its `mise.guest.toml` merges the held keys and the choices into root's `~/.claude/settings.json`
before any unit runs ([The merge](../../../internal/claudecfg/README.md#the-merge)). That holds how
long claude keeps a session ([What claude keeps](#what-claude-keeps)). It holds claude's two caps
on agents at the cores that the guest's `limits.cpu` leaves it, what `nproc` prints there
([The caps on agents](../../../internal/claudecfg/README.md#the-caps-on-agents)). Next,
`ws ubuntu guest claude settings` adds to the file each rule it lacks of the permission set
`developer`. A guest is a developer's machine, so no value changes its set. The sets and the
choices are [claude's settings](../../../internal/claudecfg/README.md). Both keep every other
key, such as the telemetry's in `env` and Rex's hook, and every value already there but the held
keys', which the merge sets. `--check`
names each key it would add by its path, as `permissions.allow`, and writes nothing. claude's own
attribution stays on ([Attribution](#attribution)).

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
other key untouched, and writes the file only where `env` changes. The role edits the file as an
ordered walk of its JSON, so that every other key keeps its place. It writes the file as claude
does: two spaces, a member a line, a new key at the end. `--check` lists the keys it would set or
remove, not the file's diff, as the file may hold tokens.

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

A prompt typed or pasted into a session may hold a token, and claude keeps it on disk. One copy is
the session's transcript under `~/.claude/projects`, a link to the tree's volume. The other is
`~/.claude/history.jsonl`, the prompts' recall. mise's merge holds `cleanupPeriodDays`, a top-level
key of `~/.claude/settings.json`, at [the days](../../../internal/claudecfg/README.md#the-days).
claude's sweep then deletes a transcript past them, and `claude --continue` resumes a session of
that time. So a token typed or pasted into a prompt stays on disk up to those days, in its
transcript and in the recall. The transcripts sit on the volume, and the sweep runs in each copy of
the guest.

claude's sweep trims `history.jsonl` under its HIPAA configuration alone, and keeps it otherwise
until deleted. So `ws-claude-history.timer` runs `ws ubuntu guest claude history` daily, and at the
next boot after a day the machine was off. The command drops each line whose `timestamp` is older
than the same days, `KeepDays`, milliseconds since the epoch or an RFC 3339 string. It keeps a
line whose time it cannot read, and the last one where claude is still writing it. It writes the
file only where it drops a line, as root's at 0600, through the home's guard and by a rename. Its
output shows no prompt. claude appends to the file, so a prompt typed between the read and the
rename leaves the recall, and stays in its transcript.

`CLAUDE_CODE_SKIP_PROMPT_HISTORY` would keep both out, but it stops the transcripts too, which
`claude --continue` resumes.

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
  there from before the link moves onto the volume where it holds none. Where both hold one, as
  after a refresh that replaced the link, the unit fails naming both.

Settings and plugins stay each copy's own, so one session's change reaches no other. ws sets no
`CLAUDE_CONFIG_DIR`, which would move them too, and no `CLAUDE_CODE_OAUTH_TOKEN`, a secret in the
env that a guest takes none of. A fork inherits both links by its clone. The unit fails where the
volume is not mounted: the host's run of the guests adds it. As each fork's root writes the volume,
the unit fails too where its `projects` or its login is a link, or no directory or regular file.
That check holds for a run alone: the guest's links follow what a fork leaves there later.

## Sessions in a fork

A guest and its forks share one tree of transcripts, so `claude --continue` in a fork may open
the conversation that another fork wrote last in the directory. So a fork keeps its own record of
the conversation its claude holds in each directory, and a command that reads it resumes that one.

- `ws ubuntu guest claude settings` adds to the user settings a `SessionStart` hook, one group
  with no matcher, that runs `ws ubuntu guest claude record`. It sits beside Rex's group and
  keeps it, and keeps any other.
- `record` reads the hook's input. Where the fork's mark, `/etc/ws/fork`, is there, it writes the
  session's id and the directory that claude started in, `CLAUDE_PROJECT_DIR`, to
  `/var/lib/ws/claude-sessions/HASH.json`, a file a directory, root's at 0600. The input's `cwd`
  follows a `cd`, and stands only where the variable is unset. A start, a resume, a clear or a
  compaction each write it, so a `/clear` moves the record to the new conversation. Where the
  mark is missing, on a listed guest, it writes nothing.
- The record stays outside the volume that the tree shares: each fork has its own. A fork of a fork
  starts with its parent's file there, and its `fork` key names the parent, so the fork counts it as
  none.
- `record` prints nothing on stdout, which claude gives the model, and exits 0 on a fault.
  It refuses an id that is no UUID, a relative directory and an input past 64 KiB.
- `ws ubuntu guest claude session [-- ARG...]` replaces itself by claude in the directory it
  runs in, so the pty and the exit code are claude's. In a fork whose record holds the
  directory's id and whose transcript is in some project of `~/.claude/projects`, it runs
  `claude --resume ID ARG...`, else `claude ARG...`. A `--resume`, `-r`, `--continue`, `-c` or
  `--session-id` of yours, in either form, stands and adds no id. A `-p` resumes too.
- In a fork it sets `REX_AUTOSTART=0` for claude: a `rex` that claude runs starts no server there.
  A fork's own login shell keeps Rex's autostart.
- A record whose transcript is gone, swept after `cleanupPeriodDays`, is named on stderr, and
  claude starts anew. Its first hook then writes the new id over the record.
- On a listed guest it runs claude plain and the hook records nothing.
- claude holds back every hook of a folder until its trust dialog is accepted, so a session that
  starts in an untrusted directory records nothing until then.
- One claude a directory a fork: two that resume one id share one transcript, and one may lose
  messages. Any other claude of the fork in the directory, as one run by `-p`, moves the record
  too, and the next `session` resumes that conversation.

## The fork skill

`file/claude-skill-fork` writes `~/.claude/skills/fork/SKILL.md` from the role's `skill-fork.md`.
claude offers a personal skill to the model by its description, and a fork inherits the file by
its clone. The skill says when to fork and how:

- A command that may break the machine runs by `fork --rm -- CMD`. The fork goes as CMD ends, and
  its output and exit code come back.
- A builder that needs its own ports or Docker takes a brief from a file, by
  `fork --label N -- bash -lc 'claude -p --permission-mode auto' < BRIEF`.
  The child pushes its branch and prints a report, and its transcript joins the tree's store. The
  call runs in the background, as a call that waits is bounded and a client that closes ends the
  command. A fork's disk is read by `git fetch` alone, as any other git command there runs the
  repository's config as root. It fetches from the repository's common git directory, as a
  worktree's `.git` names an absolute path, which reads this machine's own repository. The login
  shell puts `claude` on the `PATH`, which an exec's own lacks. The skill names `fork`'s other
  commands and `ws ubuntu guest sem run` for a heavy suite
  ([fork](../fork/README.md#running-in-a-fork)).
- Work that edits files alone is no case for a fork. A session's own fork walls it, and on a listed
  guest the edits land on the guest's own tree, as the session's do.
- It names `depth`, and the exit codes that `fork` gives at a cap.

The agent decides: no hook starts a fork, as claude has none on a workflow's start and a subagent
runs in its parent's process. A workflow runs whole where its session runs. `--permission-mode auto`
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
reach alone, the one whose file holds `WS_IKEWARD_VIA_HOST`
([The guests](../ikeward/README.md#the-guests)). Where its server takes a token, the host's
git proxy adds it ([Git's other servers](../gitproxy/README.md#gits-other-servers)). From any
other guest, the add fails its unit. claude's units run after git's routes.

`ws ubuntu guest claude plugins` adds each name that `claude plugin marketplace list` lacks, after
[the toolkit](#the-toolkit), so the next run finds it and changes nothing. `add` clones a git
source and declares the marketplace in `~/.claude/settings.json`; it needs no claude login. A name
claude lists from another source fails the run: give that source, or remove the marketplace first,
with `claude plugin marketplace remove`. The two compare without their ref, as a project may pin
one. claude drops a trailing slash, and adds `.git` to a GitHub URL, so those still match. A source
it lists otherwise after `add`, such as a relative path made absolute, fails that run. So does a
marketplace that names itself otherwise, which `add` keeps under its own name. `--check` names the
marketplaces a run would add, and clones none, so it sees neither. The role removes no
marketplace, and installs no plugin of this list.

## The toolkit

`ws ubuntu guest claude plugins` adds the toolkit's marketplace for root and installs its five
plugins at user scope, so every project of root's has them on. Its list, and how it reads claude's,
are [the toolkit](../../../internal/claudecfg/README.md#the-toolkit), which the Mac takes too. The
marketplaces of `WS_CLAUDE_MARKETPLACES` come after the installs, from the same list of claude's,
so one that fails its add leaves the toolkit in place. Its unit is the last of claude's that
writes its settings: Rex's skill waits on it ([The skill](../rex/README.md#the-skill)).
