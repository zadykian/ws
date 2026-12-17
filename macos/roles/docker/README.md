# docker on the Mac

The `docker` role puts Docker's command line, its plugins and colima, a machine to run them on, on
the Mac by [`mise.macos.toml`](mise.macos.toml). The server's
[docker](../../../ubuntu/roles/docker/README.md) runs the engine itself.

## Use

1. Run `colima start` by hand: the machine's size and its start at login are yours.
2. Run `docker` as you would anywhere. Registry logins go to the Keychain.
3. To upgrade the formulae, run `ws macos upgrade`
   ([the runbook](../../runbook.md#what-stays-by-hand)).

## Limits

- The formulae take the latest, outside the SHA-256 rule, as devtools' do
  ([The formulae](../devtools/README.md#the-formulae)).
- One manager holds the five formulae. `docker` finds buildx and compose in brew's `cli-plugins`
  directory, which `~/.docker/config.json` names. As tools of mise's, each plugin would take a link
  of ws's.
- `~/.docker/config.json` is seeded where missing, and the user's after. It holds two keys:
  `cliPluginsExtraDirs`, where `docker` finds its plugins, and `credsStore`, `osxkeychain`. A file
  of the user's without the first finds no plugin. `bootstrap status --missing` shows a missing
  file, and the plan does not ([Root's paths](../frame/README.md#roots-paths)).

## See also

- [The Mac's checks](../../checks/README.md): trial 1 asks colima, docker and its plugins.
