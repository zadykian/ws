# claude on the Mac

The `claude` role sets claude up for the user. It merges the held keys and the choices that a
guest's claude takes into `~/.claude/settings.json`, adds the permission set `readonly`, and
installs the toolkit's plugins ([claude's settings](../../../internal/claudecfg/README.md)). The
Mac's set lets claude's reads run with no check, and a guest's set, `developer`, its writes and
builds too.

## Use

- Change any key of `~/.claude/settings.json` but the held ones, and it stays. The held keys are
  `cleanupPeriodDays` and claude's two caps on agents, which take the Mac's logical cores
  ([The caps on agents](../../../internal/claudecfg/README.md#the-caps-on-agents)).
- Run `ws macos claude settings --check` or `ws macos claude plugins --check` to see whether a run
  would add a rule or a plugin.

### state/claude-plugins

claude comes from the cask `claude-code`, in setup's apps' run
([The apps' env](../frame/README.md#the-apps-env)). The plugins' unit runs in both of setup's runs:
before the cask it has nothing to do, and after it, it installs the toolkit's plugins at user
scope. So every project of the user's has them on. Where a cask fails, mise ends the apps' run
before ws's units, and the next run installs the plugins.

## Limits

- The settings need no claude: where none is there yet, the file waits for it.
- The Mac takes neither the guest's telemetry nor its timer of the prompts' history. claude's sweep
  deletes a transcript past [the days](../../../internal/claudecfg/README.md#the-days), and
  `~/.claude/history.jsonl` keeps its lines.

## See also

- [The toolkit](../../../internal/claudecfg/README.md#the-toolkit): the marketplace and its
  plugins, which a guest takes too.
- [apps](../apps/README.md): the cask `claude-code`.
