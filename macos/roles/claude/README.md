# claude on the Mac

`mise bootstrap` merges into the user's `~/.claude/settings.json` the held keys and the choices
that a guest's claude takes, from the same files, and adds the permission set `readonly`
([claude's settings](../../../internal/claudecfg/README.md)). The set is the role's constant, as
`developer` is a guest's. The Mac's set lets claude's reads run with no check, and a guest's its
writes and builds too. In `auto` mode, which the choices set, claude's own check decides the rest
([The choices](../../../internal/claudecfg/README.md#the-choices)). It installs and enables the
toolkit's plugins for the user, as a guest does for root ([state/claude-plugins](#stateclaude-plugins)).

## state/claude-settings

```sh
ws macos claude settings
```

mise's merge comes first, as the user, from the role's `mise.macos.toml`
([The merge](../../../internal/claudecfg/README.md#the-merge)). It holds `cleanupPeriodDays`
([The days](../../../internal/claudecfg/README.md#the-days)) and claude's two caps on agents, at
the Mac's logical cores, `sysctl -n hw.ncpu`
([The caps on agents](../../../internal/claudecfg/README.md#the-caps-on-agents)). It adds each
choice the file lacks. The unit then runs the command as the user, with `--check` as its check,
which fails where the command would add a rule. The command adds each rule of the set that the
file lacks, and keeps each value already there. So a key the user changes stays, but for the
three held ones, and a second run writes nothing. It needs no claude: where none is there yet, the
file waits for it.

The Mac takes neither the guest's telemetry nor its timer of the prompts' history. claude's sweep
deletes a transcript past [the days](../../../internal/claudecfg/README.md#the-days), and
`~/.claude/history.jsonl` keeps its lines.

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
