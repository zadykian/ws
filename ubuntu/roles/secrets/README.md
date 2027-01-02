# secrets

The `secrets` role gives a host the secrets that its services and its guests' need, from a private
repository of fnox's files that age encrypts. The host fetches them, opens them by the fleet key,
and seals each as a credential for the service that takes it. A guest holds no secret: its host keeps
them and serves them by sockets.

## Use

### The task

Run the host's bootstrap under the secrets:

```sh
ws ubuntu host setup --secrets
ws ubuntu host setup --secrets --plan
```

- `--secrets` runs the task `secrets`, which clones the secrets on its first run. Without it, setup
  runs the task where the clone stands, and the bare bootstrap where it does not. Where the host's
  deploy key or its `.pub` is missing, the bare bootstrap runs first, as the task refuses to run
  without them. Its plan is then the bare bootstrap's alone.
- A timer runs the task hourly, once `ws macos servers enroll` has sealed the fleet key, so a value
  merged lands within the hour. It stops after the fetch where no secret moved since a full run that
  passed, and runs a failed bootstrap again. It runs on the tree in place, and fetches no
  release. It [asks for no work](../../work/README.md#a-new-ws).
- While GitHub is down, a run by hand and its plan go on with the clone in place, as the run may mend
  the host's own network. A line gives the date of the clone's last commit. The timer's run, enroll's
  and a first clone fail there, and the timer tries again each hour.
- The task refuses a run where a required input has no value, before it changes anything but the
  clone. It names the input, and the page of its value
  ([Secret inputs](../frame/README.md#secret-inputs)).
- An input that `fnox.toml` lacks counts as empty, in the timer's run too, and a line names it. So a
  release that adds an optional input runs before the Mac declares it.
- The task runs its commands under the declared inputs alone, from a file that ws checked
  ([The fetch](#the-fetch)). It names each other secret on a line, and hands its value to no command.
- A full run that passes lists the empty inputs that leave a part of the host off, in
  `/var/lib/ws/secrets-key/empty-inputs`. Each stands with its part, and no value. An empty
  `WS_VPN_PASSWORD` leaves nothing off, so the list has no line for it. `ws macos servers enroll`
  reads the list ([ws macos servers
  enroll](../../../macos/roles/secrets/README.md#ws-macos-servers-enroll)). A plan, a failed run and
  a timer's run that finds nothing moved keep the list of the last full run. The VPN's inputs are in
  it only where the host's `WS_VPN_ENABLED` is true.
- Before the bootstrap, the task runs `ws ubuntu host ikeward values` under the same values, as
  the bootstrap's templates read the file that it writes
  ([The VPN's values](../ikeward/README.md#the-vpns-values)). A plan writes nothing, and exits 2
  where the file would change.
- The task's exit is the bootstrap's, and each refusal of its own exits 1. A plan that finds a
  change exits 2, and mise prints `[secrets] ERROR task failed` for it, as for any task that exits
  other than 0 ([The host job](../../../.github/workflows/README.md#the-host-job)).
- The host's setup ends by the line `the host is set up`.

A run of the bootstrap without the task loads none of the secrets, and leaves what they made
unchanged.

### The repository

ws keeps no secret of its own. The secrets sit in the private repository that `WS_SECRETS_REPO`
names, and the Mac changes it ([The secrets on the Mac](../../../macos/roles/secrets/README.md)).

#### The files

- `fnox.toml` holds every value, and a host reads no other file there. Its provider `age` encrypts
  each to the Nano, the backup and the fleet key. `root = true` keeps fnox from a file above the
  clone, and `if_missing = "error"` fails a run at a value that no key opens.
- No value there is one host's alone. A plain value of one host goes in its `/etc/ws/values.yml`. A
  secret one takes an input of its own, which its role picks by a value of the host's.
- The provider is of `type = "age"` with its table of recipients alone. A `key_file`, an `identity`
  or a `default_identity` would beat the key that the reader names. A host refuses any other key
  ([The fetch](#the-fetch)).

#### The recipients

- `nano`: the YubiKey 5C Nano, by age-plugin-yubikey, with a PIN once a session and a touch each
  time it decrypts.
- `backup`: a plain age key, which opens every value where the Nano is lost. `ws macos secrets init`
  prints it once, and writes it nowhere.
- `fleet`: the fleet key, which every enrolled host holds. So each of them opens every secret of
  `fnox.toml`, also one that only another host uses.

#### The inputs

Each input of a role's `mise.secrets.toml` is a secret of that name
([Secret inputs](../frame/README.md#secret-inputs)). `ws macos secrets init` declares each one in
`fnox.toml`, empty. The roles' pages say what each input holds:

| Input | Role |
| --- | --- |
| `OTEL_CLAUDE_EXPORTER_OTLP_ENDPOINT` | [otelcol](../otelcol/README.md#claudes-metrics-elsewhere) |
| `WS_GITHUB_APP_PRIVATE_KEY` | [gitproxy](../gitproxy/README.md#the-apps-token) |
| `WS_GITHUB_REVIEW_APP_PRIVATE_KEY` | [gitproxy](../gitproxy/README.md#the-reviewers-token) |
| `WS_GIT_TOKENS` | [git](../git/README.md#git-credentials) |
| `WS_REVIEW_CLAUDE_TOKEN` | [fork](../fork/README.md#the-claude-token) |
| `WS_VPN_SSWAN`, `WS_VPN_PASSWORD` | [ikeward](../ikeward/README.md#the-profiles-inputs) |
| `WS_VPN_DNS`, `WS_VPN_DOMAINS`, `WS_VPN_FLOORS` | [ikeward](../ikeward/README.md#the-vpns-values) |
| `WS_TAILSCALE_AUTHKEY` | [tailscale](../tailscale/README.md#the-input) |
| `WS_DNS_TOKEN`, which every host needs | [caddy](../caddy/README.md#the-token) |
| `WS_TELEGRAM_TOKEN`, `WS_TELEGRAM_CHAT` | [notify](../notify/README.md#the-inputs) |

#### References

One input takes another's value by fnox's `default`, with no `value` beside it, as a `value` would
win even empty:

```toml
NAME = { default = "${OTHER}" }
```

- OTHER is an input too, never a secret of its own, as the run hides the inputs alone from a
  command that is not ws's. A host refuses a file whose input refers to any other name.
- A host refuses a reference to a name that the file lacks, and a loop.
- `fnox set` by hand over a reference keeps its `default` beside the new value. A host refuses the
  pair, as fnox falls back to the `default` where the value does not open, though the check `values`
  passes it. So take the `default` out after it. `ws macos secrets set` leaves none.

#### Changes

Every change lands on `main` by a pull request, from a clone
([How a change lands](../../../macos/roles/secrets/README.md#how-a-change-lands)):

- `ws macos secrets init` starts `fnox.toml` with the Nano, the backup and the fleet key, whose
  identity `fleet.age` holds sealed to the first two. It declares the inputs.
- `ws macos servers enroll` registers a host's own key as its deploy key, which changes nothing in
  the repository.
- `ws macos servers remove HOST` gives the fleet a new key, and deletes the host's deploy key.
- `ws macos secrets set NAME...` gives inputs their values.
- A reference goes in by hand, and so does an empty value that turns an input off
  ([A change by hand](../../../macos/runbook.md#a-change-by-hand)).

The repository's ruleset on `main` takes signed merge commits alone, and requires the checks
`values` and `gitleaks`. `values` fails where a value is not an age ciphertext, or a `default` holds
more than `${NAME}` references.

### fnox

`ReadInputs` in [inputs.go](inputs.go) lists the files that fnox loads. On a bump, compare the list
with `all_config_filenames` in fnox's `crates/fnox-core/src/config.rs`.

The role's `mise.toml` links [`tools.toml`](../../../internal/fnox/tools.toml), the one pin of
fnox, which the Mac's role links too, as both sides read one repository. `make pins` bumps it with
each side's lock ([The pins](../../../.tools/README.md#the-pins)). To bump it by hand:

1. Change its version in `tools.toml`.
2. Write the locks again, in a container with git and mise:
   `MISE_ENV=guest MISE_LOCKED=0 mise -C ubuntu/guest lock --platform linux-x64,linux-arm64`,
   `MISE_ENV=host MISE_LOCKED=0 mise -C ubuntu/host lock --platform linux-x64,linux-arm64` and
   `MISE_ENV=macos MISE_LOCKED=0 mise -C macos lock --platform macos-arm64`.

## Limits

- The task runs as root alone, with fnox from the lock alone. It refuses a host without the
  deploy key, which setup makes. It refuses one without the fleet key too, which
  `ws macos servers enroll` sends.
- A run by hand goes on after any failure of the fetch but a refused deploy key or a `main` that
  origin rewrote. So it may apply a value that `main` has since changed. git's error and the date of
  the clone say so, and the timer runs the newer commit once the fetch works.
- fnox fails closed: a value that it cannot decrypt stops the run. No key but the fleet key takes
  part, and it sits in a file of the tmpfs for the run alone.
- `ws macos servers enroll` mends a deploy key that GitHub refuses, and a fleet key that is
  missing, does not open, or opens no shared value. A deploy key that does not open takes
  [the keys' reset](../../runbook.md#the-keys-reset).
- Whoever merges into the repository still sets the inputs' values on every host. A commit there
  sets no other variable of a command, and runs no command of its own.
- An optional input whose line `fnox.toml` loses, or whose name a release changes, counts as empty at
  each host's next run. For most, the run passes with the part off, which may be the git proxy's App
  key or the alerts' bot, and the journal's line alone says so. A few still fail the run, as
  `WS_TELEGRAM_CHAT` does where the bot's token stands. Put the line back from git's history, or set
  the value under the new name, by a pull request.
- An input that is newer than a host's ws is left out there, with a line that names it, until
  `ws update`. A default that refers to one is refused.
- journald drops a line of a token's shape from the timer's runs, but a key's later lines would
  stay. The run prints no value: a plan leaves a secret file's content out.
- git keeps every encrypted version of `fnox.toml`, and a new recipient list changes the current
  file alone. So a leaked identity, the fleet key, the YubiKey's or the
  backup's, opens each value ever sealed to it. Rotate each value that it sealed, and revoke the
  old ones at their source: a new key alone is not enough.

### The fleet key

Every enrolled host holds the fleet key, an age identity that opens the values of `fnox.toml`, so a
new host opens them with no change to the repository. `ws macos servers enroll` sends it, and
`ws ubuntu host secrets-key fleet` reads it on standard input and seals it as
`/var/lib/ws/secrets-key/fleet.cred`, by the TPM where the host has one. It holds the identity in
use, and the one before it while a new one waits to land, so the host opens the file on either side
of the merge. The same identities sent again write nothing.

### The credentials

The host's services take its secrets as credentials that `systemd-creds` seals, never as plain
files. An empty input removes its credential. One whose seal fails to open fails the run and stays,
naming the keys' reset.

### The fetch

The task clones the repository that `WS_SECRETS_REPO` names, in the root `mise.toml`, by the host's
read-only deploy key, titled with the hostname. GitHub's ed25519 key alone proves github.com, as
[github_known_hosts](github_known_hosts) pins it, and ssh reads nothing of root's own. The deploy
key stands open in a file of the tmpfs for the fetch alone, and no agent serves it. The task
refuses a clone that differs from origin's `main` in any way. Remove the clone, and the next run
clones it again.

fnox runs what its files configure as root, such as a lease's command. So the task has
`ws ubuntu host secrets inputs` check them before the fleet key opens:

- A host reads `fnox.toml`, a regular file. Any other file that fnox would load, such as
  `fnox.local.toml` or `.fnox.toml`, is refused. A file of a profile is left alone, as fnox reads it
  under `-P` or `FNOX_PROFILE`, and the task passes neither.
- `fnox.toml` holds `root = true`, as fnox would load the files above the clone without it.
- It holds `root`, `if_missing`, providers and secrets alone. A secret is a value of an age
  provider that the file holds, or a `default` of [references](#references) that fnox can follow.

A refusal names the file and the key, and never a value: mend the file by a pull request there. fnox
then takes the inputs alone, by `--only`. The flag is no check of the files, as a provider's command
would still run under it.

mise starts in ws's own directory, as a `.miserc.toml` of the clone could hide a config file of ws's
from the bootstrap.

## See also

- [The secrets on the Mac](../../../macos/roles/secrets/README.md), and the
  [runbook](../../runbook.md#the-keys-reset).
