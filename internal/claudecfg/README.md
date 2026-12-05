# claude's settings

`internal/claudecfg` holds claude's user settings that ws adds to `~/.claude/settings.json`: the
permission sets and the choices, a JSON file each in `files/settings`, and the edits of the file.
It holds [the toolkit's plugins](#the-toolkit) too. A
side's role names its set, and its command adds the set and the choices: on a guest
`ws ubuntu guest claude settings` ([claude](../../ubuntu/roles/claude/README.md#user-settings)), and
on the Mac `ws macos claude settings` ([claude on the Mac](../../macos/roles/claude/README.md)).

## The permission sets

Each set is a file in `files/settings/permissions`, with the keys it adds:

- `readonly`: `Read`, and Bash rules for commands that only read, such as `ls`, `grep` and
  `git status`. A Bash rule admits every option, so none of its commands takes one that runs a
  command or writes a file.
- `developer`: `Edit`, `Write`, the web, git, go, make, Docker's build and run, gh's reads,
  `gh pr create` and more. It denies the usual forms of a push to `main`. A rule matches the
  command as written, so these stop the usual forms, not every one.

## The choices

The choices, in `files/settings/choices.json`, go in with each set:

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

In `auto` mode claude's own check passes or refuses an action that no rule names, with no prompt. So
a set's `allow` rules name what runs with no check, not the limit of what claude does. A `deny` rule
still refuses.

## The days

The command holds `cleanupPeriodDays`, a top-level key, at `KeepDays`, 90, whatever the file had,
and its `--check` names it. claude's sweep then deletes a session's transcript past 90 days of age.
A prompt typed or pasted there may hold a token. So a side that cuts the prompts' recall cuts it at
`KeepDays` too. A guest does
([What claude keeps](../../ubuntu/roles/claude/README.md#what-claude-keeps)), and the Mac cuts none.

## The caps on agents

The command holds two keys of `env` at the cores of the machine it runs on, as strings, whatever
the file had: `CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS` and
`CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS`, how many agents claude runs at once. `Cores` counts
them as Go does at ws's start. On a guest that is the affinity, which its `limits.cpu` pins, so the
count is what `nproc` prints there. On the Mac `sysctl`'s `hw.ncpu` gives it, every logical core.
Every other key of `env` stays in its place, the telemetry's too. A guest whose `limits.cpu`
changes takes the new count at its next setup.

## The merge

The command adds each rule that `permissions.allow` or `permissions.deny` lacks, and each key the
file lacks, in `permissions` and `worktree` too. It keeps every value already there and
every other key, such as the telemetry's in `env` and another program's hook. It edits the file as
an ordered walk of its JSON, so that every other key keeps its place. It writes it as claude does:
two spaces, a member a line, a new key at the end. It writes the file only where it adds something
or where a held key differs, the days or a cap. It writes through a link, as into a clone of
dotfiles, and refuses a link to no file. It follows the link to the file, writes a temp file
beside that file, with its mode, and moves it over the file where it took the data's size. So the
link stays, and a write cut short, or an input that ends early as where ws is killed, leaves the
old file whole. A new file takes 0644. `--check` names each key it would add by
its path, and each held key that differs with ws's value, as `env.NAME=VALUE`. It names no other
value, as the file may hold tokens, and writes nothing.

The choices set no attribution, so claude's own stays on. Nor do they set the channel claude
notifies on: Rex tells of a session that waits by its program's status.

## The toolkit

`files/toolkit.json` names the marketplace `zadykian`, its source, GitHub's `zadykian/toolkit`,
and its five plugins: `design`, `docs`, `flow`, `lean` and `lint`. Each side's claude takes them
for the user, so every project of that user has them on. Where claude lists no marketplace of that
name, the side's command runs `claude plugin marketplace add`, which clones it at its default
branch. It then runs `claude plugin install --scope user` for each plugin that
`claude plugin list` lacks as enabled at user scope. The install enables the plugin, a disabled one
too, and asks nothing. None of it needs a claude login.

A project may pin the marketplace at a ref, as ws's own `.claude/settings.json` does. claude then
lists it at that ref, which the command takes as the same source, so a second run changes nothing.
A marketplace of that name from another repository fails the run. `--check` names each change and
runs no add or install.
