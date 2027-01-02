# claude's settings

`internal/claudecfg` holds the user settings of claude that each side's claude role puts in
`~/.claude/settings.json`: a permission set, the choices, which name the toolkit's plugins, and the
held keys. It holds the facts that every session loads, too. So every project of the user, on a
guest and on the Mac, starts with the same rules and plugins.

## Use

1. Edit the source in `files/settings`, and run the side's setup. A plugin of the choices has its
   directory in each side's unit `state/claude-plugins` too, or the roles' tests fail.
2. To see what a run would add, run `ws ubuntu guest claude settings --check` on a guest, or
   `ws macos claude settings --check` on the Mac. It names each key it would add by its path, and
   no value, as the file may hold tokens.

### The permission sets

A side's role names its set, and the side's command adds the set's rules
([claude](../../ubuntu/roles/claude/README.md#user-settings),
[claude on the Mac](../../macos/roles/claude/README.md)):

- `readonly` allows the commands that only read. A Bash rule admits every option, so none of its
  commands takes one that runs a command or writes a file.
- `developer` allows editing, the web, and the build tools. It denies the usual forms of a push to
  `main`.

### The choices

The choices go in on both sides, whatever the set. mise adds each one that the file lacks, and
leaves a value already there as the user's.

### The days

`cleanupPeriodDays` is a held key: mise puts it back at each bootstrap, as claude's sweep deletes a
transcript past it. A prompt typed or pasted may hold a token, so a side that cuts the prompts'
recall cuts it at the same age. A guest does
([What claude keeps](../../ubuntu/roles/claude/README.md#what-claude-keeps)), and the Mac cuts none.

### The caps on agents

Two held keys of `env` cap the agents that claude runs at once at the machine's cores:
`CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS` and `CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS`. On a guest
the count follows its `limits.cpu`, and takes a new limit at its next bootstrap. On the Mac it
counts every logical core.

### The merge

mise merges two entries of `[dotfiles]` into `~/.claude/settings.json`: the held keys, which go
back to their values at each bootstrap, and the choices, which go in where missing. It owns the
sources' keys alone, so every other key stays, as another program's hook and the user's own.

The side's command adds the set's rules, as mise counts an array that the file has as present and
would add no rule to it. It adds each rule and key the file lacks, keeps every value already there,
and writes through a link.

### The toolkit

Two keys of `files/settings/choices.json` have claude install the toolkit's plugins:
`extraKnownMarketplaces` names the marketplace `zadykian`, from GitHub's `zadykian/toolkit`, and
`enabledPlugins` turns on each plugin. A plugin that the user turned off stays off.

Each side's unit `state/claude-plugins` starts claude once, with no session and no login, as claude
installs in an interactive start alone by default. So the plugins are there before the first session
and the first fork. The unit is due while the marketplace or a plugin has no directory, so a setup
installs a plugin that the choices gain. Where the clone is older than the plugin, the run fails and
names the command that updates it.

claude clones the marketplace at its default branch, outside the SHA-256 rule, as the branch has no
digest to check. By `autoUpdate`, a session fetches that branch again in the background.

### The rules

`files/rules/ws.md` holds what holds on every machine that ws sets up: where its files and tools
come from, and that ws's next run replaces a file with ws's header. Each side's claude role links
it into `~/.claude/rules/ws.md` by mise's `[dotfiles]`, and claude loads each file of
`~/.claude/rules/` that names no `paths` into every session. The roles write each machine's own
file beside it: `ws-guest.md` on a guest, `ws-fork.md` in a fork and `ws-mac.md` on the Mac. A
machine's files hold 60 lines at most, which the roles' tests sum.

## Limits

- The user's key names no ref, and wins over a project's pin. So on a machine that ws set up, each
  repository has the toolkit's plugins at the version that claude last fetched from its default
  branch.
- mise refuses a `settings.json` that is a link, and the bootstrap stops before ws's units. Put a
  copy of what the link named in its place, and run setup again. A file that is not JSON, as one
  with a comment, stops it too.
- A rule matches the command as written, so a deny stops the usual forms of a command, not every
  one.
- In `auto` mode, claude's own check passes or refuses an action that no rule names, with no
  prompt. So a set's `allow` rules name what runs with no check, not the limit of what claude does.
  A `deny` rule still refuses.
- A real file at `~/.claude/rules/ws.md` stops the bootstrap, as mise's link never replaces one.
  Move it away, and run setup again.
- Setup's plan shows no merge of mise's, as the bootstrap merges before ws's units run. The status
  that setup's plan reads shows it.

## See also

- [claude](../../ubuntu/roles/claude/README.md) on a guest, and
  [claude on the Mac](../../macos/roles/claude/README.md)
- [Plugin marketplaces](../../ubuntu/roles/claude/README.md#plugin-marketplaces), a guest's other
  marketplaces
