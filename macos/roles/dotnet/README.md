# dotnet

The `dotnet` role installs .NET's SDKs on the Mac, side by side, from Microsoft's tarballs for
Apple silicon, as a guest's [devtools](../../../ubuntu/roles/devtools/README.md) does on Linux.
Each is checked against the SHA-256 that `files/sdks.toml` pins, a link to the one file of both
sides. It installs a guest's
`roslyn-language-server`, C#'s server, at its version, in `~/.dotnet/tools`.

## Use

To bump an SDK, change it in [the shared file](../../../internal/dotnet/README.md#a-bump), which
moves a guest's too.

To bump `roslyn-language-server`, change its version in the unit's command and check, and a
guest's with it, as `TestTheMacsRoslynIsTheGuestsVersion` holds the two sides to one. From
5.13.0-1.26514.10 the server sends telemetry unless told not to: a bump adds
`--telemetryLevel off` to every command that starts it.

## Limits

- A new pin replaces the SDKs' directory whole. The user's tools in `~/.dotnet/tools` stay.
- `roslyn-language-server` is pinned by its version alone, as nuget.org refuses a version's second
  upload, and is outside the SHA-256 rule.
- A shell open before the first run finds no `dotnet` until it logs in again.
