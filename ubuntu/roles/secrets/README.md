# secrets

The `secrets` role installs fnox, which decrypts ws's secrets on a host, for the task `secrets`. Its
`mise.host.toml` pins fnox, and `github_known_hosts` pins GitHub's key for [the fetch](#the-fetch).
A guest holds no secret of its own: its one unit, `state/secrets-clone-gone`, removes the clone
that its own task once fetched. The secrets sit in a repository of fnox's files
([The repository](#the-repository)). On a host, its units make [the secrets key](#the-secrets-key), the
tmpfs it opens into, and [the credentials](#the-credentials).

## fnox

mise installs fnox 1.50.0 from jdx/fnox's release on GitHub, as `[tools]` pins it, before any unit
of ws. [mise.host.lock](../../host/mise/mise.host.lock) holds the url of the asset for `linux-x64`
and `linux-arm64`, with GitHub's digest of each, which mise checked against the release's
attestations as it wrote the lock. A wrong sum fails the run, and the tree's `locked = true`
refuses a fnox that the lock lacks. `go test` fails where the pin, the lock and the digests that `pins_test.go`
holds disagree.

The pin names mise's `github` backend, `github:jdx/fnox`, which downloads from the lock's url
alone. The registry's name, `fnox`, takes the `packslip` backend, which asks GitHub's API for the
release on each first install, unauthenticated. A runner or a cloud host behind a shared address
meets the API's limit there, and the install fails.

- To bump fnox, change its version in `[tools]`, and the sums in `pins_test.go` to GitHub's
  digests of the new assets. Then write the lock again in a container with git and mise:
  `MISE_ENV=host mise -C ubuntu/host lock --platform linux-x64,linux-arm64`, which writes
  `ubuntu/host/mise/mise.host.lock`. `lock_test.go` holds its header and any entry that both locks
  share equal to the guest's.
- The Mac pins the same version of fnox, as both sides read one repository of secrets.

## The secrets key

A host keeps its guests' secrets by its secrets key, an age X25519 identity.
`ws ubuntu host secrets-key make` makes it once, in memory, and seals it by `systemd-creds` as
`/var/lib/ws/secrets-key/secrets-key.cred`, root's at `0600`, under the name `ws-secrets-key`. The
seal takes `--with-key=host+tpm2` where the host has a TPM and `--with-key=host` where not, never
`auto`. The recipient goes to `/var/lib/ws/secrets-key/secrets-key.pub`, `0644`, for the Mac to read
over ssh, and `--check` fails where either is due.

A secrets key that stands is opened, its identity parsed and discarded, and `secrets-key.pub`
written again where it differs. One that does not open fails the run and stays, as a new identity
would no longer open what the Mac sealed to the old recipient. A TPM turned on, off or cleared, or a
new board, needs [the keys' reset](../../runbook.md#the-keys-reset).

The unit `state/secrets-key` runs `ws ubuntu host secrets-key make` after `state/sshagent-keys`. Then
`service/secrets-key-tmpfs` mounts `/run/ws/secretskey`, a tmpfs of `0700`, `noswap` and 16M, by
`run-ws-secretskey.mount`.

### The credentials

The host's services take its secrets as credentials that `systemd-creds` seals, never as files of
mise's: `mise.secrets.toml` declares their inputs, which the host's task alone loads, under the env
`secrets`. Each is a unit of the kind [credential](../../../engine/core/kind/credential.go), in
`/etc/credstore.encrypted/`, by the key that seals the secrets key:

- `credential/ws-github-app-private-key` seals `WS_GITHUB_APP_PRIVATE_KEY` whole, the GitHub App's PEM
  with its newlines.
- `credential/ws-git-tokens` seals `WS_GIT_TOKENS` whole, its TOML a table per server's URL.

ikeward's `mise.secrets.toml` declares the VPN's profile in the same env, and no unit seals it: ws's
`ikeward install` reads it from the run's env alone ([The profile's inputs](../ikeward/README.md#the-profiles-inputs)).
otelcol's declares claude's endpoint, which its unit writes to `claude.env`, sealed by none.

Its plan opens each and compares, so a second run seals nothing. An empty input removes the
credential, and one that does not open fails the run and stays, naming the keys' reset.

## The task

The task `secrets`, `ubuntu/host/mise-tasks/secrets`, runs a host's bootstrap under ws's secrets.
Its caller is `ws ubuntu host setup`, which runs it after its own steps
([the runbook](../../runbook.md)). A guest has no task: its host keeps its secrets, and serves
them by sockets.

```sh
ws ubuntu host setup --secrets
ws ubuntu host setup --secrets --plan
```

- `--secrets` runs the task, which clones the secrets on its first run. Without it, setup runs the
  task where `/var/lib/ws/secrets` stands, and the bootstrap where it does not.
- The task's arguments go to `mise bootstrap` whole: none is a run, and `--plan` passes
  `plan --detailed-exitcode`. A plan fetches too, as mise needs the values to compare.
- It refuses any user but root, and a run where `mise -E ws,secrets settings get locked` does not
  print `true`, as `MISE_LOCKED=0` makes it, so fnox runs from the lock alone. The tree's
  `mise.toml` sets it.
- It refuses a host without the agent's socket, the deploy key, the secrets key or the tmpfs, which
  setup makes. A secrets key that does not open fails it, naming the keys' reset.
- The profile is the hostname, one DNS label that names no recipient. The task fetches by the
  deploy key that the host's agent serves, and opens `fnox.HOSTNAME.toml` with the shared
  `fnox.toml` by [the secrets key](#the-secrets-key). `systemd-creds decrypt` writes its identity to a file
  of `/run/ws/secretskey`, a tmpfs of `0700` that never swaps, which `FNOX_AGE_KEY_FILE` names and the
  task's exit removes. Then it runs `mise -E ws,secrets bootstrap` under fnox. Each value reaches
  mise as a variable of its name.
- fnox fails closed: `--if-missing error` stops at a value it cannot decrypt, an empty
  `FNOX_CONFIG_DIR` keeps root's config out, and no key but the secrets key takes part.
- It takes `flock` on `/run/ws/secrets.lock` before the fetch, and holds it to its exit, as the
  timer runs it too.
- The bootstrap runs with the caller's umask, and with none of the fetch's settings of git and
  ssh, as fnox passes its environment on. The commands that ws runs start without the inputs
  ([Secret inputs](../frame/README.md#secret-inputs)).
- Its exit is the bootstrap's, and each refusal of its own exits 1. A plan that finds a change
  exits 2, and mise then prints `[secrets] ERROR task failed`, as it does for any task that exits
  other than 0. That line reports the 2, not a failed plan, and no flag of `mise run` or option of
  a task drops it ([The host job](../../../.github/workflows/host.md)).
- A run that exits 0 with no arguments writes its commit to `/var/lib/ws/secrets-key/ran`. With
  `WS_SECRETS_IF_MOVED=1`, the task stops after the fetch where the clone's `HEAD` is that commit.
- `WS_SECRETS_TEST_ROOT`, for the tests alone, stands for `/` in front of the machine's paths. The
  task runs as root with no sudo, and takes the variable as it stands.

A run of the bootstrap without the task loads no `secrets` env, and leaves what that env's inputs
made unchanged.

`service/secrets-fetch` runs it hourly, by `ws-secrets-fetch.timer`, so a value merged without
`ws macos secrets add HOST` lands within the hour. Its service runs
`ws ubuntu host setup --in-place --secrets` with `WS_SECRETS_IF_MOVED=1`, once the clone stands, and
drops a line of a token's shape from the journal as [otelcol](../otelcol/README.md) does. journald
drops a line that matches, so a printed key's body would stay. The run covers it by printing no
value: a plan's diff leaves a secret file's content out, and the task prints its commit alone. In
place, the timer never moves the tree: an edit by hand stays, and `ws update` or a setup by hand
checks a release out. `Persistent=true` runs an hour that the host was off through at its next boot.
The host's setup ends by the line `secrets key: RECIPIENT SHA256:…`, the secrets key's recipient and
its fingerprint, which add shows to compare.

## The fetch

The task clones the repository that `WS_SECRETS_REPO` names, in the root `mise.toml`, into
`/var/lib/ws/secrets`, root's and 700, on `main`. A later run fast-forwards it. The host's deploy
key is the repository's read-only deploy key, titled with the hostname.

- ssh reads nothing of root's own. `-F /dev/null` keeps root's `~/.ssh/config` out, since
  `IdentitiesOnly` still takes a config's keys. `IdentityAgent` names the host's own agent, and
  `BatchMode=yes` asks nothing.
- GitHub's ed25519 key alone proves github.com, as
  [github_known_hosts](github_known_hosts) pins it. `pins_test.go` checks it against GitHub's
  published fingerprint.
- fnox reads every fnox file of the clone, an ignored one too. So the task refuses a clone that
  differs from origin's `main`. That is a link, a change, a file or a commit of its own, another
  branch or origin, or a `main` that origin rewrote. Remove the clone, and the next run clones it
  again.
- A Mac mends three refusals by `ws macos secrets add HOST`: GitHub refuses the deploy key, the
  repository holds no profile of the hostname, or the secrets key opens none of its values.

## The repository

ws keeps no secret of its own. The secrets sit in the private repository that `WS_SECRETS_REPO`
names, in the `[env]` of the root `mise.toml`, as fnox's files, whose values age encrypts. A
server reads it by [the task](#the-task) and [the fetch](#the-fetch) above. The Mac changes it
([The secrets on the Mac](../../../macos/roles/secrets/README.md)).

### The files

- `fnox.toml` holds the values that every server shares. `root = true` keeps fnox from a file
  above the clone, and `if_missing = "error"` fails a run at a value that no key opens. Its
  provider `age`, of type age, encrypts each value to every recipient.
- `fnox.HOSTNAME.toml` is one host's profile, the values of the host and of its guests, which fnox
  reads beside `fnox.toml` under `-P HOSTNAME` alone. Its provider `host`, of type age, encrypts
  to the Nano, the backup and that host's secrets key alone, and each of its values names
  `provider = "host"`. The name
  differs from `age`, as fnox merges providers by name. Under the profile, a second `age` would
  replace the shared one, and a re-encryption would hand the shared values to one server alone.

No provider sets `key_file`, `identity` or `default_identity`, as each would beat the key that the
reader names. The reader names the secrets key that the task gives by `FNOX_AGE_KEY_FILE`,
or the Nano's stub on the Mac.

### The recipients

- `nano`: the YubiKey 5C Nano, by age-plugin-yubikey, with a PIN once a session and a touch each
  time it decrypts.
- `backup`: a plain age key, which opens every value where the Nano is lost. `ws macos
  secrets init` prints it once, and writes it nowhere.
- each host's hostname: its secrets key's recipient, `/var/lib/ws/secrets-key/secrets-key.pub`. The
  repository's read-only deploy key titled with the hostname is the host agent's
  `/var/lib/ws/keys/host/deploy.pub`, a P-256 key with a TPM or without. A guest's SSH host key
  stays under the guest's hostname until its drop.

A secrets key is a recipient of `fnox.toml` and of its own profile alone, so it opens the shared values
and its host's, and no other host's. A host names its own label by its hostname, so the Mac's add
asks before a secrets key takes a label that holds another
([ws macos secrets add](../../../macos/roles/secrets/README.md#ws-macos-secrets-add)).

### The inputs

Each input of a role's `mise.secrets.toml` is a secret of that name
([Secret inputs](../frame/README.md#secret-inputs)). init declares each one in `fnox.toml`, empty,
so that mise finds each input set where a host has no value. An empty input seals nothing, and
removes what a unit made of it. The table lists the roles' but ikeward's and tailscale's, which
[ikeward's page](../ikeward/README.md#the-profiles-inputs) and
[tailscale's](../tailscale/README.md#the-input) list.

| Input | Role | What mise or ws does with it |
| --- | --- | --- |
| `OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT` | [otelcol](../otelcol/README.md#claudes-metrics-elsewhere) | A host's, of `mise.secrets.toml`: its `/etc/otelcol-contrib/claude.env`, which a unit writes |
| `WS_GITHUB_APP_PRIVATE_KEY` | [gitproxy](../gitproxy/README.md#the-apps-token) | A host's, of `mise.secrets.toml`: `credential/ws-github-app-private-key`, the App's key, which the guests' git proxies mint tokens from |
| `WS_GIT_TOKENS` | [git](../git/README.md#git-credentials) | A host's, of `mise.secrets.toml`: `credential/ws-git-tokens`, TOML of each URL's token, the host's git proxy's |

A value of one server goes in its fnox profile, and wins there over the shared empty one, as a
host's inputs of ikeward's do.

### References

One input takes another's value by fnox's `default`, which names it, with no `value` beside it:

```toml
NAME = { default = "${OTHER}" }
```

- fnox decrypts OTHER first and gives NAME its value, an empty one too. A `value` beside the
  `default` wins, even an empty one, so the line holds the `default` in place of the value.
- In `fnox.HOSTNAME.toml`, the line replaces the empty NAME of `fnox.toml` under that profile
  alone, and so gives one server another input's value.
- OTHER is an input as well, never a secret of its own. fnox gives each secret to the run's env,
  and the server's machine hides the inputs alone from a command that is not ws's
  ([Secret inputs](../frame/README.md#secret-inputs)).
- A shared value never refers to a profile's: under any other profile, fnox would fail as it
  loads. A name that no file holds fails the run, one of the env too, and so does a loop.
- A reference goes in by hand, in a clone, on a branch, as a value does. The `values` check lets a
  `default` hold `${NAME}` references alone, as any other text would sit there in the clear.

### From the Mac

Every change lands on `main` by a pull request, from a temporary clone
([How a change lands](../../../macos/roles/secrets/README.md#how-a-change-lands)):

- `ws macos secrets init` starts `fnox.toml` with the Nano and the backup, and declares the
  inputs.
- `ws macos secrets add HOST` makes the host's secrets key a recipient and its agent's key the deploy
  key, then runs `ws ubuntu host setup --secrets` there.
- `ws macos servers remove HOST` takes the hostname's label out of both, and its agent's deploy key
  by the same title.

A value goes in by hand, in a clone, on a branch: `fnox set NAME --provider age` for a shared one,
`fnox -P HOSTNAME set NAME --provider host` for one server's, the value on standard input. The
Mac's runbook gives the steps ([The secrets](../../../macos/runbook.md#the-secrets)).

### The checks

The repository's ruleset on `main` takes signed commits and merge commits alone, and refuses a
force push and a deletion. It requires the checks `values` and `gitleaks` on a branch up to date
with `main`, so a push to `main` fails. `values` fails where a value is not an age ciphertext, or a
`default` holds more than `${NAME}` references. `gitleaks` fails where a file holds a credential.
