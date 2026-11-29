---
paths:
  - "ubuntu/**"
  - "engine/core/resource/**"
  - "engine/core/kind/**"
---

# Ubuntu

The invariants a change to a role keeps, each linking where the repository gives its reason. The
hard rules of [CLAUDE.md](../CLAUDE.md#hard-rules) hold here too, as do [mac.md](mac.md)'s for
steps, and each role's README says what it sets up.

## The roles

- A role is `ubuntu/roles/NAME`, with its page, its `README.md`, and a line in the root
  README ([README](../../README.md)). Its units run in the order of their `after`
  ([The order](../../ubuntu/roles/frame/README.md#the-order)).
- A role holds its spec, `units.toml.tmpl`, where it has units, with its templates. It holds its
  mise files by env: `mise.guest.toml` for every guest and `mise.host.toml` for the host.
  `mise.secrets.toml` is under the env `secrets`, which the secrets task adds, and
  `mise.keeper.toml` under `keeper`, which the host's task adds. The role
  `secrets` has no spec. Each side's one link, `ubuntu/guest/mise/conf.d` and
  `ubuntu/host/mise/conf.d`, loads them, and `ws unit` serves a side the specs of the roles that
  hold its file. A spec runs a command of its side's group as `ws ubuntu {{ side }} NAME`, or one of
  `ws ubuntu ssh`, which both sides share, and a unit of one side holds `when = { side = "host" }`.
  A role holds no plain `mise.toml`, which every env would load
  ([specs_test.go](../../ubuntu/cli/specs_test.go)).
- Each unit of a spec is a line `"ws:KIND/NAME" = "in-sync"` of its role's `mise.guest.toml`
  and `mise.host.toml`, whichever side runs it, never of `mise.secrets.toml` or `mise.keeper.toml`.
  `TestSpecsMatchMiseLines` fails on a line missing or extra ([specs_test.go](../../ubuntu/cli/specs_test.go)).
- A path is one role's: where two roles' mise files declare it, mise keeps the later fragment's by
  name and drops the other with no error.
- A side's values are one struct, `values.Values` for a guest and `values.Host` for the host,
  parsed once from the machine's file with unknown keys refused. A role's units read it and add no
  key without a commit of their own
  ([values.go](../../ubuntu/values/values.go)).
- A role's secret is an input of its `mise.secrets.toml`, in the one form the frame's page gives
  ([Secret inputs](../../ubuntu/roles/frame/README.md#secret-inputs)). Go reads a value
  from the run's env or from the input's file, and no other. mise writes that file, as git's
  tokens, or a unit does, as otelcol's `claude.env`. ikeward's and otelcol's inputs write no file
  of mise's. One that mise writes counts in the env in the secrets task's run alone,
  where a plan writes no file ([env.go](../../engine/cli/env.go)). A host's inputs are a role's
  `mise.keeper.toml`, which writes no file: a `credential` unit seals each, but two. ikeward's
  install reads its own from the run's env, and otelcol's `claude.env` holds its endpoint.
  Of the commands that ws starts, only one of ws's own sees an input in its env: the server's
  machine drops each from the rest. What mise itself runs keeps them
  ([Secret inputs](../../ubuntu/roles/frame/README.md#secret-inputs)).
  A role's type holds that role's values alone, as `ikeward.Profile`. ws holds no store of the
  secrets and no struct that gathers them: they reach the server by fnox alone
  ([The repository](../../ubuntu/roles/secrets/README.md#the-repository)).
- The roles set the machine up for root, in `/root`, which no value names. A unit run and a
  command of `account.User` set `HOME` to it, so that `HOME` is not the caller's, and `User`'s
  starts in it from a cleared env
  ([claude's units](../../ubuntu/roles/claude/units.toml.tmpl)).
- Root reaches a file under a home through the account (`Account.File`, `Account.Dir`,
  `Account.Absent`, `User.ReadHome`), `/root` included, and each refuses a link on the way
  ([Links under the home](../../ubuntu/roles/security/README.md#links-under-the-home)).
- ws's lines in a home file are `Account.Lines`, which refuses any link, at the file or on the way.
- A version is pinned in the package of the role that installs it. SigNoz's images are pinned in
  `ubuntu/roles/signoz/casting.yaml`, as its compose files are forged from it.
- A restart or a reload that a watched change calls for is `resource.Forced`. `Group.Apply` runs it
  after a failed change too, as the next run finds the file right and plans none. It waits, owed,
  where a watched change itself did not apply, such as a file that its check refused
  ([unit.go](../../engine/core/resource/systemd/unit.go)).

## Runs

- A kind names no role's word: a role's fact comes in by its spec and its templates
  ([kind](../../engine/core/kind/README.md)).
- A unit that suits some machines alone, by their hardware or a value, says so by `when`. A new
  fact is an entry of `whenFacts` ([kind](../../engine/core/kind/README.md#the-specs)).
- A second run plans nothing, which CI's `host` job checks
  ([The host job](../../.github/workflows/host.md)). A unit that only reads plans no change.
- A plan, mise's or `ws unit write --dry-run`, applies nothing and shows how the machine differs
  ([Dry runs](../../README.md#dry-runs)). A step reads in its Plan, a GET included
  ([SigNoz's dashboards](../../ubuntu/roles/signoz/internal/dashboards/dashboards_plan.go)).
- A role's test states dpkg's database by effecttest's package table, never by a `dpkg-query` line
  in Results, so apt's read can change under it
  ([machine_dpkg.go](../../engine/core/effect/effecttest/machine_dpkg.go)).
- A package is installed where dpkg lists it `ii`, in a plan, and a step reads dpkg
  in one run ([dpkg.go](../../engine/core/resource/apt/dpkg.go)). A role reads dpkg through `apt.PackageStates`.
- A change's text holds no secret: a `Secret` file shows no diff and no sum
  ([file.go](../../engine/core/resource/file/file.go)).
- Where a dry run skips a step, a step beside it shows what the run would change
  ([claude's marketplaces](../../ubuntu/roles/claude/marketplaces.go)).
- A file ws writes whole, on the server or the Mac, has one line at its top, where its format
  takes comments: `file.Header(sign)`. The roles' templates and files spell it out. Its words,
  `Written by github.com/zadykian/ws`, are `file.Mark`, and `file.Ours` tests a first line for them.
  Each run replaces a change made to it by hand ([shell](../../ubuntu/roles/shell/README.md), [git](../../ubuntu/roles/git/README.md)).
- A tool that updates itself, such as claude or rustup, is installed only where missing
  ([claude's units](../../ubuntu/roles/claude/units.toml.tmpl)).
- The task `secrets` fails closed: root alone, a clean clone, and `--if-missing error`, so no value
  is left out. A guest fetches by its host key and a host by its deploy key, against GitHub's
  pinned key ([The task](../../ubuntu/roles/secrets/README.md#the-task)).
- A unit that reads a file of a secret input follows it whole: a run removes what it lacks, such
  as a git token's program. In the secrets task's run, it reads the input itself, so that a plan
  shows the change. A run without the `secrets` env keeps the file, so it keeps what a run with it
  made ([Git credentials](../../ubuntu/roles/git/README.md#git-credentials)).

## Downloads and keys

- A download is checked against its SHA-256 before it writes `dest`, and downloaded again
  where `dest` holds another ([the Go download](../../engine/core/resource/fetch/download.go)).
- A fetch tries five times, ten seconds apart, and stops at once on a wrong SHA-256, which
  `effect.ErrSHA256` names ([the fetch](../../engine/core/resource/fetch/download.go)).
- A package plans from its pin, a name and a version, and fetches its file only where that version
  is not installed. Before dpkg, it checks the file's own name and version against the pin
  ([package.go](../../engine/core/resource/apt/package.go)).
- A tree is unpacked beside its target and moved in whole, and its marker is its probe
  ([tree.go](../../engine/core/resource/fetch/tree.go)).
- An apt repository's key goes in only with the fingerprint that its mise source pins, as
  devtools' sources do for each certificate of a key file
  ([devtools' sources](../../ubuntu/roles/devtools/mise.guest.toml)). Docker's key too, so that a changed key fails the run
  ([docker's source](../../ubuntu/roles/docker/mise.guest.toml)).

## signoz

- foundryctl's compose files, in `ubuntu/roles/signoz/deployment/`, are never edited by
  hand: change `casting.yaml` and forge again ([The compose files](../../ubuntu/roles/signoz/README.md#the-compose-files)).
- Each forged file and directory has its entry in the role's `mise.host.toml`, as mise copies
  no tree: `TestEachForgedFileIsMises` fails on one missing or left over
  ([units_test.go](../../ubuntu/roles/signoz/units_test.go)).
- The dashboards' files are kept as SigNoz's API returns them, so that the step can compare the
  two. After a change of SigNoz's image, refresh them and commit them with the casting
  ([The dashboards](../../ubuntu/roles/signoz/internal/dashboards/dashboards/README.md#refreshing-them)).
