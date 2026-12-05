# claude on the Mac

`mise bootstrap` adds to the user's `~/.claude/settings.json` the permission set `read-only` and
the choices that a guest's claude takes, from the same files
([claude's settings](../../../internal/claudecfg/README.md)). The set is the role's constant, as
`developer` is a guest's: claude on the Mac reads, and a guest's writes and builds.

## state/claude-settings

```sh
ws macos claude settings
```

The unit runs the command as the user, with `--check` as its check, which fails where the command
would add something. The command adds each rule and key that the file lacks, keeps each value
already there, and holds `cleanupPeriodDays` at 90, as on a guest
([The days](../../../internal/claudecfg/README.md#the-days)). So a key the user changes stays, and a
second run writes nothing. It needs no claude: where none is there yet, the file waits for it.

The Mac takes neither the guest's telemetry nor its timer of the prompts' history. claude's sweep
deletes a transcript past 90 days of age, and `~/.claude/history.jsonl` keeps its lines.
