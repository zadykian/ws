---
paths:
  - "cmd/**"
  - "engine/**"
  - "ubuntu/**"
  - "macos/**"
  - "internal/**"
---

# mac

The rules a change to the ws CLI keeps, each with its check or its reason
([#273](https://github.com/zadykian/ws/issues/273)). The hard rules of
[CLAUDE.md](../CLAUDE.md#hard-rules) hold here too.

- A step plans and applies one part of the setup, and reads no other step's state. One that needs
  another done first names it in `Step.WaitsOn` ([step.go](../../engine/core/step/step.go)).
- A step is pure wherever it can be: it reads, and a pure function turns what it read into
  `Change` values that apply themselves. Tests compare the plan's headlines (`step.Headline`).
- Effects are passed in: a step holds `effect.Out` and `effect.Machine` as fields, and a function
  takes them as parameters. Tests use the fakes of
  [effecttest](../../engine/core/effect/effecttest/effecttest.go), never the real ones.
- ws's lines in a user's file are `file.HomeLines`, on both sides. On the Mac the read is the
  user's, and follows a link whose target holds the lines
  ([homelines.go](../../engine/core/resource/file/homelines.go)).
- A role of the Mac's is a directory of `macos/roles/`, with its page, `README.md`. One there is
  no role: `rolestest` holds what the roles' tests share.
- The Mac's units read as the user and never through sudo, so that a run that changes nothing asks
  no password. CI's `client` job fails on a sudo in its second run. Root runs no file of the
  user's, as one that did would let anything that runs as the user become root
  ([The Mac's frame](../../macos/roles/frame/README.md#roots-paths)). Fresh breaks the rule
  under sudo, as the default editor, with the user's config
  ([the departure](../../macos/roles/fresh/README.md#root-runs-the-users-config)).
- No cgo: ws builds with `CGO_ENABLED=0`, and the race detector's cgo is the tests' alone
  ([Makefile](../../Makefile)).
- `ws macos servers remove NAME` changes nothing on the server itself. A failure before the Mac's
  files are taken away keeps the server whole
  ([The secrets](../../macos/roles/secrets/README.md#ws-macos-servers-remove)).
- `ws macos secrets` changes the secrets' repository by a pull request from a temporary clone,
  never a push to `main`. A value, an age identity's secret or the backup's line never enters an
  argument, a file or an error
  ([The secrets on the Mac](../../macos/roles/secrets/README.md#how-a-change-lands)).
- ws is cobra's: a command parses no flag or argument by hand and holds no usage text. Commands
  take what they need from the process through `cli.Env`, which tests build from fakes with
  `clitest`.
- `macosCmd` is built everywhere and tested on Linux. `groups` lists it in a `//go:build darwin`
  file alone ([groups_macos.go](../../cmd/groups_macos.go)).
- A git hook's logic is a ws command with its tests on the fake machine, never a shell line in
  `/etc/ws/gitconfig`.
- No golden test holds the whole command tree's help: each change of the CLI would rewrite it.
