# claude on the Mac

`mise bootstrap` adds to the user's `~/.claude/settings.json` the permission set `read-only` and
the choices that a guest's claude takes, from the same files
([claude's settings](../../../internal/claudecfg/README.md)). The set is the role's constant, as
`developer` is a guest's: claude on the Mac reads, and a guest's writes and builds. It installs and
enables the toolkit's plugins for the user, as a guest does for root ([state/claude-plugins](#stateclaude-plugins)).

## state/claude-settings

```sh
ws macos claude settings
```

The unit runs the command as the user, with `--check` as its check, which fails where the command
would add something. The command adds each rule and key that the file lacks, keeps each value
already there, and holds `cleanupPeriodDays` at 90, as on a guest
([The days](../../../internal/claudecfg/README.md#the-days)). It holds claude's two caps on agents
at the Mac's logical cores, `sysctl -n hw.ncpu`
([The caps on agents](../../../internal/claudecfg/README.md#the-caps-on-agents)). So a key the user
changes stays, but for those three, and a second run writes nothing. It needs no claude: where
none is there yet, the file waits for it.

The Mac takes neither the guest's telemetry nor its timer of the prompts' history. claude's sweep
deletes a transcript past 90 days of age, and `~/.claude/history.jsonl` keeps its lines.

## state/claude-plugins

```sh
ws macos claude plugins
```

The unit runs the command as the user after the settings' unit, with `--check` as its check. The
command adds the toolkit's marketplace and installs its five plugins at user scope, by the user's
claude, `/opt/homebrew/bin/claude`, in the home. So every project of the user's has them on. Its
list, and how it reads claude's, are
[the toolkit](../../../internal/claudecfg/README.md#the-toolkit), which a guest takes too.

claude comes from the cask `claude-code`, in the apps' run, after the run of ws's units
([The apps' env](../frame/README.md#the-apps-env)). Without claude the command has nothing to do,
and its check passes. The apps' run loads ws's units too, and runs them after its casks. There
claude stands, and the unit sets the plugins up. Where a cask fails, mise ends that run before ws's
units, and the next run sets the plugins up. A run that holds them changes nothing.
