# Releases

A release of ws is one binary per platform and `ws.sha256`, their checksums. It publishes
`install.sh`, which installs ws alone, and `autoinstall.yaml`, the installer's answers for a new
server. `ws update` brings a machine that has ws to another release.

## Install

On Ubuntu Server on x86_64 or aarch64, as root, or on a Mac with Apple silicon, through `sudo`:

```sh
set -o pipefail
curl -fsSL --proto '=https' --tlsv1.2 \
    https://github.com/zadykian/ws/releases/latest/download/install.sh | sudo sh
```

`pipefail` matters: a curl that fails pipes nothing into sh, which then exits 0. `install.sh` needs
curl, and `sha256sum` or the Mac's `shasum`. Its last line names the next command, the setup of
the machine's side. Set `WS_VERSION` to install another release than the latest, a pre-release
included.

- It installs ws only once the file matches the release's `ws.sha256` and `ws version` prints the
  release's tag. A refusal keeps the ws in place and leaves no file behind.
- It refuses a `/usr/local` or `/usr/local/bin` that another user owns or that others may write,
  and names the `chown` to run. It changes no owner, as an old Homebrew there would lose its
  writes.

## The autoinstall file

`autoinstall.yaml` installs Ubuntu Server as a host of this release. Its first boot runs
`ws update --version TAG`, then `ws ubuntu host setup`. Before them, it keeps root's one key of
the fingerprint `WS_SECURITY_MAC_KEY_FINGERPRINT`. To install a new server:

1. Fill its blanks: `HOSTNAME`, the machine's name, and `HASH`, root's password hash for the
   console, from `mkpasswd -m sha-512`. `VALUES` is the text of `/etc/ws/values.yml` as a `|`
   block, with `WS_SECURITY_MAC_KEY_FINGERPRINT`.
1. Copy the file as `user-data` to a volume labelled `CIDATA`, beside an empty `meta-data`.
1. Boot the installer with the volume attached and `autoinstall` on the kernel's line.
1. Read the first boot's run in `/var/log/cloud-init-output.log`, or by
   `cloud-init status --wait --long`.

The volume takes the file as `user-data`, not under its published name: NoCloud reads `user-data`
and `meta-data` alone.

## Update

Run `ws update`, as root on a server and as the user on a Mac, where it asks sudo for the write.
`--version X.Y.Z` or `X.Y.Z-rc.N` names a release, and `WS_RELEASES_URL` the releases, as for
`install.sh`.

- It checks the release's ws as `install.sh` does, and a refusal keeps the ws in place.
- It refuses the latest release where `/usr/local/bin/ws` is a later one, such as a pre-release:
  name the older one by `--version`. A build that is no release counts as older than any.
- It then runs the setup of the machine's side. A machine that has run no setup runs none, and
  the update names both of a server's setups.

## The install job

CI's `install` job runs [install-checks.sh](../install-checks.sh) and
[update-checks.sh](../update-checks.sh) as a user with sudo on GitHub's runner, against stubs of
ws that [serve-releases](../../.tools/serve-releases/main.go) serves on loopback. A step runs
[autoinstall-checks.sh](../autoinstall-checks.sh) in an Ubuntu 26.04 container with the
installer's cloud-init. `client`'s [16-install.sh](../client/16-install.sh) runs `install.sh` on
macOS with the tree's build.

- The job runs on Ubuntu 24.04's runner, whose system refuses the setup that `ws update` starts.
- update-checks.sh deletes `/usr/local/bin/ws` as it ends. Its test,
  [update-checks-test.sh](../update-checks-test.sh), checks that a run its guards refuse deletes
  nothing.

## Cutting a release

A release is a tag on `main`, after a stack has landed. ws is at 0.y.z: a change that breaks a
caller, marked `!`, bumps y, and any other bumps z.

1. Tag the merge commit and push the tag:

   ```sh
   git switch main && git pull --ff-only
   git tag -s v0.2.0 && git push origin v0.2.0
   ```

1. Watch `release.yml`, which checks the tag, runs `ci.yml` on it, builds, and publishes. A tag
   that fails a job publishes nothing, and the ruleset keeps the tag: fix the branch, and tag the
   next patch version.

`publish` checks the release's files and notes for the words of the secret `FORBIDDEN_WORDS`, as
ws is public. It fails where one holds a word, and on an empty secret.

A pre-release is a tag `vX.Y.Z-rc.N`, N from 1, on a commit of a `feat/` branch. It lets you try
the branch before it lands on `main`.

1. Tag the branch's commit, BRANCH its name:

   ```sh
   git fetch origin && git switch --detach origin/feat/BRANCH
   git tag -s v0.13.0-rc.1 -m v0.13.0-rc.1 && git push origin v0.13.0-rc.1
   ```

1. Install it by its own `install.sh` and `WS_VERSION`, in place of each line that runs
   `install.sh` in [the server's runbook](../../ubuntu/runbook.md) and
   [the Mac's](../../macos/runbook.md). Then run the side's setup, which checks out the tree of
   that tag:

   ```sh
   set -o pipefail
   curl -fsSL --proto '=https' --tlsv1.2 \
       https://github.com/zadykian/ws/releases/download/v0.13.0-rc.1/install.sh |
       sudo env WS_VERSION=0.13.0-rc.1 sh
   ```

1. Where it fails, fix the branch, and tag the next `rc.N`.

## Settings

Set these by hand once, as they are no files:

1. The secret `FORBIDDEN_WORDS`, the lines of `~/.config/ws/forbidden-words`. `publish` fails on
   an empty one.
1. A ruleset on the tags `v*` that blocks their update and deletion.
1. Immutable releases, so that a published release's files and tag never change. `publish` fails
   where the setting is off.

## Limits

- The ruleset on `v*` lets any writer create a tag, and a guest's root writes through the host's
  token ([gitproxy](../../ubuntu/roles/gitproxy/README.md)). So a guest can tag a release that
  `ws update` takes.
- A pre-release is never the latest: `install.sh` and `ws update` take one only by name.
