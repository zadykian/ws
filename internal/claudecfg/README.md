# claude's settings

`internal/claudecfg` holds claude's user settings that ws puts in `~/.claude/settings.json`, a JSON
file each in `files/settings`: the permission sets, the choices and the held keys. It holds
[the toolkit's plugins](#the-toolkit) too. Each side's claude mise file merges the held keys and
the choices by mise's `[dotfiles]` ([The merge](#the-merge)). A side's role names its set, and its
command adds the set's rules: on a guest `ws ubuntu guest claude settings`
([claude](../../ubuntu/roles/claude/README.md#user-settings)), and on the Mac
`ws macos claude settings` ([claude on the Mac](../../macos/roles/claude/README.md)).

## The permission sets

Each set is a file in `files/settings/permissions`, with the keys it adds:

- `readonly`: `Read`, and Bash rules for commands that only read, such as `ls`, `grep` and
  `git status`. A Bash rule admits every option, so none of its commands takes one that runs a
  command or writes a file.
- `developer`: `Edit`, `Write`, the web, git, go, make, Docker's build and run, gh's reads,
  `gh pr create` and more. It denies the usual forms of a push to `main`. A rule matches the
  command as written, so these stop the usual forms, not every one.

## The choices

The choices, in [`files/settings/choices.json`](files/settings/choices.json), go in on both sides,
whatever the set. mise adds each one that the file lacks, and leaves a value already there as the
user's. `bashOutputMaxChars` is how many characters of a command's output claude receives inline,
and `autoCompactWindow` counts tokens. The choices hold no rule of a set: their `permissions` holds
`defaultMode` alone.

In `auto` mode claude's own check passes or refuses an action that no rule names, with no prompt. So
a set's `allow` rules name what runs with no check, not the limit of what claude does. A `deny` rule
still refuses.

## The days

`files/settings/held.json` holds `cleanupPeriodDays`, a top-level key, at 90, which mise holds
whatever the file had. Go's `KeepDays` is the same 90, which a test ties to the file. claude's sweep
then deletes a session's transcript past 90 days of age. A prompt typed or pasted there may hold a
token. So a side that cuts the prompts' recall cuts it at `KeepDays` too. A guest does
([What claude keeps](../../ubuntu/roles/claude/README.md#what-claude-keeps)), and the Mac cuts none.

## The caps on agents

`held.json` holds two keys of `env` at the machine's cores, as strings, over the file's values:
`CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS` and `CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS`, how many
agents claude runs at once. Each is `{{ num_cpus() }}`, which mise's tera renders as it applies the
entry. On a guest that count follows the affinity, which its `limits.cpu` pins, so it matches
what `nproc` prints there. On the Mac it counts every logical core, as `sysctl -n hw.ncpu` does.
Every other key of `env` stays in its place, the telemetry's too. A guest whose `limits.cpu`
changes takes the new count at its next bootstrap.

## The merge

Each side's claude mise file holds two `[dotfiles]` entries on `~/.claude/settings.json`, as the
file's owner. `held` takes `held.json` by `merge = true` and `template = "tera"`, so its
three keys go back to their values on each bootstrap. `choices` takes `choices.json` by
`merge = "missing"`, which adds a key the file lacks, in `permissions` and `worktree` too, and
changes no value. Their sources sit here, and each side's file names them by a path from its role,
which the side's `conf.d` link resolves. mise owns the keys of the sources alone: every other key
and every other value stays, as another program's hook and the user's own. It writes the file only
where an owned key differs. It keeps the file's indent, its order and its last newline, and adds a
new key at the end. A new file and its directory take the umask's mode, and an old file keeps its
own. A value of `env` that is no object is replaced, and a `permissions` or `worktree` that is
none keeps the choice out. The bootstrap merges before ws's units run, and its plan shows no
merge: setup's plan reads `bootstrap status --missing`, which does.

Go adds the set's rules, as mise counts an array that the file has as present: a merge adds no rule
to an existing `allow` or `deny`. The side's command adds each rule that `permissions.allow` or
`permissions.deny` lacks. A side may add keys of its own, as a guest's `SessionStart`
hook. Each key or array entry it lacks goes in, after another program's hook, and a second run
finds none. It keeps every value already there and every other key. It edits the file
as an ordered walk of its JSON, so that every other key keeps its place. It writes it as claude
does: two spaces, a member a line, a new key at the end. It writes the file only where it adds a
rule or a key. It writes through a link, as into a clone of dotfiles, and refuses a link to no
file. It follows the link to the file, writes a temp file beside that file, with its mode, and
moves it over the file where it took the data's size. So the link stays, and a write cut short, or
an input that ends early as where ws is killed, leaves the old file whole. A new file takes 0644.
`--check` names each key it would add by its path, and no value, as the file may hold tokens, and
writes nothing.

mise refuses a `settings.json` that is a link: its error names the file, and the bootstrap stops
at its dotfiles, before ws's units. Put the file there in the link's place, as a copy of what it
named, and run setup again. A file that is not JSON, as one with a comment, stops it too.

The choices set no attribution, so claude's own stays on. Nor do they set the channel claude
notifies on: Rex tells of a session that waits by its program's status.

## The toolkit

`files/toolkit.json` names the marketplace `zadykian`, its source, GitHub's `zadykian/toolkit`,
and its five plugins: `design`, `docs`, `flow`, `lean` and `lint`. Each side's claude takes them
for the user, so every project of that user has them on. Where claude lists no marketplace of that
name, the side's command runs `claude plugin marketplace add`, which clones it at its default
branch. It lists the marketplaces again, and a name or a source other than the file's fails the
run. It then runs `claude plugin install --scope user` for each plugin that
`claude plugin list` lacks as enabled at user scope. The install enables the plugin, a disabled one
too, and asks nothing. None of it needs a claude login.

A project may pin the marketplace at a ref, as ws's own `.claude/settings.json` does. claude then
lists it at that ref, which the command takes as the same source, so a second run changes nothing.
A marketplace of that name from another repository fails the run. A guest's other marketplaces
take the same rule ([Plugin marketplaces](../../ubuntu/roles/claude/README.md#plugin-marketplaces)). `--check` names each change and
runs no add or install.
