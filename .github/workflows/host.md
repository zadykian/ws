# The host job

CI sets up the scenario closest to a host installed from Ubuntu Server 26.04.1's image, with one
guest under it. The job `host` runs on GitHub's `ubuntu-26.04` runner, which boots, as root with
the defaults. Its first run makes the guest `ci` and sets it up by the tree's build, so one job
checks both sides ([Incus](../../ubuntu/roles/incus/README.md)).

## The runner

The runner's image may hold a package that ws forgot to install. A host from Ubuntu's image lacks
it, so the trial on that image finds it. The job sets the runner up as it would a host that root
alone logs in to: root's `authorized_keys` holds a key, which `WS_SECURITY_MAC_KEY_FINGERPRINT`
names, and no user is made. The runner's own Docker is purged first, as ws installs its own. Its apt
source goes too, as apt refuses a repository that two sources name with different keys, and mise
adds its own. So do the plugins that the image put in Docker's directory past dpkg, which would keep
it and warn. The image's source of the git-core PPA goes too, as ws adds the PPA with its own key.
Then apt's lists are fetched anew. apt's daily timers lose the stamps of their runs at the image's
build, as a new machine's have none before their first start. With them, systemd takes a run as
missed at the boot. Each of the bootstrap's reloads draws the run's random delay again, and one soon
falls in the past: an upgrade then holds dpkg's lock under the bootstrap.

The runner's `/etc/ws/values.yml` sets a zram device of 64 MiB, which base makes and swaps to in
place of waagent's swap file. Incus's pool is a sparse file of 48 GiB on a loop device, which
`WS_INCUS_POOL_SOURCE` names, as the runner has no spare partition. It sets `WS_SLOT` 2 and declares
`ci`, with 4 CPUs, 6 GiB of memory, 24 GiB of disk and 8 GiB of Docker's volume. `ci`'s own values
are a bare `---`. The cases are [host-checks.sh](../host-checks.sh) on the host, then
[guest-checks.sh](../guest-checks.sh) in `ci` by `incus exec`, and
[secrets-key-checks.sh](../secrets-key-checks.sh) on the host. Last,
[rex-restart-checks.sh](../rex-restart-checks.sh) restarts `ci`: Rex must list its session again.

