# dotnet

The `dotnet` role installs .NET's SDKs on the Mac, side by side, from Microsoft's tarballs for
Apple silicon, as the server's [devtools](../../../ubuntu/roles/devtools/README.md) does on Linux.
Each is checked against the SHA-256 that the unit pins.

## Use

To bump an SDK:

1. Take the file's SHA-512 from its channel's `releases.json`, such as
   `https://builds.dotnet.microsoft.com/dotnet/release-metadata/10.0/releases.json`.
2. Download the `osx-arm64` tarball, and check it with `shasum -a 512`.
3. Pin its SHA-256 and the version in [the unit](units.toml.tmpl). The server pins its own.

## Limits

- A new pin replaces the SDKs' directory whole.
- A shell open before the first run finds no `dotnet` until it logs in again.
