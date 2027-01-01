---
paths:
  - "ubuntu/**"
  - "engine/core/resource/**"
  - "engine/core/kind/**"
---

# Ubuntu

The invariants a change to a role keeps, each with its check or its reason. The hard rules of
[CLAUDE.md](../CLAUDE.md#hard-rules) hold here too, as do [mac.md](mac.md)'s for steps.

## The roles

- A role is a directory of `ubuntu/roles/`, with its page, `README.md`. Two there are no role:
  `rolestest` holds what the roles' tests share, and `frame` is the page of what every role leans
  on. A role's units run in the order of their `after`
  ([The order](../../ubuntu/roles/frame/README.md#the-order)).
- A role holds its mise files by env: `mise.guest.toml` for every guest, `mise.host.toml` for
  the host, and `mise.secrets.toml` for the env `secrets`, which the host's secrets task adds. Its
  plain `mise.toml`, which every env loads, is a link to `internal/PKG/tools.toml`: the `[tools]`
  alone that the sides share ([unittools_test.go](../../ubuntu/cli/unittools_test.go)).
- No mise file names a unit: the root's one line, `"ws:units" = "in-sync"`, stands for every unit of
  the side. A side runs the specs of the roles that hold its mise file, so a role with units alone
  still holds one: `TestEachSpecRunsOnASide` fails on a spec with none.
- A path is one role's: where two roles' mise files declare it, mise keeps the later fragment's by
  name and drops the other with no error.
- A side's values are one struct, parsed once from the machine's file with unknown keys refused. A
  new key takes a commit of its own ([values.go](../../ubuntu/values/values.go)).
- A host's secret is an input of a role's `mise.secrets.toml`, in the one form
  [Secret inputs](../../ubuntu/roles/frame/README.md#secret-inputs) gives. Go reads one from the
  run's env in the secrets task's run alone, or from a file a unit writes
  ([env.go](../../engine/cli/env.go)). A guest takes no secret, and its units read no input.
- ws holds no store of the secrets and no struct that gathers them: they reach the server by fnox
  alone ([The repository](../../ubuntu/roles/secrets/README.md#the-repository)).
- The roles set the machine up for root, in `/root`, which no value names. Root reaches a file
  under a home through the account (`Account.File`, `Account.Dir`, `Account.Absent`,
  `User.ReadHome`), which refuses a link on the way
  ([Links under the home](../../ubuntu/roles/security/README.md#links-under-the-home)). ws's
  lines in a home file are `Account.Lines`, which refuses any link.
- A version is pinned in the package of the role that installs it. One that both sides install
  is pinned once in `internal/`, which their roles link: `internal/PKG/tools.toml` as a role's
  plain `mise.toml`, or a data file, as `internal/dotnet/sdks.toml`. SigNoz's images are pinned
  in `ubuntu/roles/signoz/casting.yaml`, as its compose files are forged from it.
- A restart or a reload that a watched change calls for is `resource.Forced`. It runs after a
  failed change too, as the next run finds the file right and plans none. It waits, owed, where a
  watched change itself did not apply, such as a file that its check refused
  ([unit.go](../../engine/core/resource/systemd/unit.go)).

## The machines

- A change to a role holds on each machine ws runs on: the bare-metal host that runs Incus, a
  guest (an Incus system container) and a cloud VM. No mode targets a VM on the Mac.
- Assume no fixed router or LAN address, no cable, no TPM, and no GPU but where `when` says so. A
  cloud VM's resolver and metadata sit at link-local or private addresses.
- arm64 is supported, so a pinned download pins both architectures.
- The fans role stands on its own curves: no text of ws names the tool they were first exported
  from.

## Runs

- A kind names no role's word: a role's fact comes in by its spec and its templates
  ([kind](../../engine/core/kind/README.md)).
- A unit that suits some machines alone, by their hardware or a value, says so by `when`. A new
  fact is an entry of `whenFacts` ([kind](../../engine/core/kind/README.md#the-specs)).
- A second run plans nothing, which CI's `host` job checks, and a unit that only reads plans no
  change.
- A plan applies nothing and shows how the machine differs. A step reads in its Plan, a GET
  included ([SigNoz's dashboards](../../ubuntu/roles/signoz/internal/dashboards/dashboards_plan.go)).
  Where a dry run skips a step, a step beside it shows what the run would change
  ([the toolkit's plan](../../internal/claudecfg/toolkit.go)).
- A role's test states dpkg's database by effecttest's package table, never by a `dpkg-query`
  line in Results, so that apt's read can change under it
  ([machine_dpkg.go](../../engine/core/effect/effecttest/machine_dpkg.go)).
- A role reads dpkg through `apt.PackageStates`, which counts a package installed where dpkg lists
  it `ii` ([dpkg.go](../../engine/core/resource/apt/dpkg.go)).
- A change's text holds no secret: a `Secret` file shows no diff and no sum
  ([file.go](../../engine/core/resource/file/file.go)).
- A file ws writes whole takes `file.Header(sign)` as its first line, where its format takes
  comments, and each run replaces a change made to it by hand. The roles' templates and files
  spell the header out.
- A tool that updates itself, such as claude or rustup, is installed only where missing
  ([claude's units](../../ubuntu/roles/claude/units.toml.tmpl)).
- The task `secrets` is the host's alone. It fails closed for a required input, and names an
  optional one that the secrets' repository lacks, which counts as empty
  ([The task](../../ubuntu/roles/secrets/README.md#the-task)).
- A unit that reads a secret input follows it whole: a run removes what it lacks. A run without
  the `secrets` env keeps what a run with it made
  ([Secret inputs](../../ubuntu/roles/frame/README.md#secret-inputs)).

## Trials

- A change to an nftables table's rules or hooks is tried on the dev machine's kernel before its
  pull request, in a throwaway namespace. `unshare -r -n` gives bridges, veths and `nft -f`. The
  script refuses to run unless `ip -o link` shows `lo` alone.
- The trial covers a bystander too, another bridge or interface, as a bridge-family hook sees
  every bridge of the host: one cut Docker off. A test that reads the rendered text proves no
  verdict. Compare `lsmod` before and after, as a trial loads no module.
- A sequence of systemd's or zram's steps is tried on CI's runners before it goes in a pull
  request, as the dev machine is no runner.

## systemd

- On systemd 259 a unit's `ExecReload` gets no `$CREDENTIALS_DIRECTORY`, though `ExecStart` does.
  Where the reload command reads the config, as Caddy's expands `{$VAR}`, name
  `/run/credentials/UNIT/...` whole.
- Try it by `systemd-run --unit ws-trial-X -p SetCredential=k:v -p ExecReload=PROBE START`, each
  a script in a file, as systemd expands `$VAR` in an Exec line itself.
- A `systemctl stop` job ends done, with exit 0, though `ExecStop` failed. The unit is left failed
  but startable.
- A unit started more than 5 times in 10 s hits its start limit: pace a trial 2.5 s apart.
- `journalctl -u X -k` prints nothing, as `-k` is ANDed with the unit's match.
- `zramctl --reset` removes the device, and the setup unit then waits 90 s for `dev-zram0.device`.
  Reset by the zram generator's `--reset-device`, or by `/sys/block/zram0/reset`.

## Downloads and keys

- A download goes through `fetch`, which checks its SHA-256 before it writes `dest`
  ([download.go](../../engine/core/resource/fetch/download.go)).
- An apt repository's key goes in only with the fingerprint that its mise source pins. A key file
  takes one for each certificate, so that a changed key fails the run
  ([devtools' sources](../../ubuntu/roles/devtools/mise.guest.toml)).

## signoz

- Each forged file and directory has its entry in the role's `mise.host.toml`, as mise copies no
  tree: `TestEachForgedFileIsMises` fails on one missing or left over.
- The dashboards' files are kept as SigNoz's API returns them, so that the step can compare the
  two. After a change of SigNoz's image, refresh them and commit them with the casting
  ([The dashboards](../../ubuntu/roles/signoz/internal/dashboards/dashboards/README.md#refreshing-them)).
