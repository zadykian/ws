# dotnet

.NET's SDKs, which a guest and the Mac unpack side by side, each pinned by the SHA-256 of its
tarball for each platform. `sdks.toml` holds them once, with the version of
`roslyn-language-server`, C#'s server, which both install on them. Each side's role links it
from its `files/`: a guest's [devtools](../../ubuntu/roles/devtools/README.md#the-net-sdks) and
the Mac's [dotnet](../../macos/roles/dotnet/README.md). Each spec reads it by
`{{ data "FILE" }}` ([kind](../../engine/core/kind/README.md#the-specs)). `make pins` leaves the
file to a hand.

## Use

### A bump

1. Change the SDK's version in `sdks.toml`, or add an SDK: the later one's `dotnet` and host
   are the ones that stay.
2. Take the files' SHA-512 from the channel's `releases.json`, such as
   `https://builds.dotnet.microsoft.com/dotnet/release-metadata/MAJOR.MINOR/releases.json`.
3. Download the tarball of each platform, `linux-x64`, `linux-arm64` and `osx-arm64`, and check
   it against that SHA-512 with `sha512sum -c`, or `shasum -a 512 -c` on a Mac.
4. Pin each tarball's `sha256sum` under its platform.

The next setup of each side unpacks the SDKs again, and replaces their directory whole.

`roslyn-language-server` takes its version under `[roslyn]`, in lower case, as the tool store
names its directory. From 5.13.0-1.26514.10 the server sends telemetry unless told not to
(roslyn#86066). A bump past it adds `--telemetryLevel off` to every command of both specs that
starts it.
