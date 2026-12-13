# dotnet

The `dotnet` role installs .NET's SDKs on the Mac, side by side, from Microsoft's tarballs for
Apple silicon, as the server's [devtools](../../../ubuntu/roles/devtools/README.md) does on Linux.
Each is checked against the SHA-256 that the unit pins. It installs a guest's
`roslyn-language-server`, C#'s server, at its version, in `~/.dotnet/tools`.

## Use

To bump an SDK:

1. Take the file's SHA-512 from its channel's `releases.json`, such as
   `https://builds.dotnet.microsoft.com/dotnet/release-metadata/10.0/releases.json`.
2. Download the `osx-arm64` tarball, and check it with `shasum -a 512`.
3. Pin its SHA-256 and the version in [the unit](units.toml.tmpl). The server pins its own.

To bump `roslyn-language-server`, change its version in the unit's command and check, and a
guest's with it, as `TestTheMacsRoslynIsTheGuestsVersion` holds the two sides to one. From
5.13.0-1.26514.10 the server sends telemetry unless told not to: a bump adds
`--telemetryLevel off` to every command that starts it.

## Limits

- A new pin replaces the SDKs' directory whole. The user's tools in `~/.dotnet/tools` stay.
- `roslyn-language-server` is pinned by its version alone, as nuget.org refuses a version's second
  upload, and is outside the SHA-256 rule.
- A shell open before the first run finds no `dotnet` until it logs in again.
