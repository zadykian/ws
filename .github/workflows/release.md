# Releases

A release of ws is one binary per platform and `ws.sha256`, their checksums. It publishes
`install.sh`, which installs ws alone. `ws update` brings a machine that has ws to another release.
Each binary holds the tree of its tag, which a side's setup unpacks into `/opt/ws`, so a setup
fetches no tree. `.tools/build` embeds it at a release's tag alone, and that build fails without it.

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

## The installer's answers

`ws macos servers add` writes a new server's answers: the installer's user-data, or a cloud VM's
cloud-config ([A new server](../../README.md#a-new-server)). They install the release of the
ws that wrote them. First they set ufw to deny what comes in but TCP 22, and to start at boot
([The host's firewall](../../ubuntu/roles/security/README.md#the-hosts-firewall)). The installer
fetches that tag's `install.sh`, or a cloud VM's first boot does, and checks it against the
SHA-256 that `.tools/build` stamps into each ws. The answers hold root's keys, ws's own list, and the
first boot writes them before it runs a command, so root's login needs no download. Then the first
boot runs `ws update --version TAG` and `ws ubuntu host setup`, which writes root the keys of
`WS_KEYS` ([SSH](../../ubuntu/roles/security/README.md#ssh)).

- `servers add` takes `WS_RELEASES_URL` as `install.sh` does, and the new server installs
  `install.sh` and ws from that address. Over `http://` nothing checks that ws: the answers pin
  `install.sh` alone, and ws's sum comes from the same address. So name one on a network that you
  trust alone, as CI's `metal` does. `ws update` takes plain HTTP from 127.0.0.1 alone, so the
  first boot's update gets no address, and a host's later one takes GitHub's.
- A build of no release, such as a pull request's, refuses to write them, as no download names its
  version.
- The release publishes no file of answers. The build checks that each ws holds the sum of the
  `install.sh` it publishes.

## Update

Run `ws update`, as root on a server and as the user on a Mac, where it asks sudo for the write.
`--version X.Y.Z` or `X.Y.Z-rc.N` names a release, and `WS_RELEASES_URL` the releases, as for
`install.sh`.

- It checks the release's ws as `install.sh` does, and a refusal keeps the ws in place.
- It refuses the latest release where `/usr/local/bin/ws` is a later one, such as a pre-release:
  name the older one by `--version`. A build that is no release counts as older than any.
- Before a move to v3.0.0 or older, remove `/etc/apt/apt.conf.d/52unattended-upgrades-docker` on the
  host and in each guest. That ws lacks [the hook](../../ubuntu/roles/docker/README.md) that the file
  runs, so apt would refuse every package.
- On Ubuntu, it refuses another release [while work runs](../../ubuntu/work/README.md#a-new-ws), and
  names the work. `--cut-work` goes ahead.
- It then runs the setup of the machine's side. A machine that has run no setup runs none, and
  the update names both of a server's setups.

## The install job

CI's `install` job runs `TestInstall` and `TestUpdate` of [e2e/install](../../e2e/install) as a
user with sudo on GitHub's `ubuntu-26.04` runner, against stubs of ws that
[serve-releases](../../.tools/serve-releases/main.go) serves on loopback. A step writes the answers
by the step program [answers](../../e2e/install/answers/main.go), and `TestAnswers` checks them
with the runner's cloud-init, which is the installer's. The installer itself runs them in `metal`
alone ([The metal job](README.md#the-metal-job)). `client`'s
`16-install` ([runner_test.go](../../e2e/client/runner_test.go)) runs `install.sh` on macOS with
the tree's build.

`TestUpdate` deletes `/usr/local/bin/ws` as it ends. `TestARefusedUpdateDeletesNothing`, which
`make test` runs, checks that a run its guard refuses deletes nothing.

## Cutting a release

A release is a tag on `main`, after a stack has landed. Its version is X.Y.Z, by SemVer from 1.0.0:
a change that breaks a caller, marked `!`, bumps X, a `feat` bumps Y, and any other bumps Z.

1. Tag the merge commit and push the tag:

   ```sh
   git switch main && git pull --ff-only
   git tag -s v1.1.0 -m v1.1.0 && git push origin v1.1.0
   ```

1. Watch `release.yml`, which checks the tag, runs `ci.yml` and `e2e.yml` on it, builds, and
   publishes. A tag that fails a job publishes nothing, and the ruleset keeps the tag: fix the
   branch, and tag the next patch version.

`publish` checks the release's files and notes for the words of the secret `FORBIDDEN_WORDS`, as
ws is public, by `.tools/words`. It fails where one holds a word, and on an empty secret.

A pre-release is a tag `vX.Y.Z-rc.N`, N from 1, on a commit of a `feat/` branch. It lets you try
the branch before it lands on `main`.

1. Tag the branch's commit, BRANCH its name:

   ```sh
   git fetch origin && git switch --detach origin/feat/BRANCH
   git tag -s v1.1.0-rc.1 -m v1.1.0-rc.1 && git push origin v1.1.0-rc.1
   ```

1. Install it by its own `install.sh` and `WS_VERSION`, in place of each line that runs
   `install.sh` in [the server's runbook](../../ubuntu/runbook.md) and
   [the Mac's](../../macos/runbook.md). Then run the side's setup, which unpacks the tree of
   that tag:

   ```sh
   set -o pipefail
   curl -fsSL --proto '=https' --tlsv1.2 \
       https://github.com/zadykian/ws/releases/download/v1.1.0-rc.1/install.sh |
       sudo env WS_VERSION=1.1.0-rc.1 sh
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
