---
paths:
  - "cmd/**"
  - "engine/**"
  - "ubuntu/**"
  - "macos/**"
  - "internal/**"
---

# mac

The rules a change to the ws CLI keeps, in `cmd/`, `engine/`, `ubuntu/`, `macos/` and `internal/`
(its module is at the root), each linking its reason
([#273](https://github.com/zadykian/ws/issues/273)). The hard rules of
[CLAUDE.md](../CLAUDE.md#hard-rules) hold here too.

- Each step is isolated behind `step.Step`: it plans and applies one part of the setup, and reads
  no other step's state. A step that needs another done first names it in `Step.WaitsOn`
  ([step.go](../../engine/core/step/step.go)).
- A run reports each step to a `step.Observer`, and each step ends with one event of `Done`,
  `Failed` or `Skipped`. `ws unit` runs the units so, as steps
  ([step.go](../../engine/core/step/step.go)).
- A step is pure wherever it can be: it reads, a pure function turns what it read into `Change`
  values that apply themselves. Tests compare the plan's headlines (`step.Headline`).
- ws's lines in a user's file are `file.HomeLines`, on both sides. Its step stops at a link
  or at misplaced lines. On the Mac the read is the user's, and follows a link whose target holds
  the lines ([homelines.go](../../engine/core/resource/file/homelines.go)).
- Effects are passed in: a step holds `effect.Out` and `effect.Machine` as fields
  and a function takes them as parameters. Tests use the fakes of
  [effecttest](../../engine/core/effect/effecttest/effecttest.go), never the real ones.
- The Mac's units, of `mise -C /opt/ws/macos bootstrap`, read as the user and never through
  sudo, so that a run that changes nothing asks no password. A file of root's that a unit writes is
  readable by all, and the Mac's config holds no root path of mise's own ([The Mac's
  frame](../../macos/roles/frame/README.md#roots-paths)). Root runs no file of the user's, as one that
  did would let anything that runs as the user become root. Tailscale's system extension is signed
  code. The role `ikeward` breaks the rule: root runs Homebrew's charon and swanctl, on a
  person's command alone
  ([the departure](../../macos/roles/ikeward/README.md#root-runs-the-users-files)).
- No cgo: ws builds with `CGO_ENABLED=0`. The race detector's cgo is the tests' alone
  ([Makefile](../../Makefile)).
- `--server NAME` is `ws macos`'s persistent flag, bound once in `Command` and read through a
  pointer at run time.
- `ws macos remove NAME` changes nothing on the server itself. Before the Mac's files, it
  takes the server's key from the secrets' recipients and its deploy keys, and a failure there
  keeps the server whole. `--skip-secrets` leaves the secrets, and prints the key. Where the
  server's file holds ikeward's keys, it then runs `ws macos ikeward uninstall`'s steps, whatever
  `--skip-secrets`, and a failure there keeps the server whole too. A refused file holds them where
  a line that passes names one. Where a refused line may hide them, and ikeward holds a profile, it
  prints the uninstall as a step by hand. It then takes
  the Mac's files of that server away, and runs
  `mise -C /opt/ws/macos bootstrap`, which takes its host away.
  It takes no `--server`
  ([The secrets](../../macos/roles/secrets/README.md#ws-macos-remove)).
- `ws macos secrets` changes the secrets repository by a pull request from a temporary
  clone, never a push to `main`, and opens none where nothing changed. A value, an age identity's
  secret or the backup's line never enters an argument, a file or an error
  ([The secrets on the Mac](../../macos/roles/secrets/README.md#how-a-change-lands)).
- ws is cobra's: a command parses no flag or argument by hand and holds no usage text.
  `cli.Execute` runs the root, names the command in each error, and returns 2 for a usage error. A
  group of commands exists on the systems where it runs. `macosCmd`, over macos/cli's `Command`,
  is built everywhere and tested on Linux, and `groups` lists it in a `//go:build darwin` file
  ([groups_macos.go](../../cmd/groups_macos.go)). Commands take what they need from the
  process through `cli.Env`, which tests build from fakes with `clitest`. depguard keeps cobra and
  pflag in `cmd`, the `cli` packages and `.tools/` ([golangci.yml](../../.tools/lint/golangci.yml)).
