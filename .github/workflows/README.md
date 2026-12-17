# Checks

CI tries ws as far as a runner can, in two workflows:

- `ci.yml` runs `lint`, the linters, and `test`, every test, on every pull request, whatever its
  base, and on each push to `main`. The ruleset on `main` requires both.
- `e2e.yml` runs after the merge: on each push to `main`, each night, on a release's tag and by
  hand. Its `host` sets a runner up as a host with a guest, `client` sets up a Mac, and `install`
  tries `install.sh` and `ws update`. They run on no pull request, as `host` can take more than an
  hour.

`e2e-issue.yml` opens an issue where `e2e.yml` ends red on `main`'s push or at night, by
[e2e-issue](../../.tools/e2e-issue/main.go).

## Use

1. Run `make lint` and `make test` before a push, as `lint` and `test` run them
   ([The gates](../../.tools/README.md)).
1. Read the open issue labelled `e2e`, which is there while `main`'s run of `e2e.yml` is red. Each
   red run adds its link with each failed job and step, and the next green run closes the issue.
   Merges go on meanwhile.
1. Leave a run of `e2e.yml` by hand to the maintainer, who tries a branch by
   `gh workflow run e2e.yml --ref BRANCH`. No agent starts one, and no landing waits for one.
1. Read a failure in its step's log. A step of `host` that fails prints the system daemon's log, on
   the host and in `main`, the host's swap, and `main`'s first boot.
1. Rerun a job that a mirror's 503 failed. A rerun that ends green closes the issue too, unless a
   newer run is red.
