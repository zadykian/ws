# The host's cases

The parts of the [host's jobs](README.md#the-host-job) that need more than a line. They are the DNS
token, the fork cases, Docker Hub's limit, the runner's skel, and the caches that a job takes from
GitHub's.

## The DNS token of CI

Caddy gets its certificate from Let's Encrypt's staging for real, so `second` needs the secret
`WS_CI_DNS_TOKEN`. This Cloudflare token is CI's own, with Zone.DNS:Edit and Zone.Zone:Read on the
zone of `WS_DOMAIN`'s default. Whoever reads it can edit every record of the domain. So the
environment `dns` holds it, which `host` and `secrets` name. No pull request reads it, and a run by
hand on a branch that `dns` does not admit fails both before their first step. `forks`,
`fork-moves` and `fork-review` take no token, and leave Caddy off, as the first setup does. An
empty token fails the job at its first step.

- The environment and its rules stand in the repository's settings, by hand. `dns` admits:
  - the branch `main`, for its push and the night's run;
  - the tags `v*`, for a release's call, which passes the secret by name, as a called job gets it
    from its caller alone;
  - the branches `e2e/*`, for a focused run of a failed case ([Use](README.md#use)).
- An integration branch's proof run takes a rule of its own while the branch stands, which goes
  once the branch lands.
- A workflow pushed to an `e2e/*` branch can read the token, as one on an integration branch can.
  Only the repository's writers push a branch, and no pull request reads it.
- Each run of `host` and `secrets` shows in the repository's deployments of `dns`.
- The step program [dnstoken](../../e2e/host/dnstoken/main.go) seals it by the runner's key, and
  no later step reads the secret.
- The first setup runs with no token and must leave Caddy off
  ([caddy_off_test.go](../../e2e/host/caddy_off_test.go)). The second must start it.
- The certificate is a `Check`, though it waits on two services outside the runner, for 5 minutes:
  a warning would hide a host with no site.
- The secrets' step first waits up to 5 minutes for the certificate, as its job runs no Caddy
  case. It then proves that an empty `WS_DNS_TOKEN` fails the run and changes nothing, and sets a
  made-up one, so no case after it may ask for a certificate.

## The try cases

- `main` must not open Azure's metadata service, `169.254.169.254:80`, or its platform address,
  `168.63.129.16:80`. Where the host cannot open one either, the probe proves nothing, and its case
  warns ([egress_test.go](../../e2e/host/egress_test.go)).

## The fork cases

The case "the fork service serves main" of `TestCases` runs the fork groups that `-cases` names,
in the order of `forkGroups` ([forks_test.go](../../e2e/host/forks_test.go)). Each is a scripted
case of its own, named by its number. `forks`, `fork-moves` and `fork-review` run them, each led
by `10-list`, which checks the service and its plan. `fork-moves` builds ws a second time, with
another SHA-256, which `80-idle` installs as the host's ws before a setup, as an update would.

- Each group takes the host as the one before left it, so a case that changes state stops the rest
  where it fails. A probe that only reads fails its case, and the rest go on, unless it ran out of
  its bound.
- `ws-forks.service`'s journal of each failed group prints after the groups.
- Checks 19, 24, 26 and 27 of the real machine's forks run among them, each after the case whose
  state it needs. Each of their cases' names starts with its check's number. Check 27 runs inside
  `80-idle`'s waits, under its values, 26 is `81-pool` and 19 is `95-review`.
- `96-night` upgrades a fork for real, by the night's own run. It stands in `fork-review`, and
  fills that job: a new case goes to another. The upgrade takes longer as Ubuntu's image ages, so
  the case prints its seconds and its packages: search the log for `the night's run took`.
  The fork passes `WS_FORKS` idle meanwhile, so the case shows too that the idle sweep waits for the
  upgrade's end. It warns where the upgrade took under a minute, as no sweep may have met it.
- The review rounds' refusals run in `host`, beside its fork of `review`, as they need the reviewer
  guest.
- Add a group to `forkGroups` after the group whose state it needs, named by the number after that
  group's, and name it in the `-cases` of a job of `e2e.yml`.
- A file that a case leaves in the guest `main` reaches each later case, as each fork clones the
  guest. So a case's cleanup removes what it wrote there.

## The registry cases

[registry_test.go](../../e2e/host/registry_test.go) and
[registry_wipe_test.go](../../e2e/host/registry_wipe_test.go) run in `host`, after its fork of
`review`, for the registry mirrors and the wipe of their dataset. The wipe's cases come last, as
they empty the mirrors' mount and no later case reads it.

## The Docker volume case

[docker_volume_test.go](../../e2e/host/docker_volume_test.go) checks `main`'s Docker volume, once
`TestCases` finds `main` running. It proves two facts that no source settles: containerd's
overlay on a ZFS volume in an unprivileged guest, and the volume's IDs with no `security.shifted`.

## Docker Hub's limit

Docker Hub limits the anonymous pulls of an address, and a runner may get one that others have used
up. The first setup then fails as it pulls SigNoz's images (#2664). So the runner's Docker takes
each image from Google's mirror of Hub, `mirror.gcr.io`, by its digest, and from Hub where the
mirror fails ([runner_test.go](../../e2e/host/runner_test.go)).

- A real host pulls from Hub alone, so no job proves its pull where the mirror serves.
- The guests pull through the host's own mirrors, which ask Hub. So the limit can still fail a case
  that pulls in a guest.

## The runner's skel

The runner's image puts rustup's, cargo's and nvm's trees in `/etc/skel`. useradd would copy them
into each home that a package makes, as caddy's postinst does for `/var/lib/caddy`.
[prepare-host](../actions/prepare-host/action.yml) removes each entry of `/etc/skel` that no
package owns before the first setup, and prints its size before and after. The setup then makes
caddy's home as a real host's, and the token's scan of `/var/lib/caddy` reads that home.

## The apt cache

Each job of the host takes apt's packages from GitHub's cache, the host's and `main`'s, as a source
that is down fails the first setup. `host` alone saves them, on a push to `main` and at night. A
release's call and a run by hand, `main`'s too, only read them. The step program
[apt](../../e2e/host/apt/main.go) hands them to apt and to the host's apt cache, and back for the
save.

- A run of the versions the cache holds downloads none, so it proves none of setup's downloads.
- A cached package is trusted by its name and size alone. A damaged one fails `main`'s apt with a
  hash mismatch on each run: delete the `host-apt-` entry in the repository's caches.
- apt's lists stay out of the entry, as apt trusts a list it finds on disk, even a stale one. So a
  503 on a source's index still fails the job.
- A restore that matches no key prints a `::notice::` that names the prefix.

Go's caches of Caddy's build come back the same way, by the step program
[gocache](../../e2e/host/gocache/main.go), into `/var/cache/ws/caddy-build`
([caddy](../../ubuntu/roles/caddy/README.md#the-build)). So do root's own, `/root/go/pkg/mod` and
`/root/.cache/go-build`, where mise builds the host's `go:` tools, gopls and xcaddy. `host` alone
saves each, where a build added a file. The checksum database's files stay out of the entries'
keys, as they grow with the database alone.

- mise still runs `go install` of each tool, as a real host's second build does. Its installs
  stay out, as the setup would skip a tool it finds installed.
- Root's entry holds Go's defaults, as ws sets no `GOMODCACHE` or `GOCACHE` for mise. Where
  root has neither directory, the step program saves none, and prints a notice.

Go's caches of prepare-host's own builds, ws's and the tests', come back into the checkout's
`.cache`, where `.tools/build` keeps them, after the tree's copy to `/opt/ws`. Their key hashes
`go.sum` and Go's pin in `internal/devtools/tools.toml`, so `host` saves them on `main` only where
one of the two moved. A build then compiles ws's own packages that moved since that save.

- A restore by the prefix brings an older entry back, and its old modules stay in the next save.
  Go trims the build cache's unused entries, but never the module cache's: delete the
  `host-build-go-` entries to start over.