CI builds ws from the tree, never from a release. The tree goes in `/opt/ws`, root's alone, and
[`.tools/install-build`](../../.tools/install-build) installs the build as `/usr/local/bin/ws`, the
ws that runs ([ws at a fixed path](../../ubuntu/roles/frame/README.md#ws-at-a-fixed-path)). GitHub's
runner keeps a default ACL on `/opt` that lets anyone write what lands there, so the job drops it
first. Its image lets others write `/opt` and `/usr/share` too, where mise would refuse
[the plugin](../../ubuntu/roles/frame/README.md#the-plugin), so the cases make both root's alone.
As on a new machine, the build's `ws ubuntu host setup --in-place` installs the pinned mise and
runs the bootstrap on the tree in place ([bootstrap.sh](../bootstrap.sh)). The tree's
`locked = true` has mise install each tool as the lock holds it. The build names no release, so
`ci` takes the host's tree with ws, mise and its values, and its setup runs in place
([A guest's setup](../../ubuntu/roles/incus/README.md)).

## The runs

Setup's `--plan` must exit 2 before the first run and 0 after it. The host's plan holds `ci`'s, so
0 holds for both. Setup runs twice, then `ws ubuntu host guests setup ci` runs `ci`'s setup again
by force, and the plan must exit 0 after each. Before the forced run, 7 `cleanupPeriodDays` and no
`theme` in `ci`'s claude settings make it exit 2. Neither run nor plan may print a warning, whatever
its exit code ([The warnings check](README.md#the-warnings-check)). No apt command of the first run
may wait for dpkg's lock, and neither of apt's daily services may run. The log shows the timers and
their stamps before it and after it, and systemd's reloads, so that a failure shows what started
the upgrade. A failure prints the system daemon's log, on the host and in `ci`. It prints `ci`'s
first boot too, by [host-failure.sh](../host-failure.sh): cloud-init's state and log, what `ci`
reaches, its NIC's ACLs, and Incus's and ufw's rules. Last comes what `ci`'s own plan holds due.

apt's packages come from GitHub's cache, as a source that is down fails the first setup.
Launchpad's 503s did so four times on 2026-11-23 (#1511). The cache holds the host's packages, and
the store of the host's apt cache, which holds `ci`'s: `ci`'s apt fetches through it.

- Each run gives apt the newest save before the cases, a release's call too. A push to `main`
  saves the packages after the cases, and a pull request saves none. So only a writer of ws
  writes the cache.
- The save runs where the cases failed, as a failure in `ci`'s apt comes after the host's own
  downloads. It saves nothing where the cases never ran or apt holds no package, and nothing where
  the packages are the restored ones. One `host-apt-` entry holds them, in two parts: `archives/`,
  the host's `/var/cache/apt/archives`, and `store/`, `/var/cache/apt-cacher-ng`. The key hashes
  the `.deb` files' paths and sizes, so a change of acng's indexes alone saves none. The expiry
  runs first and drops what no index names.
- A restore makes acng's user first, as a store restored as root stays root's after the install.
  An old flat entry gives nothing once, and the next push to `main` saves the new form.
- A restore that matches no key prints a `::notice::` that names the prefix, so a rename that
  empties the cache shows in the run's summary.
- A cached package is trusted by its name and size alone. apt 2.6.1 gave dpkg one with a byte
  changed, and 26.04's apt is untried. So are the store's files. A damaged one fails `ci`'s apt
  with a hash mismatch on each run, as the key keeps its paths and sizes, until the entry goes.
- apt's lists stay out, as apt trusts a list on disk. A 503 on a source's index fails the job.
- A run of the versions the cache holds downloads none, so it proves none of setup's downloads.

## The host's cases

The runner has no fans' board, so `ws-fans`, its config and driver must be absent. apport must be
masked, and a crash must leave no core, on the host and `ci`. zram must be the one swap. ufw must be
on, with incoming denied, outgoing allowed, SSH and Tailscale's UDP port in, and Docker's rules for
its resolver and the collector. apt must reboot the host after an upgrade that asks for it. sshd
must take keys alone, with no command and no CA of keys for root. A second key of root's must fail
the plan at the lockout guard, as the values name the first by its fingerprint. A container must
resolve a name by the bridge and send OTLP to the collector ([otlp-checks.sh](../otlp-checks.sh)).
avahi ([avahi-checks.sh](../avahi-checks.sh)) must run on 5353 and join mDNS's group on the uplink,
not the bridge, past ufw. It checks the pool, bridge, ACLs, profile, image and table of sources. Its
`ws_guest_out` ([The guests](../../ubuntu/roles/ikeward/README.md#the-guests)) ends in the drop out
`ikeward0`. With no VPN profile or tailnet, `ikeward` does nothing and `tailscaled` is logged out.

Once `ci`'s cloud-init is done, [egress-checks.sh](../egress-checks.sh) tries what it reaches, and
[slot-checks.sh](../slot-checks.sh) its address in slot 2. `ci` opens `github.com` on 22 and 443,
but not the host's own address on 22. A drop proves nothing where nothing listens, so each probe
that must fail has an open one ([The bridge](../../ubuntu/roles/incus/README.md#the-bridge)).

`ci` runs, with its NIC's port, its addresses in the table of sources and a quota of 24 GiB reserved
in the pool. It has no `/dev/incus`, and its cloud-init is done. It holds the first id, 900001, as
which its proxy to the host's collector runs, and an empty OTLP export from it reaches that
collector through its socket. Within two minutes, SigNoz holds a metric under `ci`'s name, which the
host's collector keeps ([The guests' data](../../ubuntu/roles/otelcol/README.md#the-guests-data)). A
span and logs go to the OTLP/HTTP port of `ci`'s collector and of the host's, and journal lines go
by `logger` and `systemd-cat` on both. Each holds a made-up GitHub token: a personal one, a user's,
or a refresh token of 76 characters. Each reaches the host's ClickHouse with `****` in its place: in
a body, a list attribute and a journal line beside a colour's escape. No body or attribute there
holds a token ([redaction-checks.sh](../redaction-checks.sh),
[The tokens' shapes](../../ubuntu/roles/otelcol/README.md#the-tokens-shapes)). The logs name the
host as their source, and `ci`'s read `ws.source=guest` there. The host's journal runs
[journal-checks.sh](../journal-checks.sh) for its collector too. `ci`'s
`/etc/ws/values.yml` holds the bytes of the host's `/etc/ws/guests/ci/values.yml`. Its directory of
sockets on the host is `0710`, with that id as its group. The guests unit sets a changed mode back,
and a socket in it admits that id and refuses another. The image made `ci`'s directory of
handles, `/var/lib/ws/handles`, and `ws ubuntu host guests list` shows it running.

The trim of SigNoz's telemetry ([signoz-trim-checks.sh](../signoz-trim-checks.sh)) inserts a log
three days old. `ws ubuntu host signoz trim --mark-bytes 1` then drops every past day and keeps
today's. It fails, as today's data alone passes one byte
([The trim](../../ubuntu/roles/signoz/README.md#the-trim)).

ClickHouse's volume ([signoz-volume-checks.sh](../signoz-volume-checks.sh)) is an ext4 on a loop
device, which ClickHouse's container binds, and `data` is `101:101`. The image holds every block of
its size, and ClickHouse's disk keeps 256 MiB free. The job's values give it 2 GiB. Raised to 3 GiB,
the volume grows under a running ClickHouse, and a lower size is refused with the runbook named.
With a filler that leaves 128 MiB, an insert fails with `NOT_ENOUGH_SPACE`, the root's free space
stays, and a drop of a partition succeeds. The trim's timer is stopped for that case and started
after it ([SigNoz's volume](../../ubuntu/runbook.md#signozs-volume)). The log prints `df -h /` once.

The runner has no TPM, so the run says `guard/sshagent-lockout` is off, and each key under
`/var/lib/ws/keys` is a `.cred`, `0600`, sealed by the host's key. No file there holds a private key
in the clear. `ssh-add -L` on the host's agent's socket gives `host/deploy.pub`, and on `ci`'s
`guests/ci/sign.pub`. `ssh-add -D` on `ci`'s fails, and its key stays. `ci`'s holds 64 MiB, no swap
and 20 journal lines a burst ([sshagent](../../ubuntu/roles/sshagent/README.md)). `ssh-tpm-agent` and
`tpm2-tools` are installed.
`ci`'s device `ssh-agent` connects to its directory's `agent.sock` as its id, and `ssh-add -L` in `ci`
on `/var/lib/ws/handles/ssh-agent.sock` gives the same `.pub`, which `ci`'s `/root/.ssh/ws-sign.pub`
holds too ([The link to the agent](../../ubuntu/roles/incus/handles.md#the-link-to-the-agent)).
`ci`'s devices `git-proxy-gh` and `git-proxy-git` connect to its directory's `git-proxy-gh.sock` and
`git-proxy-git.sock` as its id.
gh's listens at `/var/lib/ws/handles/git-proxy-gh.sock`, root's at 0600, and git's on `127.0.0.1:14380`
([The links to the git proxy](../../ubuntu/roles/incus/handles.md#the-links-to-the-git-proxy)).
[apt-cache-checks.sh](../apt-cache-checks.sh) checks the host's apt cache
([aptcache](../../ubuntu/roles/aptcache/README.md)). acng listens on `127.0.0.1:3142` alone. The
host's probe, run as `_apt`, names the cache for its first backend and prints `DIRECT` for
`deb.debian.org`. The expiry page gets 401. `ci`'s device `apt-cache` and its socket
`ws-apt-cache@ci.socket` hold, the socket root's at 0666. acng's log holds a request from
`127.0.0.1` for lazygit's `.deb`, a guest's package alone. So `ci`'s packages came through it.

## The guest's cases

The guest's cases need no setup of their own: the push gave `ci` its tree, root's, and its values,
and the seed gave root the account's keys. A namespace holds a second network, `10.250.0.2`, which
the cases reach published ports from. apt's daily services must not have run. After the runs, with
no reboot, Docker's FORWARD policy must accept and forwarding be on. As `ci`'s start may set no
drop, the case sets drop itself: the plan must then be due, and a setup must set accept
([The forward policy](../../ubuntu/roles/docker/README.md#the-forward-policy)). The miserc must name
the env `guest` alone, and `/opt/signoz` and `tailscale0` must be absent: a guest runs neither.
`WS_SELF_CONTAINED` in the values must fail the setup's plan, naming the key, and the file
goes back ([The machine's env](../../ubuntu/roles/frame/README.md#the-machines-env)). Git must be
2.54 or above, with the PPA's version, so the setup moved the image's git up
([base](../../ubuntu/roles/base/README.md#git)). `dotnet` must list the SDKs 10.0.404 and 11.0.100
alone, and roslyn-language-server must find .NET with no `DOTNET_ROOT`
([dotnet-checks.sh](../dotnet-checks.sh), [The .NET SDKs](../../ubuntu/roles/devtools/README.md#the-net-sdks)).

With the frame's line of `file/ws-values` dropped, the plan must exit 1
([guest-plan.sh](../guest-plan.sh)): the check against a silent skip holds. A plan from `/opt/ws`,
which loads no role, must exit 1 too, and name the run directory. A plan with a bad value in the
values file must exit 1 and name its key, and the file goes back
([The check of the values](../../ubuntu/roles/frame/README.md#the-check-of-the-values)). The values
file is root's at 600, and the host compares its bytes
([The values file](../../ubuntu/roles/frame/README.md#the-values-file)). A run with no file is
`values_file_test.go`'s. Fresh's checks run on the config it loaded. Root's empty commit must sign
and verify, and hold one `Co-authored-by` trailer, which
[git's hook](../../ubuntu/roles/git/README.md#the-co-author-trailer) adds. The guest holds no
`/root/.ssh/ws-sign`, git's `gpg.ssh.program` is `/etc/ws/agent-ssh-keygen`, and a commit by
`env -i HOME=/root git commit -S` signs and verifies through the host's agent
([Signing](../../ubuntu/roles/git/README.md#signing)). `ws ubuntu ssh list` must exit 0 and show the
key `ws-sign`, whose store is `host` ([The SSH keys](../../ubuntu/runbook.md#the-ssh-keys)). gh's
`hosts.yml` holds the placeholder `ws-git-proxy` alone, and its `http_unix_socket` names the git
proxy's socket ([gh](../../ubuntu/roles/devtools/README.md#gh)). git leads GitHub's HTTPS and ssh
URLs to `127.0.0.1:14380`, and holds no credential program. With no NVIDIA GPU, `nvidia` checks its
names alone. `rex` must be Superlogical's, by ws's pin, and run, its skill and hook current, the
hook quiet outside a pane, and ws's module loaded. claude's settings pass
[claude-settings-checks.sh](../claude-settings-checks.sh) with the developer set and `nproc`: each
rule, every choice, the days and both caps on agents. claude lists the toolkit and its plugins on.

Docker must pull the image, as a run of an image it lacks warns, and run a container that reaches
the internet. A guest holds no filter, so the cases hold no table. Then:

- A container's empty OTLP/gRPC export to the bridge address, port 4317, gets the collector's
  answer. One to port 4318 is refused ([otlp-checks.sh](../otlp-checks.sh),
  [Docker's containers](../../ubuntu/roles/otelcol/README.md#dockers-containers)).
- A port published with no address answers on loopback, and not on the address of another network.
  A guest holds no filter, so they go on loopback
  ([Published ports](../../ubuntu/roles/docker/README.md#published-ports)).
- Root reaches a container's address and a port published on loopback.
- [kept-text-checks.sh](../kept-text-checks.sh) holds the cases for the places that keep text. An interactive
  bash, through root's `~/.bashrc`, keeps a line with a made-up GitHub token out of its history
  file, and the line after it in ([The history](../../ubuntu/roles/shell/README.md#the-history)).
  `ws-claude-history.timer` is active, and its service runs ([What claude keeps](../../ubuntu/roles/claude/README.md#what-claude-keeps)).
  [journal-checks.sh](../journal-checks.sh) then runs there for the collector, as on the host. The
  last `ForwardToSyslog=` of `systemd-analyze cat-config systemd/journald.conf` is `no`, and a line
  that `logger` sends stays out of `/var/log/syslog`
  ([The journal](../../ubuntu/roles/base/README.md#the-journal)). `systemctl show` lists each of
  the five shapes in the unit's `LogFilterPatterns=`
  ([The tokens' shapes](../../ubuntu/roles/otelcol/README.md#the-tokens-shapes)).
- A link at `~/.bashrc` is refused, by `ws unit write --dry-run` of the shell's line
  ([Shell](../../ubuntu/roles/shell/README.md)).
- `ci`'s probe names the cache for Ubuntu's archive. Through it `InRelease` gets 200 as the
  control, `deb.debian.org` and the host's bridge get 403, a CONNECT is refused, and the expiry
  page gets 401 ([What it serves](../../ubuntu/roles/aptcache/README.md#what-it-serves)).

## The secrets key

Then [the secrets key](../../ubuntu/roles/secrets/README.md#the-secrets-key) on the host, by
[secrets-key-checks.sh](../secrets-key-checks.sh). The runner has no TPM, so the host's key seals
it. A bare repository on disk stands in for GitHub's, as `WS_SECRETS_REPO` in the host's
`/opt/ws/mise.local.toml` names it, which the case removes at its end. The seed's recipient is the
host's `secrets-key.pub`. Its profile holds `WS_GITHUB_APP_PRIVATE_KEY`, a PKCS#1 key that
`openssl genrsa` makes, with its newlines, `WS_GIT_TOKENS`, a token for a `.invalid` server, and
`OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT`, of a `.invalid` host, each masked.
`ws ubuntu host setup --in-place --secrets` runs under the secrets key, and its last line is the
secrets key's recipient and its fingerprint. `systemd-creds decrypt` of each credential gives its
value back, the key's newlines too, root's at 600, and the host holds no
`/etc/ws/git-tokens.toml`. The host's `claude.env`, root's at 600, sets the endpoint, and its
config's `metrics/claude` takes `otlp` and `otlp/guests`. `ci` holds no `claude.env` and its config
no `otlp_grpc/claude` ([claude's metrics
elsewhere](../../ubuntu/roles/otelcol/README.md#claudes-metrics-elsewhere)). The plan exits 0, and a
second run keeps the secrets key and the credentials byte for byte. So does a run without
`--secrets`, which runs the task as the clone stands, and its plan exits 0. The timer is on, and a
run with `WS_SECRETS_IF_MOVED=1` stops where nothing moved. So does `ws-secrets-fetch.service`
started by systemd, whose `ExecStart=` runs `ws ubuntu host setup --in-place --secrets` by the job's
build, and journald drops its lines with a token's shape
([journal-checks.sh](../journal-checks.sh)). A credential with a byte changed fails the run, names
the keys' reset, and keeps the case's bytes. The case then puts the first back, and a run runs.

[git-proxy-checks.sh](../git-proxy-checks.sh) then tries `ci`'s
[git proxy](../../ubuntu/roles/gitproxy/README.md). Its socket is root's at 0666, `ci`'s id reaches
it and another id does not. Its service denies loopback and the private ranges, with their NAT64
forms and 6to4. It allows `127.0.0.53`, and loads `ws-github-app-private-key` but not `ws-git-tokens`.
`Host: 127.0.0.1` and a Host off the list get 403, and a `/KEY/` on git's loopback 404.
`git-servers.toml` names the `.invalid` server, root's at 0644. GitHub refuses the made-up key's
JWT, so a host that takes the token gets 502 on both sockets, and `raw.githubusercontent.com`, which
takes none, answers 200 for ws's `README.md`. In `ci`, curl over `git-proxy-gh.sock` gets that 200.
`gh api` ([gh](../../ubuntu/roles/devtools/README.md#gh)) and `git ls-remote`
([Git credentials](../../ubuntu/roles/git/README.md#git-credentials)) get the 502. The journal holds
a line a call, and no value. No output of the task's holds a value, the endpoint included, and no
file under `/etc`, `/root`, `/var/lib/ws` or `/opt` holds a token. The scan reads the files whose
ctime is since the case's start, binary ones too, as no copy is older than its value. The image's
own tools under `/opt` are older, so it skips them. It skips a file of 1 GiB or more too, as
`grep -a` reads ClickHouse's image as one line, and prints its name. A find or a grep that fails
fails the case, but for a file that is gone between them.
`ci` holds none either. [scan.sh](../../ubuntu/checks/scan.sh) seeks each value, and the endpoint,
in `ci`'s files changed since the case's start, its processes' environments and command lines, and
its journal since then. A ws that copied a token into `ci`, by a file, a variable of a process or a
log line, fails the case, which names the place. The scan plants a mark in a file, its grep's
environment and a journal line, which shows that each reader sees a value. `ci`'s config holds
none. The timer's start by the release's ws needs a release: a real host shows it.

## The secrets task

[secrets-checks.sh](../secrets-checks.sh) follows on the seed of the secrets key's cases, on the
host ([The task](../../ubuntu/roles/secrets/README.md#the-task)). The clone is root's 700. A plan
through the task then fetches a new value of git's tokens. It exits 2 and keeps the credential, and
mise's line of a failed task ends it, outside the warnings check. A run seals the new value, and
its plan exits 0. A run with `MISE_LOCKED=0`, where mise's setting locked prints `false`, is
refused and names `ws ubuntu host setup --secrets`. A file of the clone's own, a profile that the
secrets key can't open and a missing profile are refused too, and the credential keeps its bytes.
The last two name `ws macos secrets add HOST`. A run follows them, and its plan exits 0. The leak
checks of the secrets key's cases then cover these values too. Only GitHub proves the fetch from
github.com by a deploy key, against the key that ws pins.

A guest runs no task ([guest-secrets-checks.sh](../guest-secrets-checks.sh), in `ci` from
guest-checks.sh). `ws ubuntu guest setup --secrets` exits 2 as an unknown flag. The case plants
the files of old, which a guest's own task or an older run left. They are a clone in
`/var/lib/ws/secrets`, `/etc/ws/git-tokens.toml`, `/etc/ws/env`, `/etc/ws/gh-token` and
`/etc/otelcol-contrib/claude.env` under ws's header, and a `hosts.yml` of gh's with a token of
old. The plan is then due, and the run removes each and writes gh's
[placeholder](../../ubuntu/roles/devtools/README.md#gh) over the token. Root's git holds no
[credential program](../../ubuntu/roles/git/README.md#git-credentials), and the plan exits 0. A
tokens' file by hand stops the run, which names it and keeps it. Once it goes, the plan exits 0.

## What counts

The job fails a pull request, and `release.yml`'s call too: the build, each run of the setup, each
plan and each `must` case count. A mirror's 503 fails the job as well, on the host or in `ci`, and
the run is rerun. A `try` case of [case-checks.sh](../case-checks.sh) prints a warning where it
fails, and the job goes on. A case stays a try only where it waits on a service outside the runner.
No step of the job is a try, as its cases share the script's state.

### The try cases

A part that adds a try case lists it here, with the service that it waits on.

- `ci` must not open Azure's metadata service, `169.254.169.254:80`, or its platform address,
  `168.63.129.16:80`. Where the host cannot open one either, the probe proves nothing, and
  its case warns ([egress-checks.sh](../egress-checks.sh)).

The runner has Azure's routes, so only CI proves them. `.github/actionlint.yaml` names the label
`ubuntu-26.04`, as actionlint 1.7.12 doesn't know it yet. It goes once a release lists the label.