1. Add a case where its job runs it: see [The host job](#the-host-job) and [The Mac](#the-mac).
1. Enable the hooks in each clone, as [The hooks](#the-hooks) says.

## The warnings check

`host` fails where a bootstrap, a plan or the secrets task prints a warning, whatever its exit code.
It allows no line: fix what the warning names. The e2e tests in Go check a run by the harness's
`Result.Clean` ([warnings.go](../../internal/e2e/warnings.go)), on the host and in `main`.

## The host job

`host` sets up GitHub's `ubuntu-26.04` runner, which boots, as a host from Ubuntu Server's image,
with the default guests, `main` and `review`, at their default sizes on a pool of 96 GiB. It runs
`ws ubuntu host setup` by the tree's build twice, and `main`'s setup again by force, and setup's
`--plan` must exit 0 after each. Its cases then check both sides. On the host, the tests of
[e2e/host](../../e2e/host) run as root, a test a step: `TestCases` first, then `TestSecretsKey`
and `TestRexRestart` after the guest's cases. The job builds `TestCases` of
[e2e/guest](../../e2e/guest) for `linux/amd64`, pushes it into `main`, and runs it there as root,
so its probes read `main`'s files and units directly. A failed case turns `main`'s run red, and
stops a release.

- A case is a subtest of its step's test, by the harness [internal/e2e](../../internal/e2e). A
  `Must` changes state, and stops the test where it fails. A `Check` only reads, and the test goes
  on past it. A case waits on a service outside the runner only as a `Try`, which warns alone.
  Caddy's certificate is the one exception ([The DNS token of CI](#the-dns-token-of-ci)).
- Add a case to the file of its part, in the order of the state it needs. A part that adds a `Try`
  lists it under [The try cases](#the-try-cases), with the service that it waits on.
- No step of the job is a `Try`, as its cases share the machine's state.
- [caddy_test.go](../../e2e/host/caddy_test.go) opens a page server of `main` and SigNoz's readyz
  through Caddy, by names of the host's zone, and `main` must reach neither. Caddy must refuse a
  request to SigNoz that another site's page sends. `/usr/bin/caddy` must hold the DNS modules,
  beside the package's own. CI joins no tailnet, so Caddy must find no address and write no public
  record to the real zone. A namespace across a link stands in for a device, with the role's table
  of ports loaded for that link, and must open `main`'s port by its own number. No case proves the
  record, or the Mac's and the iPad's trust.
- `ws ubuntu host doctor` must pass after the guests' cases. The job prints and resets the
  runner's failed units before ws's setup, so its check `failed` counts ws's alone. Where the
  runner asks for a reboot, [doctor_test.go](../../e2e/host/doctor_test.go) skips the check
  `reboot` by a mise file of its own ([doctor](../../ubuntu/roles/doctor/README.md#limits)). The
  timer's service must run it and pass there too, as the verdict's line in that run's journal says
  ([The timer](../../ubuntu/roles/doctor/README.md#the-timer)).
- The last of `TestCases` load `review`, which holds the runner's cores and RAM, on each CPU, then
  fill its RAM till the kernel's OOM killer ends the filler. The host's services must keep up
  and live on ([pressure_load_test.go](../../e2e/host/pressure_load_test.go)). `TestRexRestart`
  wrecks `review` and restores it from an older snapshot.
- The disks' cases expect smartd's unit to skip itself, as the runner is a virtual machine. Each
  read of `ws ubuntu host disks` must pass, as the guests are new and the pool is healthy. The
  runner's root holds its image's tools, so its floor is 5%
  ([disks_test.go](../../e2e/host/disks_test.go), [disks](../../ubuntu/roles/disks/README.md)).
- The secrets' step builds `age-keygen` from go.sum's module, which makes the fleet key of its
  stand-in repository ([secrets_key_test.go](../../e2e/host/secrets_key_test.go)). Its test pushes
  [e2e/guest](../../e2e/guest)'s binary into `main` and `review`, where its `TestScan` seeks the
  made-up values.
- The bot's cases stand a fake of Telegram's Bot API on the runner's loopback, which
  `WS_NOTIFY_API` names, and seed a made-up token and chat. A unit that fails, and a change of the
  doctor's verdict, must reach it, with no token in the journal
  ([notify_test.go](../../e2e/host/notify_test.go), [notify](../../ubuntu/roles/notify/README.md)).

### The DNS token of CI

Caddy gets its certificate from Let's Encrypt's staging for real, so `host` needs the secret
`WS_CI_DNS_TOKEN`. This Cloudflare token is CI's own, with Zone.DNS:Edit and Zone.Zone:Read on the
zone of `WS_DOMAIN`'s default. Whoever reads it can edit every record of the domain. So the
environment `dns` holds it, which `host` names, and which `main` and the tags `v*` alone may take.
No pull request reads it, and a run by hand on another branch fails `host` before its first step.
An empty token fails the job at its first step.

- The environment and its two rules stand in the repository's settings, by hand. Each run of
  `host` shows in the repository's deployments of `dns`.
- The step program [dnstoken](../../e2e/host/dnstoken/main.go) seals it by the runner's key, and
  no later step reads the secret.
- The first setup runs with no token and must leave Caddy off
  ([caddy_off_test.go](../../e2e/host/caddy_off_test.go)). The second must start it.
- The certificate is a `Check`, though it waits on two services outside the runner, for 5 minutes:
  a warning would hide a host with no site.
- The secrets' step first proves that an empty `WS_DNS_TOKEN` fails the run and changes nothing.
  It then sets a made-up one, so no case after it may ask for a certificate.

### The try cases

- `main` must not open Azure's metadata service, `169.254.169.254:80`, or its platform address,
  `168.63.129.16:80`. Where the host cannot open one either, the probe proves nothing, and its case
  warns ([egress_test.go](../../e2e/host/egress_test.go)).

### The fork cases

The case "the fork service serves main" of `TestCases` runs the cases of the fork service, after
the host's apt cache ([forks_test.go](../../e2e/host/forks_test.go)). Each is a scripted case of its
own, named by its number. The job builds ws a second time, with another SHA-256, which a case
installs as the host's ws before a setup, as an update would.

- Each case takes the host as the one before left it, so a case that changes state stops the rest
  where it fails. A probe that only reads fails its case, and the rest go on, unless it ran out of
  its bound.
- `ws-forks.service`'s journal of each failed case prints after the cases.
- Checks 19, 24, 26 and 27 of the real machine's forks run among them, each after the case whose
  state it needs. Each of their cases' names starts with its check's number.
- Add a case to `forkService`'s list after the case whose state it needs, named by the number
  after that case's.

### The registry cases

[registry_test.go](../../e2e/host/registry_test.go) and
[registry_cache_test.go](../../e2e/host/registry_cache_test.go) run after the fork cases, for the
registry mirrors and the build cache's registry. The build cache's case empties the mirrors' mount
last, as no later case reads them. Then a wipe runs under a build's push of its cache, with the
cache at 2 GiB, and the next build must pass.

### The Docker volume case

[docker_volume_test.go](../../e2e/host/docker_volume_test.go) checks `main`'s Docker volume, once
`TestCases` finds `main` running. It proves two facts that no source settles: containerd's
overlay on a ZFS volume in an unprivileged guest, and the volume's IDs with no `security.shifted`.

### The apt cache

`host` takes apt's packages from GitHub's cache, the host's and `main`'s, as a source that is down
fails the first setup. A push to `main` and a night save them. A release's call and a run by hand,
`main`'s too, only read them. The step program [apt](../../e2e/host/apt/main.go) hands them to apt
and to the host's apt cache, and back for the save.

- A run of the versions the cache holds downloads none, so it proves none of setup's downloads.
- A cached package is trusted by its name and size alone. A damaged one fails `main`'s apt with a
  hash mismatch on each run: delete the `host-apt-` entry in the repository's caches.
- apt's lists stay out of the entry, as apt trusts a list it finds on disk, even a stale one. So a
  503 on a source's index still fails the job.
- A restore that matches no key prints a `::notice::` that names the prefix.

## The Mac

`client` sets up a Mac on GitHub's macOS runner by `ws macos setup --in-place`, as the
[runbook](../../macos/runbook.md) runs it, on the tree in `/opt/ws` with ws's build. Its cases are
`TestCases` of [e2e/client](../../e2e/client), in order. The job builds the test binary and runs
it as the runner's user, from the checkout's root, with a timeout under the job's. Setup's plan
must exit 2 before the first run and 0 after it, and a later run must call no sudo.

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
- `ws macos doctor` must pass after setup, its checks `values` and `agent` included. The runner has
  no tailnet login and no server, so `60-doctor` ([tools_test.go](../../e2e/client/tools_test.go))
  skips `tailnet` and `servers` by a `mise.local.toml` of its own, which its cleanup removes.

## The install job

`install` runs the Go tests of [e2e/install](../../e2e/install), built once as the runner's user.
They run `install.sh` and `ws update` against stubs of releases on loopback, and check the
installer's answers, which a step program writes, against cloud-init's schema
([The install job](release.md#the-install-job)). `client` runs `install.sh` on macOS with the
tree's build (`16-install` in [runner_test.go](../../e2e/client/runner_test.go)).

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
- `client` drops the role `apps` and desktop's wallpaper: no run needs the casks, and the runner
  has no screen. It holds no tailnet, no YubiKey and no Touch ID, and cannot approve Tailscale's
  extension: case 62 reads sudo's file alone. No case tries these.
- The fork cases run no claude and no Rex app: their stand-ins prove no real session.
- `host`'s reviewer guest is `review`, by default, but the host holds no claude token before the
  secrets' step, so no review round runs in its fork cases.

[lint]: https://github.com/zadykian/toolkit/blob/main/docs/lint.md#the-hooks
[vouch]: https://github.com/zadykian/toolkit/blob/main/docs/lint.md#the-vouch-rule
