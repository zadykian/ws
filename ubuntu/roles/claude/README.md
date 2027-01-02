# claude

The `claude` role sets claude up for root on every guest. It sets claude's permissions and its
telemetry to the host's collector. It adds the toolkit's plugins, a skill on when to fork, and the
[facts](#the-rules) that each session loads. The reviewer guest gets the reviewer's skill too, and
every other guest the author's. A guest and its forks share one tree of transcripts and one login,
so the guest can resume a session that a fork started.

## Use

### Sessions in a fork

1. In a fork, run `ws ubuntu guest claude session` where you would run `claude`. It resumes the
   conversation that this fork's claude held in the directory, or starts a new one. Pass claude's
   own arguments after `--`; a `--resume`, `--continue` or `--session-id` of yours stands.
2. On a listed guest, run `claude --continue`, which may take the conversation that a fork wrote
   last in the directory.

After a reboot, Rex brings each pane back as a shell, and
[Forked sessions](../rex/README.md#forked-sessions) takes each fork's session up again.

### Plugin marketplaces

1. On the host, list the marketplaces in `/etc/ws/guests/GUEST/values.yml`
   ([The values file](../frame/README.md#the-values-file)), none by default. Give each by its own
   `marketplace.json`'s name, with claude's `source` object, of `git` or `github`, which also takes
   a `ref` and a `path`. The name `zadykian` is the toolkit's:

   ```yaml
   WS_CLAUDE_MARKETPLACES:
     acme-plugins: {source: git, url: https://git.example.test/team/plugins.git}
     other-plugins: {source: github, repo: OWNER/NAME}
   ```

2. Run `ws ubuntu host setup` there.

A source that names a private server stays out of this repository. One behind the host's VPN is in
reach of every guest ([The guests](../ikeward/README.md#the-guests)), and the host's git proxy adds
its token ([Git's other servers](../gitproxy/README.md#gits-other-servers)).

The role adds each marketplace to claude's settings, and one start of claude fetches it. A
marketplace out of reach, or under a name that is not its own, fails the run. The role never removes
one, nor installs a plugin of the list.

A source changed in the values changes nothing while claude's settings hold the name. On the guest,
run `claude plugin marketplace remove NAME`, then the host's setup again. The removal turns off the
plugins that came from it. claude finds no marketplace there that it never fetched: delete that one's
entry of `extraKnownMarketplaces` from `~/.claude/settings.json` by hand.

## Limits

### User settings

- The permission set is `developer` on every guest, as a guest is a developer's machine, and no
  value changes it ([claude's settings](../../../internal/claudecfg/README.md)).
- The role adds what the file lacks, and keeps every other key and value but the held keys.
- Bypass mode stays off: claude refuses it as root, and ws lifts no refusal.
- ws sets up no MCP server for claude, on a guest or on the Mac.

### The downloads

- claude's installer is fetched at its latest, outside the SHA-256 rule. It runs only where claude is
  missing, as claude updates itself.
- claude clones the toolkit's marketplace at its default branch, outside the SHA-256 rule
  ([The toolkit](../../../internal/claudecfg/README.md#the-toolkit)).

### Attribution

claude's attribution stays at its defaults: its `Co-Authored-By` trailer on each commit, and its
line on each pull request. git's hook adds the maintainer's trailer below claude's
([The co-author trailer](../git/README.md#the-co-author-trailer)).

### Telemetry

claude sends its metrics, logs and traces to the host's collector ([otelcol](../otelcol/README.md)),
with the content that it leaves out by default turned on. So SigNoz holds what each session was
asked, what it ran and what came back, for 90 days ([Retention](../signoz/README.md#retention)).

- That includes any secret that a prompt, a command, a file claude read or a tool's output held.
  The collector masks a token's shape on the way
  ([otelcol](../otelcol/README.md#the-tokens-shapes)).
- The logs and traces stay on the host. Only claude's metrics may go elsewhere, through the host's
  collector ([claude's metrics elsewhere](../otelcol/README.md#claudes-metrics-elsewhere)).
- claude names the machine that it runs on, as `host.name`, and sends its machine-id as `host.id`.
  In a fork both are the fork's own.
- The role replaces an endpoint already in the settings' `env`. A key that it removes still
  applies where the shell exports it.
- claude reads the keys as it starts: a session started before a change keeps its old ones.

### What claude keeps

A prompt typed or pasted into a session may hold a token, and claude keeps it on disk twice: in
the session's transcript and in the prompts' recall, `~/.claude/history.jsonl`. Both keep it up to
[the days](../../../internal/claudecfg/README.md#the-days) that claude keeps a session. claude
sweeps the recall only under its HIPAA configuration, so a daily timer of ws's drops its older
lines.

- A prompt typed while the timer rewrites the recall leaves the recall, and stays in its
  transcript.
- `CLAUDE_CODE_SKIP_PROMPT_HISTORY` would keep both out, but it stops the transcripts too, which
  `claude --continue` resumes.

### Shared with the forks

A fork clones its parent's home, so a transcript, a memory or a refreshed login would stay in the
fork. Instead the guest and its forks share one volume
([the volume](../incus/README.md#the-shared-volumes)), and the role links
`~/.claude/projects` and the login into it.

- Settings and plugins stay each copy's own, so one session's change reaches no other.
- The run fails where `~/.claude/projects` holds files, or where both the home and the volume
  hold a login. It names the paths: move or remove one, and run again.
- The run fails where the volume is not mounted: the host's run of the guests adds it.

### A fork's sessions

- Run one claude a directory in a fork. Two that resume one id share one transcript, and one may
  lose messages. Any other claude of the fork in the directory, as one run by `-p`, moves the
  fork's record to its own conversation.
- A session that starts in an untrusted directory records nothing until you accept claude's trust
  dialog.
- Where the swept transcript of a fork's record is gone, `session` says so and claude starts
  anew.

### The rules

claude loads each file of `~/.claude/rules/` into every session. The role links `ws.md`, the facts
of every machine that ws sets up ([The rules](../../../internal/claudecfg/README.md#the-rules)).
It writes `ws-guest.md` from the guest's values. That file says the guest holds no token, and
names the App that its calls act as and the address a port goes on. It says that the host's agent
signs, and that the forks share the tree.

- A change to one of those facts changes `files/ws-guest.md.tmpl` in the same commit, and the
  texts it gives in `testdata/`, which `rules_test.go` holds it to and Vale reads.
  `rules_test.go` ties the App's bot and the address to the code. The other facts follow their
  pages:
  - no token: [gitproxy](../gitproxy/README.md), and no token where the host holds no App's key:
    [The App's token](../gitproxy/README.md#the-apps-token);
  - `ws-author` and `ws-review`: [The App's token](../gitproxy/README.md#the-apps-token) and
    [The reviewer's token](../gitproxy/README.md#the-reviewers-token);
  - the host's agent: [sshagent](../sshagent/README.md);
  - the address: [Published ports](../docker/README.md#published-ports);
  - the shared tree: `Shared` in `share.go`.
- The files of one machine hold 60 lines at most, which `rules_test.go` sums, as each session
  loads them whole.
- A fork inherits both by its clone.

### The fork skill

The skill tells an agent when to fork and how. A command that may break the machine runs in a
fork, and so does a builder that needs its own ports or Docker
([Running in a fork](../fork/README.md#running-in-a-fork)). The agent decides: no hook starts a
fork, as claude has none on a workflow's start, and a subagent runs in its parent's process. The
skill is ws's file, no marketplace's, as it names commands that a guest alone holds.

### The review-round skill

The reviewer guest, whose own values take `WS_REVIEW`, holds a second skill, `review-round`: the
rules of the reviewer [R] for one round of a pull request. A round's session in a fork of that
guest runs it, and no other guest holds it.

- [R] posts each finding it proves, lows included, as a thread of one review. It resolves the
  threads whose fix or reason holds, and approves once none is open.
- It tags `@zadykian` in a thread past the replies that `WS_REVIEW`'s `exchanges` allows, and
  once on the pull request on its last round. It never asks for changes, pushes or merges.
- claude starts it by its name alone, never by its own choice, so an author's session never
  takes it.
- A guest that drops `WS_REVIEW` keeps the file, as a unit that its `when` turns off removes
  nothing ([kind](../../../engine/core/kind/README.md)).

### The review-ask skill

Every guest but the reviewer's holds the skill `review-ask`: the author [A]'s rules for asking [R]
for rounds of its pull request ([Asking for a round](../review/README.md#asking-for-a-round)).

- [A] marks the pull request ready, asks `@zadykian` for a review, and runs
  `ws ubuntu guest review round` in the background.
- It answers each open thread with its fix's commit or a counter-argument, and tags `@zadykian`
  where unsure. It leaves a thread where [R] tagged `@zadykian` to the maintainer. Then it pushes
  and asks again: [R] takes a new round at a new head alone, so answers with no commit end in a
  tag of `@zadykian` on the pull request.
- It stops once [R] approves, stops after its rounds or opens its review with `@zadykian`, and on
  a round that failed or met claude's usage limit. It never resolves [R]'s threads, and it reads
  the comments of the author's bot, [R] and `@zadykian` alone.
- claude offers it by its description. The reviewer guest's forks would ask the service, which
  refuses them, so that guest holds none. A guest that takes `WS_REVIEW` later keeps the file.

## See also

- `ws ubuntu guest claude --help`: the commands that the role's units run.
- [claude's settings](../../../internal/claudecfg/README.md): the permission sets, the held keys and
  the toolkit, which the Mac shares.
- [fork](../fork/README.md): the forks that the skill starts.
