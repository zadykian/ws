# Checks

CI tries ws as far as a runner can, in two workflows:

- `ci.yml` runs `lint`, the linters, and `test`, every test, on every pull request, whatever its
  base, and on each push to `main`. The ruleset on `main` requires both.
- `e2e.yml` runs after the merge: on each push to `main`, each night, on a release's tag and by
  hand. Its `host`, `forks`, `fork-moves`, `fork-review` and `secrets` each set a runner up as a
  host with its guests, `client` sets up a Mac, and `install` tries `install.sh` and `ws update`.
  `metal` installs a host by Ubuntu's own installer, by `metal.yml`. The jobs run on no pull
  request, as each aims at 20 minutes, and `metal` takes up to 60.

`e2e-issue.yml` opens an issue where `e2e.yml` ends red on `main`'s push or at night, by
[e2e-issue](../../.tools/e2e-issue/main.go).

## Use

1. Run `make lint` and `make test` before a push, as `lint` and `test` run them
   ([The gates](../../.tools/README.md)).
1. Read the open issue labelled `e2e`, which is there while `main`'s run of `e2e.yml` is red. Each
   red run adds its link with each failed job and step, and the next green run closes the issue.
   Merges go on meanwhile.
1. Reproduce a failed e2e case by a run of its job alone on a branch `e2e/NAME`, and fix it there
   before the next full run. An agent may start one, by
   `gh workflow run e2e.yml --ref e2e/NAME -f jobs=JOB`. `dns` admits `e2e/*`, so `host` and
   `secrets` run there too ([The DNS token of CI](host.md#the-dns-token-of-ci)). A newer run on the
   branch cancels the older.
1. Land the fix by a pull request from its `e2e/*` branch, as any change. A focused run proves its
   job alone, so the fix holds once a full run is green.
1. Leave a run of `e2e.yml` on any other branch to the maintainer, who tries a branch by
   `gh workflow run e2e.yml --ref BRANCH`, and some of its jobs by `-f jobs='forks fork-moves'`.
   No landing waits for one.
1. Read a failure in its step's log. A job of the host that fails prints the system daemon's log, on
   the host and in `main`, the host's swap, and `main`'s first boot.
1. Rerun a job that a mirror's 503 failed. A rerun that ends green closes the issue too, unless a
   newer run is red.
1. Add a case where its job runs it: see [The host job](#the-host-job) and [The Mac](#the-mac).
1. Enable the hooks in each clone, as [The hooks](#the-hooks) says.

## The warnings check

A job of the host fails where a bootstrap, a plan or the secrets task prints a warning, whatever
its exit code.
It allows no line: fix what the warning names. The e2e tests in Go check a run by the harness's
`Result.Clean` ([warnings.go](../../internal/e2e/warnings.go)), on the host and in `main`.

## The host job

Five jobs at once set up GitHub's `ubuntu-26.04` runner, which boots, as a host from Ubuntu
Server's image. Its guests take their default sizes on a pool of 96 GiB. Each runs
`ws ubuntu host setup` by the tree's build, and setup's `--plan` must exit 0 after it. Its cases
then check both sides. On the host, the tests of [e2e/host](../../e2e/host) run as root, a test a
step. `TestCases`' flag `-cases` names the parts after the first setup that a job runs: `second`,
`os`, `services`, and the fork groups by name. A failed case turns `main`'s run red, and stops a
release.

| Job | Guests | Its cases | Minutes |
|---|---|---|---|
| `host` | `main`, `review` | `second`, `os` and `services`, then the guest's cases and `TestRexRestart` | 14 to 22 |
| `forks` | `main` | the fork groups from `10-list` to `94-rex-reenter`, but `80-idle` and `81-pool` | 13 to 17 |
| `fork-moves` | `main` | `10-list`, `80-idle` and `81-pool` | 13 to 19 |
| `fork-review` | `main` | `10-list`, `95-review` and `96-night` | 15 to 19 |
| `secrets` | `main`, `review` | `second`, then `TestSecretsKey` | 14 to 21 |

The minutes are the lowest and the highest of the jobs that passed in `main`'s 17 runs from
50600303760 to 51549554317. In them `fork-review` ran `81-pool`, whose minute the table
gives to `fork-moves`, and no `96-night`, whose 6 are run 51647995863's. A first setup takes 6 to
11 of them.

- `second` runs `ws ubuntu host setup` again, and `main`'s setup again by force, and the plan must
  exit 0 after each. It starts Caddy, which `os` and the secrets' cases need.
- The runner's values name a key made in the job as `WS_KEYS`, so no setup lets the maintainer's
  keys in. `os` adds a key to root's file, and one write of the unit must take it out
  ([root_keys_test.go](../../e2e/host/root_keys_test.go)).
- `-main-alone` lists `main` alone in `WS_INCUS_GUESTS`, as no fork group reads `review`.
- `host` builds `TestCases` of [e2e/guest](../../e2e/guest) for `linux/amd64`, pushes it into
  `main`, and runs it there as root, so its probes read `main`'s files and units directly.
- The composite action [prepare-host](../actions/prepare-host/action.yml) holds the steps that each
  job of the host takes before its cases. [keep-caches](../actions/keep-caches/action.yml)
  saves the caches that it restored, in `host` alone.
- [The host's cases](host.md) says more of the DNS token, the fork cases, the runner's skel and
  GitHub's caches.
- Each of the five aims at 20 minutes, and runs out at 30. A job's step gives its test a `-test.timeout`
  that ends before the job does, so a failure's steps still print. Time a new case first, and give
  its job the minutes, or a job of its own.
- A case is a subtest of its step's test, by the harness [internal/e2e](../../internal/e2e). A
  `Must` changes state, and stops the test where it fails. A `Check` only reads, and the test goes
  on past it. A case waits on a service outside the runner only as a `Try`, which warns alone.
  Caddy's certificate is the one exception ([The DNS token of CI](host.md#the-dns-token-of-ci)).
- Add a case to the file of its part, in the order of the state it needs. A part that adds a `Try`
  lists it under [The try cases](host.md#the-try-cases), with the service that it waits on.
- No step of the job is a `Try`, as its cases share the machine's state.
- [caddy_test.go](../../e2e/host/caddy_test.go) opens a page server of `main` and SigNoz's readyz
  through Caddy, by names of the host's zone, and `main` must reach neither. Caddy must refuse a
  request to SigNoz that another site's page sends. `/usr/bin/caddy` must hold the DNS modules,
  beside the package's own. CI joins no tailnet, so Caddy must find no address and write no public
  record to the real zone. A namespace across a link stands in for a device, with the role's table
  of ports loaded for that link. It must open `main`'s port by its own number, and Caddy by 443.
  No case proves the record, or the Mac's and the iPad's trust.
- `os` runs `unattended-upgrade --dry-run --debug`, which downloads each waiting upgrade and installs
  none ([base_test.go](../../e2e/host/base_test.go)). No case upgrades Incus or Docker for real.
- `ws ubuntu host doctor` must pass after the guests' cases. The job prints and resets the
  runner's failed units before ws's setup, so its check `failed` counts ws's alone. The timer's
  service must run it and pass there too, as the verdict's line in that run's journal says
  ([The timer](../../ubuntu/roles/doctor/README.md#the-timer)).
- The runner and each guest take a zone whose day lasts as long as the job, so ws's
  [night upgrade](../../ubuntu/roles/base/README.md#unattended-upgrades) never meets a case there.
  A guest takes no zone of the host's, so each holds a file of its own with the zone alone.
- The last of `host`'s `TestCases` load `review`, which holds the runner's cores, on each CPU. The
  host's services must keep up ([pressure_load_test.go](../../e2e/host/pressure_load_test.go)). No
  case fills the RAM, as on a runner the fill ends the job.
  `TestRexRestart` wrecks `review` and restores it from an older snapshot.
- The disks' cases expect smartd's unit to skip itself, as the runner is a virtual machine. Each
  read of `ws ubuntu host disks` must pass, as the guests are new and the pool is healthy. The
  runner's root holds its image's tools, so its floor is 5%
  ([disks_test.go](../../e2e/host/disks_test.go), [disks](../../ubuntu/roles/disks/README.md)).
- `secrets` builds `age-keygen` from go.sum's module, which makes the fleet key of its
  stand-in repository ([secrets_key_test.go](../../e2e/host/secrets_key_test.go)). Its test pushes
  [e2e/guest](../../e2e/guest)'s binary into `main` and `review`, where its `TestScan` seeks the
  made-up values.
- The bot's cases stand a fake of Telegram's Bot API on the runner's loopback, which
  `WS_NOTIFY_API` names, and seed a made-up token and chat. A unit that fails, and a change of the
  doctor's verdict, must reach it, with no token in the journal
  ([notify_test.go](../../e2e/host/notify_test.go), [notify](../../ubuntu/roles/notify/README.md)).

## The Mac

`client` sets up a Mac on GitHub's macOS runner by `ws macos setup --in-place`, as the
[runbook](../../macos/runbook.md) runs it, on the tree in `/opt/ws` with ws's build. Its cases are
`TestCases` of [e2e/client](../../e2e/client), in order. The job builds the test binary and runs it
as the runner's user, from the checkout's root, with a timeout under the job's. Setup's plan must
exit 2 before the first run and 0 after it, and a later run must call no sudo. The job runs the
tree's tests of `internal/setup` too, as its unpack takes the Mac's own `sh` and `tar`.

- Each case takes the runner as the one before left it, so a case that changes state stops the
  rest where it fails. A probe that only reads fails its case, and the rest go on, unless it ran
  out of its bound.
- Add a case to `TestCases`'s list, numbered after the case whose state it needs, and nothing in
  `e2e.yml`. A case that works on a second server passes its name to `confWrite` of
  [conf_test.go](../../e2e/client/conf_test.go).
- A case that compares a server's file with the lines it wrote lists no `WS_SLOT`, as
  `confWrite` adds `WS_SLOT: 0` where the lines hold none.
- The cases of a second server run before the last bootstrap's case, as a failed setup stops the
  cases after it.
- The cases run setup with no terminal. `30-terminal` alone runs it on one, and a unit of its own
  must find it ([terminal_test.go](../../e2e/client/terminal_test.go)), as gh's login needs it and is
  off on the runner.
- The runner has no card, so each run of ws takes a software key of gpg's real agent as `WS_KEYS`.
  The job makes it before the first setup, by the image's gnupg
  ([softwarekey_test.go](../../e2e/client/softwarekey_test.go)).
- `ws macos doctor` must pass after setup, its checks `values` and `agent` included. With no tailnet
  login and no server, `60-doctor` ([tools_test.go](../../e2e/client/tools_test.go)) skips `tailnet`
  and `servers` by a `mise.local.toml` of its own, which its cleanup removes.
- `97-stick` ([stick_test.go](../../e2e/client/stick_test.go)) makes the installer's stick on a disk
  image, compares each file with the ISO's and prints the seconds that it took. Keep it the last,
  as its download may fail for no fault of the Mac's.

## The install job

`install` runs the Go tests of [e2e/install](../../e2e/install), built once as the runner's user.
They run `install.sh` and `ws update` against stubs of releases on loopback, and check the
installer's answers, which a step program writes, against cloud-init's schema
([The install job](release.md#the-install-job)). `client` runs `install.sh` on macOS with the
tree's build (`16-install` in [runner_test.go](../../e2e/client/runner_test.go)).

## The metal job

`metal` installs the commit's own build on a made-up server in QEMU, as
[the README](../../README.md#a-new-server) installs a real one, and `TestCases` of
[e2e/metal](../../e2e/metal) follows it. The installer boots from its one stick with Secure Boot on
and a TPM of swtpm's, the first boot sets the host up, and the host reboots once.

- It runs in every run of `e2e.yml` that names no jobs, and alone by `-f jobs=metal` ([Use](#use)).
  The machine is a guest of the runner, so it fails at once where that has no `/dev/kvm`.
- Read a failure in the groups that the step prints last: each console, and `/var/log/installer`.
- The job builds ws as a release's `build` does, and
  [serve-releases](../../.tools/serve-releases/main.go) serves it on the runner. The answers take
  that address by `WS_RELEASES_URL`, and the machine reaches it at 10.0.2.2, QEMU's gateway.
- A release's ws holds its tree, and a build at no release's tag holds none
  ([Releases](release.md)). So the job tags the commit `v0.0.0-rc.1` in its own checkout, and
  never pushes the tag. A release's run builds at its own tag.
- Its answers are ws's own, for the host `metal` and a key made in the job. The differences are
  the runner's releases and Docker's file for [Docker Hub's mirror](host.md#docker-hubs-limit).
- The test makes the stick's image from Ubuntu's ISO: an MBR with one FAT32 volume named `CIDATA`,
  as macOS erases a stick. It holds the ISO's files, less the symlinks, which FAT cannot hold, and
  ws's answers at its top. The machine takes it as a USB drive, and has the installer nowhere else.
- Another volume answers the installer's storage and network screens, which ws leaves to a person.
  The installer mounts it by its UUID, a hook for Ubuntu's own tests. The test types the GRUB entry
  itself, for a serial console.
- [ubuntu.sha256](../../internal/iso/ubuntu.sha256) pins the ISO, and
  [moves by hand](../../.tools/README.md#the-pins).

## The release

`release.yml` runs `ci.yml` and `e2e.yml` on a tag before it publishes
([Cutting a release](release.md#cutting-a-release)).

## The pins

`pins.yml` runs `make pins` each Monday and on demand, and opens a pull request of the pins it
moved ([The pins](../../.tools/README.md#the-pins)). Its two jobs keep a fetched release away
from a write:

- `bump` runs `make pins` on `main`, which runs the releases it fetches, so it holds no secret:
  the read-only `github.token` alone, for GitHub's API limit. It uploads the diff and the body,
  and writes the body to its summary, which names the held and unchecked pins where nothing
  moved.
- `open` runs no code of the diff. It refuses a diff that makes, deletes or renames a file, or
  touches one that holds no pin, and names the file. It closes the pull requests of the weeks
  before, and deletes each `pins/` branch left. Then it commits the diff on `main` through
  GitHub's API as the App `ws-upkeep`, with no author, so GitHub signs it. Its pull request on
  `pins/YYYY-MM-DD` opens ready, and `host` and `client` try the moved pins after its merge.

The App's token, not the workflow's: a pull request that `github.token` opens starts no check. Its
key is not `ws-author`'s, which reaches each repository a guest may push to. Set the App up once:

1. Make a GitHub App `ws-upkeep` with no webhook, with the repository permissions contents and
   pull requests, read and write, and install it on ws alone.
1. Store its private key as the Actions secret `WS_UPKEEP_PRIVATE_KEY`, and its client ID as the
   Actions variable `WS_UPKEEP_CLIENT_ID`.
1. Run `pins.yml` once by hand from the Actions tab, and read its pull request.

## The rules

`rules.yml` runs the checks of
[zadykian/toolkit](https://github.com/zadykian/toolkit/tree/main/actions) on each pull request: its
commits, size, title, description and the terms it adds. `issues.yml` runs the toolkit's issue check
as an issue opens or changes. Each only warns on what it finds. The ruleset on `main` still requires
the job `rules`, so a run that breaks holds a merge.

The workflows pin the toolkit's actions, and `.claude/settings.json` its marketplace, to one
release. `.github/` holds that release's templates: the pull request template and the issue form.
The toolkit's `tools/pin` moves both pins and writes the templates, as its
[Pin a release](https://github.com/zadykian/toolkit#pin-a-release) says. So change a template in
the toolkit, never here.

## The hooks

The hooks in `.githooks` refuse a commit whose added lines, file names or message hold a word of the
local list, and a staged secret where gitleaks is installed.

1. Place the list by hand as `~/.config/ws/forbidden-words`, mode 600, with the lines of the
   secret `FORBIDDEN_WORDS`: a word or phrase a line.
1. In a clone's checkout, run `git config core.hooksPath "$PWD/.githooks"`. The path is absolute,
   so that each worktree runs the checkout's hooks, never those of the branch it holds.

Each hook runs the checkout's `.tools/words` with `go run`, by the Go that `.tools/run` pins, so
the first commit of a clone downloads Go. A hook refuses the commit where Go cannot be fetched or
the check does not build. A pass there would leave a word in a pushed commit by the time the
`words` job finds it.

## The `words` job

`words.yml` checks a pull request's commits, branch's name, title and body for the list's words,
from the secret `FORBIDDEN_WORDS`, and an issue's title and body. It fails on an empty secret, and
`main` requires it. It builds `.tools/words` from the head's tree, as the hooks run it, and takes
its files by `git archive`, with no checkout.

- It skips a pull request from a fork, and an issue that neither the owner nor `ws-author[bot]`
  opened. A skipped job passes the required check.
- Its log names where a word is, such as `body line N`, never the word, a path or a ref's name.

## Claude's hooks

The lint plugin of the `zadykian` marketplace, which `.claude/settings.json` enables, has Claude
Code run two targets of the `Makefile`, as [its docs][lint] say:

- after each edit, `make lint-file FILES=PATH`, the gates of the file's kind
  ([The gates of one file](../../.tools/README.md#the-gates-of-one-file));
- as Claude ends its turn, `make lint-tree`, which is `make lint` with gitleaks on the branch's own
  commits from `origin/main`.

Neither runs a test, so run `make test` before a push.

Each target runs the work tree's own `Makefile`, `.tools/` and the tools they pin, as root on the
server. So the plugin runs them only on a tree that the maintainer vouches for, as
[the vouch rule][vouch] says. The gate code includes what
[.claude/lint-gates](../../.claude/lint-gates) lists.

## Limits

- `host` has no GPU, TPM, Wi-Fi, VPN, Mac or LAN, and never reboots. Its guests are made with
  every device, so no case shows a device added to a running guest. No case tries these.
- `metal` alone boots the installer, takes Secure Boot and a TPM, and reboots. It shows neither
  the two screens by hand nor the pick among several drives. Linux's tools make its stick, not
  `ws macos servers stick`. It has no GPU module under Secure Boot, Wi-Fi, fan, drive's SMART data
  or real TPM. It enrolls on no Mac, but waits for the first boot by enroll's own command. It takes
  ws from the runner by plain HTTP. So no job runs the fetch that a real server's answers hold:
  GitHub's, by HTTPS and its redirect.
- `client` drops the role `apps` and desktop's wallpaper: no run needs the casks, and the runner has
  no screen. It holds no tailnet, no YubiKey and no Touch ID, and cannot approve Tailscale's
  extension: case 62 reads sudo's file alone. No case tries these. With no USB disk either, ws only
  refuses to erase there, and the case itself runs the `diskutil eraseDisk` that ws would. Its setup
  runs in place, so no job unpacks a tree through sudo.
- The fork cases run no claude and no Rex app: their stand-ins prove no real session.
- `host`'s reviewer guest is `review`, by default, but the host holds no claude token before the
  secrets' step, so no review round runs in its fork cases.

[lint]: https://github.com/zadykian/toolkit/blob/main/docs/lint.md#the-hooks
[vouch]: https://github.com/zadykian/toolkit/blob/main/docs/lint.md#the-vouch-rule
